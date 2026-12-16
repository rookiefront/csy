# utils\csy_mdns_util锛坧ackage csy_mdns_util锛?
> 鏈枃浠剁敱 tool/gen_pkg_readmes.ps1 鑷姩鐢熸垚锛坓o doc 杈撳嚭锛夛紱瀵煎嚭 API 鍙樺寲鍚庨噸鏂拌繍琛岃鑴氭湰銆?> 鐢ㄦ硶鎬昏瑙佸寘鏂囨。涓庝笅鏂?API 鍒楄〃锛涙墜鍐欒ˉ鍏呰鐪嬫棤鈥滆嚜鍔ㄧ敓鎴愨€濇爣璁扮殑 README銆?
瀵煎叆锛歚import "github.com/front-ck996/csy/utils/csy_mdns_util"`

## API 涓€瑙?
```
package csy_mdns_util // import "github.com/front-ck996/csy/utils/csy_mdns_util"

Package csy_mdns_util 局域网服务发现（mDNS / DNS-SD）： 自己收发多播包，不依赖系统 Bonjour。

典型场景：Android 无线调试的 _adb-tls-pairing._tcp / _adb-tls-connect._tcp。 Windows 上没装
Bonjour 时 adb mdns 直接报 "mdns daemon unavailable"， 用这个包照样能发现手机开的服务。

const DefaultWait = 2 * time.Second
type Service struct{ ... }
    func Browse(serviceType string, wait time.Duration) ([]Service, error)
    func BrowseAll(serviceTypes []string, wait time.Duration) ([]Service, error)
```
