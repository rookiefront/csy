# utils\csy_sysproxy_util锛坧ackage csy_sysproxy_util锛?
> 鏈枃浠剁敱 tool/gen_pkg_readmes.ps1 鑷姩鐢熸垚锛坓o doc 杈撳嚭锛夛紱瀵煎嚭 API 鍙樺寲鍚庨噸鏂拌繍琛岃鑴氭湰銆?> 鐢ㄦ硶鎬昏瑙佸寘鏂囨。涓庝笅鏂?API 鍒楄〃锛涙墜鍐欒ˉ鍏呰鐪嬫棤鈥滆嚜鍔ㄧ敓鎴愨€濇爣璁扮殑 README銆?
瀵煎叆锛歚import "github.com/front-ck996/csy/utils/csy_sysproxy_util"`

## API 涓€瑙?
```
package csy_sysproxy_util // import "github.com/front-ck996/csy/utils/csy_sysproxy_util"

Package csy_sysproxy_util 把代理设成「全局」：

  - Windows系统代理（Internet 选项，写进每个已登录用户的
    HKU\<SID>\Software\Microsoft\Windows\CurrentVersion\Internet Settings）
  - 系统级环境变量（HKLM\SYSTEM\CurrentControlSet\Control\Session Manager\Environment 的
    HTTP_PROXY / HTTPS_PROXY / NO_PROXY）
  - 改完广播 WM_SETTINGCHANGE，让新的进程/页面读到

需要在 SYSTEM / 管理员下执行（面板服务就是 SYSTEM）。非 Windows 返回不支持。

func Apply(cfg Config) error
func Clear() error
type Config struct{ ... }
type Status struct{ ... }
    func Current() (Status, error)
```
