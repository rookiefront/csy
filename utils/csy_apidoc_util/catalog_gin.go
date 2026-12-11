package csy_apidoc_util

import (
	"sort"
	"strings"

	"github.com/gin-gonic/gin"
)

// GinOptions 从 gin 路由表自动生成接口清单时的选项。
//
// 手写清单（Catalog）适合对外提供、需要逐条写说明的接口；
// 面板 / 本机服务这种「自己的接口自己看」的场景，直接用路由表生成更省事，
// 不会出现文档和实现对不上的情况。
type GinOptions struct {
	// Prefixes 只收录这些前缀下的路由；为空表示全部。
	Prefixes []string
	// Tag 自定义分组名；为空时按「前缀后第一段」分组（/api/vbox/list → vbox），
	// 落在前缀根上的接口（/api/ip）归到「本机」。
	Tag func(path string) string
	// Public 返回 true 表示该接口不需要登录；默认全部需要登录。
	Public func(path string) bool
	// Skip 返回 true 表示不收录（例如静态页面、反代入口）。
	Skip func(path string) bool
	// Summary 自定义说明文字，默认留空。
	Summary func(method, path string) string
	// Desc 自定义接口描述（详情页「接口描述」），默认留空。
	Desc func(method, path string) string
}

// CatalogFromGin 遍历 gin 已注册的路由，生成接口清单。
//
// 因为是在请求时才取路由表，后面再注册的路由也能出现在文档里。
func CatalogFromGin(engine *gin.Engine, opts GinOptions) []Entry {
	if engine == nil {
		return nil
	}
	entries := make([]Entry, 0, 128)
	for _, route := range engine.Routes() {
		if route.Method == "" || route.Method == "OPTIONS" || route.Method == "HEAD" {
			continue
		}
		path := route.Path
		prefix := matchPrefix(path, opts.Prefixes)
		if prefix == "" && len(opts.Prefixes) > 0 {
			continue
		}
		if opts.Skip != nil && opts.Skip(path) {
			continue
		}
		tag := defaultTag(path, prefix)
		if opts.Tag != nil {
			tag = opts.Tag(path)
		}
		login := true
		if opts.Public != nil && opts.Public(path) {
			login = false
		}
		summary := ""
		if opts.Summary != nil {
			summary = opts.Summary(route.Method, path)
		}
		desc := ""
		if opts.Desc != nil {
			desc = opts.Desc(route.Method, path)
		}
		entries = append(entries, Entry{
			Method:      route.Method,
			Path:        path,
			Tag:         tag,
			Summary:     summary,
			Description: desc,
			Login:       login,
		})
	}
	// 路径 + 方法排序，文档每次打开顺序都稳定
	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].Path != entries[j].Path {
			return entries[i].Path < entries[j].Path
		}
		return entries[i].Method < entries[j].Method
	})
	return entries
}

// matchPrefix 返回命中的前缀；path 落在前缀边界上（/api 或 /api/...）才算命中。
func matchPrefix(path string, prefixes []string) string {
	if len(prefixes) == 0 {
		return ""
	}
	best := ""
	for _, p := range prefixes {
		p = "/" + strings.Trim(p, "/")
		if p == "/" {
			continue
		}
		if path != p && !strings.HasPrefix(path, p+"/") {
			continue
		}
		if len(p) > len(best) {
			best = p
		}
	}
	return best
}

// defaultTag 按前缀后第一段分组；只有一个路径段（/api/ip）或就在前缀上，
// 归到「本机」，免得每个根级接口各成一组。
func defaultTag(path, prefix string) string {
	rest := path
	if prefix != "" {
		rest = strings.TrimPrefix(path, prefix)
	}
	rest = strings.Trim(rest, "/")
	if rest == "" || !strings.Contains(rest, "/") {
		return "本机"
	}
	seg := strings.SplitN(rest, "/", 2)[0]
	if strings.HasPrefix(seg, ":") || strings.HasPrefix(seg, "*") {
		return "本机"
	}
	return seg
}
