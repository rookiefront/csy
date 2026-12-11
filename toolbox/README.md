# toolbox锛坧ackage toolbox锛?
> 鏈枃浠剁敱 tool/gen_pkg_readmes.ps1 鑷姩鐢熸垚锛坓o doc 杈撳嚭锛夛紱瀵煎嚭 API 鍙樺寲鍚庨噸鏂拌繍琛岃鑴氭湰銆?> 鐢ㄦ硶鎬昏瑙佸寘鏂囨。涓庝笅鏂?API 鍒楄〃锛涙墜鍐欒ˉ鍏呰鐪嬫棤鈥滆嚜鍔ㄧ敓鎴愨€濇爣璁扮殑 README銆?
瀵煎叆锛歚import "github.com/front-ck996/csy/toolbox"`

## API 涓€瑙?
```
package toolbox // import "github.com/front-ck996/csy/toolbox"

Package toolbox 面板共用的小工具页面：Vue 构建产物（环境变量 / Java / Flutter / 安卓模拟器 /
代理管理），go:embed 进二进制后由面板挂一个静态前缀，页面用 iframe 嵌入。

后端接口仍由宿主项目提供（约定路径 /api/toolbox/*）， 这样前端只维护这一份，后端逻辑在各项目的 toolbox 包里调用 csy 的
csy_*_util。

func FS() (fs.FS, error)
func Handler() (http.Handler, error)
func Register(engine *gin.Engine, prefix string) error
func RegisterGroup(g *gin.RouterGroup) error
```
