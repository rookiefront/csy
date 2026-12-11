package csy_apidoc_util

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestKnife4jHandler(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	MountKnife4j(engine, "/api/apidocs/ui", "test-api", func() map[string]any {
		return BuildOpenAPI(OpenAPIOptions{Title: "test-api"}, Catalog())
	})

	get := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec
	}

	rec := get("/api/apidocs/ui/")
	if rec.Code != http.StatusOK {
		t.Fatalf("index 状态码 %d，Location=%s", rec.Code, rec.Header().Get("Location"))
	}
	if !strings.Contains(rec.Body.String(), "webjars/js/app.") {
		t.Fatalf("index.html 内容不对：%s", rec.Body.String()[:120])
	}

	rec = get("/api/apidocs/ui/v3/api-docs/swagger-config")
	if rec.Code != http.StatusOK {
		t.Fatalf("swagger-config 状态码 %d", rec.Code)
	}
	var cfg struct {
		URL string `json:"url"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &cfg); err != nil {
		t.Fatalf("swagger-config 不是 JSON：%v", err)
	}
	if cfg.URL != "swagger.json" {
		t.Fatalf("swagger-config url 不对：%s", cfg.URL)
	}

	rec = get("/api/apidocs/ui/swagger.json")
	var spec map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &spec); err != nil {
		t.Fatalf("swagger.json 不是 JSON：%v", err)
	}
	if spec["openapi"] != "3.0.3" {
		t.Fatalf("swagger.json openapi 不对：%v", spec["openapi"])
	}

	rec = get("/api/apidocs/ui/not-exists.js")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("不存在的资源应该 404，实际 %d", rec.Code)
	}
}

// Knife4j 的实际行为：页面地址以 / 结尾时，它会把整段 pathname 当目录再拼
// "/v3/api-docs/swagger-config"，请求变成 "ui//v3/api-docs/..."；不带 / 的页面地址
// 又会把 /ui 这层切掉。两种都得能正常打开。
func TestKnife4jTrailingSlashQuirks(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	// 故意挂在带前缀的组上（和真实用法一样：/api/apidocs + /ui），
	// 检查 301 用的是完整路径而不是局部前缀。
	MountKnife4j(engine.Group("/api").Group("/apidocs"), "/ui", "test-api", func() map[string]any {
		return BuildOpenAPI(OpenAPIOptions{Title: "test-api"}, Catalog())
	})

	get := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec
	}

	rec := get("/api/apidocs/ui//v3/api-docs/swagger-config")
	if rec.Code != http.StatusOK {
		t.Fatalf("双斜杠 swagger-config 状态码 %d：%s", rec.Code, strings.TrimSpace(rec.Body.String()))
	}
	if !strings.Contains(rec.Body.String(), "v3/api-docs/swagger-config") || !strings.Contains(rec.Body.String(), "\"url\":\"swagger.json\"") {
		t.Fatalf("双斜杠 swagger-config 内容不对：%s", rec.Body.String()[:120])
	}

	rec = get("/api/apidocs/ui")
	if rec.Code != http.StatusMovedPermanently {
		t.Fatalf("不带斜杠的页面地址应该 301，实际 %d", rec.Code)
	}
	if loc := rec.Header().Get("Location"); loc != "/api/apidocs/ui/" {
		t.Fatalf("301 Location 不对：%s", loc)
	}
}
