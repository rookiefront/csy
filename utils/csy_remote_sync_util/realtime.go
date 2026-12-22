package csy_remote_sync_util

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
	"golang.org/x/crypto/ssh"
)

// RealtimeOptions 实时同步的方向和节奏。
type RealtimeOptions struct {
	Direction string        // both（默认，双向）/ push（只推）/ pull（只拉）
	Debounce  time.Duration // 本地连续改动合并多久再跑一轮，默认 800ms
	Poll      time.Duration // 多久扫一遍远端（远端没法监听），默认 10s
}

// RealtimeHooks 实时同步的进度回调，都在同步 goroutine 里调用，别阻塞。
type RealtimeHooks struct {
	OnPass  func(Result)             // 每轮跑完（成功）
	OnError func(error)              // 这一轮出错（连不上会自动重连重试）
	OnEvent func(phase, path string) // scan / connect / retry 之类
}

// Realtime 实时同步（支持 push / pull / both，默认双向），一直跑到 opt.Cancel 返回 true（返回 nil）。
//
//   - push / both：本地用 fsnotify 递归监听，改动合并 Debounce 后跑一轮
//   - pull / both：远端没有 agent，按 Poll 间隔扫一遍
//   - 断线不退出：关掉连接、按 2 秒退避重连，重连期间本地监听还在
//
// Delete / Force / DryRun 在实时模式下不生效（实时就是按「大小 + 时间」同步）。
func Realtime(cfg Config, opt Options, rt RealtimeOptions, hooks RealtimeHooks) error {
	direction := strings.ToLower(strings.TrimSpace(rt.Direction))
	if direction == "" || direction == "watch" {
		direction = "both"
	}
	if direction != "push" && direction != "pull" && direction != "both" {
		return errors.New("实时同步方向只能是 push、pull 或 both")
	}
	debounce := rt.Debounce
	if debounce <= 0 {
		debounce = 800 * time.Millisecond
	}
	poll := rt.Poll
	if poll <= 0 {
		poll = 10 * time.Second
	}

	localRoot, err := localRootDir(opt.LocalDir)
	if err != nil {
		return err
	}
	remoteRoot, err := remoteRootDir(opt.RemoteDir)
	if err != nil {
		return err
	}

	var watcher *recursiveWatcher
	if direction != "pull" {
		watcher, err = newRecursiveWatcher(localRoot, opt.Ignore)
		if err != nil {
			return err
		}
		defer watcher.Close()
	}

	var (
		client     *ssh.Client
		sftpClient remoteFS
		transport  string
	)
	closeClient := func() {
		if sftpClient != nil {
			_ = sftpClient.Close()
			sftpClient = nil
		}
		if client != nil {
			_ = client.Close()
			client = nil
		}
	}
	defer closeClient()

	// options 里的 Cancel 给到每一轮，取消时文件之间就会停
	stopped := func() bool { return opt.Cancel != nil && opt.Cancel() }

	var lastConnect time.Time
	ensureConn := func() bool {
		if client != nil && sftpClient != nil {
			return true
		}
		if time.Since(lastConnect) < 2*time.Second {
			return false
		}
		lastConnect = time.Now()
		c, s, kind, err := DialFS(cfg)
		if err != nil {
			if hooks.OnError != nil {
				hooks.OnError(err)
			}
			return false
		}
		client, sftpClient, transport = c, s, kind
		return true
	}

	runPass := func() {
		if !ensureConn() {
			return
		}
		if hooks.OnEvent != nil {
			hooks.OnEvent("scan", "")
		}
		var (
			res Result
			err error
		)
		switch direction {
		case "push":
			res, err = syncPushOnce(localRoot, remoteRoot, sftpClient, transport, opt)
		case "pull":
			res, err = syncPullOnce(localRoot, remoteRoot, sftpClient, transport, opt)
		default:
			res, err = syncBothOnce(localRoot, remoteRoot, sftpClient, transport, opt)
		}
		if err == nil {
			if hooks.OnPass != nil {
				hooks.OnPass(res)
			}
			return
		}
		if errors.Is(err, ErrCanceled) {
			return
		}
		if hooks.OnError != nil {
			hooks.OnError(err)
		}
		// 多半是连接断了：关掉，下一轮重连
		closeClient()
	}

	if !ensureConn() {
		// 第一次就连不上也别退出：本地监听继续，2 秒后重试
		if hooks.OnEvent != nil {
			hooks.OnEvent("retry", "首次连接失败，稍后重试")
		}
	} else {
		if hooks.OnEvent != nil {
			hooks.OnEvent("connect", "")
		}
		runPass()
	}

	heartbeat := time.NewTicker(100 * time.Millisecond)
	defer heartbeat.Stop()

	var events <-chan fsnotify.Event
	var errorsCh <-chan error
	if watcher != nil {
		events = watcher.Events
		errorsCh = watcher.Errors
	}

	var lastLocalEvent time.Time
	lastPass := time.Now()

	for {
		if stopped() {
			return nil
		}
		select {
		case <-heartbeat.C:
			now := time.Now()
			dueLocal := !lastLocalEvent.IsZero() && now.Sub(lastLocalEvent) >= debounce
			duePoll := now.Sub(lastPass) >= poll
			if !dueLocal && !duePoll {
				continue
			}
			lastPass = now
			lastLocalEvent = time.Time{}
			runPass()
			// 自己刚写回本地的文件也会触发事件，跑完清一下，别自激
			if watcher != nil {
				watcher.drain()
			}
		case ev, ok := <-events:
			if !ok {
				events = nil
				continue
			}
			if ev.Op != 0 {
				lastLocalEvent = time.Now()
			}
		case err, ok := <-errorsCh:
			if ok && err != nil && hooks.OnError != nil {
				hooks.OnError(err)
			}
		}
	}
}

// recursiveWatcher 递归监听目录：新建子目录自动加监听，忽略规则命中的目录不进去。
type recursiveWatcher struct {
	Events chan fsnotify.Event
	Errors chan error

	fsw     *fsnotify.Watcher
	root    string
	ignores []string

	mu   sync.Mutex
	dirs map[string]bool
}

func newRecursiveWatcher(root string, ignores []string) (*recursiveWatcher, error) {
	fsw, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	rw := &recursiveWatcher{
		Events:  make(chan fsnotify.Event, 4096),
		Errors:  make(chan error, 16),
		fsw:     fsw,
		root:    root,
		ignores: ignores,
		dirs:    make(map[string]bool, 64),
	}
	if err := rw.addTree(root); err != nil {
		_ = fsw.Close()
		return nil, err
	}
	go rw.loop()
	return rw, nil
}

func (r *recursiveWatcher) addTree(dir string) error {
	return filepath.WalkDir(dir, func(current string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.IsDir() {
			// 权限不足之类：跳过这个目录，不整体失败
			return nil
		}
		rel, relErr := filepath.Rel(r.root, current)
		if relErr != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if rel != "." && len(r.ignores) > 0 && ignored(r.ignores, rel, true) {
			return filepath.SkipDir
		}
		if addErr := r.fsw.Add(current); addErr != nil {
			return nil
		}
		r.mu.Lock()
		r.dirs[current] = true
		r.mu.Unlock()
		return nil
	})
}

func (r *recursiveWatcher) loop() {
	for {
		select {
		case ev, ok := <-r.fsw.Events:
			if !ok {
				close(r.Events)
				return
			}
			// 新建的目录（包括 mkdir -p 中间层）补上监听
			if ev.Op&fsnotify.Create != 0 {
				if info, err := os.Stat(ev.Name); err == nil && info.IsDir() {
					_ = r.addTree(ev.Name)
				}
			}
			select {
			case r.Events <- ev:
			default:
				// 事件太多：丢掉也可以，下一轮轮询会补齐
			}
		case err, ok := <-r.fsw.Errors:
			if !ok {
				continue
			}
			select {
			case r.Errors <- err:
			default:
			}
		}
	}
}

func (r *recursiveWatcher) drain() {
	for {
		select {
		case _, ok := <-r.Events:
			if !ok {
				return
			}
		default:
			return
		}
	}
}

func (r *recursiveWatcher) Close() error {
	return r.fsw.Close()
}
