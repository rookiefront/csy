package csy_runtime_util

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// ---------------------------------------------------------------------------
// KillProcessByPort：跨平台杀掉占用指定 TCP 端口的进程
// ---------------------------------------------------------------------------

// KillProcessByPort 查找并杀掉正在监听指定 TCP 端口的进程。
// 若无进程监听该端口，返回 nil。
//
// 平台实现：
//   - Windows：netstat -ano + taskkill /F
//   - Linux / Android：解析 /proc/net/tcp{,6} + 扫描 /proc/*/fd
func KillProcessByPort(port int) error {
	if port <= 0 || port > 65535 {
		return fmt.Errorf("非法端口: %d", port)
	}

	switch runtime.GOOS {
	case "windows":
		pid, err := findPIDByPortWindows(port)
		if err != nil {
			return err
		}
		return killPIDWindows(pid)
	case "linux", "android":
		return killByPortProcfs(port)
	default:
		return fmt.Errorf("KillProcessByPort 不支持当前平台: %s", runtime.GOOS)
	}
}

// ---------------------------------------------------------------------------
// PortIsUse：跨平台判断端口是否被监听
// ---------------------------------------------------------------------------

// PortIsUse 判断指定 TCP 端口当前是否处于监听状态。
func PortIsUse(port int) (bool, error) {
	if port <= 0 || port > 65535 {
		return false, fmt.Errorf("非法端口: %d", port)
	}

	switch runtime.GOOS {
	case "windows":
		pid, err := findPIDByPortWindows(port)
		if err != nil {
			return false, err
		}
		return pid != 0, nil
	case "linux", "android":
		inode, err := findListenInode(port)
		if err != nil {
			return false, err
		}
		return inode != "", nil
	default:
		return false, fmt.Errorf("PortIsUse 不支持当前平台: %s", runtime.GOOS)
	}
}

// ---------------------------------------------------------------------------
// KillProcessByName：跨平台按进程名杀进程
// ---------------------------------------------------------------------------

// KillProcessByName 杀掉所有名为 exeName 的进程。
//
//   - Windows：taskkill /F /IM <exeName> /T
//   - Linux / Android：pkill -f <exeName>（若无 pkill，退化为扫描 /proc）
func KillProcessByName(exeName string) error {
	if exeName == "" {
		return fmt.Errorf("进程名为空")
	}

	switch runtime.GOOS {
	case "windows":
		cmd := exec.Command("taskkill", "/F", "/IM", exeName, "/T")
		output, err := cmd.CombinedOutput()
		if err != nil {
			return fmt.Errorf("执行 taskkill 失败 (可能是进程未运行): %w, 输出: %s",
				err, string(output))
		}
		fmt.Printf("成功终止所有名为 %s 的进程\n", exeName)
		return nil
	case "linux", "android":
		return killByNameProcfs(exeName)
	default:
		return fmt.Errorf("KillProcessByName 不支持当前平台: %s", runtime.GOOS)
	}
}

// ---------------------------------------------------------------------------
// IsProcessRunning：跨平台判断进程是否在运行
// ---------------------------------------------------------------------------

// IsProcessRunning 判断是否存在名为 exeName 的进程。
func IsProcessRunning(exeName string) bool {
	if exeName == "" {
		return false
	}

	switch runtime.GOOS {
	case "windows":
		cmd := exec.Command("tasklist", "/NH", "/FI", "IMAGENAME eq "+exeName)
		output, err := cmd.Output()
		if err != nil {
			return false
		}
		return strings.Contains(string(output), exeName)
	case "linux", "android":
		pids, _ := findPIDsByNameProcfs(exeName)
		return len(pids) > 0
	default:
		return false
	}
}

// ---------------------------------------------------------------------------
// GetProcessInfoByPort：跨平台通过端口获取进程信息
// ---------------------------------------------------------------------------

// PortProcessInfo 进程信息结构体
type PortProcessInfo struct {
	PID            int
	ExecutablePath string
	ProcessName    string
}

// GetProcessInfoByPort 通过端口号获取进程详细信息。
// 找不到监听进程时返回错误。
func GetProcessInfoByPort(port int) (*PortProcessInfo, error) {
	if port <= 0 || port > 65535 {
		return nil, fmt.Errorf("非法端口: %d", port)
	}

	switch runtime.GOOS {
	case "windows":
		return getProcessInfoWindows(port)
	case "linux", "android":
		return getProcessInfoProcfs(port)
	default:
		return nil, fmt.Errorf("GetProcessInfoByPort 不支持当前平台: %s", runtime.GOOS)
	}
}

// ---------------------------------------------------------------------------
// Windows 实现
// ---------------------------------------------------------------------------

// findPIDByPortWindows 用 netstat -ano 找到监听指定端口的 PID。
// 找不到返回 0, nil。
func findPIDByPortWindows(port int) (int, error) {
	out, err := exec.Command("netstat", "-ano").Output()
	if err != nil {
		return 0, fmt.Errorf("执行 netstat 失败: %w", err)
	}

	suffix := fmt.Sprintf(":%d", port)
	for _, line := range strings.Split(string(out), "\n") {
		if !strings.Contains(line, "LISTENING") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 5 {
			continue
		}
		// fields[1] = 本地地址，形如 0.0.0.0:9999 或 [::]:9999
		if !strings.HasSuffix(fields[1], suffix) {
			continue
		}
		if pid, err := strconv.Atoi(fields[4]); err == nil {
			return pid, nil
		}
	}
	return 0, nil
}

// killPIDWindows 用 taskkill /F /PID 杀掉指定进程。
// pid == 0 时直接返回 nil。
func killPIDWindows(pid int) error {
	if pid == 0 {
		fmt.Println("未找到占用端口的进程")
		return nil
	}
	if err := exec.Command("taskkill", "/PID", strconv.Itoa(pid), "/F").Run(); err != nil {
		return fmt.Errorf("杀死进程 %d 失败: %w", pid, err)
	}
	fmt.Printf("成功杀死占用端口的进程 (PID: %d)\n", pid)
	return nil
}

// getProcessInfoWindows 通过 wmic 查询进程路径与名称。
func getProcessInfoWindows(port int) (*PortProcessInfo, error) {
	pid, err := findPIDByPortWindows(port)
	if err != nil {
		return nil, err
	}
	if pid == 0 {
		return nil, fmt.Errorf("未找到占用端口 %d 的进程", port)
	}

	info := &PortProcessInfo{PID: pid}

	out, err := exec.Command("wmic", "process",
		"where", "processid="+strconv.Itoa(pid),
		"get", "executablepath,name").Output()
	if err != nil {
		return nil, fmt.Errorf("获取进程信息失败: %w", err)
	}

	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.Contains(strings.ToLower(line), "executablepath") {
			continue
		}
		lastSpace := strings.LastIndex(line, " ")
		if lastSpace > 0 {
			info.ExecutablePath = strings.TrimSpace(line[:lastSpace])
			info.ProcessName = strings.TrimSpace(line[lastSpace:])
		} else {
			info.ExecutablePath = line
			parts := strings.Split(line, "\\")
			info.ProcessName = parts[len(parts)-1]
		}
		break
	}

	if info.ExecutablePath == "" {
		return nil, fmt.Errorf("未找到 PID %d 对应的进程信息", pid)
	}
	return info, nil
}

// ---------------------------------------------------------------------------
// Linux / Android 实现（走 /proc，不依赖 netstat / ss / lsof）
// ---------------------------------------------------------------------------

// killByPortProcfs 通过 /proc 找到并杀掉占用端口的进程。
func killByPortProcfs(port int) error {
	inode, err := findListenInode(port)
	if err != nil {
		return err
	}
	if inode == "" {
		fmt.Printf("未找到占用端口 %d 的进程\n", port)
		return nil
	}

	pid, err := findPIDBySocketInode(inode)
	if err != nil {
		return err
	}
	if pid == 0 {
		fmt.Printf("端口 %d 处于 LISTEN，但未找到持有它的进程\n", port)
		return nil
	}
	if pid == os.Getpid() {
		return nil // 不杀自己
	}

	p, err := os.FindProcess(pid)
	if err != nil {
		return fmt.Errorf("查找进程 %d 失败: %w", pid, err)
	}
	if err := p.Kill(); err != nil {
		return fmt.Errorf("结束进程 %d 失败: %w", pid, err)
	}

	time.Sleep(500 * time.Millisecond) // 给端口释放留点时间
	fmt.Printf("成功杀死占用端口 %d 的进程 (PID: %d)\n", port, pid)
	return nil
}

// getProcessInfoProcfs 通过端口反查进程信息。
func getProcessInfoProcfs(port int) (*PortProcessInfo, error) {
	inode, err := findListenInode(port)
	if err != nil {
		return nil, err
	}
	if inode == "" {
		return nil, fmt.Errorf("未找到占用端口 %d 的进程", port)
	}

	pid, err := findPIDBySocketInode(inode)
	if err != nil {
		return nil, err
	}
	if pid == 0 {
		return nil, fmt.Errorf("端口 %d 处于 LISTEN，但未找到持有它的进程", port)
	}

	info := &PortProcessInfo{PID: pid}

	// /proc/<pid>/exe 是符号链接，指向可执行文件
	exeLink := filepath.Join("/proc", strconv.Itoa(pid), "exe")
	if target, err := os.Readlink(exeLink); err == nil {
		info.ExecutablePath = target
		info.ProcessName = filepath.Base(target)
	} else {
		// 权限不足或读不到时，退化用 /proc/<pid>/comm
		commPath := filepath.Join("/proc", strconv.Itoa(pid), "comm")
		if data, err := os.ReadFile(commPath); err == nil {
			info.ProcessName = strings.TrimSpace(string(data))
		}
	}

	if info.ExecutablePath == "" && info.ProcessName == "" {
		return nil, fmt.Errorf("未找到 PID %d 对应的进程信息", pid)
	}
	return info, nil
}

// killByNameProcfs 扫描 /proc 找到所有匹配进程名的 PID 并杀掉。
func killByNameProcfs(name string) error {
	pids, err := findPIDsByNameProcfs(name)
	if err != nil {
		return err
	}
	if len(pids) == 0 {
		return fmt.Errorf("未找到名为 %s 的进程", name)
	}

	self := os.Getpid()
	var lastErr error
	for _, pid := range pids {
		if pid == self {
			continue
		}
		p, err := os.FindProcess(pid)
		if err != nil {
			lastErr = err
			continue
		}
		if err := p.Kill(); err != nil {
			lastErr = err
			continue
		}
	}
	if lastErr != nil {
		return fmt.Errorf("部分进程结束失败: %w", lastErr)
	}
	time.Sleep(300 * time.Millisecond)
	fmt.Printf("成功终止所有名为 %s 的进程 (%d 个)\n", name, len(pids))
	return nil
}

// findPIDsByNameProcfs 扫描 /proc，按进程名（comm）或可执行文件 basename 匹配。
func findPIDsByNameProcfs(name string) ([]int, error) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil, fmt.Errorf("读取 /proc 失败: %w", err)
	}

	// 目标比较用 basename，用户传 "phone_control" 也能匹配 "/data/local/tmp/phone_control"
	targetBase := filepath.Base(name)

	var pids []int
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		pid, err := strconv.Atoi(entry.Name())
		if err != nil {
			continue
		}

		// 优先看 /proc/<pid>/comm（永远是进程名，无路径）
		commPath := filepath.Join("/proc", entry.Name(), "comm")
		if data, err := os.ReadFile(commPath); err == nil {
			comm := strings.TrimSpace(string(data))
			if comm == name || comm == targetBase {
				pids = append(pids, pid)
				continue
			}
		}

		// 退化看 /proc/<pid>/exe 的 basename
		exeLink := filepath.Join("/proc", entry.Name(), "exe")
		if target, err := os.Readlink(exeLink); err == nil {
			base := filepath.Base(target)
			if base == name || base == targetBase {
				pids = append(pids, pid)
			}
		}
	}
	return pids, nil
}

// findListenInode 在 /proc/net/tcp 与 /proc/net/tcp6 中查找
// 处于 LISTEN、本地端口为 port 的 socket inode。
//
// /proc/net/tcp 每行格式（空格分隔）：
//
//	sl  local_address  rem_address  st  tx:rx  tr:tm->when  retrnsmt  uid  timeout  inode ...
//
//	fields[1] = local_address，形如 "0100007F:1F90"（IP:端口，端口十六进制）
//	fields[3] = st，0A 表示 LISTEN
//	fields[9] = inode
func findListenInode(port int) (string, error) {
	portHex := fmt.Sprintf(":%04X", port)
	var lastErr error

	for _, path := range []string{"/proc/net/tcp", "/proc/net/tcp6"} {
		data, err := os.ReadFile(path)
		if err != nil {
			lastErr = err
			continue
		}
		lines := strings.Split(string(data), "\n")
		for i, line := range lines {
			if i == 0 { // 表头
				continue
			}
			fields := strings.Fields(line)
			if len(fields) < 10 {
				continue
			}
			if !strings.HasSuffix(fields[1], portHex) {
				continue
			}
			if fields[3] != "0A" { // 非 LISTEN
				continue
			}
			return fields[9], nil
		}
	}
	return "", lastErr
}

// findPIDBySocketInode 遍历 /proc/<pid>/fd/*，
// 找到引用 socket:[inode] 的进程 PID。找不到返回 0, nil。
func findPIDBySocketInode(inode string) (int, error) {
	if inode == "" {
		return 0, nil
	}
	target := "socket:[" + inode + "]"

	procEntries, err := os.ReadDir("/proc")
	if err != nil {
		return 0, fmt.Errorf("读取 /proc 失败: %w", err)
	}

	self := os.Getpid()

	for _, entry := range procEntries {
		if !entry.IsDir() {
			continue
		}
		pid, err := strconv.Atoi(entry.Name())
		if err != nil {
			continue
		}
		if pid == self {
			continue
		}

		fdDir := filepath.Join("/proc", entry.Name(), "fd")
		fds, err := os.ReadDir(fdDir)
		if err != nil {
			continue // 权限不足或进程已退出
		}
		for _, fd := range fds {
			link, err := os.Readlink(filepath.Join(fdDir, fd.Name()))
			if err != nil {
				continue
			}
			if link == target {
				return pid, nil
			}
		}
	}
	return 0, nil
}
