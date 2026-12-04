package csy_android_util

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

type fakeRunner struct {
	lookPath map[string]string
	run      func(input, exe string, args ...string) (string, error)
	starts   []string
}

func (f *fakeRunner) Run(input, exe string, args ...string) (string, error) {
	if f.run != nil {
		return f.run(input, exe, args...)
	}
	return "", nil
}

func (f *fakeRunner) Start(exe string, args ...string) error {
	f.starts = append(f.starts, exe+" "+fmt.Sprint(args))
	return nil
}

func (f *fakeRunner) LookPath(name string) (string, error) {
	if p, ok := f.lookPath[name]; ok {
		return p, nil
	}
	return "", fmt.Errorf("not found: %s", name)
}

func TestParseAVDList(t *testing.T) {
	list := ParseAVDList("INFO    | Storing crashdata\nPixel_7_API_34\n\nNexus_5X\n")
	if len(list) != 2 || list[0].ID != "Pixel_7_API_34" || list[1].Name != "Nexus_5X" {
		t.Fatalf("解析不对：%+v", list)
	}
}

func TestBuildPresets(t *testing.T) {
	devices := []string{"pixel_9", "pixel_7", "Nexus 5X", "other_device"}
	images := []string{
		"system-images;android-33;google_apis;x86_64",
		"system-images;android-34;google_apis_playstore;x86_64",
		"system-images;android-30;default;x86",
	}
	presets := BuildPresets(devices, images)
	if len(presets) == 0 || len(presets) > 6 {
		t.Fatalf("预设数量不对：%d", len(presets))
	}
	found := false
	for _, p := range presets {
		if p.Device == "pixel_9" && p.Image == "system-images;android-34;google_apis_playstore;x86_64" {
			found = true
			if p.Label == "" || p.ID == "" {
				t.Fatalf("预设字段不完整：%+v", p)
			}
		}
	}
	if !found {
		t.Fatalf("应该包含 pixel_9 + Android 34 Play Store：%+v", presets)
	}
}

func TestResolveAvdmanagerPrefersCmdlineTools(t *testing.T) {
	root := t.TempDir()
	old := filepath.Join(root, "tools", "bin")
	latest := filepath.Join(root, "cmdline-tools", "latest", "bin")
	for _, d := range []string{old, latest} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	oldExe := filepath.Join(old, "avdmanager.bat")
	latestExe := filepath.Join(latest, "avdmanager.bat")
	for _, p := range []string{oldExe, latestExe} {
		if err := os.WriteFile(p, []byte("@echo off"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if got := ResolveAvdmanager(root); got != latestExe {
		t.Fatalf("应该优先 cmdline-tools/latest：%s", got)
	}
}

func TestListDevicesAndLaunch(t *testing.T) {
	r := &fakeRunner{
		lookPath: map[string]string{
			"emulator":   `C:\sdk\emulator\emulator.exe`,
			"avdmanager": `C:\sdk\cmdline-tools\latest\bin\avdmanager.bat`,
		},
		run: func(input, exe string, args ...string) (string, error) {
			switch {
			case len(args) >= 2 && args[0] == "list" && args[1] == "device":
				return "pixel_7\nWarning: x\npixel_7\n", nil
			case len(args) >= 1 && args[0] == "-list-avds":
				return "Pixel_7_API_34\n", nil
			}
			return "", nil
		},
	}
	res := Resolver{Runner: r, Env: func(key, fallback string) string { return fallback }}
	devices, avd, err := res.ListDevices()
	if err != nil {
		t.Fatal(err)
	}
	if avd == "" || len(devices) != 1 || devices[0] != "pixel_7" {
		t.Fatalf("设备列表不对：%v %v", devices, avd)
	}
	engine, _, err := res.Launch("Pixel_7_API_34")
	if err != nil || engine != "emulator" || len(r.starts) != 1 {
		t.Fatalf("启动不对：%s %v %v", engine, err, r.starts)
	}
	if _, _, err := res.Launch("NoSuchAVD"); err == nil {
		t.Fatal("不存在的 AVD 应该报错")
	}
}

func TestSanitizeAVDName(t *testing.T) {
	if got := SanitizeAVDName("Pixel 7 · API 34（Play Store）"); got != "Pixel_7___API_34_Play_Store" {
		t.Fatalf("清洗结果不对：%s", got)
	}
	if got := SanitizeAVDName("***"); got != "AVD" {
		t.Fatalf("全非法字符应回退 AVD：%s", got)
	}
}