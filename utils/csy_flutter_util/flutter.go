// Package csy_flutter_util Flutter 环境相关的小工具：
//
//   - 定位 flutter（先看环境变量 FLUTTER_PATH，再退回 PATH）
//   - 跑 flutter --version 拿版本
//   - 解析 `flutter emulators` 的输出（表格里 ID / Name / Manufacturer / Platform）
//
// 不负责下载安装 Flutter SDK，也不依赖 gin / 数据库；
// 执行命令用调用方传进来的 Runner（方便注入超时、GBK 解码、环境变量）。
package csy_flutter_util

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Runner 执行一个命令并等它结束，返回合并后的输出。
type Runner interface {
	Run(exe string, args ...string) (string, error)
}

// Emulator 一台 Flutter 能启动的模拟器
type Emulator struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Manufacturer string `json:"manufacturer"`
	Platform     string `json:"platform"`
}

// EnvLookup 取环境变量，没有就返回 fallback（一般是项目的 envValue）。
type EnvLookup func(key, fallback string) string

// BinPath 定位 flutter 可执行文件：FLUTTER_PATH 优先，否则用 PATH 上的 flutter。
//
// 配置值可以是可执行文件，也可以是 SDK 目录（面板上更常见的是填一个目录）：
//
//	G:\flutter                              → G:\flutter\bin\flutter.bat
//	G:\flutter\flutter_windows_3.44.8-stable\flutter
//	                                        → ...\flutter\bin\flutter.bat
//	G:\flutter\bin                          → G:\flutter\bin\flutter.bat
//	G:\flutter\bin\flutter.bat              → 原样使用
func BinPath(lookup EnvLookup) string {
	if lookup != nil {
		if v := strings.TrimSpace(lookup("FLUTTER_PATH", "")); v != "" {
			return ResolveBin(v)
		}
	}
	return "flutter"
}

// ResolveBin 把「SDK 目录 / bin 目录 / 可执行文件 / 版本化安装目录」统一解析成
// flutter 可执行文件的完整路径；解析不出来就返回 "flutter"，交给 PATH。
func ResolveBin(raw string) string {
	raw = strings.Trim(strings.TrimSpace(raw), `"`)
	if raw == "" {
		return "flutter"
	}
	if found := flutterBinAt(raw); found != "" {
		return found
	}

	// 版本化安装目录：<root>\<版本目录>\flutter\bin\flutter.bat
	entries, err := os.ReadDir(raw)
	if err == nil {
		names := make([]string, 0, len(entries))
		for _, entry := range entries {
			if entry.IsDir() {
				names = append(names, entry.Name())
			}
		}
		// 有多个版本时用最新的那个（目录名倒序，flutter_windows_3.44.8 在 3.24 前面）
		sort.Sort(sort.Reverse(sort.StringSlice(names)))
		for _, name := range names {
			if found := flutterBinAt(filepath.Join(raw, name, "flutter")); found != "" {
				return found
			}
			if found := flutterBinAt(filepath.Join(raw, name)); found != "" {
				return found
			}
		}
	}
	return "flutter"
}

// flutterBinAt 在给定目录 / 文件上找 flutter 可执行文件。
func flutterBinAt(base string) string {
	if info, err := os.Stat(base); err == nil && !info.IsDir() {
		return base
	}
	candidates := []string{
		filepath.Join(base, "bin", "flutter.bat"),
		filepath.Join(base, "bin", "flutter.exe"),
		filepath.Join(base, "bin", "flutter"),
		filepath.Join(base, "flutter.bat"),
		filepath.Join(base, "flutter.exe"),
		filepath.Join(base, "flutter"),
		filepath.Join(base, "flutter", "bin", "flutter.bat"),
		filepath.Join(base, "flutter", "bin", "flutter"),
	}
	for _, path := range candidates {
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return path
		}
	}
	return ""
}

// Version 取 Flutter 版本号（`flutter --version` 里以 Flutter 开头的那一行）。
// 首次运行会顺手下载 Dart SDK / 引擎，输出前面可能混着 "Resolving dependencies..."
// 之类的提示，所以优先找带 "Flutter x.y.z" 的行。
func Version(r Runner, bin string) (string, error) {
	out, err := r.Run(bin, "--version")
	line := versionLine(out)
	if err != nil {
		if line != "" {
			return line, fmt.Errorf("flutter --version 执行失败：%w（%s）", err, line)
		}
		return "", fmt.Errorf("flutter --version 执行失败：%w", err)
	}
	return line, nil
}

var flutterVersionRe = regexp.MustCompile(`(?i)^flutter\s+\d`)

func versionLine(out string) string {
	fallback := ""
	for _, raw := range strings.Split(out, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		if fallback == "" {
			fallback = line
		}
		if flutterVersionRe.MatchString(line) || strings.Contains(line, " • channel ") {
			return line
		}
	}
	return fallback
}

var emulatorLine = regexp.MustCompile(`^([^•]+?)\s*•\s*([^•]+?)\s*•\s*([^•]*?)\s*•\s*([^•]+)$`)

// ParseEmulators 解析 `flutter emulators` 的表格输出。
// 只保留 platform=android 的真模拟器，跳过表头 / 提示 / INFO 行。
func ParseEmulators(output string) ([]Emulator, error) {
	list := make([]Emulator, 0)
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if strings.Contains(line, "available emulators:") ||
			strings.Contains(line, "To run an emulator") ||
			strings.Contains(line, "To create a new emulator") ||
			strings.Contains(line, "You can find more information") ||
			(strings.Contains(line, "INFO") && strings.Contains(line, "Storing crashdata")) {
			continue
		}
		if strings.Contains(line, "Id") && strings.Contains(line, "Name") &&
			strings.Contains(line, "Manufacturer") && strings.Contains(line, "Platform") {
			continue
		}
		m := emulatorLine.FindStringSubmatch(line)
		if len(m) < 5 {
			continue
		}
		emu := Emulator{
			ID:           strings.TrimSpace(m[1]),
			Name:         strings.TrimSpace(m[2]),
			Manufacturer: strings.TrimSpace(m[3]),
			Platform:     strings.TrimSpace(m[4]),
		}
		if strings.Contains(emu.ID, "INFO") || emu.ID == "" || emu.ID == "flutter_emulator" {
			continue
		}
		if !strings.EqualFold(emu.Platform, "android") {
			continue
		}
		list = append(list, emu)
	}
	return list, nil
}