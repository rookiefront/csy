# utils\csy_flutter_util锛坧ackage csy_flutter_util锛?
> 鏈枃浠剁敱 tool/gen_pkg_readmes.ps1 鑷姩鐢熸垚锛坓o doc 杈撳嚭锛夛紱瀵煎嚭 API 鍙樺寲鍚庨噸鏂拌繍琛岃鑴氭湰銆?> 鐢ㄦ硶鎬昏瑙佸寘鏂囨。涓庝笅鏂?API 鍒楄〃锛涙墜鍐欒ˉ鍏呰鐪嬫棤鈥滆嚜鍔ㄧ敓鎴愨€濇爣璁扮殑 README銆?
瀵煎叆锛歚import "github.com/front-ck996/csy/utils/csy_flutter_util"`

## API 涓€瑙?
```
package csy_flutter_util // import "github.com/front-ck996/csy/utils/csy_flutter_util"

Package csy_flutter_util Flutter 环境相关的小工具：

  - 定位 flutter（先看环境变量 FLUTTER_PATH，再退回 PATH）
  - 跑 flutter --version 拿版本
  - 解析 `flutter emulators` 的输出（表格里 ID / Name / Manufacturer / Platform）

不负责下载安装 Flutter SDK，也不依赖 gin / 数据库； 执行命令用调用方传进来的 Runner（方便注入超时、GBK 解码、环境变量）。

func BinPath(lookup EnvLookup) string
func Version(r Runner, bin string) (string, error)
type Emulator struct{ ... }
    func ParseEmulators(output string) ([]Emulator, error)
type EnvLookup func(key, fallback string) string
type Runner interface{ ... }
```
