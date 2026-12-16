package toolbox

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
)

type fakeStore struct {
	mu sync.Mutex
	m  map[string]string
}

func (s *fakeStore) get(k string) (string, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.m[k]
	return v, ok, nil
}

func (s *fakeStore) set(k, v string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.m[k] = v
	return nil
}

func (s *fakeStore) del(k string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.m, k)
	return nil
}

// 一个 gin.Group 就把整个工具箱挂起来：页面、静态资源、build.json、接口全在。
func TestRegisterGroupMountsEverything(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	fs := &fakeStore{m: map[string]string{}}
	if err := RegisterGroup(engine.Group("/csy/toolbox"), WithStore(fs.get, fs.set, fs.del)); err != nil {
		t.Fatalf("RegisterGroup: %v", err)
	}
	do := func(method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)
		return rec
	}

	// 页面
	rec := do(http.MethodGet, "/csy/toolbox/", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "<div id=\"app\">") {
		t.Fatalf("页面不完整: %d %q", rec.Code, rec.Body.String()[:60])
	}
	if rec.Header().Get("X-Toolbox-Build") == "" {
		t.Fatal("页面没有 X-Toolbox-Build")
	}

	// build.json
	rec = do(http.MethodGet, "/csy/toolbox/build.json", "")
	var build struct {
		Build string `json:"build"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &build); err != nil || build.Build == "" {
		t.Fatalf("build.json 异常: %d %s", rec.Code, rec.Body.String())
	}

	// 接口：保存一个环境变量，再读列表（走的是宿主传进来的存储）
	rec = do(http.MethodPost, "/csy/toolbox/api/env/save", `{"name":"CSY_TOOLBOX_TEST","value":"1","description":"测试"}`)
	var saved struct {
		Code int `json:"code"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &saved)
	if rec.Code != http.StatusOK || saved.Code != 200 {
		t.Fatalf("保存环境变量失败: %d %s", rec.Code, rec.Body.String())
	}
	if _, ok, _ := fs.get("toolbox.env.vars"); !ok {
		t.Fatal("接口没往宿主存储里写数据")
	}

	rec = do(http.MethodGet, "/csy/toolbox/api/env/list", "")
	if !strings.Contains(rec.Body.String(), "CSY_TOOLBOX_TEST") {
		t.Fatalf("环境变量列表里没有刚保存的项: %s", rec.Body.String())
	}

	// 不带结尾斜杠要跳到带斜杠，页面的相对接口地址才不会算错
	rec = do(http.MethodGet, "/csy/toolbox", "")
	if rec.Code != http.StatusMovedPermanently && rec.Code != http.StatusFound {
		t.Fatalf("/csy/toolbox 没跳转: %d", rec.Code)
	}
}
