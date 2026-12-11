# 0_extend\deepcopy锛坧ackage deepcopy锛?
> 鏈枃浠剁敱 tool/gen_pkg_readmes.ps1 鑷姩鐢熸垚锛坓o doc 杈撳嚭锛夛紱瀵煎嚭 API 鍙樺寲鍚庨噸鏂拌繍琛岃鑴氭湰銆?> 鐢ㄦ硶鎬昏瑙佸寘鏂囨。涓庝笅鏂?API 鍒楄〃锛涙墜鍐欒ˉ鍏呰鐪嬫棤鈥滆嚜鍔ㄧ敓鎴愨€濇爣璁扮殑 README銆?
瀵煎叆锛歚import "github.com/front-ck996/csy/0_extend/deepcopy"`

## API 涓€瑙?
```
package deepcopy // import "github.com/front-ck996/csy/0_extend/deepcopy"

https://github.com/mohae/deepcopy/blob/master/deepcopy.go deepcopy makes deep
copies of things. A standard copy will copy the pointers: deep copy copies the
values pointed to. Unexported field values are not copied.

Copyright (c)2014-2016, Joel Scoble (github.com/mohae), all rights reserved.
License: MIT, for more details check the included LICENSE file.

func Copy(src interface{}) interface{}
func Iface(iface interface{}) interface{}
type Interface interface{ ... }
```
