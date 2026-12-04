package csy_proxy_util

import (
	"strings"
	"testing"
)

func TestNormalizeValidatesURL(t *testing.T) {
	ok := Config{HTTPProxy: " http://127.0.0.1:7890 ", HTTPSProxy: "socks5://127.0.0.1:1080", NoProxy: "localhost, 127.0.0.1 "}
	if err := ok.Normalize(); err != nil {
		t.Fatalf("合法配置不该报错：%v", err)
	}
	if ok.HTTPProxy != "http://127.0.0.1:7890" || ok.NoProxy != "localhost, 127.0.0.1" {
		t.Fatalf("应该去空格：%+v", ok)
	}

	bad := []Config{
		{HTTPProxy: "127.0.0.1:7890"},
		{HTTPSProxy: "ftp://127.0.0.1:21"},
		{HTTPProxy: "http://"},
	}
	for _, cfg := range bad {
		if err := cfg.Normalize(); err == nil {
			t.Errorf("应该报错：%+v", cfg)
		}
	}
}

func TestEnvAndMerge(t *testing.T) {
	cfg := Config{HTTPProxy: "http://a:1", HTTPSProxy: "http://a:2", NoProxy: "localhost"}
	if got := cfg.Env()["HTTP_PROXY"]; got != "http://a:1" {
		t.Fatalf("HTTP_PROXY 不对：%s", got)
	}
	if _, ok := cfg.Env()["http_proxy"]; !ok {
		t.Fatal("应该同时给大小写两套")
	}

	merged := cfg.Merge([]string{"PATH=C:\\x", "HTTP_PROXY=http://old:9"})
	joined := strings.Join(merged, "\n")
	if strings.Contains(joined, "http://old:9") {
		t.Fatalf("旧代理应该被覆盖：%s", joined)
	}
	if !strings.Contains(joined, "PATH=C:\\x") || !strings.Contains(joined, "HTTP_PROXY=http://a:1") {
		t.Fatalf("合并结果不对：%s", joined)
	}
}

func TestParseAndJSON(t *testing.T) {
	cfg, err := Parse(`{"httpProxy":"http://a:1"}`)
	if err != nil || cfg.HTTPProxy != "http://a:1" {
		t.Fatalf("解析失败：%v %+v", err, cfg)
	}
	back, err := Parse(cfg.JSON())
	if err != nil || back.HTTPProxy != cfg.HTTPProxy {
		t.Fatalf("序列化往返失败：%v %+v", err, back)
	}
	if cfg, _ := Parse(""); !cfg.Empty() {
		t.Fatal("空串应该是空配置")
	}
}