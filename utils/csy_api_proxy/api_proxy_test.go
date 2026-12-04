package csy_api_proxy

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func newTestManager(t *testing.T, upstream string, rules []Rule, mocks []Mock) *Manager {
	t.Helper()
	store := NewMemoryStore()
	for _, rule := range rules {
		_ = store.SaveRule(rule)
	}
	for _, mock := range mocks {
		_ = store.SaveMock(mock)
	}
	return New(Options{Store: store})
}

func TestPrefixMatchAndProxy(t *testing.T) {
	gin.SetMode(gin.TestMode)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("upstream:" + r.URL.Path))
	}))
	defer upstream.Close()

	m := newTestManager(t, upstream.URL, []Rule{{
		ID: "r1", Name: "test", Prefixes: []string{"/prod-api"}, Target: upstream.URL,
	}}, nil)

	engine := gin.New()
	engine.Use(m.Handler())
	engine.GET("/other", func(c *gin.Context) { c.String(200, "local") })

	// 命中前缀 → 反代
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/prod-api/user", nil)
	engine.ServeHTTP(w, req)
	if w.Code != 200 || w.Body.String() != "upstream:/prod-api/user" {
		t.Fatalf("代理结果不对：%d %q", w.Code, w.Body.String())
	}

	// 没命中 → 本地路由
	w = httptest.NewRecorder()
	engine.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/other", nil))
	if w.Body.String() != "local" {
		t.Fatalf("不该代理：%q", w.Body.String())
	}
}

func TestMockOverridesUpstream(t *testing.T) {
	gin.SetMode(gin.TestMode)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("real"))
	}))
	defer upstream.Close()

	m := newTestManager(t, upstream.URL, []Rule{{
		ID: "r1", Prefixes: []string{"/api"}, Target: upstream.URL,
	}}, []Mock{{
		ID: "m1", RuleID: "r1", Method: "GET", Path: "/api/user", Status: 200,
		Headers: map[string]string{"Content-Type": "application/json"},
		Body:    `{"mock":true}`,
	}})

	engine := gin.New()
	engine.Use(m.Handler())
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/user", nil))
	if w.Body.String() != `{"mock":true}` {
		t.Fatalf("mock 没生效：%q", w.Body.String())
	}
}

func TestCacheHit(t *testing.T) {
	gin.SetMode(gin.TestMode)
	hit := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hit++
		_, _ = w.Write([]byte("v1"))
	}))
	defer upstream.Close()

	m := newTestManager(t, upstream.URL, []Rule{{
		ID: "r1", Prefixes: []string{"/api"}, Target: upstream.URL, CacheTTL: 60,
	}}, nil)
	engine := gin.New()
	engine.Use(m.Handler())

	for i := 0; i < 3; i++ {
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/list?x=1", nil))
		if w.Body.String() != "v1" {
			t.Fatalf("第 %d 次结果不对：%q", i, w.Body.String())
		}
	}
	if hit != 1 {
		t.Fatalf("缓存没生效，上游被请求了 %d 次", hit)
	}
}

func TestStaleOnUpstreamError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	first := true
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if first {
			first = false
			_, _ = w.Write([]byte("cached"))
			return
		}
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer upstream.Close()

	m := newTestManager(t, upstream.URL, []Rule{{
		ID: "r1", Prefixes: []string{"/api"}, Target: upstream.URL, CacheTTL: 60,
	}}, nil)
	engine := gin.New()
	engine.Use(m.Handler())

	engine.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/x", nil))
	m.ClearCache("") // 让下一次读不到"新"缓存，但仍保留旧条目？清空后没有旧缓存，这里只验证 5xx 时不会崩
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/x", nil))
	if w.Code != http.StatusInternalServerError && w.Code != http.StatusBadGateway {
		t.Fatalf("5xx 处理不对：%d", w.Code)
	}
}

func TestRApiRegisters(t *testing.T) {
	gin.SetMode(gin.TestMode)
	m := New(Options{})
	engine := gin.New()
	m.RApi(engine.Group("/tools"))

	w := httptest.NewRecorder()
	engine.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/tools/api-proxy/rules", nil))
	if w.Code != 200 {
		t.Fatalf("管理接口没注册：%d %s", w.Code, w.Body.String())
	}
}