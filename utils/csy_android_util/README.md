# utils\csy_android_util锛坧ackage csy_android_util锛?
> 鏈枃浠剁敱 tool/gen_pkg_readmes.ps1 鑷姩鐢熸垚锛坓o doc 杈撳嚭锛夛紱瀵煎嚭 API 鍙樺寲鍚庨噸鏂拌繍琛岃鑴氭湰銆?> 鐢ㄦ硶鎬昏瑙佸寘鏂囨。涓庝笅鏂?API 鍒楄〃锛涙墜鍐欒ˉ鍏呰鐪嬫棤鈥滆嚜鍔ㄧ敓鎴愨€濇爣璁扮殑 README銆?
瀵煎叆锛歚import "github.com/front-ck996/csy/utils/csy_android_util"`

## API 涓€瑙?
```
package csy_android_util // import "github.com/front-ck996/csy/utils/csy_android_util"

Package csy_android_util Android SDK / 模拟器（AVD）相关的小工具：

  - 定位 emulator / avdmanager / SDK 根目录（ANDROID_SDK_ROOT / ANDROID_HOME / PATH）
  - 列出已装的 AVD、设备定义、系统镜像
  - 启动 / 停止 AVD，创建 / 删除 AVD
  - 生成「设备 × 镜像」的创建预设
  - 无线调试：配对码 / 二维码配对、mDNS 发现配对与连接服务

只依赖调用方注入的 Runner（执行命令用）和 Env（取环境变量）， 不依赖 gin / 数据库，Flutter 那套在 csy_flutter_util
里，两边互不引用。

const QRServiceNamePrefix = "ADBQR-" ...
func BuildQRPayload(serviceName, password string) string
func Contains(list []string, want string) bool
func DefaultABI() string
func ImageAPINumber(image string) string
func ImageTagLabel(image string) string
func PairGUID(output string) string
func PrettyDevice(id string) string
func ResolveAvdmanager(root string) string
func SanitizeAVDName(name string) string
func SystemImage(api int, tag, abi string) string
func ValidAVDName(name string) bool
func VersionName(api int) string
type AndroidVersion struct{ ... }
    func Versions() []AndroidVersion
type Device struct{ ... }
    func ParseADBDevices(output string) []Device
type Emulator struct{ ... }
    func ParseAVDList(output string) []Emulator
type Env func(key, fallback string) string
type Preset struct{ ... }
    func BuildPresets(devices, images []string) []Preset
type QRPairing struct{ ... }
    func NewQRPairing() QRPairing
    func ParseQRPayload(payload string) (QRPairing, error)
type Resolver struct{ ... }
type Runner interface{ ... }
type WirelessService struct{ ... }
    func MatchWirelessService(list []WirelessService, name, kind string) (WirelessService, bool)
    func ParseMDNSServices(output string) []WirelessService
```
