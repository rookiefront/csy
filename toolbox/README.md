# toolbox锛坧ackage toolbox锛?
> 鏈枃浠剁敱 tool/gen_pkg_readmes.ps1 鑷姩鐢熸垚锛坓o doc 杈撳嚭锛夛紱瀵煎嚭 API 鍙樺寲鍚庨噸鏂拌繍琛岃鑴氭湰銆?> 鐢ㄦ硶鎬昏瑙佸寘鏂囨。涓庝笅鏂?API 鍒楄〃锛涙墜鍐欒ˉ鍏呰鐪嬫棤鈥滆嚜鍔ㄧ敓鎴愨€濇爣璁扮殑 README銆?
瀵煎叆锛歚import "github.com/front-ck996/csy/toolbox"`

## API 涓€瑙?
```
package toolbox // import "github.com/front-ck996/csy/toolbox"

Package toolbox 面板共用的小工具：Vue 构建产物（环境变量 / Java / Flutter / 安卓模拟器 /
代理管理）加上对应接口，整块挂到宿主的一个 gin.Group 上。

    csytoolbox.RegisterGroup(rEngine.Group("/csy/toolbox", apiAuth),
    	csytoolbox.WithStore(store.Get, store.Set, store.Delete))

页面在 {prefix}/，接口在 {prefix}/api/...（前端写相对地址）， panel 用 iframe 嵌页面即可；宿主不需要再自己写
/api/toolbox/* 的接口。

var ProxyModules = []struct{ ... }{ ... }
func FS() (fs.FS, error)
func Handler() (http.Handler, error)
func Register(engine *gin.Engine, prefix string, opts ...Option) error
func RegisterGroup(g *gin.RouterGroup, opts ...Option) error
type EnvVar struct{ ... }
type KV interface{ ... }
type Option func(*options)
    func WithStore(get func(key string) (value string, ok bool, err error), ...) Option
type ProxyProfile struct{ ... }
type SyncHost struct{ ... }
type SyncJob struct{ ... }
```
