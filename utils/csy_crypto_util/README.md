# utils\csy_crypto_util锛坧ackage csy_crypto_util锛?
> 鏈枃浠剁敱 tool/gen_pkg_readmes.ps1 鑷姩鐢熸垚锛坓o doc 杈撳嚭锛夛紱瀵煎嚭 API 鍙樺寲鍚庨噸鏂拌繍琛岃鑴氭湰銆?> 鐢ㄦ硶鎬昏瑙佸寘鏂囨。涓庝笅鏂?API 鍒楄〃锛涙墜鍐欒ˉ鍏呰鐪嬫棤鈥滆嚜鍔ㄧ敓鎴愨€濇爣璁扮殑 README銆?
瀵煎叆锛歚import "github.com/front-ck996/csy/utils/csy_crypto_util"`

## API 涓€瑙?
```
package csy_crypto_util // import "github.com/front-ck996/csy/utils/csy_crypto_util"

func DecryptAES_CBC(base64Str, publicKey, privateKey string) ([]byte, error)
func EncryptAES_CBC(data []byte, publicKey, privateKey string) (string, error)
func Md5(s string) string
```
