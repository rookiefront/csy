package csy_apidoc_util

import (
	"embed"
	"io/fs"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// Knife4j 的静态页面（doc.html / index.html / webjars / img）直接嵌进来，
// 各项目不用再各自拷一份 frontend/static/knife4j。
//
//go:embed knife4j
var knife4jEmbed embed.FS

// Knife4jFS 返回嵌入的 Knife4j 静态资源根目录。
func Knife4jFS() (fs.FS, error) {
	return fs.Sub(knife4jEmbed, "knife4j")
}

// Knife4jDoc 返回 doc.html 的内容（给还有 /doc.html 老地址的项目用）。
func Knife4jDoc() ([]byte, error) {
	return knife4jEmbed.ReadFile("knife4j/doc.html")
}

// SwaggerConfig 生成 Knife4j / springdoc 的 swagger-config。
//
// openapiPath 是 OpenAPI JSON 的访问路径（如 /api/apidocs/ui/swagger.json），
// name 是界面上显示的服务名。
func SwaggerConfig(openapiPath, name string) gin.H {
	if name == "" {
		name = "api"
	}
	base := strings.TrimSuffix(openapiPath, "swagger.json")
	configURL := base + "v3/api-docs/swagger-config"
	return gin.H{
		"configUrl":         configURL,
		"oauth2RedirectUrl": "",
		"url":               openapiPath,
		"validatorUrl":      "",
		"urls": []gin.H{
			{"url": openapiPath, "name": name},
		},
	}
}

// MountKnife4j 把 Knife4j 页面挂到 g 上（prefix 例如 /api/apidocs/ui）。
// 不带斜杠的地址 301 到带斜杠：Knife4j 是用页面 pathname 推导配置地址的，
// 只有以 / 结尾时推导才正确（否则会把 /ui 这一层当文件名切掉）。
func MountKnife4j(g gin.IRoutes, prefix, name string, spec func() map[string]any) {
	prefix = "/" + strings.Trim(prefix, "/")
	h := Knife4jHandler(prefix, name, spec)
	g.GET(prefix, func(c *gin.Context) {
		// 用请求里的完整路径：prefix 只是挂载时的局部前缀（例如 /ui），
		// 外面还有组前缀（/api/apidocs），不能直接拼 prefix。
		to := c.Request.URL.Path + "/"
		if q := c.Request.URL.RawQuery; q != "" {
			to += "?" + q
		}
		c.Redirect(http.StatusMovedPermanently, to)
	})
	g.GET(prefix+"/*filepath", h)
}

// Knife4jHandler 一个挂在 <prefix>/*filepath 上的 gin handler：
//
//	<prefix>/                           → index.html（Knife4j 界面）
//	<prefix>/v3/api-docs/swagger-config → {"url": "<prefix>/swagger.json", ...}
//	<prefix>/swagger.json               → spec() 生成的 OpenAPI
//	其余                                 → 嵌入的静态资源（webjars / img）
//
// Knife4j 在 springdoc 模式下按「页面目录 + /v3/api-docs/swagger-config」取配置，
// 所以页面和 swagger.json 放在同一个前缀下就不用碰全局路由。
func Knife4jHandler(prefix string, name string, spec func() map[string]any) gin.HandlerFunc {
	prefix = "/" + strings.Trim(prefix, "/")
	sub, err := Knife4jFS()
	if err != nil {
		return func(c *gin.Context) { c.String(http.StatusInternalServerError, "读取 Knife4j 资源失败: %v", err) }
	}
	fileServer := http.FileServer(http.FS(sub))

	return func(c *gin.Context) {
		// Knife4j 在前端拼地址时会出现 "ui//v3/api-docs/swagger-config" 这种双斜杠
		// （它把「以 / 结尾的 pathname」整体当目录再拼一层），这里统一折叠掉。
		rel := c.Param("filepath")
		for strings.Contains(rel, "//") {
			rel = strings.ReplaceAll(rel, "//", "/")
		}
		rel = strings.Trim(rel, "/")
		switch rel {
		case "v3/api-docs/swagger-config":
			// 用相对地址：页面在 <prefix>/ 下，浏览器按页面目录解析，
			// 不管外面挂了几层前缀（/api/apidocs/ui、/docs/ui ...）都不会错
			c.JSON(http.StatusOK, SwaggerConfig("swagger.json", name))
			return
		case "swagger.json":
			c.JSON(http.StatusOK, spec())
			return
		}

		p := strings.TrimSpace(rel)
		if p == "" {
			// 目录请求：让 FileServer 直接返回 index.html（它自己不会再 301）
			req := c.Request.Clone(c.Request.Context())
			req.URL.Path = "/"
			fileServer.ServeHTTP(c.Writer, req)
			return
		}
		p = strings.TrimPrefix(strings.ReplaceAll(p, "\\", "/"), "/")
		if p == "" || strings.Contains(p, "..") {
			c.String(http.StatusNotFound, "not found")
			return
		}
		if info, statErr := fs.Stat(sub, p); statErr != nil || info.IsDir() {
			c.String(http.StatusNotFound, "not found: %s", p)
			return
		}

		// 复用 FileServer 处理 Content-Type / Range / 缓存头
		req := c.Request.Clone(c.Request.Context())
		req.URL.Path = "/" + p
		fileServer.ServeHTTP(c.Writer, req)
	}
}
