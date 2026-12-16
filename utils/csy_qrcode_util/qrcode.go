// Package csy_qrcode_util 二维码小工具：把一段文本编码成二维码 PNG / data URI。
// 面板里直接 <img :src="dataUri"> 就能显示，前端不用再引二维码库；
// 调试时也能用 ASCII 在终端里看一眼。
package csy_qrcode_util

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image/png"
	"strings"

	qrcode "github.com/skip2/go-qrcode"
)

// DefaultSize 二维码图片默认边长（像素）
const DefaultSize = 320

// PNG 生成二维码 PNG 字节；size <= 0 用 DefaultSize。
// 纠错级别用 M（15% 冗余）：面板放大缩小、手机斜着扫都够用。
func PNG(text string, size int) ([]byte, error) {
	if text == "" {
		return nil, fmt.Errorf("二维码内容不能为空")
	}
	if size <= 0 {
		size = DefaultSize
	}
	return qrcode.Encode(text, qrcode.Medium, size)
}

// DataURI 生成 data:image/png;base64,... 形式的二维码，直接塞给 <img src>。
func DataURI(text string, size int) (string, error) {
	data, err := PNG(text, size)
	if err != nil {
		return "", err
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(data), nil
}

// ASCII 把二维码画成终端字符画（两行像素拼一行字符），排错 / 命令行用。
func ASCII(text string) (string, error) {
	if text == "" {
		return "", fmt.Errorf("二维码内容不能为空")
	}
	code, err := qrcode.New(text, qrcode.Medium)
	if err != nil {
		return "", err
	}
	return strings.TrimRight(code.ToSmallString(false), "\n"), nil
}

// ImageSize 读 PNG 的边长（测试 / 校验用；正常调用不需要）。
func ImageSize(data []byte) (width, height int, err error) {
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return 0, 0, err
	}
	bounds := img.Bounds()
	return bounds.Dx(), bounds.Dy(), nil
}
