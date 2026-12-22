package csy_remote_sync_util

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// ErrCanceled 同步被 Options.Cancel 叫停。
var ErrCanceled = errors.New("同步已取消")

func canceled(opt Options) bool { return opt.Cancel != nil && opt.Cancel() }

// Options 一次同步的参数。
type Options struct {
	LocalDir    string   // 本地目录（推）或落到哪个目录（拉）
	RemoteDir   string   // 远端目录（例如 /root/app）；相对路径按远端登录用户的家目录算
	Ignore      []string // 忽略规则：不带 / 的按文件名匹配（*.log），带 / 的按相对路径匹配（tmp/**）
	Delete      bool     // 删掉目标端多出来的文件（危险，默认关）
	DryRun      bool     // 只算一遍，不真传
	Force       bool     // 不比大小 / 时间，全部重传
	Concurrency int      // 并行传输数，默认 4
	Progress    func(Progress)
	Cancel      func() bool // 每传一个文件问一次；返回 true 就停下来（页面「取消」用）
}

// Progress 进度回调（面板上显示「3/120 上传 a/b.txt」这类信息用）。
type Progress struct {
	Phase      string // scan / upload / download / delete / done
	Path       string // 当前文件（相对路径）
	Index      int    // 第几个
	Total      int    // 一共几个
	Bytes      int64  // 已传字节
	TotalBytes int64  // 这轮要传的总字节
}

// Result 一次同步的结果。
type Result struct {
	Uploaded   []string      // 推上去的文件（拉取时是 Downloaded）
	Downloaded []string      // 双向同步时从远端拉回来的文件
	Skipped    int           // 内容没变、跳过的文件数
	Deleted    []string      // 删掉的文件
	Bytes      int64         // 传输的字节数
	Elapsed    time.Duration // 耗时
	Transport  string        // 走的路子：sftp / sftp-exec / ssh-exec
}

// Sync 把本地目录推到远端（rsync 式增量：大小 + 修改时间一致就跳过）。
func Sync(cfg Config, opt Options) (Result, error) {
	start := time.Now()
	localRoot, err := localRootDir(opt.LocalDir)
	if err != nil {
		return Result{}, err
	}
	remoteRoot, err := remoteRootDir(opt.RemoteDir)
	if err != nil {
		return Result{}, err
	}

	localFiles, localDirs, err := scanLocal(localRoot, opt.Ignore, opt.Progress)
	if err != nil {
		return Result{}, err
	}

	client, sftpClient, transport, err := DialFS(cfg)
	if err != nil {
		return Result{}, err
	}
	defer client.Close()
	defer sftpClient.Close()

	remoteFiles, remoteDirs, err := scanRemote(sftpClient, remoteRoot, opt.Ignore)
	if err != nil {
		return Result{}, err
	}

	result := Result{Uploaded: make([]string, 0, len(localFiles)), Transport: transport}

	// 1. 先把远端目录补齐（按层级从浅到深）
	for dir := range localDirs {
		target := path.Join(remoteRoot, dir)
		if remoteDirs[dir] || opt.DryRun {
			continue
		}
		if err := sftpClient.MkdirAll(target); err != nil {
			return result, fmt.Errorf("远端建目录失败 %s：%w", target, err)
		}
	}

	// 2. 挑出要传的文件
	type job struct {
		rel  string
		info fs.FileInfo
	}
	todo := make([]job, 0, len(localFiles))
	for rel, info := range localFiles {
		if opt.Force || needTransfer(info, remoteFiles[rel], remoteFiles[rel] != nil) {
			todo = append(todo, job{rel: rel, info: info})
		} else {
			result.Skipped++
		}
	}
	sort.Slice(todo, func(i, j int) bool { return todo[i].rel < todo[j].rel })
	var totalBytes int64
	for _, item := range todo {
		totalBytes += item.info.Size()
	}

	// 3. 并行传
	if len(todo) > 0 && !opt.DryRun {
		concurrency := opt.Concurrency
		if concurrency <= 0 {
			concurrency = 4
		}
		var (
			mu       sync.Mutex
			wg       sync.WaitGroup
			sem      = make(chan struct{}, concurrency)
			firstErr error
			sent     int64
			done     int
		)
		for _, item := range todo {
			item := item
			if canceled(opt) {
				break
			}
			wg.Add(1)
			sem <- struct{}{}
			go func() {
				defer wg.Done()
				defer func() { <-sem }()
				if canceled(opt) {
					return
				}
				src := filepath.Join(localRoot, filepath.FromSlash(item.rel))
				dst := path.Join(remoteRoot, item.rel)
				if err := uploadFile(sftpClient, src, dst, item.info.Mode(), item.info.ModTime()); err != nil {
					mu.Lock()
					if firstErr == nil {
						firstErr = fmt.Errorf("上传 %s 失败：%w", item.rel, err)
					}
					mu.Unlock()
					return
				}
				mu.Lock()
				result.Uploaded = append(result.Uploaded, item.rel)
				result.Bytes += item.info.Size()
				sent += item.info.Size()
				done++
				index, bytes := done, sent
				mu.Unlock()
				reportProgress(opt.Progress, Progress{
					Phase: "upload", Path: item.rel, Index: index, Total: len(todo),
					Bytes: bytes, TotalBytes: totalBytes,
				})
			}()
		}
		wg.Wait()
		if firstErr != nil {
			result.Elapsed = time.Since(start)
			return result, firstErr
		}
		if canceled(opt) {
			result.Elapsed = time.Since(start)
			return result, ErrCanceled
		}
	} else {
		for _, item := range todo {
			if canceled(opt) {
				result.Elapsed = time.Since(start)
				return result, ErrCanceled
			}
			result.Uploaded = append(result.Uploaded, item.rel)
			result.Bytes += item.info.Size()
		}
	}
	sort.Strings(result.Uploaded)

	// 4. 删掉远端多出来的文件
	if opt.Delete {
		extra := make([]string, 0, 8)
		for rel := range remoteFiles {
			if _, ok := localFiles[rel]; ok {
				continue
			}
			extra = append(extra, rel)
		}
		sort.Strings(extra)
		for _, rel := range extra {
			if canceled(opt) {
				result.Elapsed = time.Since(start)
				return result, ErrCanceled
			}
			target := path.Join(remoteRoot, rel)
			if opt.DryRun {
				result.Deleted = append(result.Deleted, rel)
				reportProgress(opt.Progress, Progress{Phase: "delete", Path: rel})
				continue
			}
			if err := sftpClient.Remove(target); err != nil {
				return result, fmt.Errorf("删远端文件失败 %s：%w", target, err)
			}
			result.Deleted = append(result.Deleted, rel)
			reportProgress(opt.Progress, Progress{Phase: "delete", Path: rel})
		}
		// 远端多出来的目录（从深到浅删，删不掉就算了：非空说明还有文件）
		for _, dir := range sortDirsDeepFirst(remoteDirs, localDirs) {
			if opt.DryRun {
				continue
			}
			_ = sftpClient.RemoveDirectory(path.Join(remoteRoot, dir))
		}
	}

	result.Elapsed = time.Since(start)
	reportProgress(opt.Progress, Progress{Phase: "done", Index: len(result.Uploaded), Total: len(todo)})
	return result, nil
}

// Pull 把远端目录拉回本地（同样只拉变化的文件）。
func Pull(cfg Config, opt Options) (Result, error) {
	start := time.Now()
	localRoot, err := localRootDir(opt.LocalDir)
	if err != nil {
		return Result{}, err
	}
	remoteRoot, err := remoteRootDir(opt.RemoteDir)
	if err != nil {
		return Result{}, err
	}

	client, sftpClient, transport, err := DialFS(cfg)
	if err != nil {
		return Result{}, err
	}
	defer client.Close()
	defer sftpClient.Close()

	remoteFiles, remoteDirs, err := scanRemote(sftpClient, remoteRoot, opt.Ignore)
	if err != nil {
		return Result{}, err
	}
	localFiles, localDirs, err := scanLocal(localRoot, opt.Ignore, opt.Progress)
	if err != nil {
		return Result{}, err
	}

	result := Result{Uploaded: make([]string, 0, len(remoteFiles)), Transport: transport}

	for dir := range remoteDirs {
		target := filepath.Join(localRoot, filepath.FromSlash(dir))
		if localDirs[dir] || opt.DryRun {
			continue
		}
		if err := os.MkdirAll(target, 0o755); err != nil {
			return result, fmt.Errorf("本地建目录失败 %s：%w", target, err)
		}
	}

	type job struct {
		rel  string
		info fs.FileInfo
	}
	todo := make([]job, 0, len(remoteFiles))
	for rel, info := range remoteFiles {
		if opt.Force || needTransfer(info, localFiles[rel], localFiles[rel] != nil) {
			todo = append(todo, job{rel: rel, info: info})
		} else {
			result.Skipped++
		}
	}
	sort.Slice(todo, func(i, j int) bool { return todo[i].rel < todo[j].rel })
	var totalBytes int64
	for _, item := range todo {
		totalBytes += item.info.Size()
	}

	for index, item := range todo {
		if canceled(opt) {
			result.Elapsed = time.Since(start)
			return result, ErrCanceled
		}
		if opt.DryRun {
			result.Uploaded = append(result.Uploaded, item.rel)
			result.Bytes += item.info.Size()
			continue
		}
		src := path.Join(remoteRoot, item.rel)
		dst := filepath.Join(localRoot, filepath.FromSlash(item.rel))
		if err := downloadFile(sftpClient, src, dst, item.info.Mode()); err != nil {
			result.Elapsed = time.Since(start)
			return result, fmt.Errorf("下载 %s 失败：%w", item.rel, err)
		}
		if err := os.Chtimes(dst, time.Now(), item.info.ModTime()); err != nil {
			// 时间戳设不上不影响同步结果，下次可能重传而已
			_ = err
		}
		result.Uploaded = append(result.Uploaded, item.rel)
		result.Bytes += item.info.Size()
		reportProgress(opt.Progress, Progress{
			Phase: "download", Path: item.rel, Index: index + 1, Total: len(todo),
			Bytes: result.Bytes, TotalBytes: totalBytes,
		})
	}

	if opt.Delete {
		extra := make([]string, 0, 8)
		for rel := range localFiles {
			if _, ok := remoteFiles[rel]; ok {
				continue
			}
			extra = append(extra, rel)
		}
		sort.Strings(extra)
		for _, rel := range extra {
			if canceled(opt) {
				result.Elapsed = time.Since(start)
				return result, ErrCanceled
			}
			if !opt.DryRun {
				if err := os.Remove(filepath.Join(localRoot, filepath.FromSlash(rel))); err != nil {
					return result, fmt.Errorf("删本地文件失败 %s：%w", rel, err)
				}
			}
			result.Deleted = append(result.Deleted, rel)
			reportProgress(opt.Progress, Progress{Phase: "delete", Path: rel})
		}
		for _, dir := range sortDirsDeepFirst(localDirs, remoteDirs) {
			if !opt.DryRun {
				_ = os.Remove(filepath.Join(localRoot, filepath.FromSlash(dir)))
			}
		}
	}

	result.Elapsed = time.Since(start)
	reportProgress(opt.Progress, Progress{Phase: "done", Index: len(result.Uploaded), Total: len(todo)})
	return result, nil
}

// SyncBoth 双向同步：两边各缺的文件补到对面；同名文件比修改时间，新的覆盖旧的
// （时间一样但大小不同时算冲突，以本地为准）。
//
// 注意：
//   - Delete 在双向里没有意义（单边存在按「新增」处理，不是多余），会被忽略；
//   - 没有同步状态库，所以「一边删了文件」不会传到另一边；
//   - Force 也只对单向有效，双向总是按大小 + 时间判断。
func SyncBoth(cfg Config, opt Options) (Result, error) {
	localRoot, err := localRootDir(opt.LocalDir)
	if err != nil {
		return Result{}, err
	}
	remoteRoot, err := remoteRootDir(opt.RemoteDir)
	if err != nil {
		return Result{}, err
	}

	client, sftpClient, transport, err := DialFS(cfg)
	if err != nil {
		return Result{}, err
	}
	defer client.Close()
	defer sftpClient.Close()

	return syncBothOnce(localRoot, remoteRoot, sftpClient, transport, opt)
}

// syncBothOnce 在已经连好的远端连接上跑一轮双向同步（实时同步会反复调用它）。
func syncBothOnce(localRoot, remoteRoot string, sftpClient remoteFS, transport string, opt Options) (Result, error) {
	start := time.Now()

	localFiles, localDirs, err := scanLocal(localRoot, opt.Ignore, opt.Progress)
	if err != nil {
		return Result{}, err
	}

	remoteFiles, remoteDirs, err := scanRemote(sftpClient, remoteRoot, opt.Ignore)
	if err != nil {
		return Result{}, err
	}

	// 1. 两边的目录都补齐
	if !opt.DryRun {
		for dir := range localDirs {
			if remoteDirs[dir] {
				continue
			}
			if err := sftpClient.MkdirAll(path.Join(remoteRoot, dir)); err != nil {
				return Result{}, fmt.Errorf("远端建目录失败 %s：%w", path.Join(remoteRoot, dir), err)
			}
		}
		for dir := range remoteDirs {
			if localDirs[dir] {
				continue
			}
			if err := os.MkdirAll(filepath.Join(localRoot, filepath.FromSlash(dir)), 0o755); err != nil {
				return Result{}, fmt.Errorf("本地建目录失败 %s：%w", dir, err)
			}
		}
	}

	// 2. 挑出要动的文件：缺的补、都有的比时间
	type job struct {
		rel  string
		up   bool // true = 本地 → 远端
		info fs.FileInfo
	}
	todo := make([]job, 0, len(localFiles)+len(remoteFiles))
	result := Result{Uploaded: make([]string, 0, len(localFiles)), Downloaded: make([]string, 0, 8), Transport: transport}
	for rel, linfo := range localFiles {
		rinfo, exists := remoteFiles[rel]
		if !exists {
			todo = append(todo, job{rel: rel, up: true, info: linfo})
			continue
		}
		if !needTransfer(linfo, rinfo, true) {
			result.Skipped++
			continue
		}
		switch {
		case linfo.ModTime().After(rinfo.ModTime().Add(time.Second)):
			todo = append(todo, job{rel: rel, up: true, info: linfo})
		case rinfo.ModTime().After(linfo.ModTime().Add(time.Second)):
			todo = append(todo, job{rel: rel, up: false, info: rinfo})
		default:
			// 时间差不多但大小不同：冲突，本地赢
			todo = append(todo, job{rel: rel, up: true, info: linfo})
		}
	}
	for rel, rinfo := range remoteFiles {
		if _, exists := localFiles[rel]; exists {
			continue
		}
		todo = append(todo, job{rel: rel, up: false, info: rinfo})
	}
	sort.Slice(todo, func(i, j int) bool { return todo[i].rel < todo[j].rel })
	var totalBytes int64
	for _, item := range todo {
		totalBytes += item.info.Size()
	}

	// 3. 并行传（上传 / 下载混在一起，进度里用 phase 区分）
	if len(todo) > 0 && !opt.DryRun {
		concurrency := opt.Concurrency
		if concurrency <= 0 {
			concurrency = 4
		}
		var (
			mu       sync.Mutex
			wg       sync.WaitGroup
			sem      = make(chan struct{}, concurrency)
			firstErr error
			sent     int64
			done     int
		)
		for _, item := range todo {
			item := item
			if canceled(opt) {
				break
			}
			wg.Add(1)
			sem <- struct{}{}
			go func() {
				defer wg.Done()
				defer func() { <-sem }()
				if canceled(opt) {
					return
				}
				var err error
				phase := "upload"
				if item.up {
					err = uploadFile(sftpClient,
						filepath.Join(localRoot, filepath.FromSlash(item.rel)),
						path.Join(remoteRoot, item.rel), item.info.Mode(), item.info.ModTime())
				} else {
					phase = "download"
					dst := filepath.Join(localRoot, filepath.FromSlash(item.rel))
					_ = os.MkdirAll(filepath.Dir(dst), 0o755)
					err = downloadFile(sftpClient, path.Join(remoteRoot, item.rel), dst, item.info.Mode())
					if err == nil {
						if chtimesErr := os.Chtimes(dst, time.Now(), item.info.ModTime()); chtimesErr != nil {
							// 时间戳设不上只影响下次判断，不算失败
							_ = chtimesErr
						}
					}
				}
				if err != nil {
					mu.Lock()
					if firstErr == nil {
						firstErr = fmt.Errorf("%s %s 失败：%w", phase, item.rel, err)
					}
					mu.Unlock()
					return
				}
				mu.Lock()
				if item.up {
					result.Uploaded = append(result.Uploaded, item.rel)
				} else {
					result.Downloaded = append(result.Downloaded, item.rel)
				}
				result.Bytes += item.info.Size()
				sent += item.info.Size()
				done++
				index, bytes := done, sent
				mu.Unlock()
				reportProgress(opt.Progress, Progress{
					Phase: phase, Path: item.rel, Index: index, Total: len(todo),
					Bytes: bytes, TotalBytes: totalBytes,
				})
			}()
		}
		wg.Wait()
		if firstErr != nil {
			result.Elapsed = time.Since(start)
			return result, firstErr
		}
		if canceled(opt) {
			result.Elapsed = time.Since(start)
			return result, ErrCanceled
		}
	} else {
		for _, item := range todo {
			if canceled(opt) {
				result.Elapsed = time.Since(start)
				return result, ErrCanceled
			}
			if item.up {
				result.Uploaded = append(result.Uploaded, item.rel)
			} else {
				result.Downloaded = append(result.Downloaded, item.rel)
			}
			result.Bytes += item.info.Size()
		}
	}
	sort.Strings(result.Uploaded)
	sort.Strings(result.Downloaded)

	result.Elapsed = time.Since(start)
	reportProgress(opt.Progress, Progress{Phase: "done", Index: len(result.Uploaded) + len(result.Downloaded), Total: len(todo)})
	return result, nil
}

// syncPushOnce 在已经连好的远端连接上跑一轮单向推送（实时推送会反复调用它）。
func syncPushOnce(localRoot, remoteRoot string, sftpClient remoteFS, transport string, opt Options) (Result, error) {
	start := time.Now()

	localFiles, localDirs, err := scanLocal(localRoot, opt.Ignore, opt.Progress)
	if err != nil {
		return Result{}, err
	}
	remoteFiles, remoteDirs, err := scanRemote(sftpClient, remoteRoot, opt.Ignore)
	if err != nil {
		return Result{}, err
	}

	result := Result{Uploaded: make([]string, 0, len(localFiles)), Transport: transport}
	for dir := range localDirs {
		target := path.Join(remoteRoot, dir)
		if remoteDirs[dir] {
			continue
		}
		if err := sftpClient.MkdirAll(target); err != nil {
			return result, fmt.Errorf("远端建目录失败 %s：%w", target, err)
		}
	}

	type job struct {
		rel  string
		info fs.FileInfo
	}
	todo := make([]job, 0, len(localFiles))
	for rel, info := range localFiles {
		if needTransfer(info, remoteFiles[rel], remoteFiles[rel] != nil) {
			todo = append(todo, job{rel: rel, info: info})
		} else {
			result.Skipped++
		}
	}
	sort.Slice(todo, func(i, j int) bool { return todo[i].rel < todo[j].rel })
	var totalBytes int64
	for _, item := range todo {
		totalBytes += item.info.Size()
	}

	if len(todo) > 0 {
		concurrency := opt.Concurrency
		if concurrency <= 0 {
			concurrency = 4
		}
		var (
			mu       sync.Mutex
			wg       sync.WaitGroup
			sem      = make(chan struct{}, concurrency)
			firstErr error
			sent     int64
			done     int
		)
		for _, item := range todo {
			item := item
			if canceled(opt) {
				break
			}
			wg.Add(1)
			sem <- struct{}{}
			go func() {
				defer wg.Done()
				defer func() { <-sem }()
				if canceled(opt) {
					return
				}
				src := filepath.Join(localRoot, filepath.FromSlash(item.rel))
				dst := path.Join(remoteRoot, item.rel)
				if err := uploadFile(sftpClient, src, dst, item.info.Mode(), item.info.ModTime()); err != nil {
					mu.Lock()
					if firstErr == nil {
						firstErr = fmt.Errorf("上传 %s 失败：%w", item.rel, err)
					}
					mu.Unlock()
					return
				}
				mu.Lock()
				result.Uploaded = append(result.Uploaded, item.rel)
				result.Bytes += item.info.Size()
				sent += item.info.Size()
				done++
				index, bytes := done, sent
				mu.Unlock()
				reportProgress(opt.Progress, Progress{
					Phase: "upload", Path: item.rel, Index: index, Total: len(todo),
					Bytes: bytes, TotalBytes: totalBytes,
				})
			}()
		}
		wg.Wait()
		if firstErr != nil {
			result.Elapsed = time.Since(start)
			return result, firstErr
		}
		if canceled(opt) {
			result.Elapsed = time.Since(start)
			return result, ErrCanceled
		}
	}

	sort.Strings(result.Uploaded)
	result.Elapsed = time.Since(start)
	reportProgress(opt.Progress, Progress{Phase: "done", Index: len(result.Uploaded), Total: len(todo)})
	return result, nil
}

// syncPullOnce 在已经连好的远端连接上跑一轮单向拉取（实时拉取会反复调用它）。
func syncPullOnce(localRoot, remoteRoot string, sftpClient remoteFS, transport string, opt Options) (Result, error) {
	start := time.Now()

	remoteFiles, remoteDirs, err := scanRemote(sftpClient, remoteRoot, opt.Ignore)
	if err != nil {
		return Result{}, err
	}
	localFiles, localDirs, err := scanLocal(localRoot, opt.Ignore, opt.Progress)
	if err != nil {
		return Result{}, err
	}

	result := Result{Downloaded: make([]string, 0, len(remoteFiles)), Transport: transport}
	for dir := range remoteDirs {
		target := filepath.Join(localRoot, filepath.FromSlash(dir))
		if localDirs[dir] {
			continue
		}
		if err := os.MkdirAll(target, 0o755); err != nil {
			return result, fmt.Errorf("本地建目录失败 %s：%w", target, err)
		}
	}

	type job struct {
		rel  string
		info fs.FileInfo
	}
	todo := make([]job, 0, len(remoteFiles))
	for rel, info := range remoteFiles {
		if needTransfer(info, localFiles[rel], localFiles[rel] != nil) {
			todo = append(todo, job{rel: rel, info: info})
		} else {
			result.Skipped++
		}
	}
	sort.Slice(todo, func(i, j int) bool { return todo[i].rel < todo[j].rel })
	var totalBytes int64
	for _, item := range todo {
		totalBytes += item.info.Size()
	}

	for index, item := range todo {
		if canceled(opt) {
			result.Elapsed = time.Since(start)
			return result, ErrCanceled
		}
		src := path.Join(remoteRoot, item.rel)
		dst := filepath.Join(localRoot, filepath.FromSlash(item.rel))
		if err := downloadFile(sftpClient, src, dst, item.info.Mode()); err != nil {
			result.Elapsed = time.Since(start)
			return result, fmt.Errorf("下载 %s 失败：%w", item.rel, err)
		}
		if err := os.Chtimes(dst, time.Now(), item.info.ModTime()); err != nil {
			// 时间戳设不上不影响同步结果，下次可能重拉而已
			_ = err
		}
		result.Downloaded = append(result.Downloaded, item.rel)
		result.Bytes += item.info.Size()
		reportProgress(opt.Progress, Progress{
			Phase: "download", Path: item.rel, Index: index + 1, Total: len(todo),
			Bytes: result.Bytes, TotalBytes: totalBytes,
		})
	}

	sort.Strings(result.Downloaded)
	result.Elapsed = time.Since(start)
	reportProgress(opt.Progress, Progress{Phase: "done", Index: len(result.Downloaded), Total: len(todo)})
	return result, nil
}

// scanLocal 扫本地目录，返回「相对路径 → 文件信息」和目录列表。
func scanLocal(root string, ignores []string, progress func(Progress)) (map[string]fs.FileInfo, map[string]bool, error) {
	files := make(map[string]fs.FileInfo, 64)
	dirs := make(map[string]bool, 16)
	err := filepath.WalkDir(root, func(current string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, current)
		if err != nil {
			return err
		}
		if rel == "." {
			dirs[""] = true
			return nil
		}
		rel = filepath.ToSlash(rel)
		if ignored(ignores, rel, entry.IsDir()) {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.Type()&fs.ModeSymlink != 0 {
			// 软链不跟：跟着同步容易把远端目录搞乱
			return nil
		}
		if entry.IsDir() {
			dirs[rel] = true
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		files[rel] = info
		return nil
	})
	if err != nil {
		return nil, nil, fmt.Errorf("扫本地目录失败：%w", err)
	}
	reportProgress(progress, Progress{Phase: "scan", Index: len(files), Total: len(files)})
	return files, dirs, nil
}

// scanRemote 扫远端目录；目录不存在就当空目录。
func scanRemote(client remoteFS, root string, ignores []string) (map[string]fs.FileInfo, map[string]bool, error) {
	files := make(map[string]fs.FileInfo, 64)
	dirs := make(map[string]bool, 16)
	if _, err := client.Stat(root); err != nil {
		return files, dirs, nil
	}
	dirs[""] = true
	if err := walk(client, root, "", ignores, files, dirs); err != nil {
		return nil, nil, err
	}
	return files, dirs, nil
}

func walk(client remoteFS, root, rel string, ignores []string, files map[string]fs.FileInfo, dirs map[string]bool) error {
	current := root
	if rel != "" {
		current = path.Join(root, rel)
	}
	entries, err := client.ReadDir(current)
	if err != nil {
		return fmt.Errorf("读远端目录失败 %s：%w", current, err)
	}
	for _, entry := range entries {
		child := path.Join(rel, entry.Name())
		if rel == "" {
			child = entry.Name()
		}
		if ignored(ignores, child, entry.IsDir()) {
			continue
		}
		if entry.Mode()&fs.ModeSymlink != 0 {
			continue
		}
		if entry.IsDir() {
			dirs[child] = true
			if err := walk(client, root, child, ignores, files, dirs); err != nil {
				return err
			}
			continue
		}
		if !entry.Mode().IsRegular() {
			continue
		}
		files[child] = entry
	}
	return nil
}

// needTransfer 大小或修改时间（容差 1 秒）不一样就要传。
func needTransfer(source, target fs.FileInfo, exists bool) bool {
	if !exists || target == nil {
		return true
	}
	if source.Size() != target.Size() {
		return true
	}
	diff := source.ModTime().Sub(target.ModTime())
	if diff < 0 {
		diff = -diff
	}
	return diff > time.Second
}

// uploadFile 先写 .part 再改名，传一半断掉不会留个坏文件；最后把远端 mtime 对齐本地，
// 下次同步靠「大小 + 时间」就能判断要不要重传。
func uploadFile(client remoteFS, localPath, remotePath string, mode fs.FileMode, modTime time.Time) error {
	src, err := os.Open(localPath)
	if err != nil {
		return err
	}
	defer src.Close()
	if dir := path.Dir(remotePath); dir != "" && dir != "." {
		if err := client.MkdirAll(dir); err != nil {
			return err
		}
	}
	tmp := remotePath + ".part"
	dst, err := client.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := io.Copy(dst, src); err != nil {
		_ = dst.Close()
		_ = client.Remove(tmp)
		return err
	}
	if err := dst.Close(); err != nil {
		_ = client.Remove(tmp)
		return err
	}
	if mode.Perm() != 0 {
		if err := client.Chmod(tmp, mode.Perm()); err != nil {
			// 有些服务端不让 chmod，不影响内容
			_ = err
		}
	}
	// 目标已存在时先删：Windows 上的 OpenSSH 不允许 rename 覆盖
	_ = client.Remove(remotePath)
	if err := client.Rename(tmp, remotePath); err != nil {
		return err
	}
	if !modTime.IsZero() {
		// 时间戳设不上不影响内容，下次可能重传而已
		_ = client.Chtimes(remotePath, modTime, modTime)
	}
	return nil
}

// downloadFile 同样先写 .part 再改名。
func downloadFile(client remoteFS, remotePath, localPath string, mode fs.FileMode) error {
	src, err := client.Open(remotePath)
	if err != nil {
		return err
	}
	defer src.Close()
	if dir := filepath.Dir(localPath); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	tmp := localPath + ".part"
	perm := mode.Perm()
	if perm == 0 {
		perm = 0o644
	}
	dst, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, perm)
	if err != nil {
		return err
	}
	if _, err := io.Copy(dst, src); err != nil {
		_ = dst.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := dst.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	_ = os.Remove(localPath)
	return os.Rename(tmp, localPath)
}

// localRootDir 本地目录必须存在（拉取时允许不存在，自动建）。
func localRootDir(dir string) (string, error) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		dir = "."
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", fmt.Errorf("本地目录不合法：%w", err)
	}
	if err := os.MkdirAll(abs, 0o755); err != nil {
		return "", fmt.Errorf("建本地目录失败 %s：%w", abs, err)
	}
	return abs, nil
}

// remoteRootDir 远端目录统一成斜杠路径。
func remoteRootDir(dir string) (string, error) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return "", fmt.Errorf("RemoteDir 必填（例如 /root/app）")
	}
	return path.Clean(dir), nil
}

// sortDirsDeepFirst 挑出「另一端多出来」的目录，从深到浅（先删子目录）。
func sortDirsDeepFirst(dirs, keep map[string]bool) []string {
	extra := make([]string, 0, len(dirs))
	for dir := range dirs {
		if dir == "" || keep[dir] {
			continue
		}
		extra = append(extra, dir)
	}
	sort.Slice(extra, func(i, j int) bool {
		depthI := strings.Count(extra[i], "/")
		depthJ := strings.Count(extra[j], "/")
		if depthI != depthJ {
			return depthI > depthJ
		}
		return extra[i] > extra[j]
	})
	return extra
}

func reportProgress(progress func(Progress), event Progress) {
	if progress != nil {
		progress(event)
	}
}
