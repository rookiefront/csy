// Package csy_sysproxy_util 把代理设成「全局」：
//
//   - Windows系统代理（Internet 选项，写进每个已登录用户的
//     HKU\<SID>\Software\Microsoft\Windows\CurrentVersion\Internet Settings）
//   - 系统级环境变量（HKLM\SYSTEM\CurrentControlSet\Control\Session Manager\Environment
//     的 HTTP_PROXY / HTTPS_PROXY / NO_PROXY）
//   - 改完广播 WM_SETTINGCHANGE，让新的进程/页面读到
//
// 需要在 SYSTEM / 管理员下执行（面板服务就是 SYSTEM）。非 Windows 返回不支持。
package csy_sysproxy_util

import "fmt"

// Config 全局代理配置
type Config struct {
	HTTPProxy  string `json:"httpProxy"`
	HTTPSProxy string `json:"httpsProxy"`
	NoProxy    string `json:"noProxy"`
	// Username / Password 代理认证账号密码（可选），只写进环境变量。
	// Windows 系统代理（Internet 选项）本身不支持认证，地址里的 user:pass 会被去掉。
	Username string `json:"username,omitempty"`
	Password string `json:"password,omitempty"`
}

// Status 当前全局代理状态
type Status struct {
	Enabled    bool   `json:"enabled"`
	Server     string `json:"server"`
	Override   string `json:"override"`
	HTTPProxy  string `json:"httpProxy"`
	HTTPSProxy string `json:"httpsProxy"`
	NoProxy    string `json:"noProxy"`
}

// Apply 把配置写成全局代理（系统代理 + 系统环境变量）。
func Apply(cfg Config) error {
	if cfg.HTTPProxy == "" && cfg.HTTPSProxy == "" {
		return fmt.Errorf("代理地址不能为空")
	}
	return applyPlatform(cfg)
}

// Clear 关闭全局代理。
func Clear() error {
	return clearPlatform()
}

// Current 读当前系统代理状态（取第一个可读的用户 + 系统环境变量）。
func Current() (Status, error) {
	return currentPlatform()
}
