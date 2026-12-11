# common_handle\cmd锛坧ackage cmd锛?
> 鏈枃浠剁敱 tool/gen_pkg_readmes.ps1 鑷姩鐢熸垚锛坓o doc 杈撳嚭锛夛紱瀵煎嚭 API 鍙樺寲鍚庨噸鏂拌繍琛岃鑴氭湰銆?> 鐢ㄦ硶鎬昏瑙佸寘鏂囨。涓庝笅鏂?API 鍒楄〃锛涙墜鍐欒ˉ鍏呰鐪嬫棤鈥滆嚜鍔ㄧ敓鎴愨€濇爣璁扮殑 README銆?
瀵煎叆锛歚import "github.com/front-ck996/csy/common_handle/cmd"`

## API 涓€瑙?
```
package cmd // import "github.com/front-ck996/csy/common_handle/cmd"

func ScanLinesOrCR(data []byte, atEOF bool) (advance int, token []byte, err error)
type Cmd struct{ ... }
    func NewCMD() Cmd
```
