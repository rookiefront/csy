package csy_mdns_util

import (
	"net"
	"testing"
)

func TestPickAddr(t *testing.T) {
	_, lan, _ := net.ParseCIDR("192.168.188.0/24")
	_, vbox, _ := net.ParseCIDR("192.168.56.0/24")
	nets := []*net.IPNet{lan, vbox}

	// 同网段的优先，不管顺序
	if got := pickAddr([]string{"192.168.56.1", "192.168.188.77"}, []*net.IPNet{lan}); got != "192.168.188.77" {
		t.Fatalf("应该挑同网段：%s", got)
	}
	// 没有同网段的就随便取一个 IPv4，IPv6 排最后
	if got := pickAddr([]string{"fe80::1", "10.9.9.9"}, nets); got != "10.9.9.9" {
		t.Fatalf("应该优先 IPv4：%s", got)
	}
	if got := pickAddr([]string{"", "bogus"}, nil); got != "" {
		t.Fatalf("没有可用 IP 应该返回空：%q", got)
	}
}

func TestServiceAddress(t *testing.T) {
	svc := Service{Name: "ADBQR-ab12", Type: "_adb-tls-pairing._tcp", Port: 37051, Addrs: []string{"192.168.188.77"}}
	if got := svc.Address(); got != "192.168.188.77:37051" {
		t.Fatalf("地址不对：%s", got)
	}
	if got := (Service{Port: 0, Addrs: []string{"192.168.188.77"}}).Address(); got != "" {
		t.Fatalf("没端口应该返回空：%s", got)
	}
}

func TestNormalizeTypes(t *testing.T) {
	got := normalizeTypes([]string{" _adb-tls-pairing._tcp. ", "_adb-tls-pairing._tcp", "", "  "})
	if len(got) != 1 || got[0] != "_adb-tls-pairing._tcp" {
		t.Fatalf("归一化不对：%v", got)
	}
}
