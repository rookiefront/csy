# utils\csy_assert_util锛坧ackage csy_assert_util锛?
> 鏈枃浠剁敱 tool/gen_pkg_readmes.ps1 鑷姩鐢熸垚锛坓o doc 杈撳嚭锛夛紱瀵煎嚭 API 鍙樺寲鍚庨噸鏂拌繍琛岃鑴氭湰銆?> 鐢ㄦ硶鎬昏瑙佸寘鏂囨。涓庝笅鏂?API 鍒楄〃锛涙墜鍐欒ˉ鍏呰鐪嬫棤鈥滆嚜鍔ㄧ敓鎴愨€濇爣璁扮殑 README銆?
瀵煎叆锛歚import "github.com/front-ck996/csy/utils/csy_assert_util"`

## API 涓€瑙?
```
package csy_assert_util // import "github.com/front-ck996/csy/utils/csy_assert_util"

func Empty(obj interface{}) bool
func Equal(expected, actual interface{}) bool
func False(condition bool) bool
func HasError(err error) bool
func Implements(interfaceType interface{}, obj interface{}) bool
func IsError(v interface{}) bool
func Len(obj interface{}, length int) bool
func Nil(obj interface{}) bool
func NoError(err error) bool
func NotEmpty(obj interface{}) bool
func NotEqual(expected, actual interface{}) bool
func NotNil(obj interface{}) bool
func NotZero(obj interface{}) bool
func Panics(fn func()) (panicked bool)
func True(condition bool) bool
func Type(expected, actual interface{}) bool
func Zero(obj interface{}) bool
```
