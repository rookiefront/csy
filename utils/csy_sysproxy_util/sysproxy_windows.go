//go:build windows

package csy_sysproxy_util

import (
	"net/url"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	machineEnvKey = `SYSTEM\CurrentControlSet\Control\Session Manager\Environment`
	inetSettings  = `Software\Microsoft\Windows\CurrentVersion\Internet Settings`
)

func applyPlatform(cfg Config) error {
	httpProxy := cfg.proxyURL(cfg.HTTPProxy)
	httpsProxy := cfg.proxyURL(cfg.HTTPSProxy)

	// 1) 系统环境变量：新开的进程都会带上（认证走 URL 里的 user:pass）
	setMachineEnv("HTTP_PROXY", httpProxy)
	setMachineEnv("HTTPS_PROXY", httpsProxy)
	setMachineEnv("NO_PROXY", cfg.NoProxy)

	// 2) 每个已登录用户的 Internet 选项（系统代理）
	server := buildProxyServer(httpProxy, httpsProxy)
	for _, sid := range userSIDs() {
		key, err := registry.OpenKey(registry.USERS, sid+`\`+inetSettings, registry.SET_VALUE)
		if err != nil {
			continue
		}
		_ = key.SetDWordValue("ProxyEnable", 1)
		_ = key.SetStringValue("ProxyServer", server)
		_ = key.SetStringValue("ProxyOverride", cfg.NoProxy)
		key.Close()
	}
	broadcastSettingChange()
	return nil
}

func clearPlatform() error {
	deleteMachineEnv("HTTP_PROXY")
	deleteMachineEnv("HTTPS_PROXY")
	deleteMachineEnv("NO_PROXY")

	for _, sid := range userSIDs() {
		key, err := registry.OpenKey(registry.USERS, sid+`\`+inetSettings, registry.SET_VALUE)
		if err != nil {
			continue
		}
		_ = key.SetDWordValue("ProxyEnable", 0)
		key.Close()
	}
	broadcastSettingChange()
	return nil
}

func currentPlatform() (Status, error) {
	status := Status{}
	for _, sid := range userSIDs() {
		key, err := registry.OpenKey(registry.USERS, sid+`\`+inetSettings, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		enable, _, _ := key.GetIntegerValue("ProxyEnable")
		server, _, _ := key.GetStringValue("ProxyServer")
		override, _, _ := key.GetStringValue("ProxyOverride")
		key.Close()
		if enable == 1 && server != "" {
			status.Enabled = true
			status.Server = stripUserinfo(server)
			status.Override = override
			status.HTTPProxy, status.HTTPSProxy = parseProxyServer(server)
			status.HTTPProxy = stripUserinfo(status.HTTPProxy)
			status.HTTPSProxy = stripUserinfo(status.HTTPSProxy)
			status.NoProxy = override
			break
		}
	}
	// 系统环境变量兜底
	if k, err := registry.OpenKey(registry.LOCAL_MACHINE, machineEnvKey, registry.QUERY_VALUE); err == nil {
		if v, _, e := k.GetStringValue("HTTP_PROXY"); e == nil && v != "" {
			// 状态接口不回显密码
			status.HTTPProxy = stripUserinfo(v)
			if status.Server == "" {
				status.Enabled = true
			}
		}
		if v, _, e := k.GetStringValue("HTTPS_PROXY"); e == nil && v != "" {
			status.HTTPSProxy = stripUserinfo(v)
		}
		if v, _, e := k.GetStringValue("NO_PROXY"); e == nil && v != "" {
			status.NoProxy = v
		}
		k.Close()
	}
	return status, nil
}

// proxyURL 拼上账号密码（和 csy_proxy_util.Config.ProxyURL 行为一致）。
func (c Config) proxyURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || (c.Username == "" && c.Password == "") {
		return raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil {
		return raw
	}
	u.User = url.UserPassword(c.Username, c.Password)
	return u.String()
}

// stripUserinfo 去掉 URL 里的 user:pass。
// Windows 系统代理不支持认证，写进 ProxyServer 反而会让客户端连不上。
func stripUserinfo(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User == nil {
		return raw
	}
	u.User = nil
	return u.String()
}

func buildProxyServer(httpProxy, httpsProxy string) string {
	// 系统代理（Internet 选项）不支持认证，去掉 user:pass 再写。
	httpProxy = stripUserinfo(httpProxy)
	httpsProxy = stripUserinfo(httpsProxy)
	if httpsProxy == "" {
		httpsProxy = httpProxy
	}
	if httpProxy == "" {
		return httpsProxy
	}
	if httpProxy == httpsProxy {
		return httpProxy
	}
	return "http=" + httpProxy + ";https=" + httpsProxy
}

func parseProxyServer(server string) (httpProxy, httpsProxy string) {
	if !strings.Contains(server, "=") {
		return server, server
	}
	for _, part := range strings.Split(server, ";") {
		k, v, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(k)) {
		case "http":
			httpProxy = v
		case "https":
			httpsProxy = v
		}
	}
	return httpProxy, httpsProxy
}

func setMachineEnv(name, value string) {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, machineEnvKey, registry.SET_VALUE)
	if err != nil {
		return
	}
	defer key.Close()
	if strings.TrimSpace(value) == "" {
		_ = key.DeleteValue(name)
		return
	}
	_ = key.SetStringValue(name, value)
}

func deleteMachineEnv(name string) {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, machineEnvKey, registry.SET_VALUE)
	if err != nil {
		return
	}
	defer key.Close()
	_ = key.DeleteValue(name)
}

// userSIDs 已登录用户（HKU 下已加载且能读到 Internet Settings 的 SID）。
func userSIDs() []string {
	k, err := registry.OpenKey(registry.USERS, "", registry.READ)
	if err != nil {
		return nil
	}
	defer k.Close()
	names, err := k.ReadSubKeyNames(-1)
	if err != nil {
		return nil
	}
	out := make([]string, 0, len(names))
	for _, name := range names {
		if !strings.HasPrefix(name, "S-1-5-21-") {
			continue
		}
		probe, err := registry.OpenKey(registry.USERS, name+`\`+inetSettings, registry.READ)
		if err != nil {
			continue
		}
		probe.Close()
		out = append(out, name)
	}
	return out
}

func broadcastSettingChange() {
	user32 := windows.NewLazySystemDLL("user32.dll")
	proc := user32.NewProc("SendMessageTimeoutW")
	const (
		hwndBroadcast   = 0xffff
		wmSettingChange = 0x001A
		smtoAbortIfHung = 0x0002
	)
	name, _ := windows.UTF16PtrFromString("Environment")
	var result uintptr
	_, _, _ = proc.Call(hwndBroadcast, wmSettingChange, 0, uintptr(unsafe.Pointer(name)), smtoAbortIfHung, 5000, uintptr(unsafe.Pointer(&result)))
}
