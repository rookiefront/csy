package csy_android_util

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// AndroidVersion 一个 Android 版本（创建 AVD 时选）
type AndroidVersion struct {
	API  int    `json:"api"`
	Name string `json:"name"`
}

var androidVersions = []AndroidVersion{
	{21, "Android 5.0"},
	{22, "Android 5.1"},
	{23, "Android 6.0"},
	{24, "Android 7.0"},
	{25, "Android 7.1"},
	{26, "Android 8.0"},
	{27, "Android 8.1"},
	{28, "Android 9"},
	{29, "Android 10"},
	{30, "Android 11"},
	{31, "Android 12"},
	{32, "Android 12L"},
	{33, "Android 13"},
	{34, "Android 14"},
	{35, "Android 15"},
	{36, "Android 16"},
}

// Versions 可选 Android 版本（从 5.0 到 16）
func Versions() []AndroidVersion {
	return append([]AndroidVersion(nil), androidVersions...)
}

// VersionName API 对应的 Android 版本名
func VersionName(api int) string {
	for _, v := range androidVersions {
		if v.API == api {
			return v.Name
		}
	}
	return fmt.Sprintf("API %d", api)
}

// DefaultABI 本机默认的模拟器架构
func DefaultABI() string {
	if runtime.GOARCH == "arm64" {
		return "arm64-v8a"
	}
	return "x86_64"
}

// SystemImage 拼系统镜像名：system-images;android-26;google_apis;x86_64
func SystemImage(api int, tag, abi string) string {
	tag = strings.TrimSpace(tag)
	if tag == "" {
		tag = "google_apis"
	}
	abi = strings.TrimSpace(abi)
	if abi == "" {
		abi = DefaultABI()
	}
	return fmt.Sprintf("system-images;android-%d;%s;%s", api, tag, abi)
}

// SDKManagerPath 定位 sdkmanager（cmdline-tools 优先，旧版 tools\bin 兜底）。
func (r Resolver) SDKManagerPath() string {
	if r.Env != nil {
		if v := strings.TrimSpace(r.Env("SDKMANAGER_PATH", "")); v != "" {
			return v
		}
	}
	root := r.SDKRoot()
	if root != "" {
		candidates := []string{
			filepath.Join(root, "cmdline-tools", "latest", "bin", "sdkmanager.bat"),
			filepath.Join(root, "cmdline-tools", "latest", "bin", "sdkmanager"),
			filepath.Join(root, "cmdline-tools", "bin", "sdkmanager.bat"),
			filepath.Join(root, "cmdline-tools", "bin", "sdkmanager"),
		}
		if entries, err := os.ReadDir(filepath.Join(root, "cmdline-tools")); err == nil {
			for _, e := range entries {
				if !e.IsDir() || e.Name() == "latest" || e.Name() == "bin" {
					continue
				}
				candidates = append(candidates,
					filepath.Join(root, "cmdline-tools", e.Name(), "bin", "sdkmanager.bat"),
					filepath.Join(root, "cmdline-tools", e.Name(), "bin", "sdkmanager"),
				)
			}
		}
		candidates = append(candidates,
			filepath.Join(root, "tools", "bin", "sdkmanager.bat"),
			filepath.Join(root, "tools", "bin", "sdkmanager"),
		)
		for _, p := range candidates {
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return p
			}
		}
	}
	if r.Runner != nil {
		if p, err := r.Runner.LookPath("sdkmanager"); err == nil {
			return p
		}
	}
	return ""
}

// HasSystemImage 这个版本 / 镜像是否已经装好。
func (r Resolver) HasSystemImage(api int, tag, abi string) bool {
	return Contains(r.SystemImages(), SystemImage(api, tag, abi))
}

// InstallSystemImage 下载系统镜像（sdkmanager --install），已装会很快返回。
// 会连续回 y，自动接受 license；模块选了代理时给 sdkmanager 带上 --proxy 参数
// （sdkmanager 是 Java 程序，不认 HTTP_PROXY 环境变量）。
func (r Resolver) InstallSystemImage(api int, tag, abi string) (string, error) {
	sdk := r.SDKManagerPath()
	if sdk == "" {
		return "", fmt.Errorf("没找到 sdkmanager，请配置 SDKMANAGER_PATH 或 Android SDK 的 cmdline-tools")
	}
	image := SystemImage(api, tag, abi)
	args := []string{"--install", image}
	args = append(args, r.proxyArgs()...)
	out, err := r.Runner.Run(strings.Repeat("y\n", 200), sdk, args...)
	if err != nil {
		return out, fmt.Errorf("下载系统镜像失败（%s）：%w", image, err)
	}
	return out, nil
}

// proxyArgs sdkmanager 的代理参数（取 HTTPS_PROXY，没有再用 HTTP_PROXY）。
func (r Resolver) proxyArgs() []string {
	if r.Env == nil {
		return nil
	}
	raw := strings.TrimSpace(r.Env("HTTPS_PROXY", ""))
	if raw == "" {
		raw = strings.TrimSpace(r.Env("HTTP_PROXY", ""))
	}
	if raw == "" {
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" {
		return nil
	}
	port := u.Port()
	if port == "" {
		if strings.EqualFold(u.Scheme, "https") {
			port = "443"
		} else {
			port = "80"
		}
	}
	args := []string{"--proxy=http", "--proxy_host=" + u.Hostname(), "--proxy_port=" + port}
	// 代理需要账号密码时 sdkmanager 也得显式给（它不读 HTTP_PROXY）。
	if u.User != nil {
		if user := u.User.Username(); user != "" {
			args = append(args, "--proxy_user="+user)
			if pass, ok := u.User.Password(); ok {
				args = append(args, "--proxy_pass="+pass)
			}
		}
	}
	return args
}
