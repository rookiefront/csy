// Package csy_jdk_util 本机 JDK 的安装 / 切换小工具：
//
//   - 扫描托管目录、JAVA_HOME、PATH 上的 java，列出已装的 JDK 和版本
//   - 从下载地址（zip / tar.gz）或本地压缩包安装到托管目录
//   - 切换：返回需要写入的环境变量（JAVA_HOME + PATH 里加 %JAVA_HOME%\bin）
//
// 不依赖 gin / 数据库：装到哪、切完写到哪里由调用方决定；
// 网络下载、解压、版本识别都在这里，方便别的项目复用。
package csy_jdk_util

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

// JDK 一套已安装的 JDK
type JDK struct {
	Name    string `json:"name"`
	Home    string `json:"home"`
	Version string `json:"version"`
	Source  string `json:"source"` // managed / JAVA_HOME / PATH
}

// Manager JDK 管理器
type Manager struct {
	// Root 托管目录：从这里装的 JDK 都放在 Root/<目录> 下
	Root string
	// Env 取环境变量（一般是项目的 envValue）
	Env func(key, fallback string) string
	// Client 下载用的 HTTP 客户端，nil 用默认（120 秒超时）
	Client *http.Client
	// Progress 下载进度回调，可为 nil
	Progress func(done, total int64)
}

func (m *Manager) env(key, fallback string) string {
	if m.Env != nil {
		return m.Env(key, fallback)
	}
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func (m *Manager) client() *http.Client {
	if m.Client != nil {
		return m.Client
	}
	return &http.Client{Timeout: 120 * time.Second}
}

// List 列出所有能找到的 JDK：托管目录、JAVA_HOME、PATH 上的 java（去重、按版本排序）。
func (m *Manager) List() []JDK {
	seen := make(map[string]bool)
	out := make([]JDK, 0, 4)
	add := func(home, source string) {
		home = normalizeHome(home)
		if home == "" || seen[home] {
			return
		}
		seen[home] = true
		out = append(out, JDK{
			Name:    filepath.Base(home),
			Home:    home,
			Version: readVersion(home),
			Source:  source,
		})
	}

	if home := m.env("JAVA_HOME", ""); home != "" {
		add(home, "JAVA_HOME")
	}
	if p := findOnPath("java"); p != "" {
		add(filepath.Dir(filepath.Dir(p)), "PATH")
	}
	if m.Root != "" {
		entries, _ := os.ReadDir(m.Root)
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			dir := filepath.Join(m.Root, e.Name())
			if isJDKHome(dir) {
				add(dir, "managed")
				continue
			}
			// 有的压缩包多套一层目录
			subs, _ := os.ReadDir(dir)
			for _, s := range subs {
				if s.IsDir() && isJDKHome(filepath.Join(dir, s.Name())) {
					add(filepath.Join(dir, s.Name()), "managed")
				}
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Home < out[j].Home })
	return out
}

// Use 切换 JDK：返回 JAVA_HOME 和要加进 PATH 的 bin 目录。
// 调用方自己决定写到业务库还是系统环境变量、PATH 怎么拼。
func Use(home string) (env map[string]string, pathDir string, err error) {
	home = normalizeHome(home)
	if home == "" || !isJDKHome(home) {
		return nil, "", fmt.Errorf("不是有效的 JDK 目录（找不到 bin/java）：%s", home)
	}
	return map[string]string{"JAVA_HOME": home}, filepath.Join(home, "bin"), nil
}

// InstallFromURL 下载并安装 JDK（zip / tar.gz），装到 Root 下，返回装好的 JDK。
// 已经是压缩包就在临时目录里解，装完删临时文件。
func (m *Manager) InstallFromURL(url string) (JDK, error) {
	if m.Root == "" {
		return JDK{}, fmt.Errorf("没有配置 JDK 托管目录")
	}
	if err := os.MkdirAll(m.Root, 0o755); err != nil {
		return JDK{}, fmt.Errorf("创建托管目录失败：%w", err)
	}
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return JDK{}, fmt.Errorf("下载地址不合法：%w", err)
	}
	resp, err := m.client().Do(req)
	if err != nil {
		return JDK{}, fmt.Errorf("下载失败：%w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return JDK{}, fmt.Errorf("下载失败：HTTP %d", resp.StatusCode)
	}

	tmp, err := os.CreateTemp("", "jdk-*"+archiveExt(resp.Header.Get("Content-Disposition"), url))
	if err != nil {
		return JDK{}, fmt.Errorf("创建临时文件失败：%w", err)
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)

	total := resp.ContentLength
	var done int64
	buf := make([]byte, 256*1024)
	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if _, err := tmp.Write(buf[:n]); err != nil {
				tmp.Close()
				return JDK{}, fmt.Errorf("写入临时文件失败：%w", err)
			}
			done += int64(n)
			if m.Progress != nil {
				m.Progress(done, total)
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			tmp.Close()
			return JDK{}, fmt.Errorf("下载中断：%w", readErr)
		}
	}
	if err := tmp.Close(); err != nil {
		return JDK{}, fmt.Errorf("关闭临时文件失败：%w", err)
	}
	return m.InstallFromFile(tmpPath)
}

// InstallFromFile 从本地压缩包安装（zip 或 tar.gz）。
func (m *Manager) InstallFromFile(archive string) (JDK, error) {
	if m.Root == "" {
		return JDK{}, fmt.Errorf("没有配置 JDK 托管目录")
	}
	kind, err := detectArchive(archive)
	if err != nil {
		return JDK{}, err
	}
	dest := filepath.Join(m.Root, fmt.Sprintf("jdk-%s", time.Now().Format("20060102-150405")))
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return JDK{}, fmt.Errorf("创建安装目录失败：%w", err)
	}
	switch kind {
	case "zip":
		err = unzip(archive, dest)
	case "tar.gz":
		err = untargz(archive, dest)
	}
	if err != nil {
		return JDK{}, fmt.Errorf("解压失败：%w", err)
	}
	home := findJDKHome(dest)
	if home == "" {
		return JDK{}, fmt.Errorf("解压后没找到 bin/java，确认一下是不是 JDK 压缩包")
	}
	return JDK{
		Name:    filepath.Base(home),
		Home:    home,
		Version: readVersion(home),
		Source:  "managed",
	}, nil
}

// ---------------- 内部工具 ----------------

func normalizeHome(home string) string {
	home = strings.TrimSpace(strings.Trim(home, `"`))
	if home == "" {
		return ""
	}
	return filepath.Clean(home)
}

func isJDKHome(dir string) bool {
	for _, name := range []string{"java.exe", "java"} {
		if st, err := os.Stat(filepath.Join(dir, "bin", name)); err == nil && !st.IsDir() {
			return true
		}
	}
	return false
}

// findJDKHome 在解压目录里找真正的 JDK 根（含 bin/java 的那层，最多往下找两层）。
func findJDKHome(root string) string {
	if isJDKHome(root) {
		return root
	}
	entries, _ := os.ReadDir(root)
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		child := filepath.Join(root, e.Name())
		if isJDKHome(child) {
			return child
		}
		subs, _ := os.ReadDir(child)
		for _, s := range subs {
			if s.IsDir() && isJDKHome(filepath.Join(child, s.Name())) {
				return filepath.Join(child, s.Name())
			}
		}
	}
	return ""
}

// readVersion 优先读 release 文件里的 JAVA_VERSION，读不到再去目录名里找版本号。
func readVersion(home string) string {
	if raw, err := os.ReadFile(filepath.Join(home, "release")); err == nil {
		for _, line := range strings.Split(string(raw), "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "JAVA_VERSION=") {
				return strings.Trim(strings.TrimPrefix(line, "JAVA_VERSION="), `"`)
			}
		}
	}
	name := filepath.Base(home)
	for _, part := range strings.FieldsFunc(name, func(r rune) bool { return r == '-' || r == '_' || r == '+' }) {
		if len(part) > 0 && part[0] >= '0' && part[0] <= '9' && strings.Contains(part, ".") {
			return part
		}
	}
	return "未知版本"
}

func findOnPath(name string) string {
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		p := filepath.Join(dir, name)
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return ""
}

func archiveExt(disposition, url string) string {
	lower := strings.ToLower(disposition + " " + url)
	for _, ext := range []string{".tar.gz", ".tgz", ".zip"} {
		if strings.Contains(lower, ext) {
			return ext
		}
	}
	return ".zip"
}

func detectArchive(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("打开压缩包失败：%w", err)
	}
	defer f.Close()
	head := make([]byte, 4)
	if _, err := io.ReadFull(f, head); err != nil {
		return "", fmt.Errorf("压缩包太小：%w", err)
	}
	if head[0] == 'P' && head[1] == 'K' {
		return "zip", nil
	}
	if head[0] == 0x1f && head[1] == 0x8b {
		return "tar.gz", nil
	}
	return "", fmt.Errorf("只支持 zip / tar.gz 的 JDK 压缩包")
}

func unzip(archive, dest string) error {
	r, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer r.Close()
	for _, f := range r.File {
		target, err := safeJoin(dest, f.Name)
		if err != nil {
			return err
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, f.Mode())
		if err != nil {
			rc.Close()
			return err
		}
		_, err = io.Copy(out, rc)
		out.Close()
		rc.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func untargz(archive, dest string) error {
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		target, err := safeJoin(dest, hdr.Name)
		if err != nil {
			return err
		}
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			out, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, os.FileMode(hdr.Mode))
			if err != nil {
				return err
			}
			if _, err := io.Copy(out, tr); err != nil {
				out.Close()
				return err
			}
			out.Close()
		case tar.TypeSymlink:
			_ = os.Symlink(hdr.Linkname, target)
		}
	}
}

// safeJoin 防止压缩包里的 ../ 把文件写到目录外。
func safeJoin(dest, name string) (string, error) {
	target := filepath.Join(dest, filepath.FromSlash(name))
	rel, err := filepath.Rel(dest, target)
	if err != nil || strings.HasPrefix(rel, "..") {
		return "", fmt.Errorf("压缩包里有非法路径：%s", name)
	}
	return target, nil
}