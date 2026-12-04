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
	"regexp"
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
func BinPath(lookup EnvLookup) string {
	if lookup != nil {
		if v := strings.TrimSpace(lookup("FLUTTER_PATH", "")); v != "" {
			return v
		}
	}
	return "flutter"
}

// Version 取 Flutter 版本号（`flutter --version` 的第一行）。
func Version(r Runner, bin string) (string, error) {
	out, err := r.Run(bin, "--version")
	line := strings.TrimSpace(firstNonEmptyLine(out))
	if err != nil {
		if line != "" {
			return line, fmt.Errorf("flutter --version 执行失败：%w（%s）", err, line)
		}
		return "", fmt.Errorf("flutter --version 执行失败：%w", err)
	}
	return line, nil
}

func firstNonEmptyLine(out string) string {
	for _, line := range strings.Split(out, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			return line
		}
	}
	return ""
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