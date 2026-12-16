package csy_android_util

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/front-ck996/csy/utils/csy_mdns_util"
)

// 无线调试「二维码配对」（Android 11+）：
//
//	面板生成二维码 → 设备扫码 → 设备自己起配对服务并广播 mDNS → 面板 adb pair 收尾。
//
// 二维码内容是 Android 侧约定的格式（Android Studio 用的也是这个）：
//
//	WIFI:T:ADB;S:<服务名>;P:<配对码>;;
//
// 设备扫到之后会把「服务名」当 mDNS 实例名，广播 _adb-tls-pairing._tcp，
// 所以面板这边靠 adb mdns services 认领自己发出去的那条，再走普通 adb pair；
// 配对成功后 adb 输出里带 guid，用它去找 _adb-tls-connect._tcp 的地址再 connect。

const (
	// QRServiceNamePrefix 服务名前缀（跟 Android Studio 一致）
	QRServiceNamePrefix = "ADBQR-"
	// QRServiceNameRandom 服务名里随机部分的长度
	QRServiceNameRandom = 8
	// QRPasswordLength 配对码长度（设备侧上限 63，10 位字母数字够用）
	QRPasswordLength = 10

	// ServicePairing 配对阶段广播的服务（扫码后才有）
	ServicePairing = "adb-tls-pairing"
	// ServiceConnect 连接阶段广播的服务（配对成功后才能连）
	ServiceConnect = "adb-tls-connect"

	// servicePairingDNS / serviceConnectDNS mDNS 里的完整服务类型
	servicePairingDNS = "_adb-tls-pairing._tcp"
	serviceConnectDNS = "_adb-tls-connect._tcp"
)

// QRPairing 一次二维码配对要用的材料
type QRPairing struct {
	ServiceName string `json:"serviceName"`
	Password    string `json:"password"`
	Payload     string `json:"payload"`
}

// NewQRPairing 生成一份全新的配对材料（服务名 + 配对码 + 二维码内容）。
func NewQRPairing() QRPairing {
	service := QRServiceNamePrefix + randomAlnum(QRServiceNameRandom)
	password := randomAlnum(QRPasswordLength)
	return QRPairing{
		ServiceName: service,
		Password:    password,
		Payload:     BuildQRPayload(service, password),
	}
}

// BuildQRPayload 拼 Android 认的二维码内容：WIFI:T:ADB;S:xxx;P:yyy;;
func BuildQRPayload(serviceName, password string) string {
	return "WIFI:T:ADB;S:" + strings.TrimSpace(serviceName) + ";P:" + strings.TrimSpace(password) + ";;"
}

// ParseQRPayload 从二维码内容里取回服务名和配对码（排错 / 测试用）。
func ParseQRPayload(payload string) (QRPairing, error) {
	payload = strings.TrimSpace(payload)
	if !strings.HasPrefix(payload, "WIFI:") || !strings.Contains(payload, "T:ADB") {
		return QRPairing{}, fmt.Errorf("不是 adb 二维码内容：%s", payload)
	}
	service, password := "", ""
	for _, field := range strings.Split(payload, ";") {
		field = strings.TrimSpace(field)
		switch {
		case strings.HasPrefix(field, "S:"):
			service = strings.TrimPrefix(field, "S:")
		case strings.HasPrefix(field, "P:"):
			password = strings.TrimPrefix(field, "P:")
		}
	}
	if service == "" || password == "" {
		return QRPairing{}, fmt.Errorf("二维码内容缺服务名或配对码：%s", payload)
	}
	return QRPairing{ServiceName: service, Password: password, Payload: payload}, nil
}

// MatchWirelessService 从 adb mdns services 的结果里认领某个名字的服务。
// kind 传 ServicePairing / ServiceConnect 限定服务类型，传空表示不限。
// adb 有时会把实例名打成 "ADBQR-xxxx._adb-tls-pairing._tcp."，这里只比实例名。
func MatchWirelessService(list []WirelessService, name, kind string) (WirelessService, bool) {
	name = strings.TrimSpace(name)
	if name == "" {
		return WirelessService{}, false
	}
	kind = strings.ToLower(strings.TrimSpace(kind))
	for _, svc := range list {
		if !strings.EqualFold(instanceName(svc.Name), name) {
			continue
		}
		if kind != "" && !strings.Contains(strings.ToLower(svc.Service), kind) {
			continue
		}
		return svc, true
	}
	return WirelessService{}, false
}

// DiscoverWireless 找局域网里可无线调试的服务：
//   - 先用 adb mdns services（macOS / 装了 Bonjour 的机器走系统发现）
//   - 再自己发一遍 mDNS 查询（Windows 没装 Bonjour 时 adb 那套是空的）
//
// kind 传 ServicePairing / ServiceConnect 限定类型，传空表示两类都要。
func (r Resolver) DiscoverWireless(kind string, wait time.Duration) ([]WirelessService, error) {
	list := make([]WirelessService, 0, 8)
	seen := make(map[string]bool)
	add := func(svc WirelessService) {
		if svc.Address == "" {
			return
		}
		key := svc.Name + "|" + svc.Address
		if seen[key] {
			return
		}
		seen[key] = true
		list = append(list, svc)
	}

	kindKey := strings.ToLower(strings.TrimSpace(kind))
	if r.Runner != nil {
		if adbList, _, err := r.WirelessServices(); err == nil {
			for _, svc := range adbList {
				if kindKey != "" && !strings.Contains(strings.ToLower(svc.Service), kindKey) {
					continue
				}
				add(svc)
			}
		}
	}
	// adb 已经认到要的那类服务，就不用再自己查一遍了
	if kindKey != "" && len(list) > 0 {
		sortWireless(list)
		return list, nil
	}

	services, err := csy_mdns_util.BrowseAll(wirelessDNSTypes(kindKey), wait)
	if err != nil && len(list) == 0 {
		return nil, err
	}
	for _, service := range services {
		add(WirelessService{Name: service.Name, Service: service.Type, Address: service.Address()})
	}
	sortWireless(list)
	return list, nil
}

// FindWirelessService 找名字（和类型）对得上的那条服务。
func (r Resolver) FindWirelessService(name, kind string, wait time.Duration) (WirelessService, bool, error) {
	list, err := r.DiscoverWireless(kind, wait)
	if err != nil {
		return WirelessService{}, false, err
	}
	svc, ok := MatchWirelessService(list, name, kind)
	return svc, ok, nil
}

// wirelessDNSTypes 把服务类型换成 mDNS 的完整类型。
func wirelessDNSTypes(kind string) []string {
	switch kind {
	case ServicePairing:
		return []string{servicePairingDNS}
	case ServiceConnect:
		return []string{serviceConnectDNS}
	default:
		return []string{servicePairingDNS, serviceConnectDNS}
	}
}

// sortWireless 按服务类型 + 名字排序，页面列表稳定一些。
func sortWireless(list []WirelessService) {
	sort.Slice(list, func(i, j int) bool {
		if list[i].Service != list[j].Service {
			return list[i].Service < list[j].Service
		}
		return list[i].Name < list[j].Name
	})
}

var pairGUIDPattern = regexp.MustCompile(`\[guid=([^\]\s]+)\]`)

// PairGUID 从 `adb pair` 成功输出里取 guid：
// Successfully paired to 192.168.1.7:37051 [guid=adb-1A2B3C4D5E6F-ABCDEF]
// 这个 guid 就是后面 _adb-tls-connect._tcp 的 mDNS 实例名。
func PairGUID(output string) string {
	match := pairGUIDPattern.FindStringSubmatch(output)
	if len(match) < 2 {
		return ""
	}
	return match[1]
}

// instanceName 取 mDNS 实例名（去掉 adb 可能带上的服务类型后缀）。
func instanceName(name string) string {
	name = strings.TrimSpace(name)
	name = strings.TrimSuffix(name, ".")
	if idx := strings.Index(name, "._"); idx > 0 {
		name = name[:idx]
	}
	return name
}

// randomAlnum 用 crypto/rand 取一段大小写字母 + 数字的随机串。
func randomAlnum(length int) string {
	const alphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	if length <= 0 {
		return ""
	}
	max := big.NewInt(int64(len(alphabet)))
	out := make([]byte, 0, length)
	for i := 0; i < length; i++ {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			// crypto/rand 出错极罕见，退回按位置取值保证还能用
			out = append(out, alphabet[i%len(alphabet)])
			continue
		}
		out = append(out, alphabet[n.Int64()])
	}
	return string(out)
}
