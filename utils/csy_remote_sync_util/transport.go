package csy_remote_sync_util

// 远端文件操作抽象：正常走 SFTP；远端没开 sftp 子系统、机器上也没有 sftp-server 时，
// 退回「SSH 直接执行命令」（cat / mv / rm / stat），效果和 Xftp 自动用 SCP 一样，
// 不需要在远端改任何配置。

import (
	"bufio"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

// remoteFS 同步引擎需要的远端操作。*sftp.Client 天然满足，execFS 用 SSH 命令实现。
type remoteFS interface {
	Stat(name string) (fs.FileInfo, error)
	ReadDir(name string) ([]fs.FileInfo, error)
	MkdirAll(dir string) error
	Remove(name string) error
	RemoveDirectory(name string) error
	Rename(oldpath, newpath string) error
	Chmod(name string, mode fs.FileMode) error
	Chtimes(name string, atime, mtime time.Time) error
	Open(name string) (io.ReadCloser, error)
	Create(name string) (io.WriteCloser, error)
	Close() error
}

// 编译期确认 sftp 包装满足接口。
var _ remoteFS = (*sftpFS)(nil)

// sftpFS 把 *sftp.Client 包一层：Open / Create 的返回类型和接口不完全一致，
// 包一下就能和 execFS 一样用。
type sftpFS struct {
	c *sftp.Client
}

func (s *sftpFS) Stat(name string) (fs.FileInfo, error)      { return s.c.Stat(name) }
func (s *sftpFS) ReadDir(name string) ([]fs.FileInfo, error) { return s.c.ReadDir(name) }
func (s *sftpFS) MkdirAll(dir string) error                  { return s.c.MkdirAll(dir) }
func (s *sftpFS) Remove(name string) error                   { return s.c.Remove(name) }
func (s *sftpFS) RemoveDirectory(name string) error          { return s.c.RemoveDirectory(name) }
func (s *sftpFS) Rename(oldpath, newpath string) error       { return s.c.Rename(oldpath, newpath) }
func (s *sftpFS) Chmod(name string, mode fs.FileMode) error  { return s.c.Chmod(name, mode) }
func (s *sftpFS) Chtimes(name string, atime, mtime time.Time) error {
	return s.c.Chtimes(name, atime, mtime)
}
func (s *sftpFS) Close() error                               { return s.c.Close() }
func (s *sftpFS) Open(name string) (io.ReadCloser, error)    { return s.c.Open(name) }
func (s *sftpFS) Create(name string) (io.WriteCloser, error) { return s.c.Create(name) }

// shellQuote 单引号包一层，供远端 sh 用。
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// execFS 用 SSH exec 当「穷人版 SFTP」：不依赖 sftp 子系统、不依赖 sftp-server，
// 只要能 SSH 登录、能跑 cat / mv / rm / mkdir / stat 就行。
//
// 两个坑要注意（有些服务器给的是受限 shell，rbash）：
//   - rbash 不许 cd、不许任何输出重定向，所以命令里不能出现 `>`、`2>/dev/null`、`cd`；
//   - rbash 下上传没法 `cat > 文件`，改用 scp -t（和 Xftp 自动回退 SCP 一样）。
type execFS struct {
	client     *ssh.Client
	restricted bool // 登录 shell 是受限 shell（rbash 之类）
	hasSCP     bool // 远端有 scp，受限时代替 cat > 写文件
}

// newExecFS 连上后先探一下：是不是受限 shell、有没有 scp。
func newExecFS(client *ssh.Client) *execFS {
	e := &execFS{client: client}
	if _, err := e.run("echo csy-probe > /dev/null"); err != nil {
		e.restricted = true
	}
	if _, err := e.run("command -v scp"); err == nil {
		e.hasSCP = true
	}
	return e
}

func (e *execFS) Close() error { return nil }

// run 在远端跑一条命令，返回 stdout。
func (e *execFS) run(cmd string) (string, error) {
	session, err := e.client.NewSession()
	if err != nil {
		return "", err
	}
	defer session.Close()
	out, err := session.CombinedOutput(cmd)
	text := string(out)
	if err != nil {
		return text, fmt.Errorf("远端命令失败：%v（%s）", err, strings.TrimSpace(text))
	}
	return text, nil
}

// statCmd 拿「类型 + 大小 + 修改时间」：先试 GNU/busybox 的 stat -c，再试 BSD/macOS 的 -f。
// 这里不能用 2>/dev/null（受限 shell 会直接报错），失败的 stderr 留给调用方忽略。
func statCmd(p string) string {
	q := shellQuote(p)
	return fmt.Sprintf(`p=%s; if [ -d "$p" ]; then t=d; elif [ -e "$p" ]; then t=f; else echo MISSING; exit 3; fi; `+
		`s=$(stat -c '%%s %%Y' "$p" || stat -f '%%z %%m' "$p"); echo "$t $s"`, q)
}

func (e *execFS) Stat(name string) (fs.FileInfo, error) {
	out, err := e.run(statCmd(name))
	if err != nil {
		return nil, err
	}
	fields := strings.Fields(strings.TrimSpace(out))
	if len(fields) < 3 || fields[0] == "MISSING" {
		return nil, fmt.Errorf("远端没有这个文件或目录：%s", name)
	}
	size, _ := strconv.ParseInt(fields[1], 10, 64)
	sec, _ := strconv.ParseInt(fields[2], 10, 64)
	mode := fs.FileMode(0o644)
	if fields[0] == "d" {
		mode = fs.ModeDir | 0o755
	}
	return &execFileInfo{name: baseName(name), size: size, mode: mode, mtime: time.Unix(sec, 0)}, nil
}

func (e *execFS) ReadDir(name string) ([]fs.FileInfo, error) {
	// 不用 cd、不用任何重定向（受限 shell 都不允许）：直接给 find 一个绝对目录。
	// 用 -type f / -type d 分开列，各带一个类型前缀（不依赖 stat 的 %F，busybox 上也稳）；
	// 分隔用空格而不是 \t：busybox 的 stat -c 不认 \t 转义。
	q := shellQuote(name)
	cmd := fmt.Sprintf(`find %s -mindepth 1 -maxdepth 1 -type f -exec stat -c 'F %%s %%Y %%n' {} +; `+
		`find %s -mindepth 1 -maxdepth 1 -type d -exec stat -c 'D %%s %%Y %%n' {} +`, q, q)
	out, err := e.run(cmd)
	if err != nil {
		return nil, fmt.Errorf("读远端目录失败 %s：%w", name, err)
	}
	list := make([]fs.FileInfo, 0, 32)
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		parts := strings.SplitN(line, " ", 4)
		if len(parts) != 4 {
			continue
		}
		kind, sizeStr, secStr, full := parts[0], parts[1], parts[2], parts[3]
		entry := baseName(full)
		if entry == "" || entry == "." || entry == ".." {
			continue
		}
		size, _ := strconv.ParseInt(strings.TrimSpace(sizeStr), 10, 64)
		sec, _ := strconv.ParseInt(strings.TrimSpace(secStr), 10, 64)
		mode := fs.FileMode(0o644)
		if kind == "D" {
			mode = fs.ModeDir | 0o755
		}
		list = append(list, &execFileInfo{name: entry, size: size, mode: mode, mtime: time.Unix(sec, 0)})
	}
	return list, nil
}

func (e *execFS) MkdirAll(dir string) error {
	_, err := e.run(fmt.Sprintf(`mkdir -p -- %s`, shellQuote(dir)))
	if err != nil {
		return fmt.Errorf("远端建目录失败 %s：%w", dir, err)
	}
	return nil
}

func (e *execFS) Remove(name string) error {
	_, err := e.run(fmt.Sprintf(`rm -rf -- %s`, shellQuote(name)))
	if err != nil {
		return fmt.Errorf("远端删除失败 %s：%w", name, err)
	}
	return nil
}

func (e *execFS) RemoveDirectory(name string) error {
	// 目录不空就算了（和 sftp 的语义一致，调用方也是尽力而为）
	_, _ = e.run(fmt.Sprintf(`rmdir -- %s`, shellQuote(name)))
	return nil
}

func (e *execFS) Rename(oldpath, newpath string) error {
	_, err := e.run(fmt.Sprintf(`mv -f -- %s %s`, shellQuote(oldpath), shellQuote(newpath)))
	if err != nil {
		return fmt.Errorf("远端改名失败 %s -> %s：%w", oldpath, newpath, err)
	}
	return nil
}

func (e *execFS) Chmod(name string, mode fs.FileMode) error {
	_, err := e.run(fmt.Sprintf(`chmod %o -- %s`, mode.Perm(), shellQuote(name)))
	return err
}

func (e *execFS) Chtimes(name string, atime, mtime time.Time) error {
	// 时间要对到「同一个瞬间」：先试 GNU/busybox 的 -d @秒（不涉及时区）；
	// 不行就让远端 date 把时间戳转成它自己的本地时间，再 touch -t（BSD/macOS 用 date -r）。
	epoch := mtime.Unix()
	q := shellQuote(name)
	if _, err := e.run(fmt.Sprintf(`touch -m -d @%d -- %s`, epoch, q)); err == nil {
		return nil
	}
	cmd := fmt.Sprintf(`ts=$(date -d @%d '+%%Y%%m%%d%%H%%M.%%S' || date -r %d '+%%Y%%m%%d%%H%%M.%%S'); touch -m -t "$ts" -- %s`,
		epoch, epoch, q)
	if _, err := e.run(cmd); err == nil {
		return nil
	}
	// 最后退回「按 UTC 写」，远端时区就是 UTC 的话也是准的
	_, err := e.run(fmt.Sprintf(`touch -m -t %s -- %s`, mtime.UTC().Format("200601021504.05"), q))
	return err
}

func (e *execFS) Open(name string) (io.ReadCloser, error) {
	session, err := e.client.NewSession()
	if err != nil {
		return nil, err
	}
	stdout, err := session.StdoutPipe()
	if err != nil {
		_ = session.Close()
		return nil, err
	}
	session.Stderr = io.Discard
	if err := session.Start("cat -- " + shellQuote(name)); err != nil {
		_ = session.Close()
		return nil, fmt.Errorf("远端读文件失败 %s：%w", name, err)
	}
	return &sessionReader{out: stdout, session: session}, nil
}

func (e *execFS) Create(name string) (io.WriteCloser, error) {
	// 受限 shell 不允许重定向，`cat > 文件` 用不了：先落到本地临时文件，
	// 关闭时再用 scp -t 推上去（Xftp 回退 SCP 走的就是这个）
	if e.restricted {
		f, err := os.CreateTemp("", "csy-sync-*")
		if err != nil {
			return nil, err
		}
		return &scpSpoolWriter{fs: e, remote: name, file: f}, nil
	}

	session, err := e.client.NewSession()
	if err != nil {
		return nil, err
	}
	stdin, err := session.StdinPipe()
	if err != nil {
		_ = session.Close()
		return nil, err
	}
	session.Stderr = io.Discard
	if err := session.Start("cat > " + shellQuote(name)); err != nil {
		_ = session.Close()
		return nil, fmt.Errorf("远端写文件失败 %s：%w", name, err)
	}
	return &sessionWriter{in: stdin, session: session}, nil
}

// scpSpoolWriter 受限 shell 时的上传：写本地临时文件，Close 时用 scp -t 发过去。
type scpSpoolWriter struct {
	fs     *execFS
	remote string
	file   *os.File
}

func (w *scpSpoolWriter) Write(p []byte) (int, error) { return w.file.Write(p) }

func (w *scpSpoolWriter) Close() error {
	name := w.file.Name()
	if err := w.file.Close(); err != nil {
		_ = os.Remove(name)
		return err
	}
	defer os.Remove(name)
	return w.fs.scpUpload(name, w.remote)
}

// scpUpload 按 SCP 的老协议往远端写一个文件（scp -t 只负责收）。
func (e *execFS) scpUpload(localPath, remotePath string) error {
	f, err := os.Open(localPath)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}

	session, err := e.client.NewSession()
	if err != nil {
		return err
	}
	defer session.Close()
	stdin, err := session.StdinPipe()
	if err != nil {
		return err
	}
	stdout, err := session.StdoutPipe()
	if err != nil {
		return err
	}
	var errBuf strings.Builder
	session.Stderr = &errBuf

	// scp -t 的参数是「收到哪个目录里」，带空格的路径要引号
	if err := session.Start("scp -t " + shellQuote(path.Dir(remotePath))); err != nil {
		return fmt.Errorf("远端启动 scp 失败：%w", err)
	}

	// 出错时 scp 不是写 stderr，而是在协议流里回「1/2 + 一行原因」，
	// 所以这里用带缓冲的 reader，把那一行也读出来，别只报一个空错误。
	reader := bufio.NewReader(stdout)
	ack := func() error {
		b, err := reader.ReadByte()
		if err != nil {
			return fmt.Errorf("scp 没有响应：%w（%s）", err, strings.TrimSpace(errBuf.String()))
		}
		if b == 0 {
			return nil
		}
		msg, _ := reader.ReadString('\n')
		text := strings.TrimSpace(msg)
		if text == "" {
			text = strings.TrimSpace(errBuf.String())
		}
		if text == "" {
			text = fmt.Sprintf("scp 回了个错误码 %d", b)
		}
		return fmt.Errorf("scp 拒绝：%s", text)
	}
	if err := ack(); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(stdin, "C0644 %d %s\n", info.Size(), baseName(remotePath)); err != nil {
		return err
	}
	if err := ack(); err != nil {
		return err
	}
	if _, err := io.Copy(stdin, f); err != nil {
		return fmt.Errorf("scp 上传中断：%w", err)
	}
	if _, err := stdin.Write([]byte{0}); err != nil {
		return err
	}
	if err := ack(); err != nil {
		return err
	}
	// 收尾直接关 stdin 就行：再补一个 0 字节 scp 会当成异常退出（status 1）
	_ = stdin.Close()
	if err := session.Wait(); err != nil {
		return fmt.Errorf("scp 上传 %s 失败：%v（%s）", remotePath, err, strings.TrimSpace(errBuf.String()))
	}
	return nil
}

type sessionReader struct {
	out     io.Reader
	session *ssh.Session
}

func (r *sessionReader) Read(p []byte) (int, error) { return r.out.Read(p) }

func (r *sessionReader) Close() error {
	_, _ = io.Copy(io.Discard, r.out) // 读干净，别让远端 cat 卡在管道上
	_ = r.session.Wait()
	return r.session.Close()
}

type sessionWriter struct {
	in      io.WriteCloser
	session *ssh.Session
}

func (w *sessionWriter) Write(p []byte) (int, error) { return w.in.Write(p) }

func (w *sessionWriter) Close() error {
	if err := w.in.Close(); err != nil {
		_ = w.session.Close()
		return err
	}
	err := w.session.Wait()
	_ = w.session.Close()
	return err
}

// execFileInfo 让远端 stat 的结果能当 fs.FileInfo 用。
type execFileInfo struct {
	name  string
	size  int64
	mode  fs.FileMode
	mtime time.Time
}

func (f *execFileInfo) Name() string       { return f.name }
func (f *execFileInfo) Size() int64        { return f.size }
func (f *execFileInfo) Mode() fs.FileMode  { return f.mode }
func (f *execFileInfo) ModTime() time.Time { return f.mtime }
func (f *execFileInfo) IsDir() bool        { return f.mode.IsDir() }
func (f *execFileInfo) Sys() any           { return nil }

// baseName 拿路径最后一段（远端路径都是斜杠）。
func baseName(p string) string {
	p = strings.TrimRight(p, "/")
	if p == "" {
		return ""
	}
	if i := strings.LastIndex(p, "/"); i >= 0 {
		return p[i+1:]
	}
	return p
}
