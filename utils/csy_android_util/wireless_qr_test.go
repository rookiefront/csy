package csy_android_util

import (
	"strings"
	"testing"
)

// 真实的 adb mdns services 里，扫码后设备会用自己的服务名播 pairing 服务，
// 配对成功后再播 connect 服务（名字就是 adb pair 输出里的 guid）。
const qrMdnsOut = `List of discovered mdns services
ADBQR-Ab3dE9xZ	_adb-tls-pairing._tcp	192.168.1.7:37051
adb-1A2B3C4D5E6F-Ab3dE9xZ	_adb-tls-connect._tcp	192.168.1.7:42077
`

func TestNewQRPairing(t *testing.T) {
	qr := NewQRPairing()
	if !strings.HasPrefix(qr.ServiceName, QRServiceNamePrefix) {
		t.Fatalf("服务名前缀不对：%+v", qr)
	}
	if len(qr.ServiceName) != len(QRServiceNamePrefix)+QRServiceNameRandom {
		t.Fatalf("服务名长度不对：%+v", qr)
	}
	if len(qr.Password) != QRPasswordLength {
		t.Fatalf("配对码长度不对：%+v", qr)
	}
	if qr.Payload != "WIFI:T:ADB;S:"+qr.ServiceName+";P:"+qr.Password+";;" {
		t.Fatalf("二维码内容不对：%s", qr.Payload)
	}
	if other := NewQRPairing(); other.Payload == qr.Payload {
		t.Fatal("两次生成的材料不该一样")
	}
}

func TestParseQRPayload(t *testing.T) {
	qr, err := ParseQRPayload("WIFI:T:ADB;S:ADBQR-ab12CD34;P:abcdEF1234;;")
	if err != nil {
		t.Fatalf("解析失败：%v", err)
	}
	if qr.ServiceName != "ADBQR-ab12CD34" || qr.Password != "abcdEF1234" {
		t.Fatalf("解析结果不对：%+v", qr)
	}
	if rebuilt := BuildQRPayload(qr.ServiceName, qr.Password); rebuilt != qr.Payload {
		t.Fatalf("来回拼不一致：%s != %s", rebuilt, qr.Payload)
	}

	for _, bad := range []string{"", "hello", "WIFI:T:ADB;S:only;", "WIFI:T:ADB;P:only;"} {
		if _, err := ParseQRPayload(bad); err == nil {
			t.Fatalf("应该报错：%q", bad)
		}
	}
}

func TestMatchWirelessService(t *testing.T) {
	list := ParseMDNSServices(qrMdnsOut)
	if len(list) != 2 {
		t.Fatalf("mdns 解析不对：%+v", list)
	}

	svc, ok := MatchWirelessService(list, "ADBQR-Ab3dE9xZ", ServicePairing)
	if !ok || svc.Address != "192.168.1.7:37051" {
		t.Fatalf("没认领到 pairing 服务：%+v %v", svc, ok)
	}
	// 大小写不一致也要认（设备侧回显的大小写不一定跟二维码一致）
	if _, ok := MatchWirelessService(list, "adbqr-ab3de9xz", ServicePairing); !ok {
		t.Fatal("大小写不同应该也能认领")
	}
	// 类型不符不能认错
	if _, ok := MatchWirelessService(list, "ADBQR-Ab3dE9xZ", ServiceConnect); ok {
		t.Fatal("pairing 服务不该被当成 connect 服务")
	}
	if _, ok := MatchWirelessService(list, "ADBQR-other", ""); ok {
		t.Fatal("名字不符不该认领")
	}

	// guid 那台 connect 服务
	svc, ok = MatchWirelessService(list, "adb-1A2B3C4D5E6F-Ab3dE9xZ", ServiceConnect)
	if !ok || svc.Address != "192.168.1.7:42077" {
		t.Fatalf("没认领到 connect 服务：%+v %v", svc, ok)
	}

	// adb 偶尔把实例名连服务类型一起打出来
	withSuffix := []WirelessService{{Name: "ADBQR-Ab3dE9xZ._adb-tls-pairing._tcp.", Service: "_adb-tls-pairing._tcp.", Address: "192.168.1.7:37051"}}
	if _, ok := MatchWirelessService(withSuffix, "ADBQR-Ab3dE9xZ", ServicePairing); !ok {
		t.Fatal("带服务类型后缀的实例名应该也能认领")
	}
}

func TestPairGUID(t *testing.T) {
	out := "Successfully paired to 192.168.1.7:37051 [guid=adb-1A2B3C4D5E6F-Ab3dE9xZ]"
	if guid := PairGUID(out); guid != "adb-1A2B3C4D5E6F-Ab3dE9xZ" {
		t.Fatalf("guid 取错了：%q", guid)
	}
	if guid := PairGUID("Successfully paired to 192.168.1.7:37051"); guid != "" {
		t.Fatalf("没有 guid 应该返回空：%q", guid)
	}
}

func TestFindWirelessService(t *testing.T) {
	r := Resolver{
		Runner: &fakeRunner{
			lookPath: map[string]string{"adb": `C:\sdk\platform-tools\adb.exe`},
			run: func(input, exe string, args ...string) (string, error) {
				return qrMdnsOut, nil
			},
		},
		Env: func(string, string) string { return "" },
	}
	svc, ok, err := r.FindWirelessService("ADBQR-Ab3dE9xZ", ServicePairing, 0)
	if err != nil || !ok || svc.Address != "192.168.1.7:37051" {
		t.Fatalf("查找失败：%v %v %+v", err, ok, svc)
	}
	if _, ok, err := r.FindWirelessService("ADBQR-none", ServicePairing, 0); err != nil || ok {
		t.Fatalf("不该找到：%v %v", err, ok)
	}
}
