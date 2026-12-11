# utils\csy_api_proxy锛坧ackage csy_api_proxy锛?
> 鏈枃浠剁敱 tool/gen_pkg_readmes.ps1 鑷姩鐢熸垚锛坓o doc 杈撳嚭锛夛紱瀵煎嚭 API 鍙樺寲鍚庨噸鏂拌繍琛岃鑴氭湰銆?> 鐢ㄦ硶鎬昏瑙佸寘鏂囨。涓庝笅鏂?API 鍒楄〃锛涙墜鍐欒ˉ鍏呰鐪嬫棤鈥滆嚜鍔ㄧ敓鎴愨€濇爣璁扮殑 README銆?
瀵煎叆锛歚import "github.com/front-ck996/csy/utils/csy_api_proxy"`

## API 涓€瑙?
```
package csy_api_proxy // import "github.com/front-ck996/csy/utils/csy_api_proxy"

Package csy_api_proxy 可复用的「接口代理」小模块：按路径前缀把请求反代到后端服务，
带响应缓存、Mock、故障兜底，并把管理接口一起注册到调用方传进来的 gin.RouterGroup。

典型用法（接口前缀由调用方决定）：

    m := csy_api_proxy.New(csy_api_proxy.Options{Store: myStore})
    engine.Use(m.Handler())        // 命中前缀的请求走代理，其余继续往下走
    m.RApi(engine.Group("/tools")) // 注册 /tools/api-proxy/... 管理接口

存储只要求实现 Store（规则 / Mock 的增删查）；不传就用内存存储， 调用方可以用 SQLite / bbolt / 文件随便实现，方便各项目复用。

type Manager struct{ ... }
    func New(opts Options) *Manager
type MemoryStore struct{ ... }
    func NewMemoryStore() *MemoryStore
type Mock struct{ ... }
type Options struct{ ... }
type Rule struct{ ... }
type Store interface{ ... }
```
