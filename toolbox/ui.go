// Package toolbox 面板共用的小工具：Vue 构建产物（环境变量 / Java / Flutter /
// 安卓模拟器 / 代理管理）加上对应接口，整块挂到宿主的一个 gin.Group 上。
//
//	csytoolbox.RegisterGroup(rEngine.Group("/csy/toolbox", apiAuth),
//		csytoolbox.WithStore(store.Get, store.Set, store.Delete))
//
// 页面在 {prefix}/，接口在 {prefix}/api/...（前端写相对地址），
// panel 用 iframe 嵌页面即可；宿主不需要再自己写 /api/toolbox/* 的接口。
package toolbox

import (
	"crypto/sha1"
	"embed"
	"encoding/hex"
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
//
// 缓存策略（这样 csy 发了新版页面，面板重启后刷新一下就能看到，不会被旧缓存卡住）：
//   - index.html：no-cache，每次都要回源
//   - assets/*：文件名带 hash，长期缓存
//   - 响应头 X-Toolbox-Build：index.html 的指纹，用来核对服务端跑的是哪一版页面
func Handler() (http.Handler, error) {
	sub, err := FS()
	if err != nil {
		return nil, err
	}
	fileServer := http.FileServer(http.FS(sub))
	build := buildStamp(sub)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if build != "" {
			w.Header().Set("X-Toolbox-Build", build)
		}
		// 页面右上角用它显示「build xxxxxxxx」：没有这个文件的旧页面显示不出来。
		if r.URL.Path == "/build.json" {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.Header().Set("Cache-Control", "no-cache, must-revalidate")
			_, _ = w.Write([]byte(`{"build":"` + build + `"}`))
			return
		}
		switch {
		case r.URL.Path == "/" || strings.HasSuffix(r.URL.Path, ".html"):
			w.Header().Set("Cache-Control", "no-cache, must-revalidate")
		case strings.Contains(r.URL.Path, "/assets/"):
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		default:
			w.Header().Set("Cache-Control", "no-cache")
		}
		fileServer.ServeHTTP(w, r)
	}), nil
}

// buildStamp 页面产物的指纹（index.html 的 sha1 前 12 位）。
func buildStamp(sub fs.FS) string {
	data, err := fs.ReadFile(sub, "index.html")
	if err != nil {
		return ""
	}
	sum := sha1.Sum(data)
	return hex.EncodeToString(sum[:])[:12]
}

// Option 挂载工具箱时用的选项。
type Option func(*options)

type options struct {
	store KV
}

// WithStore 接上宿主的键值存储（环境变量 / 代理配置等）。
//
// 三个函数直接传宿主存储包的 Get / Set / Delete 即可，例如面板：
//
//	csytoolbox.RegisterGroup(rEngine.Group("/csy/toolbox", apiAuth),
//		csytoolbox.WithStore(store.Get, store.Set, store.Delete))
//
// 不传就用进程内存（重启丢数据），键名沿用 toolbox.*，老数据能直接读出来。
func WithStore(get func(key string) (value string, ok bool, err error), set func(key, value string) error, del func(key string) error) Option {
	return func(o *options) {
		o.store = storeKV{get: get, set: set, del: del}
	}
}

// Register 同 RegisterGroup，只是用 engine + prefix 的写法。
func Register(engine *gin.Engine, prefix string, opts ...Option) error {
	return RegisterGroup(engine.Group(strings.TrimSuffix(prefix, "/")), opts...)
}

// RegisterGroup 把整个工具箱挂到调用方给的 group 上（页面 + 全部接口）：
//
//	GET  {prefix}/              页面（index.html，无缓存）
//	GET  {prefix}/build.json    页面指纹（右上角显示 build 用）
//	GET  {prefix}/assets/*      页面静态资源（文件名带 hash，长期缓存）
//	*    {prefix}/api/...       工具箱接口（环境变量 / Java / Flutter / 安卓 / 代理）
//
// group 上的中间件（登录校验等）对页面和接口都生效，宿主不用再单独注册接口：
//
//	csytoolbox.RegisterGroup(rEngine.Group("/csy/toolbox", apiAuth),
//		csytoolbox.WithStore(store.Get, store.Set, store.Delete))
func RegisterGroup(g *gin.RouterGroup, opts ...Option) error {
	o := options{}
	for _, opt := range opts {
		opt(&o)
	}
	if o.store != nil {
		kv = o.store
	}
	if err := mountPage(g); err != nil {
		return err
	}
	mountAPI(g)
	return nil
}

// mountPage 挂页面：只注册明确存在的路径，不用 /*filepath，
// 免得和 {prefix}/api/... 在 gin 路由树里打架。
func mountPage(g *gin.RouterGroup) error {
	sub, err := FS()
	if err != nil {
		return err
	}
	index, err := fs.ReadFile(sub, "index.html")
	if err != nil {
		return err
	}
	build := buildStamp(sub)
	files := http.FileServer(http.FS(sub))

	// 页面入口不缓存：服务端换了新产物，刷新一下就是新页面
	g.GET("/", func(c *gin.Context) {
		c.Header("Cache-Control", "no-cache, must-revalidate")
		if build != "" {
			c.Header("X-Toolbox-Build", build)
		}
		c.Data(http.StatusOK, "text/html; charset=utf-8", index)
	})

	// 页面右上角读它显示「build xxxxxxxx」
	g.GET("/build.json", func(c *gin.Context) {
		c.Header("Cache-Control", "no-cache, must-revalidate")
		c.JSON(http.StatusOK, gin.H{"build": build})
	})

	// dist 根目录下的零散文件（favicon 之类）逐个注册
	entries, err := fs.ReadDir(sub, ".")
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() || entry.Name() == "index.html" {
			continue
		}
		name := entry.Name()
		g.GET("/"+name, func(c *gin.Context) {
			c.Header("Cache-Control", "no-cache")
			c.Request.URL.Path = "/" + name
			files.ServeHTTP(c.Writer, c.Request)
		})
	}

	// assets：文件名自带 hash，直接长期缓存
	g.GET("/assets/*filepath", func(c *gin.Context) {
		c.Header("Cache-Control", "public, max-age=31536000, immutable")
		c.Request.URL.Path = "/assets" + c.Param("filepath")
		files.ServeHTTP(c.Writer, c.Request)
	})
	return nil
}
