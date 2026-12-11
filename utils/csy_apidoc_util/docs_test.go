package csy_apidoc_util

import "testing"

func TestCatalogAndGrouped(t *testing.T) {
	entries := Catalog()
	if len(entries) < 100 {
		t.Fatalf("接口清单太短：%d", len(entries))
	}
	for _, item := range entries {
		if item.Method == "" || item.Path == "" || item.Tag == "" || item.Summary == "" {
			t.Fatalf("接口字段不完整：%+v", item)
		}
	}

	groups, total := Grouped()
	if total != len(entries) {
		t.Fatalf("分组总数 %d != 清单长度 %d", total, len(entries))
	}
	sum := 0
	for _, g := range groups {
		if len(g.Items) == 0 {
			t.Fatalf("出现空分组：%s", g.Name)
		}
		sum += len(g.Items)
	}
	if sum != len(entries) {
		t.Fatalf("分组内接口数 %d != %d", sum, len(entries))
	}
}

func TestBuildOpenAPI(t *testing.T) {
	spec := BuildOpenAPI(OpenAPIOptions{
		Title:      "local_server API",
		CookieName: "gapi_auth",
	}, Catalog())

	if spec["openapi"] != "3.0.3" {
		t.Fatalf("openapi 版本不对：%v", spec["openapi"])
	}
	paths, ok := spec["paths"].(map[string]any)
	if !ok || len(paths) == 0 {
		t.Fatalf("paths 为空")
	}
	if _, ok := spec["components"]; !ok {
		t.Fatalf("声明了 cookie 就应该带 components.securitySchemes")
	}
	if _, ok := paths["/login"]; !ok {
		t.Fatalf("/login 没进 OpenAPI")
	}
}
