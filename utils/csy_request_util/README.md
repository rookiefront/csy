# utils\csy_request_util锛坧ackage csy_request_util锛?
> 鏈枃浠剁敱 tool/gen_pkg_readmes.ps1 鑷姩鐢熸垚锛坓o doc 杈撳嚭锛夛紱瀵煎嚭 API 鍙樺寲鍚庨噸鏂拌繍琛岃鑴氭湰銆?> 鐢ㄦ硶鎬昏瑙佸寘鏂囨。涓庝笅鏂?API 鍒楄〃锛涙墜鍐欒ˉ鍏呰鐪嬫棤鈥滆嚜鍔ㄧ敓鎴愨€濇爣璁扮殑 README銆?
瀵煎叆锛歚import "github.com/front-ck996/csy/utils/csy_request_util"`

## API 涓€瑙?
```
package csy_request_util // import "github.com/front-ck996/csy/utils/csy_request_util"

func NewRequest() *resty.Client
func SendFormData(url string, data map[string]string) (*resty.Response, error)
func SendJsonData(url string, data any) (*resty.Response, error)
```
