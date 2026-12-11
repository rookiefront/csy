package csy_apidoc_util

import (
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestCatalogFromGin(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	h := func(c *gin.Context) {}
	engine.GET("/api/vbox/list", h)
	engine.POST("/api/vbox/start", h)
	engine.GET("/api/ip", h)
	engine.GET("/api/apidocs/list", h)
	engine.GET("/api/apidocs/ui/*filepath", h)
	engine.GET("/csy/toolbox/flutter/status", h)
	engine.GET("/view/index.html", h)

	entries := CatalogFromGin(engine, GinOptions{
		Prefixes: []string{"/api", "/csy/toolbox"},
		Skip: func(path string) bool {
			return strings.Contains(path, "/*filepath")
		},
		Public: func(path string) bool {
			return path == "/api/ip"
		},
	})

	byPath := make(map[string]Entry, len(entries))
	for _, e := range entries {
		byPath[e.Method+" "+e.Path] = e
	}

	for _, key := range []string{
		"GET /api/vbox/list",
		"POST /api/vbox/start",
		"GET /api/ip",
		"GET /api/apidocs/list",
		"GET /csy/toolbox/flutter/status",
	} {
		if _, ok := byPath[key]; !ok {
			t.Fatalf("缺少接口 %s：%+v", key, entries)
		}
	}
	for _, key := range []string{"GET /view/index.html", "GET /api/apidocs/ui/*filepath"} {
		if _, ok := byPath[key]; ok {
			t.Fatalf("不该收录 %s", key)
		}
	}

	if got := byPath["GET /api/vbox/list"].Tag; got != "vbox" {
		t.Fatalf("/api/vbox/list 分组应为 vbox，实际 %s", got)
	}
	if got := byPath["GET /api/ip"].Tag; got != "本机" {
		t.Fatalf("/api/ip 分组应为本机，实际 %s", got)
	}
	if got := byPath["GET /csy/toolbox/flutter/status"].Tag; got != "flutter" {
		t.Fatalf("/csy/toolbox/flutter/status 分组应为 flutter，实际 %s", got)
	}
	if byPath["GET /api/ip"].Login {
		t.Fatalf("/api/ip 应为公开接口")
	}
	if !byPath["GET /api/vbox/list"].Login {
		t.Fatalf("/api/vbox/list 应需要登录")
	}

	// 排序稳定：按路径升序
	for i := 1; i < len(entries); i++ {
		if entries[i-1].Path > entries[i].Path {
			t.Fatalf("清单未按路径排序：%s 在 %s 前", entries[i-1].Path, entries[i].Path)
		}
	}

	// 自定义 Tag / Summary
	custom := CatalogFromGin(engine, GinOptions{
		Prefixes: []string{"/api"},
		Tag:      func(path string) string { return "全部" },
		Summary:  func(method, path string) string { return method + " " + path },
	})
	if len(custom) == 0 {
		t.Fatalf("自定义选项下清单为空")
	}
	for _, e := range custom {
		if e.Tag != "全部" || e.Summary != e.Method+" "+e.Path {
			t.Fatalf("自定义 Tag/Summary 未生效：%+v", e)
		}
	}
}

func TestGroupedEntries(t *testing.T) {
	entries := []Entry{
		{Method: "GET", Path: "/a", Tag: "beta"},
		{Method: "GET", Path: "/b", Tag: "alpha"},
		{Method: "GET", Path: "/c", Tag: "beta"},
	}
	groups, total := GroupedEntries(entries, nil)
	if total != 3 || len(groups) != 2 {
		t.Fatalf("分组结果不对：total=%d groups=%+v", total, groups)
	}
	if groups[0].Name != "beta" || len(groups[0].Items) != 2 || groups[1].Name != "alpha" {
		t.Fatalf("未按出现顺序分组：%+v", groups)
	}

	groups, _ = GroupedEntries(entries, []string{"alpha", "beta"})
	if groups[0].Name != "alpha" || groups[1].Name != "beta" {
		t.Fatalf("指定顺序无效：%+v", groups)
	}
}
