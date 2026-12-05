package csy_jdk_util

import "testing"

func TestCatalogTemurin(t *testing.T) {
	list := Catalog("windows", "amd64")
	found := false
	for _, item := range list {
		if item.Brand == "temurin" && item.Version == "21" {
			found = true
			if item.URL != "https://api.adoptium.net/v3/binary/latest/21/ga/windows/x64/jdk/hotspot/normal/eclipse" {
				t.Fatalf("Temurin URL 不对：%s", item.URL)
			}
		}
	}
	if !found {
		t.Fatal("没有 Temurin 21")
	}
}

func TestCatalogMicrosoftOnlyWindows(t *testing.T) {
	if _, ok := FindDownload(Catalog("windows", "amd64"), "microsoft", "21"); !ok {
		t.Fatal("Windows 应该有 Microsoft 21")
	}
	if _, ok := FindDownload(Catalog("linux", "amd64"), "microsoft", "21"); ok {
		t.Fatal("Linux 不该有 Microsoft 选项")
	}
}

func TestCatalogArch(t *testing.T) {
	list := Catalog("windows", "arm64")
	item, ok := FindDownload(list, "temurin", "17")
	if !ok || item.URL == "" || !contains(item.URL, "aarch64") {
		t.Fatalf("arm64 映射不对：%+v", item)
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(sub) == 0 || indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}