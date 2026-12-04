package csy_flutter_util

import "testing"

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

func TestBinPathPrefersEnv(t *testing.T) {
	if got := BinPath(func(key, fallback string) string { return `D:\flutter\bin\flutter.bat` }); got != `D:\flutter\bin\flutter.bat` {
		t.Fatalf("应该用 FLUTTER_PATH：%s", got)
	}
	if got := BinPath(func(string, string) string { return "" }); got != "flutter" {
		t.Fatalf("没配置时应该退回 PATH：%s", got)
	}
}