package toolbox

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// 远程同步接口：主机增删改、密码不外泄、状态初始值。
func TestSyncHostsAPI(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	fs := &fakeStore{m: map[string]string{}}
	if err := RegisterGroup(engine.Group("/csy/toolbox"), WithStore(fs.get, fs.set, fs.del)); err != nil {
		t.Fatalf("RegisterGroup: %v", err)
	}
	do := func(method, path, body string) map[string]any {
		req := httptest.NewRequest(method, "/csy/toolbox"+path, strings.NewReader(body))
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)
		var out map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("%s %s 返回不是 JSON: %d %s", method, path, rec.Code, rec.Body.String())
		}
		return out
	}

	// 初始列表为空
	out := do(http.MethodGet, "/api/sync/hosts", "")
	if out["code"].(float64) != 200 {
		t.Fatalf("hosts 失败: %v", out)
	}

	// 新增一台，带密码
	out = do(http.MethodPost, "/api/sync/hosts/save", `{"name":"vbox","host":"192.168.188.225","password":"secret"}`)
	if out["code"].(float64) != 200 {
		t.Fatalf("保存主机失败: %v", out)
	}

	// 列表里不能带密码原文，但要标出来有密码
	raw, _ := json.Marshal(out)
	if strings.Contains(string(raw), "secret") {
		t.Fatalf("接口把密码带出去了: %s", raw)
	}
	list := out["data"].(map[string]any)["hosts"].([]any)
	if len(list) != 1 {
		t.Fatalf("主机数不对: %v", list)
	}
	first := list[0].(map[string]any)
	if first["hasPassword"] != true {
		t.Fatalf("没标出有密码: %v", first)
	}
	if first["user"] != "root" || first["port"].(float64) != 22 {
		t.Fatalf("默认值没补上: %v", first)
	}

	// 编辑时不填密码：沿用原来的
	out = do(http.MethodPost, "/api/sync/hosts/save", `{"name":"vbox","host":"192.168.188.225","remark":"改个备注"}`)
	if out["code"].(float64) != 200 {
		t.Fatalf("再次保存失败: %v", out)
	}
	hosts := loadSyncHosts()
	if len(hosts) != 1 || hosts[0].Password != "secret" {
		t.Fatalf("空密码把原密码冲掉了: %+v", hosts)
	}
	if hosts[0].Remark != "改个备注" {
		t.Fatalf("备注没存上: %+v", hosts[0])
	}

	// 状态：没跑过是 idle
	out = do(http.MethodGet, "/api/sync/status", "")
	data := out["data"].(map[string]any)
	if data["state"] != "idle" || data["running"] != false {
		t.Fatalf("初始状态不对: %v", data)
	}

	// 缺参数的 run 要报错而不是真跑
	out = do(http.MethodPost, "/api/sync/run", `{"host":"vbox","localDir":"","remoteDir":"/tmp"}`)
	if out["code"].(float64) == 200 {
		t.Fatalf("本地目录为空居然启动了: %v", out)
	}

	// 不认识的方向要报错
	out = do(http.MethodPost, "/api/sync/run", `{"host":"vbox","direction":"sideways","localDir":"x","remoteDir":"/tmp"}`)
	if out["code"].(float64) == 200 {
		t.Fatalf("非法方向居然启动了: %v", out)
	}

	// 删除
	out = do(http.MethodPost, "/api/sync/hosts/delete", `{"name":"vbox"}`)
	if out["code"].(float64) != 200 {
		t.Fatalf("删除失败: %v", out)
	}
	if len(loadSyncHosts()) != 0 {
		t.Fatal("删除后还有数据")
	}
}
