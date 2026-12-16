package csy_remote_sync_util

import (
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

// startTestSFTP 起一个本地 SSH + SFTP 服务（tester/secret），给同步测试当远端。
func startTestSFTP(t *testing.T) (Config, func()) {
	t.Helper()
	_, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("生成主机密钥失败：%v", err)
	}
	signer, err := ssh.NewSignerFromKey(privateKey)
	if err != nil {
		t.Fatalf("主机密钥不可用：%v", err)
	}
	serverConfig := &ssh.ServerConfig{
		PasswordCallback: func(conn ssh.ConnMetadata, password []byte) (*ssh.Permissions, error) {
			if conn.User() == "tester" && string(password) == "secret" {
				return nil, nil
			}
			return nil, fmt.Errorf("认证失败")
		},
	}
	serverConfig.AddHostKey(signer)

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("监听失败：%v", err)
	}
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go serveTestSSH(conn, serverConfig)
		}
	}()

	cfg := Config{
		Host: "127.0.0.1", Port: listener.Addr().(*net.TCPAddr).Port,
		User: "tester", Password: "secret", TimeoutSec: 5,
	}
	return cfg, func() { _ = listener.Close() }
}

func serveTestSSH(conn net.Conn, config *ssh.ServerConfig) {
	sshConn, chans, reqs, err := ssh.NewServerConn(conn, config)
	if err != nil {
		return
	}
	defer sshConn.Close()
	go ssh.DiscardRequests(reqs)
	for newChannel := range chans {
		if newChannel.ChannelType() != "session" {
			_ = newChannel.Reject(ssh.UnknownChannelType, "只支持 session")
			continue
		}
		channel, requests, err := newChannel.Accept()
		if err != nil {
			continue
		}
		go func(in <-chan *ssh.Request) {
			for req := range in {
				// 只放行 `subsystem sftp`，其它请求一律拒绝
				ok := req.Type == "subsystem" && len(req.Payload) > 4 && string(req.Payload[4:]) == "sftp"
				_ = req.Reply(ok, nil)
			}
		}(requests)
		go func() {
			server, err := sftp.NewServer(channel)
			if err != nil {
				_ = channel.Close()
				return
			}
			_ = server.Serve()
			_ = server.Close()
		}()
	}
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("建目录失败：%v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("写文件失败：%v", err)
	}
}

func readTestFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读文件失败 %s：%v", path, err)
	}
	return string(data)
}

func TestSyncPushIncremental(t *testing.T) {
	local := t.TempDir()
	remote := t.TempDir()
	writeTestFile(t, filepath.Join(local, "a", "b.txt"), "hello")
	writeTestFile(t, filepath.Join(local, "c", "d.txt"), "world")
	writeTestFile(t, filepath.Join(local, "skip.log"), "nope")

	cfg, stop := startTestSFTP(t)
	defer stop()
	opt := Options{LocalDir: local, RemoteDir: remote, Ignore: []string{"*.log"}}

	first, err := Sync(cfg, opt)
	if err != nil {
		t.Fatalf("第一次同步失败：%v", err)
	}
	if len(first.Uploaded) != 2 || first.Skipped != 0 {
		t.Fatalf("第一次应该传 2 个：%+v", first)
	}
	if got := readTestFile(t, filepath.Join(remote, "a", "b.txt")); got != "hello" {
		t.Fatalf("远端内容不对：%q", got)
	}
	if _, err := os.Stat(filepath.Join(remote, "skip.log")); err == nil {
		t.Fatal("*.log 不该同步过去")
	}

	// 再同步一次：内容没变就不该重传（靠 mtime 对齐）
	second, err := Sync(cfg, opt)
	if err != nil {
		t.Fatalf("第二次同步失败：%v", err)
	}
	if len(second.Uploaded) != 0 || second.Skipped != 2 {
		t.Fatalf("第二次应该全部跳过：%+v", second)
	}

	// 改一个文件：只传这一个
	writeTestFile(t, filepath.Join(local, "a", "b.txt"), "hello again")
	third, err := Sync(cfg, opt)
	if err != nil {
		t.Fatalf("第三次同步失败：%v", err)
	}
	if len(third.Uploaded) != 1 || third.Uploaded[0] != "a/b.txt" {
		t.Fatalf("第三次只该传 a/b.txt：%+v", third)
	}
	if got := readTestFile(t, filepath.Join(remote, "a", "b.txt")); got != "hello again" {
		t.Fatalf("远端内容没更新：%q", got)
	}

	// 本地删一个 + Delete：远端也要删
	if err := os.Remove(filepath.Join(local, "c", "d.txt")); err != nil {
		t.Fatalf("删本地文件失败：%v", err)
	}
	opt.Delete = true
	fourth, err := Sync(cfg, opt)
	if err != nil {
		t.Fatalf("第四次同步失败：%v", err)
	}
	if len(fourth.Deleted) != 1 || fourth.Deleted[0] != "c/d.txt" {
		t.Fatalf("应该删掉 c/d.txt：%+v", fourth)
	}
	if _, err := os.Stat(filepath.Join(remote, "c", "d.txt")); err == nil {
		t.Fatal("远端 c/d.txt 应该被删掉")
	}
}

func TestPullIncremental(t *testing.T) {
	remote := t.TempDir()
	writeTestFile(t, filepath.Join(remote, "x", "y.txt"), "remote-1")
	writeTestFile(t, filepath.Join(remote, "z.txt"), "remote-2")

	cfg, stop := startTestSFTP(t)
	defer stop()
	local := filepath.Join(t.TempDir(), "pulled")

	first, err := Pull(cfg, Options{LocalDir: local, RemoteDir: remote})
	if err != nil {
		t.Fatalf("第一次拉取失败：%v", err)
	}
	if len(first.Uploaded) != 2 {
		t.Fatalf("应该拉 2 个：%+v", first)
	}
	if got := readTestFile(t, filepath.Join(local, "x", "y.txt")); got != "remote-1" {
		t.Fatalf("拉下来的内容不对：%q", got)
	}

	second, err := Pull(cfg, Options{LocalDir: local, RemoteDir: remote})
	if err != nil {
		t.Fatalf("第二次拉取失败：%v", err)
	}
	if len(second.Uploaded) != 0 || second.Skipped != 2 {
		t.Fatalf("第二次应该全部跳过：%+v", second)
	}
}

func TestDryRun(t *testing.T) {
	local := t.TempDir()
	remote := t.TempDir()
	writeTestFile(t, filepath.Join(local, "only.txt"), "data")

	cfg, stop := startTestSFTP(t)
	defer stop()

	res, err := Sync(cfg, Options{LocalDir: local, RemoteDir: remote, DryRun: true})
	if err != nil {
		t.Fatalf("dry-run 失败：%v", err)
	}
	if len(res.Uploaded) != 1 {
		t.Fatalf("dry-run 也算出要传 1 个：%+v", res)
	}
	if _, err := os.Stat(filepath.Join(remote, "only.txt")); err == nil {
		t.Fatal("dry-run 不该真写文件")
	}
}

// 页面「取消」：Cancel 返回 true 后不再传文件，返回 ErrCanceled。
func TestCancel(t *testing.T) {
	local := t.TempDir()
	remote := t.TempDir()
	writeTestFile(t, filepath.Join(local, "a.txt"), "aaa")
	writeTestFile(t, filepath.Join(local, "b.txt"), "bbb")

	cfg, stop := startTestSFTP(t)
	defer stop()

	res, err := Sync(cfg, Options{
		LocalDir:  local,
		RemoteDir: remote,
		Cancel:    func() bool { return true },
	})
	if !errors.Is(err, ErrCanceled) {
		t.Fatalf("期望 ErrCanceled，实际 %v", err)
	}
	if len(res.Uploaded) != 0 {
		t.Fatalf("取消后不该传文件：%+v", res)
	}
	if _, err := os.Stat(filepath.Join(remote, "a.txt")); err == nil {
		t.Fatal("取消后远端不该有文件")
	}
}

// 双向同步：两边缺的互补，同名按修改时间新的赢，再跑一次不动文件。
func TestSyncBoth(t *testing.T) {
	local := t.TempDir()
	remote := t.TempDir()

	// 只在本地 / 只在远端
	writeTestFile(t, filepath.Join(local, "local-only.txt"), "from-local")
	writeTestFile(t, filepath.Join(remote, "remote-only.txt"), "from-remote")
	// 一样的内容
	writeTestFile(t, filepath.Join(local, "same.txt"), "same")
	writeTestFile(t, filepath.Join(remote, "same.txt"), "same")
	// 同名不同版本：本地更新
	writeTestFile(t, filepath.Join(local, "conflict.txt"), "local-new")
	remoteConflict := filepath.Join(remote, "conflict.txt")
	writeTestFile(t, remoteConflict, "remote-old")
	// 同名不同版本：远端更新
	localConflict := filepath.Join(local, "remote-wins.txt")
	writeTestFile(t, localConflict, "local-old")
	writeTestFile(t, filepath.Join(remote, "remote-wins.txt"), "remote-new")
	if err := os.Chtimes(remoteConflict, time.Now().Add(-2*time.Hour), time.Now().Add(-2*time.Hour)); err != nil {
		t.Fatalf("改远端时间失败：%v", err)
	}
	// remote-wins 的本地那份要旧一点
	earlier := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(localConflict, earlier, earlier); err != nil {
		t.Fatalf("改本地时间失败：%v", err)
	}

	cfg, stop := startTestSFTP(t)
	defer stop()

	res, err := SyncBoth(cfg, Options{LocalDir: local, RemoteDir: remote})
	if err != nil {
		t.Fatalf("双向同步失败：%v", err)
	}
	if len(res.Uploaded) != 2 { // local-only, conflict
		t.Fatalf("上传数不对：%+v", res.Uploaded)
	}
	if len(res.Downloaded) != 2 { // remote-only, remote-wins
		t.Fatalf("下载数不对：%+v", res.Downloaded)
	}
	if res.Skipped != 1 { // same.txt
		t.Fatalf("跳过数不对：%+v", res)
	}

	cases := []struct{ rel, want string }{
		{"local-only.txt", "from-local"},
		{"remote-only.txt", "from-remote"},
		{"same.txt", "same"},
		{"conflict.txt", "local-new"},
		{"remote-wins.txt", "remote-new"},
	}
	for _, item := range cases {
		if got := readTestFile(t, filepath.Join(local, item.rel)); got != item.want {
			t.Fatalf("本地 %s = %q，期望 %q", item.rel, got, item.want)
		}
		if got := readTestFile(t, filepath.Join(remote, item.rel)); got != item.want {
			t.Fatalf("远端 %s = %q，期望 %q", item.rel, got, item.want)
		}
	}

	// 已收敛：再跑一次不该再传
	res, err = SyncBoth(cfg, Options{LocalDir: local, RemoteDir: remote})
	if err != nil {
		t.Fatalf("二次双向同步失败：%v", err)
	}
	if len(res.Uploaded)+len(res.Downloaded) != 0 {
		t.Fatalf("收敛后还在传：%+v", res)
	}
}

func TestIgnored(t *testing.T) {
	patterns := []string{"*.log", "node_modules", "tmp/**", "build/", "# 注释", ""}
	cases := []struct {
		rel   string
		isDir bool
		want  bool
	}{
		{"a.log", false, true},
		{"deep/dir/b.log", false, true},
		{"node_modules", true, true},
		{"deep/node_modules", true, true},
		{"tmp/x/y.txt", false, true},
		{"tmp", true, true},
		{"build", true, true},
		{"build", false, false}, // 只匹配目录
		{"src/main.go", false, false},
		{"", false, false},
	}
	for _, item := range cases {
		if got := ignored(patterns, item.rel, item.isDir); got != item.want {
			t.Fatalf("ignored(%q, dir=%v) = %v，期望 %v", item.rel, item.isDir, got, item.want)
		}
	}
}

func TestLoadConfig(t *testing.T) {
	dir := t.TempDir()
	arrayFile := filepath.Join(dir, "array.yaml")
	writeTestFile(t, arrayFile, "hosts:\n  - name: a\n    host: 1.1.1.1\n    user: root\n  - name: b\n    host: 2.2.2.2\n")
	list, err := LoadConfig(arrayFile)
	if err != nil || len(list) != 2 || list[1].Host != "2.2.2.2" {
		t.Fatalf("带 hosts 的配置读不对：%v %+v", err, list)
	}
	if cfg, err := FindConfig(list, "b"); err != nil || cfg.Host != "2.2.2.2" {
		t.Fatalf("按名字找不到：%v %+v", err, cfg)
	}
	if cfg, err := FindConfig(list, ""); err != nil || cfg.Name != "a" {
		t.Fatalf("空名字应该取第一台：%v %+v", err, cfg)
	}
	if _, err := FindConfig(list, "nope"); err == nil {
		t.Fatal("找不到应该报错")
	}

	singleFile := filepath.Join(dir, "single.yaml")
	writeTestFile(t, singleFile, "host: 3.3.3.3\nport: 2222\n")
	single, err := LoadConfig(singleFile)
	if err != nil || len(single) != 1 || single[0].Port != 2222 {
		t.Fatalf("单台配置读不对：%v %+v", err, single)
	}

	if _, err := LoadConfig(filepath.Join(dir, "missing.yaml")); err == nil || !strings.Contains(err.Error(), "读同步配置失败") {
		t.Fatalf("文件不存在应该报错：%v", err)
	}
}

func waitFor(t *testing.T, timeout time.Duration, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("等待超时：%s", what)
}

// 实时同步：本地改动自动推、远端改动轮询拉，停止后 Realtime 返回。
func TestRealtime(t *testing.T) {
	local := t.TempDir()
	remote := t.TempDir()
	writeTestFile(t, filepath.Join(local, "seed.txt"), "seed")

	cfg, stopServer := startTestSFTP(t)
	defer stopServer()

	stop := make(chan struct{})
	done := make(chan error, 1)
	passes := make(chan Result, 64)
	go func() {
		done <- Realtime(cfg, Options{
			LocalDir:  local,
			RemoteDir: remote,
			Cancel: func() bool {
				select {
				case <-stop:
					return true
				default:
					return false
				}
			},
		}, RealtimeOptions{Debounce: 200 * time.Millisecond, Poll: 300 * time.Millisecond}, RealtimeHooks{
			OnPass: func(res Result) {
				select {
				case passes <- res:
				default:
				}
			},
		})
	}()

	// 首轮：现有文件先补齐
	waitFor(t, 5*time.Second, "首轮把 seed.txt 推上去", func() bool {
		_, err := os.Stat(filepath.Join(remote, "seed.txt"))
		return err == nil
	})

	// 本地新建文件 → 自动推
	writeTestFile(t, filepath.Join(local, "new.txt"), "new")
	waitFor(t, 5*time.Second, "本地新文件自动推上去", func() bool {
		_, err := os.Stat(filepath.Join(remote, "new.txt"))
		return err == nil
	})

	// 远端新建文件 → 轮询拉回来
	writeTestFile(t, filepath.Join(remote, "from-remote.txt"), "remote")
	waitFor(t, 5*time.Second, "远端新文件被拉回来", func() bool {
		_, err := os.Stat(filepath.Join(local, "from-remote.txt"))
		return err == nil
	})

	close(stop)
	select {
	case err := <-done:
		if err != nil && !errors.Is(err, ErrCanceled) {
			t.Fatalf("Realtime 退出错误：%v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("关闭后 Realtime 没退出")
	}
}
