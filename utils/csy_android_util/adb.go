package csy_android_util

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Device `adb devices -l` 里的一台设备
type Device struct {
	Serial    string `json:"serial"`
	State     string `json:"state"`
	Product   string `json:"product,omitempty"`
	Model     string `json:"model,omitempty"`
	Device    string `json:"device,omitempty"`
	Transport string `json:"transportId,omitempty"`
	// Wireless 是不是 192.168.x.x:5555 这种无线连接
	Wireless bool `json:"wireless"`
}

// WirelessService `adb mdns services` 发现的服务（无线调试配对用）
type WirelessService struct {
	Name    string `json:"name"`
	Service string `json:"service"`
	Address string `json:"address"`
}

// ADBPath 定位 adb：ADB_PATH → PATH → SDK/platform-tools/adb(.exe)。
func (r Resolver) ADBPath() string {
	if r.Env != nil {
		if v := strings.TrimSpace(r.Env("ADB_PATH", "")); v != "" {
			return v
		}
	}
	if r.Runner != nil {
		if p, err := r.Runner.LookPath("adb"); err == nil {
			return p
		}
	}
	root := r.SDKRoot()
	if root == "" {
		return ""
	}
	for _, name := range []string{"adb.exe", "adb"} {
		p := filepath.Join(root, "platform-tools", name)
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return ""
}

// ListADBDevices 查看已连接的设备（adb devices -l）。
func (r Resolver) ListADBDevices() ([]Device, string, error) {
	adb := r.ADBPath()
	if adb == "" {
		return nil, "", fmt.Errorf("没找到 adb，请配置 ADB_PATH 或 Android SDK 的 platform-tools")
	}
	out, err := r.Runner.Run("", adb, "devices", "-l")
	if err != nil {
		return nil, adb, fmt.Errorf("adb devices 执行失败：%w", err)
	}
	return ParseADBDevices(out), adb, nil
}

// ParseADBDevices 解析 `adb devices -l` 输出。
func ParseADBDevices(output string) []Device {
	list := make([]Device, 0)
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "List of devices") || strings.HasPrefix(line, "* daemon") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		d := Device{
			Serial:   fields[0],
			State:    fields[1],
			Wireless: strings.Contains(fields[0], ":") && !strings.HasPrefix(fields[0], "emulator-"),
		}
		for _, field := range fields[2:] {
			k, v, ok := strings.Cut(field, ":")
			if !ok {
				continue
			}
			switch k {
			case "product":
				d.Product = v
			case "model":
				d.Model = v
			case "device":
				d.Device = v
			case "transport_id":
				d.Transport = v
			}
		}
		list = append(list, d)
	}
	return list
}

// WirelessServices 列出局域网里可无线调试的设备（adb mdns services）。
func (r Resolver) WirelessServices() ([]WirelessService, string, error) {
	adb := r.ADBPath()
	if adb == "" {
		return nil, "", fmt.Errorf("没找到 adb，请配置 ADB_PATH 或 Android SDK 的 platform-tools")
	}
	out, err := r.Runner.Run("", adb, "mdns", "services")
	if err != nil {
		return nil, adb, fmt.Errorf("adb mdns services 执行失败（需要 Android 11+ 且开了无线调试）：%w", err)
	}
	return ParseMDNSServices(out), adb, nil
}

// ParseMDNSServices 解析 `adb mdns services` 输出（tab/空格分隔）。
func ParseMDNSServices(output string) []WirelessService {
	list := make([]WirelessService, 0)
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "List of discovered") || strings.HasPrefix(line, "* daemon") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		list = append(list, WirelessService{Name: fields[0], Service: fields[1], Address: fields[2]})
	}
	return list
}

// PairWireless 无线调试配对：adb pair <地址> <6 位配对码>。
func (r Resolver) PairWireless(addr, code string) (string, error) {
	addr = strings.TrimSpace(addr)
	code = strings.TrimSpace(code)
	if addr == "" || code == "" {
		return "", fmt.Errorf("配对地址和配对码都要填")
	}
	adb := r.ADBPath()
	if adb == "" {
		return "", fmt.Errorf("没找到 adb，请配置 ADB_PATH 或 Android SDK 的 platform-tools")
	}
	out, err := r.Runner.Run("", adb, "pair", addr, code)
	if err != nil {
		return out, fmt.Errorf("adb pair 失败：%w", err)
	}
	return out, nil
}

// ConnectWireless 连接无线调试设备：adb connect <地址>。
func (r Resolver) ConnectWireless(addr string) (string, error) {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return "", fmt.Errorf("地址必填（例如 192.168.1.7:5555）")
	}
	adb := r.ADBPath()
	if adb == "" {
		return "", fmt.Errorf("没找到 adb，请配置 ADB_PATH 或 Android SDK 的 platform-tools")
	}
	out, err := r.Runner.Run("", adb, "connect", addr)
	if err != nil {
		return out, fmt.Errorf("adb connect 失败：%w", err)
	}
	return out, nil
}

// StopEmulator 停止一台正在运行的模拟器（adb -s <serial> emu kill）。
func (r Resolver) StopEmulator(serial string) (string, error) {
	serial = strings.TrimSpace(serial)
	if serial == "" {
		return "", fmt.Errorf("设备序列号必填")
	}
	adb := r.ADBPath()
	if adb == "" {
		return "", fmt.Errorf("没找到 adb，请配置 ADB_PATH 或 Android SDK 的 platform-tools")
	}
	out, err := r.Runner.Run("", adb, "-s", serial, "emu", "kill")
	if err != nil {
		return out, fmt.Errorf("停止模拟器失败：%w", err)
	}
	return out, nil
}

// DisconnectWireless 断开无线设备；addr 为空时断开全部。
func (r Resolver) DisconnectWireless(addr string) (string, error) {
	adb := r.ADBPath()
	if adb == "" {
		return "", fmt.Errorf("没找到 adb，请配置 ADB_PATH 或 Android SDK 的 platform-tools")
	}
	args := []string{"disconnect"}
	if addr = strings.TrimSpace(addr); addr != "" {
		args = append(args, addr)
	}
	out, err := r.Runner.Run("", adb, args...)
	if err != nil {
		return out, fmt.Errorf("adb disconnect 失败：%w", err)
	}
	return out, nil
}
