# utils\csy_qrcode_util锛坧ackage csy_qrcode_util锛?
> 鏈枃浠剁敱 tool/gen_pkg_readmes.ps1 鑷姩鐢熸垚锛坓o doc 杈撳嚭锛夛紱瀵煎嚭 API 鍙樺寲鍚庨噸鏂拌繍琛岃鑴氭湰銆?> 鐢ㄦ硶鎬昏瑙佸寘鏂囨。涓庝笅鏂?API 鍒楄〃锛涙墜鍐欒ˉ鍏呰鐪嬫棤鈥滆嚜鍔ㄧ敓鎴愨€濇爣璁扮殑 README銆?
瀵煎叆锛歚import "github.com/front-ck996/csy/utils/csy_qrcode_util"`

## API 涓€瑙?
```
package csy_qrcode_util // import "github.com/front-ck996/csy/utils/csy_qrcode_util"

Package csy_qrcode_util 二维码小工具：把一段文本编码成二维码 PNG / data URI。 面板里直接 <img
:src="dataUri"> 就能显示，前端不用再引二维码库； 调试时也能用 ASCII 在终端里看一眼。

const DefaultSize = 320
func ASCII(text string) (string, error)
func DataURI(text string, size int) (string, error)
func ImageSize(data []byte) (width, height int, err error)
func PNG(text string, size int) ([]byte, error)
```
