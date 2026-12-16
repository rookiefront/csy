// Package csy_android_util Android SDK / 模拟器（AVD）相关的小工具：
//
//   - 定位 emulator / avdmanager / SDK 根目录（ANDROID_SDK_ROOT / ANDROID_HOME / PATH）
//   - 列出已装的 AVD、设备定义、系统镜像
//   - 启动 / 停止 AVD，创建 / 删除 AVD
//   - 生成「设备 × 镜像」的创建预设
//   - 无线调试：配对码 / 二维码配对、mDNS 发现配对与连接服务
//
// 只依赖调用方注入的 Runner（执行命令用）和 Env（取环境变量），
// 不依赖 gin / 数据库，Flutter 那套在 csy_flutter_util 里，两边互不引用。
package csy_android_util

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var avdNamePattern = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

// Emulator 页面上的一个模拟器条目（SDK 和 Flutter 两种来源共用这个形状）
type Emulator struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Manufacturer string `json:"manufacturer"`
	Platform     string `json:"platform"`
}

// Runner 执行命令。Run 等结束；Start 只拉起不等待（启动模拟器用）。
type Runner interface {
	Run(input, exe string, args ...string) (string, error)
	Start(exe string, args ...string) error
	LookPath(name string) (string, error)
}

// Env 取环境变量（一般是项目的 envValue：业务库优先，进程环境兜底）。
type Env func(key, fallback string) string

// Resolver 一个绑定了 Runner / Env 的解析器
type Resolver struct {
	Runner Runner
	Env    Env
}

// EmulatorPath 定位 emulator 可执行文件：EMULATOR_PATH 优先，其次 PATH。
func (r Resolver) EmulatorPath() string {
	if r.Env != nil {
		if v := strings.TrimSpace(r.Env("EMULATOR_PATH", "")); v != "" {
			return v
		}
	}
	if r.Runner != nil {
		if p, err := r.Runner.LookPath("emulator"); err == nil {
			return p
		}
	}
	return ""
}

// SDKRoot 定位 Android SDK 根目录：ANDROID_SDK_ROOT → ANDROID_HOME → 从 emulator 路径反推。
func (r Resolver) SDKRoot() string {
	if r.Env != nil {
		if v := strings.TrimSpace(r.Env("ANDROID_SDK_ROOT", "")); v != "" {
			return v
		}
		if v := strings.TrimSpace(r.Env("ANDROID_HOME", "")); v != "" {
			return v
		}
	}
	if emu := r.EmulatorPath(); emu != "" {
		return filepath.Dir(filepath.Dir(emu))
	}
	return ""
}

// AvdmanagerPath 定位 avdmanager：AVDMANAGER_PATH 优先，其次 SDK 目录，最后 PATH。
func (r Resolver) AvdmanagerPath() string {
	if r.Env != nil {
		if v := strings.TrimSpace(r.Env("AVDMANAGER_PATH", "")); v != "" {
			return v
		}
	}
	if p := ResolveAvdmanager(r.SDKRoot()); p != "" {
		return p
	}
	if r.Runner != nil {
		if p, err := r.Runner.LookPath("avdmanager"); err == nil {
			return p
		}
	}
	return ""
}

// ResolveAvdmanager 在 SDK 目录里挑一个可用的 avdmanager。
// 优先 cmdline-tools：PATH 上常见的 tools\bin\avdmanager.bat 是旧版 SDK Tools（25/26），
// 依赖 javax.xml.bind，在 JDK 11+ 下直接抛 NoClassDefFoundError（exit status 1）。
func ResolveAvdmanager(root string) string {
	if root == "" {
		return ""
	}
	candidates := []string{
		filepath.Join(root, "cmdline-tools", "latest", "bin", "avdmanager.bat"),
		filepath.Join(root, "cmdline-tools", "latest", "bin", "avdmanager"),
		filepath.Join(root, "cmdline-tools", "bin", "avdmanager.bat"),
		filepath.Join(root, "cmdline-tools", "bin", "avdmanager"),
	}
	// 新版 SDK 的版本目录形如 cmdline-tools\17.0\bin，这里一并覆盖。
	if entries, err := os.ReadDir(filepath.Join(root, "cmdline-tools")); err == nil {
		for _, e := range entries {
			if !e.IsDir() || e.Name() == "latest" || e.Name() == "bin" {
				continue
			}
			candidates = append(candidates,
				filepath.Join(root, "cmdline-tools", e.Name(), "bin", "avdmanager.bat"),
				filepath.Join(root, "cmdline-tools", e.Name(), "bin", "avdmanager"),
			)
		}
	}
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	// 旧版 tools\bin 放最后兜底（需要 JDK 8）。
	for _, p := range []string{
		filepath.Join(root, "tools", "bin", "avdmanager.bat"),
		filepath.Join(root, "tools", "bin", "avdmanager"),
	} {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

// ParseAVDList 解析 `emulator -list-avds`：一行一个名字，跳过 INFO 行。
func ParseAVDList(output string) []Emulator {
	list := make([]Emulator, 0)
	for _, line := range strings.Split(output, "\n") {
		name := strings.TrimSpace(line)
		if name == "" || strings.HasPrefix(name, "INFO") {
			continue
		}
		list = append(list, Emulator{ID: name, Name: name, Manufacturer: "Android SDK", Platform: "android"})
	}
	return list
}

// ListAVDs 列出已安装的 AVD（优先 emulator -list-avds）。
func (r Resolver) ListAVDs() ([]Emulator, string, error) {
	emu := r.EmulatorPath()
	if emu == "" {
		return nil, "", fmt.Errorf("未找到 emulator，请配置 EMULATOR_PATH 或 Android SDK")
	}
	out, err := r.Runner.Run("", emu, "-list-avds")
	if err != nil {
		return nil, emu, fmt.Errorf("emulator -list-avds 执行失败：%w", err)
	}
	return ParseAVDList(out), emu, nil
}

// ListDevices 用 avdmanager 列出可用的设备定义（一行一个 device id）。
func (r Resolver) ListDevices() (devices []string, avdmanager string, err error) {
	avd := r.AvdmanagerPath()
	if avd == "" {
		return nil, "", fmt.Errorf("未找到 avdmanager，请配置 ANDROID_SDK_ROOT 或 AVDMANAGER_PATH")
	}
	out, err := r.Runner.Run("", avd, "list", "device", "-c")
	if err != nil {
		if msg := strings.TrimSpace(out); msg != "" {
			return nil, avd, fmt.Errorf("avdmanager list device 执行失败：%w\n%s", err, msg)
		}
		return nil, avd, fmt.Errorf("avdmanager list device 执行失败：%w", err)
	}
	seen := make(map[string]bool)
	devices = make([]string, 0)
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "Error:") || strings.HasPrefix(line, "Warning:") {
			continue
		}
		if !seen[line] {
			seen[line] = true
			devices = append(devices, line)
		}
	}
	sort.Strings(devices)
	return devices, avd, nil
}

// SystemImages 扫描 SDK 里已装的系统镜像，返回 `system-images;api;tag;abi` 形式。
func (r Resolver) SystemImages() []string {
	root := r.SDKRoot()
	if root == "" {
		return nil
	}
	base := filepath.Join(root, "system-images")
	apis, err := os.ReadDir(base)
	if err != nil {
		return nil
	}
	images := make([]string, 0)
	for _, api := range apis {
		if !api.IsDir() {
			continue
		}
		tags, _ := os.ReadDir(filepath.Join(base, api.Name()))
		for _, tag := range tags {
			if !tag.IsDir() {
				continue
			}
			abis, _ := os.ReadDir(filepath.Join(base, api.Name(), tag.Name()))
			for _, abi := range abis {
				if !abi.IsDir() {
					continue
				}
				dir := filepath.Join(base, api.Name(), tag.Name(), abi.Name())
				if _, err := os.Stat(filepath.Join(dir, "package.xml")); err != nil {
					if _, err := os.Stat(filepath.Join(dir, "system.img")); err != nil {
						continue
					}
				}
				images = append(images, "system-images;"+api.Name()+";"+tag.Name()+";"+abi.Name())
			}
		}
	}
	sort.Strings(images)
	return images
}

// Launch 启动一个 AVD：优先 emulator -avd，其次 flutter emulators --launch。
// 返回实际用的引擎（emulator / flutter）和命令输出。
func (r Resolver) Launch(id string) (engine string, out string, err error) {
	if emu := r.EmulatorPath(); emu != "" {
		listOut, listErr := r.Runner.Run("", emu, "-list-avds")
		if listErr == nil {
			if !strings.Contains("\n"+listOut+"\n", "\n"+id+"\n") {
				return "emulator", "", fmt.Errorf("模拟器不存在: %s", id)
			}
			if err := r.Runner.Start(emu, "-avd", id); err != nil {
				return "emulator", "", fmt.Errorf("启动失败：%w", err)
			}
			return "emulator", "已发起启动", nil
		}
	}
	flutter := "flutter"
	if r.Env != nil {
		if v := strings.TrimSpace(r.Env("FLUTTER_PATH", "")); v != "" {
			flutter = v
		}
	}
	if out, err := r.Runner.Run("", flutter, "emulators", "--launch", id); err != nil {
		return "flutter", out, fmt.Errorf("启动失败：%w", err)
	}
	return "flutter", out, nil
}

// Create 创建 AVD。avdmanager 会问「要不要自定义硬件配置」，这里提前回一个 no。
func (r Resolver) Create(name, device, image string, force bool) (string, error) {
	avd := r.AvdmanagerPath()
	if avd == "" {
		return "", fmt.Errorf("未找到 avdmanager，请配置 ANDROID_SDK_ROOT 或 AVDMANAGER_PATH")
	}
	if !force {
		if emu := r.EmulatorPath(); emu != "" {
			if listOut, err := r.Runner.Run("", emu, "-list-avds"); err == nil {
				for _, line := range strings.Split(listOut, "\n") {
					if strings.TrimSpace(line) == name {
						return "", fmt.Errorf("AVD 已存在: %s；如需覆盖请勾选「同名覆盖」", name)
					}
				}
			}
		}
	}
	args := []string{"create", "avd", "-n", name, "-k", image, "-d", device}
	if force {
		args = append(args, "--force")
	}
	return r.Runner.Run("no\n", avd, args...)
}

// Delete 删除一个 AVD。
func (r Resolver) Delete(name string) (string, error) {
	avd := r.AvdmanagerPath()
	if avd == "" {
		return "", fmt.Errorf("未找到 avdmanager，请配置 ANDROID_SDK_ROOT 或 AVDMANAGER_PATH")
	}
	return r.Runner.Run("", avd, "delete", "avd", "-n", name)
}

// Preset 「设备 × 系统镜像」的创建预设（页面上一键创建用）。
type Preset struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Name        string `json:"name"`
	Device      string `json:"device"`
	Image       string `json:"image"`
	Description string `json:"description"`
}

// BuildPresets 给每个 Android 版本生成一个创建预设（新版本在前）。
// 设备按版本挑常见的 Pixel / Nexus；已经装了的镜像直接复用，没装的按
// google_apis 拼镜像名，创建时由页面自动下载。
func BuildPresets(devices, images []string) []Preset {
	if len(devices) == 0 {
		return nil
	}
	abi := pickABI(images)
	versions := Versions()
	presets := make([]Preset, 0, len(versions))
	for i := len(versions) - 1; i >= 0; i-- {
		v := versions[i]
		device := pickDevice(devices, preferredDevices(v.API))
		image := pickInstalledImage(images, v.API, abi)
		installed := image != ""
		if !installed {
			image = SystemImage(v.API, "google_apis", abi)
		}
		name := SanitizeAVDName(PrettyDevice(device) + "_API_" + fmt.Sprint(v.API) + "_" + v.Name)
		desc := "设备：" + device + " · 镜像：" + image
		if !installed {
			desc += "（创建时自动下载）"
		}
		presets = append(presets, Preset{
			ID:          name,
			Label:       PrettyDevice(device) + " · " + v.Name + "（" + ImageTagLabel(image) + "）",
			Name:        name,
			Device:      device,
			Image:       image,
			Description: desc,
		})
	}
	return presets
}

// preferredDevices 每个 Android 版本比较搭的设备定义，按优先级排。
func preferredDevices(api int) []string {
	switch {
	case api >= 33:
		return []string{"pixel_9", "pixel_8", "pixel_7", "pixel_6", "pixel_5", "pixel", "Nexus 5X"}
	case api >= 30:
		return []string{"pixel_7", "pixel_6", "pixel_5", "pixel_4", "pixel", "Nexus 5X"}
	case api >= 26:
		return []string{"pixel_4", "pixel_3", "pixel_2", "pixel", "Nexus 5X"}
	default:
		return []string{"Nexus 5X", "Nexus 5", "pixel", "pixel_2"}
	}
}

func pickDevice(devices, preferred []string) string {
	for _, want := range preferred {
		if Contains(devices, want) {
			return want
		}
	}
	for _, device := range devices {
		if strings.HasPrefix(strings.ToLower(device), "pixel") {
			return device
		}
	}
	return devices[0]
}

// pickABI 优先用本机默认架构；没有的话取已装镜像里第一个架构。
func pickABI(images []string) string {
	def := DefaultABI()
	fallback := ""
	for _, image := range images {
		parts := strings.Split(image, ";")
		if len(parts) < 4 {
			continue
		}
		if parts[3] == def {
			return def
		}
		if fallback == "" {
			fallback = parts[3]
		}
	}
	if fallback != "" {
		return fallback
	}
	return def
}

// pickInstalledImage 这个版本已经装了的镜像里挑一个（同架构 / Play Store 优先）。
func pickInstalledImage(images []string, api int, abi string) string {
	prefix := fmt.Sprintf("system-images;android-%d;", api)
	score := func(image string) int {
		parts := strings.Split(image, ";")
		s := 0
		if len(parts) >= 4 && parts[3] == abi {
			s += 10
		}
		if len(parts) >= 3 {
			switch parts[2] {
			case "google_apis_playstore":
				s += 3
			case "google_apis":
				s += 2
			case "default":
				s++
			}
		}
		return s
	}
	best := ""
	bestScore := -1
	for _, image := range images {
		if !strings.HasPrefix(image, prefix) {
			continue
		}
		if s := score(image); s > bestScore {
			best, bestScore = image, s
		}
	}
	return best
}

// PrettyDevice 把 pixel_7 变成 "Pixel 7"。
func PrettyDevice(id string) string {
	parts := strings.Split(id, "_")
	for i, part := range parts {
		if part == "" {
			continue
		}
		parts[i] = strings.ToUpper(part[:1]) + part[1:]
	}
	return strings.Join(parts, " ")
}

// ImageAPINumber 从 `system-images;android-34;google_apis;x86_64` 取 "34"。
func ImageAPINumber(image string) string {
	parts := strings.Split(image, ";")
	if len(parts) < 2 {
		return "image"
	}
	return strings.TrimPrefix(parts[1], "android-")
}

// ImageTagLabel 从镜像名取「Play Store / x86_64」这种标签。
func ImageTagLabel(image string) string {
	parts := strings.Split(image, ";")
	if len(parts) < 4 {
		return "system image"
	}
	tag := strings.ReplaceAll(parts[2], "google_apis_playstore", "Play Store")
	tag = strings.ReplaceAll(tag, "google_apis", "Google APIs")
	tag = strings.ReplaceAll(tag, "_", " ")
	return tag + " / " + parts[3]
}

// SanitizeAVDName 只保留字母数字和 . _ -，其余替换成下划线。
func SanitizeAVDName(name string) string {
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '_', r == '-':
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}
	out := strings.Trim(b.String(), "_")
	if out == "" {
		return "AVD"
	}
	return out
}

// ValidAVDName AVD 名称：字母 / 数字 / 点 / 下划线 / 横线，最长 64 位。
func ValidAVDName(name string) bool {
	name = strings.TrimSpace(name)
	return len(name) > 0 && len(name) <= 64 && avdNamePattern.MatchString(name)
}

// Contains 判断列表里有没有某个值。
func Contains(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
}
