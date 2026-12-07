package csy_android_util

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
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
	if len(presets) != len(androidVersions) {
		t.Fatalf("每个 Android 版本都应该有一个预设：%d", len(presets))
	}
	byAPI := make(map[string]Preset, len(presets))
	for _, p := range presets {
		if p.Label == "" || p.ID == "" || p.Name == "" || p.Device == "" || p.Image == "" {
			t.Fatalf("预设字段不完整：%+v", p)
		}
		byAPI[ImageAPINumber(p.Image)] = p
	}
	for _, v := range androidVersions {
		p, ok := byAPI[fmt.Sprint(v.API)]
		if !ok {
			t.Fatalf("缺少 Android %d 的预设：%+v", v.API, presets)
		}
		if !strings.Contains(p.Label, v.Name) {
			t.Fatalf("预设标签应该带版本名：%+v", p)
		}
		if want := "_" + SanitizeAVDName(v.Name); !strings.HasSuffix(p.Name, want) {
			t.Fatalf("AVD 名称应该以安卓版本结尾（要 %s）：%+v", want, p)
		}
	}
	// 已装镜像优先复用
	if p := byAPI["34"]; p.Device != "pixel_9" || p.Image != "system-images;android-34;google_apis_playstore;x86_64" {
		t.Fatalf("API 34 预设不对：%+v", p)
	}
	// 没装的版本也要有预设，默认 google_apis
	if p := byAPI["36"]; p.Image != "system-images;android-36;google_apis;x86_64" {
		t.Fatalf("API 36 应该默认 google_apis：%+v", p)
	}
	// 没有已装镜像时也能按版本生成预设
	if got := BuildPresets(devices, nil); len(got) != len(androidVersions) {
		t.Fatalf("没有镜像也应该生成全部版本预设：%d", len(got))
	}
}

func TestProxyArgsWithAuth(t *testing.T) {
	res := Resolver{Env: func(key, fallback string) string {
		if key == "HTTPS_PROXY" {
			return "http://u:p%40ss@127.0.0.1:7890"
		}
		return fallback
	}}
	got := strings.Join(res.proxyArgs(), " ")
	want := "--proxy=http --proxy_host=127.0.0.1 --proxy_port=7890 --proxy_user=u --proxy_pass=p@ss"
	if got != want {
		t.Fatalf("sdkmanager 代理参数不对：\n%s\n%s", got, want)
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
