package csy_android_util

import "testing"

const devicesOut = `List of devices attached
emulator-5554          device product:sdk_gphone64_x86_64 model:sdk_gphone64_x86_64 device:emu64xa transport_id:1
192.168.1.7:42077      device product:panther model:Pixel_7 device:panther transport_id:2
192.168.1.9:5555       offline
`

func TestParseADBDevices(t *testing.T) {
	list := ParseADBDevices(devicesOut)
	if len(list) != 3 {
		t.Fatalf("应该解析出 3 台：%+v", list)
	}
	if list[0].Serial != "emulator-5554" || list[0].Wireless || list[0].Model != "sdk_gphone64_x86_64" {
		t.Fatalf("第一台不对：%+v", list[0])
	}
	if !list[1].Wireless || list[1].Serial != "192.168.1.7:42077" || list[1].Device != "panther" {
		t.Fatalf("无线设备解析不对：%+v", list[1])
	}
	if list[2].State != "offline" {
		t.Fatalf("状态不对：%+v", list[2])
	}
}

const mdnsOut = `List of discovered mdns services
adb-1A2B3C	_adb-tls-connect._tcp	192.168.1.7:37051
adb-4D5E6F	_adb-tls-connect._tcp	192.168.1.9:39121
`

func TestParseMDNSServices(t *testing.T) {
	list := ParseMDNSServices(mdnsOut)
	if len(list) != 2 || list[0].Address != "192.168.1.7:37051" || list[1].Name != "adb-4D5E6F" {
		t.Fatalf("mdns 解析不对：%+v", list)
	}
}

func TestWirelessPairConnectFlow(t *testing.T) {
	var calls []string
	r := &fakeRunner{
		lookPath: map[string]string{"adb": `C:\sdk\platform-tools\adb.exe`},
		run: func(input, exe string, args ...string) (string, error) {
			calls = append(calls, exe+" "+joinArgs(args))
			switch args[0] {
			case "devices":
				return devicesOut, nil
			case "mdns":
				return mdnsOut, nil
			case "pair":
				return "Successfully paired", nil
			case "connect":
				return "connected to " + args[1], nil
			case "disconnect":
				return "disconnected", nil
			}
			return "", nil
		},
	}
	res := Resolver{Runner: r, Env: func(string, string) string { return "" }}

	devices, adb, err := res.ListADBDevices()
	if err != nil || len(devices) != 3 || adb == "" {
		t.Fatalf("设备列表失败：%v %v", err, adb)
	}
	services, _, err := res.WirelessServices()
	if err != nil || len(services) != 2 {
		t.Fatalf("mdns 失败：%v", err)
	}
	if _, err := res.PairWireless("192.168.1.7:37051", "123456"); err != nil {
		t.Fatalf("pair 失败：%v", err)
	}
	if _, err := res.ConnectWireless("192.168.1.7:42077"); err != nil {
		t.Fatalf("connect 失败：%v", err)
	}
	if _, err := res.DisconnectWireless("192.168.1.7:42077"); err != nil {
		t.Fatalf("disconnect 失败：%v", err)
	}
	if _, err := res.PairWireless("", "123456"); err == nil {
		t.Fatal("空地址应该报错")
	}
	if len(calls) != 5 {
		t.Fatalf("调用次数不对：%v", calls)
	}
}

func joinArgs(args []string) string {
	out := ""
	for _, a := range args {
		out += a + " "
	}
	return out
}
