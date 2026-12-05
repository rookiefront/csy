package csy_jdk_util

import (
	"fmt"
	"strings"
)

// Download 一条可选的 JDK 下载项（页面上的「品牌 + 版本」）
type Download struct {
	Brand   string `json:"brand"`   // temurin / microsoft
	Version string `json:"version"` // 8 / 11 / 17 / 21 / 25
	Label   string `json:"label"`
	URL     string `json:"url"`
}

// Catalog 常用 JDK 品牌 × 版本的下载地址（按品牌 + 版本现拼，不依赖任何第三方 API）。
// osName: windows / linux / mac；arch: amd64 / arm64（内部映射成 x64 / aarch64）。
func Catalog(osName, arch string) []Download {
	osName = strings.ToLower(strings.TrimSpace(osName))
	arch = strings.ToLower(strings.TrimSpace(arch))
	switch arch {
	case "amd64", "x86_64", "x64":
		arch = "x64"
	case "arm64", "aarch64":
		arch = "aarch64"
	}

	out := make([]Download, 0, 12)
	// Adoptium Temurin（API 会重定向到实际压缩包）
	for _, v := range []string{"8", "11", "17", "21", "25"} {
		out = append(out, Download{
			Brand:   "temurin",
			Version: v,
			Label:   fmt.Sprintf("Temurin %s%s", v, ltsTag(v)),
			URL: fmt.Sprintf(
				"https://api.adoptium.net/v3/binary/latest/%s/ga/%s/%s/jdk/hotspot/normal/eclipse",
				v, osName, arch,
			),
		})
	}
	// Microsoft OpenJDK（只有 Windows 的稳定直链）
	if osName == "windows" {
		for _, v := range []string{"11", "17", "21", "25"} {
			out = append(out, Download{
				Brand:   "microsoft",
				Version: v,
				Label:   fmt.Sprintf("Microsoft OpenJDK %s%s", v, ltsTag(v)),
				URL: fmt.Sprintf(
					"https://aka.ms/download-jdk/microsoft-jdk-%s-windows-%s.zip",
					v, arch,
				),
			})
		}
	}
	return out
}

// FindDownload 按品牌 + 版本取一条；找不到返回 nil。
func FindDownload(list []Download, brand, version string) (Download, bool) {
	brand = strings.ToLower(strings.TrimSpace(brand))
	version = strings.TrimSpace(version)
	for _, item := range list {
		if item.Brand == brand && item.Version == version {
			return item, true
		}
	}
	return Download{}, false
}

func ltsTag(version string) string {
	switch version {
	case "8", "11", "17", "21", "25":
		return "（LTS）"
	}
	return ""
}