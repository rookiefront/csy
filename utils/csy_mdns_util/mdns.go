// Package csy_mdns_util 局域网服务发现（mDNS / DNS-SD）：
// 自己收发多播包，不依赖系统 Bonjour。
//
// 典型场景：Android 无线调试的 _adb-tls-pairing._tcp / _adb-tls-connect._tcp。
// Windows 上没装 Bonjour 时 adb mdns 直接报 "mdns daemon unavailable"，
// 用这个包照样能发现手机开的服务。
package csy_mdns_util

import (
	"context"
	"fmt"
	"net"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/grandcat/zeroconf"
)

// DefaultWait 默认收集时长
const DefaultWait = 2 * time.Second

// Service 发现到的一个服务实例
type Service struct {
	Name  string   `json:"name"`  // 实例名，例如 ADBQR-ab12CD34
	Type  string   `json:"type"`  // 服务类型，例如 _adb-tls-pairing._tcp
	Host  string   `json:"host"`  // 目标主机名，例如 Pixel-7.local.
	Port  int      `json:"port"`  // 端口
	Addrs []string `json:"addrs"` // 解析到的 IP（可能多个网卡 / IPv4 + IPv6）
}

// Address 挑一个最可能连得上的「IP:端口」：跟本机同网段的 IPv4 优先。
// 没有可用 IP 或端口时返回空串。
func (s Service) Address() string {
	if s.Port <= 0 {
		return ""
	}
	ip := pickAddr(s.Addrs, localNets())
	if ip == "" {
		return ""
	}
	return net.JoinHostPort(ip, strconv.Itoa(s.Port))
}

// Browse 在 wait 内收集局域网里 serviceType（"_adb-tls-pairing._tcp" 这种）的服务实例。
// wait <= 0 用 DefaultWait；返回的列表按名字排好序、按「名字 + 地址」去过重。
func Browse(serviceType string, wait time.Duration) ([]Service, error) {
	list, err := BrowseAll([]string{serviceType}, wait)
	return list, err
}

// BrowseAll 同时看多类服务（各类并行，总耗时约等于 wait）。
func BrowseAll(serviceTypes []string, wait time.Duration) ([]Service, error) {
	types := normalizeTypes(serviceTypes)
	if len(types) == 0 {
		return nil, fmt.Errorf("服务类型不能为空")
	}
	if wait <= 0 {
		wait = DefaultWait
	}

	type result struct {
		services []Service
		err      error
	}
	results := make(chan result, len(types))
	for _, serviceType := range types {
		go func(serviceType string) {
			services, err := browseOne(serviceType, wait)
			results <- result{services: services, err: err}
		}(serviceType)
	}

	out := make([]Service, 0, 8)
	errs := make([]string, 0, len(types))
	seen := make(map[string]bool)
	for i := 0; i < len(types); i++ {
		res := <-results
		if res.err != nil {
			errs = append(errs, res.err.Error())
			continue
		}
		for _, service := range res.services {
			key := service.Name + "|" + service.Type
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, service)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	if len(out) == 0 && len(errs) > 0 {
		return nil, fmt.Errorf("mDNS 查询失败：%s", strings.Join(errs, "；"))
	}
	return out, nil
}

// browseOne 看一类服务（每次新建 resolver：zeroconf 退出时会关掉底下的 socket）。
func browseOne(serviceType string, wait time.Duration) ([]Service, error) {
	resolver, err := zeroconf.NewResolver(nil)
	if err != nil {
		return nil, err
	}
	entries := make(chan *zeroconf.ServiceEntry, 64)
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	if err := resolver.Browse(ctx, serviceType, "local.", entries); err != nil {
		return nil, err
	}
	out := make([]Service, 0, 4)
	for entry := range entries {
		service := Service{
			Name: entry.Instance,
			Type: trimDot(entry.Service),
			Host: entry.HostName,
			Port: entry.Port,
		}
		for _, ip := range entry.AddrIPv4 {
			service.Addrs = append(service.Addrs, ip.String())
		}
		for _, ip := range entry.AddrIPv6 {
			service.Addrs = append(service.Addrs, ip.String())
		}
		out = append(out, service)
	}
	return out, nil
}

// pickAddr 同网段 IPv4 优先 → 任意 IPv4 → 任意地址。
func pickAddr(addrs []string, nets []*net.IPNet) string {
	ips := make([]net.IP, 0, len(addrs))
	for _, addr := range addrs {
		if ip := net.ParseIP(strings.TrimSpace(addr)); ip != nil {
			ips = append(ips, ip)
		}
	}
	for _, ip := range ips {
		if ip.To4() == nil {
			continue
		}
		for _, network := range nets {
			if network.Contains(ip) {
				return ip.String()
			}
		}
	}
	for _, ip := range ips {
		if ip.To4() != nil {
			return ip.String()
		}
	}
	if len(ips) > 0 {
		return ips[0].String()
	}
	return ""
}

// localNets 本机所有网卡的网段（挑同网段地址用）。
func localNets() []*net.IPNet {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	nets := make([]*net.IPNet, 0, 8)
	for _, iface := range ifaces {
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			if network, ok := addr.(*net.IPNet); ok {
				nets = append(nets, network)
			}
		}
	}
	return nets
}

// normalizeTypes 去掉空值、首尾空格和结尾的点，并去重。
func normalizeTypes(serviceTypes []string) []string {
	out := make([]string, 0, len(serviceTypes))
	seen := make(map[string]bool)
	for _, serviceType := range serviceTypes {
		serviceType = trimDot(strings.TrimSpace(serviceType))
		if serviceType == "" || seen[serviceType] {
			continue
		}
		seen[serviceType] = true
		out = append(out, serviceType)
	}
	return out
}

func trimDot(s string) string {
	return strings.TrimSuffix(s, ".")
}
