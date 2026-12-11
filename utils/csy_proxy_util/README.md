# utils\csy_proxy_util锛坧ackage csy_proxy_util锛?
> 鏈枃浠剁敱 tool/gen_pkg_readmes.ps1 鑷姩鐢熸垚锛坓o doc 杈撳嚭锛夛紱瀵煎嚭 API 鍙樺寲鍚庨噸鏂拌繍琛岃鑴氭湰銆?> 鐢ㄦ硶鎬昏瑙佸寘鏂囨。涓庝笅鏂?API 鍒楄〃锛涙墜鍐欒ˉ鍏呰鐪嬫棤鈥滆嚜鍔ㄧ敓鎴愨€濇爣璁扮殑 README銆?
瀵煎叆锛歚import "github.com/front-ck996/csy/utils/csy_proxy_util"`

## API 涓€瑙?
```
package csy_proxy_util // import "github.com/front-ck996/csy/utils/csy_proxy_util"

Package csy_proxy_util 命令行「全局代理」配置：

  - HTTP_PROXY / HTTPS_PROXY / NO_PROXY（大小写两套都写，Windows / Linux 通用）
  - 校验代理地址、去空格、拼子进程环境

存哪、什么时候注入由项目决定（这里只管配置本身）。

const EnvHTTPProxy = "HTTP_PROXY" ...
type Config struct{ ... }
    func Parse(raw string) (Config, error)
```
