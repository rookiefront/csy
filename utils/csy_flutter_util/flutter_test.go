package csy_flutter_util

import (
	"os"
	"path/filepath"
	"testing"
)

const sample = `
2 available emulators:

Id            • Name          • Manufacturer • Platform
Pixel_7_API_34 • Pixel 7       • Google       • android
Nexus_5X      • Nexus 5X      • Google       • android

To run an emulator, run 'flutter emulators --launch <emulator id>'.
`

func TestParseEmulators(t *testing.T) {
	list, err := ParseEmulators(sample)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("应该解析出 2 台：%+v", list)
	}
	if list[0].ID != "Pixel_7_API_34" || list[0].Platform != "android" {
		t.Fatalf("第一台解析不对：%+v", list[0])
	}
	if list[1].Name != "Nexus 5X" {
		t.Fatalf("第二台解析不对：%+v", list[1])
	}
}

// makeSDK 造一个假 SDK 目录，返回（SDK 根, flutter 可执行文件）。
func makeSDK(t *testing.T, root string) (string, string) {
	t.Helper()
	sdk := filepath.Join(root, "flutter")
	bin := filepath.Join(sdk, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(bin, "flutter.bat")
	if err := os.WriteFile(exe, []byte("@echo off\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return sdk, exe
}

func TestResolveBin(t *testing.T) {
	sdk, exe := makeSDK(t, t.TempDir())

	cases := []struct {
		name string
		in   string
	}{
		{"SDK 根目录", sdk},
		{"bin 目录", filepath.Join(sdk, "bin")},
		{"可执行文件", exe},
	}
	for _, item := range cases {
		if got := ResolveBin(item.in); got != exe {
			t.Fatalf("%s 解析不对：%s", item.name, got)
		}
	}

	// 版本化安装目录：<root>\flutter_windows_3.44.8-stable\flutter\bin\flutter.bat
	parent := t.TempDir()
	sdk2, exe2 := makeSDK(t, filepath.Join(parent, "flutter_windows_3.44.8-stable"))
	if got := ResolveBin(parent); got != exe2 {
		t.Fatalf("版本化目录解析不对：%s（期望 %s，SDK %s）", got, exe2, sdk2)
	}

	if got := ResolveBin(filepath.Join(t.TempDir(), "not-exists")); got != "flutter" {
		t.Fatalf("找不到时应该退回 PATH：%s", got)
	}
}

func TestBinPathPrefersEnv(t *testing.T) {
	_, exe := makeSDK(t, t.TempDir())
	lookup := func(key, fallback string) string { return filepath.Dir(filepath.Dir(exe)) }
	if got := BinPath(lookup); got != exe {
		t.Fatalf("应该用 FLUTTER_PATH 并解析成可执行文件：%s", got)
	}
	if got := BinPath(func(string, string) string { return "" }); got != "flutter" {
		t.Fatalf("没配置时应该退回 PATH：%s", got)
	}
}

func TestVersionLine(t *testing.T) {
	out := "Resolving dependencies...\nFlutter 3.44.8 • channel stable • https://github.com/flutter/flutter.git\nFramework • revision abc\n"
	if got := versionLine(out); got != "Flutter 3.44.8 • channel stable • https://github.com/flutter/flutter.git" {
		t.Fatalf("版本行取错了：%s", got)
	}
	if got := versionLine("  \n  only-one-line  \n"); got != "only-one-line" {
		t.Fatalf("兜底行取错了：%s", got)
	}
}