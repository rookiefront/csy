# utils\csy_slice_util锛坧ackage csy_slice_util锛?
> 鏈枃浠剁敱 tool/gen_pkg_readmes.ps1 鑷姩鐢熸垚锛坓o doc 杈撳嚭锛夛紱瀵煎嚭 API 鍙樺寲鍚庨噸鏂拌繍琛岃鑴氭湰銆?> 鐢ㄦ硶鎬昏瑙佸寘鏂囨。涓庝笅鏂?API 鍒楄〃锛涙墜鍐欒ˉ鍏呰鐪嬫棤鈥滆嚜鍔ㄧ敓鎴愨€濇爣璁扮殑 README銆?
瀵煎叆锛歚import "github.com/front-ck996/csy/utils/csy_slice_util"`

## API 涓€瑙?
```
package csy_slice_util // import "github.com/front-ck996/csy/utils/csy_slice_util"

func SliceChunk[T any](s []T, size int) [][]T
func SliceInclude[T any](src []T, target T) bool
func SliceReverse[T any](slice []T) []T
func SliceUnique[T any](arr []T) (newArr []T)
```
