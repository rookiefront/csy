package csy_env_util

import "testing"

type fakeProvider struct{ vars map[string]string }

func (f fakeProvider) EnvMap() (map[string]string, error) { return f.vars, nil }

func TestValidName(t *testing.T) {
	ok := []string{"JAVA_HOME", "_X", "A1"}
	bad := []string{"1A", "A-B", "", "A B"}
	for _, name := range ok {
		if !ValidName(name) {
			t.Errorf("%q 应该合法", name)
		}
	}
	for _, name := range bad {
		if ValidName(name) {
			t.Errorf("%q 应该不合法", name)
		}
	}
}

func TestSplitPathVars(t *testing.T) {
	paths, rest := SplitPathVars([]Pair{
		{Name: "Path", Value: `C:\a;C:\b ;`},
		{Name: "JAVA_HOME", Value: `C:\jdk`},
	}, ";")
	if len(paths) != 2 || paths[0] != `C:\a` || paths[1] != `C:\b` {
		t.Fatalf("Path 拆得不对：%v", paths)
	}
	if len(rest) != 1 || rest[0].Name != "JAVA_HOME" {
		t.Fatalf("其余变量不该动：%v", rest)
	}
}

func TestValuePrefersProvider(t *testing.T) {
	t.Setenv("CSY_ENV_TEST_KEY", "from-process")
	p := fakeProvider{vars: map[string]string{"CSY_ENV_TEST_KEY": "from-store"}}
	if got := Value(p, "CSY_ENV_TEST_KEY", "fallback"); got != "from-store" {
		t.Fatalf("应该优先用业务库：%q", got)
	}
	if got := Value(p, "CSY_ENV_TEST_MISSING", "fallback"); got != "fallback" {
		t.Fatalf("都没有时用 fallback：%q", got)
	}
}

func TestCommandEnvOverrides(t *testing.T) {
	t.Setenv("CSY_ENV_BASE", "base")
	p := fakeProvider{vars: map[string]string{"CSY_ENV_BASE": "override"}}
	found := false
	for _, kv := range CommandEnv(p) {
		if kv == "CSY_ENV_BASE=override" {
			found = true
		}
	}
	if !found {
		t.Fatal("业务库的变量应该覆盖进程环境")
	}
}