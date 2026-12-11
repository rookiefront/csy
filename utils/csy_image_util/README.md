# utils\csy_image_util锛坧ackage csy_image_util锛?
> 鏈枃浠剁敱 tool/gen_pkg_readmes.ps1 鑷姩鐢熸垚锛坓o doc 杈撳嚭锛夛紱瀵煎嚭 API 鍙樺寲鍚庨噸鏂拌繍琛岃鑴氭湰銆?> 鐢ㄦ硶鎬昏瑙佸寘鏂囨。涓庝笅鏂?API 鍒楄〃锛涙墜鍐欒ˉ鍏呰鐪嬫棤鈥滆嚜鍔ㄧ敓鎴愨€濇爣璁扮殑 README銆?
瀵煎叆锛歚import "github.com/front-ck996/csy/utils/csy_image_util"`

## API 涓€瑙?
```
package csy_image_util // import "github.com/front-ck996/csy/utils/csy_image_util"

func Base64RemoveFirstTag(base64Str string) string
func Base64toImage(base64Str string) (image.Image, error)
func ByteToBase64Str(buf []byte) (string, error)
func ImageToBase64(img image.Image, format string, quality int) (string, error)
func ImageToDataURI(img image.Image, format string, quality int) (string, error)
func LoadImageToRGBA(filePath string) (*image.RGBA, error)
func Resize(img *image.RGBA, width int) (resizedImg image.Image)
func ToBase64Str(img image.Image) (string, error)
```
