package csy_file_save_util

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// 文件保存的安全边界：dir/name 只允许是根目录以内的相对路径。
// 绝对路径、盘符、UNC、任何 ".." 段，以及符号链接指向根目录外，都算越界。
var (
	// ErrOutsideRoot 路径越界（含 ..、绝对路径、符号链接逃逸）。
	ErrOutsideRoot = errors.New("路径越界：只允许写在根目录以内")
	// ErrInvalidInput dir 或 name 不合法（空、含分隔符、非法字符、Windows 保留名等）。
	ErrInvalidInput = errors.New("非法的文件路径")
	// ErrExists 文件已存在且 overwrite=false。
	ErrExists = errors.New("文件已存在，未开启覆盖")
)

// windowsReservedNames Windows 保留设备名（大小写不敏感，无论扩展名）。
var windowsReservedNames = map[string]bool{
	"con": true, "prn": true, "aux": true, "nul": true,
	"com1": true, "com2": true, "com3": true, "com4": true, "com5": true, "com6": true, "com7": true, "com8": true, "com9": true,
	"lpt1": true, "lpt2": true, "lpt3": true, "lpt4": true, "lpt5": true, "lpt6": true, "lpt7": true, "lpt8": true, "lpt9": true,
}

// invalidNameChars 文件名各段里不允许出现的字符（跨平台统一收紧）。
const invalidNameChars = `/\:*?"<>|`

// checkNameSegment 校验单个路径段（文件名或目录名）；返回清理后的段。
func checkNameSegment(seg string, what string) (string, error) {
	seg = strings.TrimSpace(seg)
	if seg == "" {
		return "", fmt.Errorf("%w：%s为空", ErrInvalidInput, what)
	}
	if seg == "." || seg == ".." {
		return "", fmt.Errorf("%w：%s不允许是 . 或 ..", ErrOutsideRoot, what)
	}
	if strings.ContainsAny(seg, invalidNameChars) {
		return "", fmt.Errorf("%w：%s含有非法字符：%s", ErrInvalidInput, what, seg)
	}
	for _, r := range seg {
		if r < 0x20 || r == 0x7f {
			return "", fmt.Errorf("%w：%s含有控制字符", ErrInvalidInput, what)
		}
	}
	// Windows 会把结尾的点/空格裁掉，可能造成实际落盘名与请求不一致，直接拒绝。
	if strings.TrimRight(seg, ". ") != seg {
		return "", fmt.Errorf("%w：%s不能以点或空格结尾：%s", ErrInvalidInput, what, seg)
	}
	// 保留设备名：取第一段（去掉扩展名）比较。
	base := seg
	if i := strings.Index(base, "."); i > 0 {
		base = base[:i]
	}
	if windowsReservedNames[strings.ToLower(base)] {
		return "", fmt.Errorf("%w：%s是系统保留名：%s", ErrInvalidInput, what, seg)
	}
	return seg, nil
}

// SanitizeFileName 校验文件名：不允许为空、带路径分隔符、非法字符、控制字符、保留名、结尾点/空格。
func SanitizeFileName(name string) (string, error) {
	return checkNameSegment(name, "文件名")
}

// SanitizeDirPath 校验相对目录并拆成段：允许 / 与 \ 作分隔；拒绝绝对路径（/ 开头、盘符、UNC）与 .. 段。
func SanitizeDirPath(dir string) ([]string, error) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return nil, nil
	}
	if strings.HasPrefix(dir, "/") || strings.HasPrefix(dir, `\`) {
		return nil, fmt.Errorf("%w：目录必须是相对路径：%s", ErrOutsideRoot, dir)
	}
	// 盘符（C:、C:\）与 UNC（\\server\share）统一用 VolumeName 拦截。
	if filepath.VolumeName(filepath.FromSlash(dir)) != "" {
		return nil, fmt.Errorf("%w：目录不能是绝对路径/盘符/UNC：%s", ErrOutsideRoot, dir)
	}
	parts := strings.Split(strings.ReplaceAll(dir, "\\", "/"), "/")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p == "" || p == "." {
			continue
		}
		seg, err := checkNameSegment(p, "目录")
		if err != nil {
			return nil, err
		}
		out = append(out, seg)
	}
	return out, nil
}

// EnsureInside 校验 target 严格位于 root 以内（不等于 root，也不在外面）。
// 纯词法比较；Windows 下大小写不敏感。root 应已是绝对路径。
func EnsureInside(root, target string) error {
	r, t := root, target
	if runtime.GOOS == "windows" {
		r, t = strings.ToLower(r), strings.ToLower(t)
	}
	for len(r) > 1 && (r[len(r)-1] == '\\' || r[len(r)-1] == '/') {
		r = r[:len(r)-1]
	}
	// 根目录就是文件系统根（/ 或盘符根 C:\、UNC 根）：只要求在绝对路径内。
	if r == "" || (len(r) == 1 && (r[0] == '/' || r[0] == '\\')) ||
		(runtime.GOOS == "windows" && (len(r) == 2 && r[1] == ':')) {
		if len(t) < 2 || (t[0] != '/' && t[0] != '\\') {
			return ErrOutsideRoot
		}
		return nil
	}
	if !strings.HasPrefix(t, r) {
		return ErrOutsideRoot
	}
	rest := t[len(r):]
	if rest == "" {
		// target 就是根目录本身，不能当文件写。
		return ErrOutsideRoot
	}
	if rest[0] != '\\' && rest[0] != '/' {
		// 前缀相同但不是子路径，比如 root=C:\a、target=C:\ab。
		return ErrOutsideRoot
	}
	return nil
}

// JoinUnderRoot 校验并拼出 <root>/<dir>/<name> 的绝对路径，结果必须在 root 以内。
// 返回 root 的绝对路径与目标绝对路径。
func JoinUnderRoot(root, dir, name string) (rootAbs, target string, err error) {
	if strings.TrimSpace(root) == "" {
		return "", "", fmt.Errorf("%w：未配置根目录", ErrInvalidInput)
	}
	rootAbs, err = filepath.Abs(strings.TrimSpace(root))
	if err != nil {
		return "", "", fmt.Errorf("解析根目录失败: %w", err)
	}
	segs, err := SanitizeDirPath(dir)
	if err != nil {
		return "", "", err
	}
	name, err = SanitizeFileName(name)
	if err != nil {
		return "", "", err
	}
	target = filepath.Join(append([]string{rootAbs}, append(segs, name)...)...)
	if err := EnsureInside(rootAbs, target); err != nil {
		return "", "", err
	}
	return rootAbs, target, nil
}

// SaveUnderRoot 把 content 写到 <root>/<dir>/<name>，全程限制在根目录以内：
// 目录段与文件名逐级校验，落盘前再解析符号链接，链接指向根外同样拒绝。
// 返回落盘的绝对路径、字节数、是否新建（已存在且 overwrite=false 返回 ErrExists）。
func SaveUnderRoot(root, dir, name, content string, overwrite bool) (string, int64, bool, error) {
	rootAbs, target, err := JoinUnderRoot(root, dir, name)
	if err != nil {
		return "", 0, false, err
	}
	if info, err := os.Stat(rootAbs); err != nil || !info.IsDir() {
		return "", 0, false, fmt.Errorf("根目录不存在：%s", rootAbs)
	}

	parent := filepath.Dir(target)
	base := filepath.Base(target)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return "", 0, false, fmt.Errorf("创建目录失败: %w", err)
	}
	// 符号链接加固：根目录与落盘父目录解析链接后仍要在根内（防目录软链指向根外）。
	// 注意 Windows 下 EvalSymlinks 会还原大小写与 8.3 短名，所以校验用解析后的根，
	// 落盘路径保留请求里的原始写法。
	resolvedRoot := rootAbs
	if rr, err := filepath.EvalSymlinks(rootAbs); err == nil {
		resolvedRoot = rr
	}
	resolvedParent := parent
	if rp, err := filepath.EvalSymlinks(parent); err == nil {
		resolvedParent = rp
	}
	if err := EnsureInside(resolvedRoot, resolvedParent); err != nil {
		return "", 0, false, err
	}
	if err := EnsureInside(rootAbs, target); err != nil {
		return "", 0, false, err
	}
	final := filepath.Join(resolvedParent, base)

	created := true
	if fi, err := os.Stat(final); err == nil {
		if fi.IsDir() {
			return "", 0, false, fmt.Errorf("%w：目标已是一个目录：%s", ErrInvalidInput, target)
		}
		if !overwrite {
			return "", 0, false, ErrExists
		}
		created = false
	}
	if err := os.WriteFile(final, []byte(content), 0o644); err != nil {
		return "", 0, false, fmt.Errorf("写入失败: %w", err)
	}
	return final, int64(len(content)), created, nil
}
