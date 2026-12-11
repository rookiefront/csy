# utils\csy_ip_util锛坧ackage csy_ip_util锛?
> 鏈枃浠剁敱 tool/gen_pkg_readmes.ps1 鑷姩鐢熸垚锛坓o doc 杈撳嚭锛夛紱瀵煎嚭 API 鍙樺寲鍚庨噸鏂拌繍琛岃鑴氭湰銆?> 鐢ㄦ硶鎬昏瑙佸寘鏂囨。涓庝笅鏂?API 鍒楄〃锛涙墜鍐欒ˉ鍏呰鐪嬫棤鈥滆嚜鍔ㄧ敓鎴愨€濇爣璁扮殑 README銆?
瀵煎叆锛歚import "github.com/front-ck996/csy/utils/csy_ip_util"`

## API 涓€瑙?
```
package csy_ip_util // import "github.com/front-ck996/csy/utils/csy_ip_util"

func GetFirstIPv4() (string, error)
func GetIPByInterface(interfaceName string) (string, error)
func GetLocalIPList() (map[string]string, error)
func GetLocalIPv4List() ([]string, error)
func GetLocalIPv6List() ([]string, error)
func GetPublicIP() (string, error)
func GetPublicIPWithTimeout(timeout time.Duration) (string, error)
func IsPrivateIP(ip string) bool
type IPInfo struct{ ... }
    func GetAllLocalIPs() ([]IPInfo, error)
```
