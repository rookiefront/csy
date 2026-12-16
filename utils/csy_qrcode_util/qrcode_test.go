package csy_qrcode_util

import (
	"strings"
	"testing"
)

const sample = "WIFI:T:ADB;S:ADBQR-ab12CD34;P:abcdEF1234;;"

func TestPNG(t *testing.T) {
	data, err := PNG(sample, 256)
	if err != nil {
		t.Fatalf("生成失败：%v", err)
	}
	w, h, err := ImageSize(data)
	if err != nil {
		t.Fatalf("png 解不开：%v", err)
	}
	if w != 256 || h != 256 {
		t.Fatalf("尺寸不对：%dx%d", w, h)
	}

	if data, err := PNG(sample, 0); err != nil || len(data) == 0 {
		t.Fatalf("默认尺寸生成失败：%v", err)
	}
	if _, err := PNG("", 128); err == nil {
		t.Fatal("空内容应该报错")
	}
}

func TestDataURI(t *testing.T) {
	uri, err := DataURI(sample, 120)
	if err != nil {
		t.Fatalf("生成失败：%v", err)
	}
	if !strings.HasPrefix(uri, "data:image/png;base64,") || len(uri) < 200 {
		t.Fatalf("data URI 不对：%s", uri[:min(len(uri), 40)])
	}
}

func TestASCII(t *testing.T) {
	out, err := ASCII(sample)
	if err != nil {
		t.Fatalf("生成失败：%v", err)
	}
	if !strings.Contains(out, "█") && !strings.Contains(out, "▀") {
		t.Fatalf("字符画不对：%q", out)
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
