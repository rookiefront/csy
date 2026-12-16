package toolbox

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// 缓存 / 指纹：页面更新后浏览器必须能拿到新页面，且一眼能看出服务端跑的是哪一版。
func TestHandlerCacheAndBuild(t *testing.T) {
	h, err := Handler()
	if err != nil {
		t.Fatalf("Handler: %v", err)
	}

	// index.html：必须回源，并带上 build 指纹头
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("index status = %d", rec.Code)
	}
	build := rec.Header().Get("X-Toolbox-Build")
	if len(build) != 12 {
		t.Fatalf("X-Toolbox-Build = %q", build)
	}
	if got := rec.Header().Get("Cache-Control"); !strings.Contains(got, "no-cache") {
		t.Fatalf("index Cache-Control = %q", got)
	}

	// build.json：页面右上角读它
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/build.json", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("build.json status = %d", rec.Code)
	}
	var payload struct {
		Build string `json:"build"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("build.json 不是合法 JSON: %v (%s)", err, rec.Body.String())
	}
	if payload.Build != build {
		t.Fatalf("build.json = %q, header = %q", payload.Build, build)
	}

	// assets（文件名带 hash）：长期缓存
	sub, err := FS()
	if err != nil {
		t.Fatalf("FS: %v", err)
	}
	entries, err := fs.ReadDir(sub, "assets")
	if err != nil || len(entries) == 0 {
		t.Fatalf("读取 assets 失败: %v", err)
	}
	name := entries[0].Name()
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/assets/"+name, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("asset %s status = %d", name, rec.Code)
	}
	if got := rec.Header().Get("Cache-Control"); !strings.Contains(got, "immutable") {
		t.Fatalf("assets Cache-Control = %q", got)
	}
}
