// Package toolbox 面板共用的小工具页面：Vue 构建产物（环境变量 / Java / Flutter /
// 安卓模拟器 / 代理管理），go:embed 进二进制后由面板挂一个静态前缀，页面用 iframe 嵌入。
//
// 后端接口仍由宿主项目提供（约定路径 /api/toolbox/*），
// 这样前端只维护这一份，后端逻辑在各项目的 toolbox 包里调用 csy 的 csy_*_util。
package toolbox

import (
	"embed"
	"io/fs"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

//go:embed ui/dist
var uiFS embed.FS

// FS 返回页面文件系统（ui/dist）。
func FS() (fs.FS, error) {
	return fs.Sub(uiFS, "ui/dist")
}

// Handler 返回静态文件处理器；挂到哪个前缀下都能用（产物里是相对路径）。
func Handler() (http.Handler, error) {
	sub, err := FS()
	if err != nil {
		return nil, err
	}
	return http.FileServer(http.FS(sub)), nil
}

// Register 把页面挂到 engine 的 prefix 下（例如 "/csy/devenv"）。
func Register(engine *gin.Engine, prefix string) error {
	h, err := Handler()
	if err != nil {
		return err
	}
	prefix = strings.TrimSuffix(prefix, "/")
	strip := http.StripPrefix(prefix, h)
	// 只注册通配：gin 里 "/prefix/" 和 "/prefix/*filepath" 会冲突，通配本身能匹配到 "/prefix/"。
	engine.GET(prefix+"/*filepath", gin.WrapH(strip))
	return nil
}

// RegisterGroup 挂在调用方给的 group 上（可以顺带带认证中间件）。
// 例如：csydevenv.RegisterGroup(rEngine.Group("/csy/devenv", apiAuth))
func RegisterGroup(g *gin.RouterGroup) error {
	h, err := Handler()
	if err != nil {
		return err
	}
	prefix := strings.TrimSuffix(g.BasePath(), "/")
	strip := http.StripPrefix(prefix, h)
	g.GET("/*filepath", gin.WrapH(strip))
	return nil
}