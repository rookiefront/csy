package csy_file_save_util

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestSaveUnderRootBasic(t *testing.T) {
	root := t.TempDir()
	path, size, created, err := SaveUnderRoot(root, "0006_流体模拟/区域数据", "a.geojson", `{"a":1}`, true)
	if err != nil {
		t.Fatalf("写入失败: %v", err)
	}
	if !created {
		t.Fatal("首次写入 created 应为 true")
	}
	if size != int64(len(`{"a":1}`)) {
		t.Fatalf("size=%d", size)
	}
	if err := EnsureInside(root, path); err != nil {
		t.Fatalf("落盘路径不在根内: %s", path)
	}
	raw, err := os.ReadFile(path)
	if err != nil || string(raw) != `{"a":1}` {
		t.Fatalf("内容不对: %v %s", err, raw)
	}

	// overwrite=false 撞已存在文件
	if _, _, _, err := SaveUnderRoot(root, "0006_流体模拟/区域数据", "a.geojson", "x", false); !errors.Is(err, ErrExists) {
		t.Fatalf("期望 ErrExists，得到 %v", err)
	}
	// overwrite=true 覆盖
	if _, _, created, err := SaveUnderRoot(root, "0006_流体模拟/区域数据", "a.geojson", "x", true); err != nil || created {
		t.Fatalf("覆盖写入异常: %v created=%v", err, created)
	}
}

func TestSaveUnderRootRejectEscape(t *testing.T) {
	root := t.TempDir()
	outsideDir := filepath.Dir(root)
	cases := []struct {
		name string
		dir  string
		file string
	}{
		{"dir 上一层", "..", "a.txt"},
		{"dir 中间 ..", "a/../../b", "a.txt"},
		{"dir 反斜杠 ..", "..\\..\\x", "a.txt"},
		{"dir 绝对路径", "/etc", "a.txt"},
		{"dir 反斜杠绝对", "\\share", "a.txt"},
		{"dir 盘符", "C:\\Windows", "a.txt"},
		{"dir UNC", "//nc/share", "a.txt"},
		{"file 是 ..", "x", ".."},
		{"file 带分隔符", "x", "a/b.txt"},
		{"file 带反斜杠", "x", "a\\b.txt"},
		{"file 盘符", "x", "C:x.txt"},
		{"file 保留名", "x", "CON"},
		{"file 结尾点", "x", "a."},
		{"file 为空", "x", ""},
	}
	for _, c := range cases {
		if p, _, _, err := SaveUnderRoot(root, c.dir, c.file, "x", true); err == nil {
			t.Errorf("%s: 应拒绝，却写到了 %s", c.name, p)
		}
	}
	// 确认没有在根外落盘
	if _, err := os.Stat(filepath.Join(outsideDir, "a.txt")); err == nil {
		t.Fatal("根外出现了 a.txt")
	}
}

func TestEnsureInsideSimilarPrefix(t *testing.T) {
	// EnsureInside 是纯词法比较：前缀相同但不是子目录要拒绝（如 /a 与 /ab）。
	if err := EnsureInside("/x/a", "/x/ab/f.txt"); err == nil {
		t.Fatal("/x/ab 不应视为在 /x/a 内")
	}
	if err := EnsureInside("/x/a", "/x/a/f.txt"); err != nil {
		t.Fatalf("/x/a/f.txt 应在 /x/a 内: %v", err)
	}
	if err := EnsureInside("/x/a", "/x/a"); err == nil {
		t.Fatal("target 等于 root 应拒绝")
	}
	if err := EnsureInside("/", "/etc/a.txt"); err != nil {
		t.Fatalf("根目录 / 下应放行: %v", err)
	}
}

func TestLoadSaveConfig(t *testing.T) {
	def := SaveConfig{
		Token:     "default-token",
		MaxSizeMB: 20,
		Roots:     map[string]string{"proj-a": `C:\srv\a`},
	}
	dir := t.TempDir()

	// 文件不存在：写默认并返回
	p1 := filepath.Join(dir, "file_save_roots.json")
	cfg, err := LoadSaveConfig(p1, def)
	if err != nil {
		t.Fatalf("缺文件应返回默认: %v", err)
	}
	if cfg.Token != def.Token || cfg.MaxSizeMB != 20 {
		t.Fatalf("默认值不对: %+v", cfg)
	}
	if raw, err := os.ReadFile(p1); err != nil || !bytes.Contains(raw, []byte("roots")) {
		t.Fatalf("默认文件应写盘且为新格式: %v %s", err, raw)
	}

	// 旧格式（顶层 frontKey->root）自动当 roots，token 用默认补齐
	p2 := filepath.Join(dir, "old.json")
	if err := os.WriteFile(p2, []byte(`{"proj-old":"D:/web/old"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err = LoadSaveConfig(p2, def)
	if err != nil {
		t.Fatalf("旧格式解析失败: %v", err)
	}
	if root, ok := cfg.RootFor("PROJ-OLD"); !ok || root != "D:/web/old" {
		t.Fatalf("旧格式 roots 不对: %+v", cfg.Roots)
	}
	if cfg.Token != def.Token {
		t.Fatalf("旧格式应补默认 token: %+v", cfg)
	}

	// 新格式：文件里的 token/maxSizeMB 覆盖默认
	p3 := filepath.Join(dir, "new.json")
	if err := os.WriteFile(p3, []byte(`{"token":"file-token","maxSizeMB":5,"roots":{"a":"D:/a"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err = LoadSaveConfig(p3, def)
	if err != nil {
		t.Fatalf("新格式解析失败: %v", err)
	}
	if cfg.Token != "file-token" || cfg.MaxSizeMB != 5 {
		t.Fatalf("新格式字段不对: %+v", cfg)
	}

	// Options：roots 命中 -> 直接返回；未命中 -> fallback
	opts := cfg.Options(func(frontKey string) (string, error) {
		return "D:/fallback", nil
	})
	if root, err := opts.ResolveRoot("a"); err != nil || root != "D:/a" {
		t.Fatalf("roots 命中失败: %v %s", err, root)
	}
	if root, err := opts.ResolveRoot("zzz"); err != nil || root != "D:/fallback" {
		t.Fatalf("fallback 失败: %v %s", err, root)
	}
	if opts.MaxBytes != 5<<20 {
		t.Fatalf("MaxBytes=%d", opts.MaxBytes)
	}
}

func TestSaveHandler(t *testing.T) {
	root := t.TempDir()
	token := "test-token"
	h := NewSaveHandler(SaveOptions{
		Token:       token,
		ResolveRoot: func(frontKey string) (string, error) { return root, nil },
	})

	post := func(header map[string]string, body any) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(body)
		req := httptest.NewRequest(http.MethodPost, "/file/save", bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		for k, v := range header {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	// 缺 token
	if rec := post(nil, SaveRequest{Name: "a.txt", Content: "x"}); rec.Code != http.StatusUnauthorized {
		t.Fatalf("缺 token 应 401，得到 %d", rec.Code)
	}
	// 越界
	rec := post(map[string]string{"X-File-Save-Token": token}, SaveRequest{Dir: "../out", Name: "a.txt", Content: "x"})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("越界应 403，得到 %d body=%s", rec.Code, rec.Body.String())
	}
	// 正常
	okBody := SaveRequest{Dir: "区域数据", Name: "a.geojson", Content: "abc"}
	okRec := post(map[string]string{"X-File-Save-Token": token}, okBody)
	if okRec.Code != http.StatusOK {
		t.Fatalf("正常保存应 200，得到 %d body=%s", okRec.Code, okRec.Body.String())
	}
	var resp struct {
		Code int        `json:"code"`
		Data SaveResult `json:"data"`
	}
	if err := json.Unmarshal(okRec.Body.Bytes(), &resp); err != nil || resp.Code != 200 || resp.Data.Size != 3 {
		t.Fatalf("响应不对: %v %s", err, okRec.Body.String())
	}
	if err := EnsureInside(root, resp.Data.Path); err != nil {
		t.Fatalf("返回路径不在根内: %s", resp.Data.Path)
	}
}
