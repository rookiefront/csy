package csy_gzip_util

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func readBody(t *testing.T, resp *http.Response) string {
	t.Helper()
	defer resp.Body.Close()
	var reader io.Reader = resp.Body
	if resp.Header.Get("Content-Encoding") == "gzip" {
		gz, err := gzip.NewReader(resp.Body)
		if err != nil {
			t.Fatalf("gzip.NewReader: %v", err)
		}
		defer gz.Close()
		reader = gz
	}
	data, err := io.ReadAll(reader)
	if err != nil {
		t.Fatalf("io.ReadAll: %v", err)
	}
	return string(data)
}

func bigText() string {
	return `{"msg":"` + strings.Repeat("中文内容-", 400) + `"}`
}

func serve(t *testing.T, opt Options, handler http.HandlerFunc, req *http.Request) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	HandlerWith(handler, opt).ServeHTTP(rec, req)
	return rec
}

func TestCompressJSON(t *testing.T) {
	body := bigText()
	req := httptest.NewRequest(http.MethodGet, "/api", nil)
	req.Header.Set("Accept-Encoding", "gzip, deflate")

	rec := serve(t, Options{}, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_, _ = w.Write([]byte(body))
	}, req)

	resp := rec.Result()
	if got := resp.Header.Get("Content-Encoding"); got != "gzip" {
		t.Fatalf("Content-Encoding = %q, want gzip", got)
	}
	if resp.Header.Get("Content-Length") != "" {
		t.Fatalf("Content-Length 应该被去掉")
	}
	if !strings.Contains(resp.Header.Get("Vary"), "Accept-Encoding") {
		t.Fatalf("Vary 缺少 Accept-Encoding: %q", resp.Header.Get("Vary"))
	}
	if got := readBody(t, resp); got != body {
		t.Fatalf("解压后内容不一致，长度 %d vs %d", len(got), len(body))
	}
	if rec.Body.Len() >= len(body) {
		t.Fatalf("压缩后反而更大：%d >= %d", rec.Body.Len(), len(body))
	}
}

func TestSmallBodyNotCompressed(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Accept-Encoding", "gzip")

	rec := serve(t, Options{}, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("ok"))
	}, req)

	resp := rec.Result()
	if got := resp.Header.Get("Content-Encoding"); got != "" {
		t.Fatalf("小响应不该压缩，Content-Encoding = %q", got)
	}
	if got := readBody(t, resp); got != "ok" {
		t.Fatalf("body = %q", got)
	}
}

func TestUpstreamAlreadyGzip(t *testing.T) {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	_, _ = gz.Write([]byte(bigText()))
	_ = gz.Close()
	payload := buf.Bytes()

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Accept-Encoding", "gzip")

	rec := serve(t, Options{}, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Encoding", "gzip")
		_, _ = w.Write(payload)
	}, req)

	if got := rec.Result().Header.Get("Content-Encoding"); got != "gzip" {
		t.Fatalf("Content-Encoding = %q", got)
	}
	if !bytes.Equal(rec.Body.Bytes(), payload) {
		t.Fatalf("上游已经是 gzip，不该再压一遍")
	}
}

func TestNoAcceptEncoding(t *testing.T) {
	body := bigText()
	req := httptest.NewRequest(http.MethodGet, "/", nil)

	rec := serve(t, Options{}, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}, req)

	if got := rec.Result().Header.Get("Content-Encoding"); got != "" {
		t.Fatalf("客户端不要 gzip，不该压：%q", got)
	}
	if rec.Body.String() != body {
		t.Fatalf("body 被改动")
	}
}

func TestGzipQZero(t *testing.T) {
	body := bigText()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Accept-Encoding", "gzip;q=0, identity")

	rec := serve(t, Options{}, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}, req)

	if got := rec.Result().Header.Get("Content-Encoding"); got != "" {
		t.Fatalf("q=0 表示不要，Content-Encoding = %q", got)
	}
}

func TestSkipBinary(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/a.apk", nil)
	req.Header.Set("Accept-Encoding", "gzip")

	rec := serve(t, Options{}, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write(bytes.Repeat([]byte{0x01, 0x02}, 4000))
	}, req)

	if got := rec.Result().Header.Get("Content-Encoding"); got != "" {
		t.Fatalf("二进制不该压：%q", got)
	}
}

func TestSkipEventStream(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/events", nil)
	req.Header.Set("Accept-Encoding", "gzip")

	rec := serve(t, Options{}, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: " + strings.Repeat("x", 4096) + "\n\n"))
	}, req)

	if got := rec.Result().Header.Get("Content-Encoding"); got != "" {
		t.Fatalf("SSE 不该压：%q", got)
	}
}

func TestRangeRequestSkipped(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/video", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	req.Header.Set("Range", "bytes=0-1023")

	rec := serve(t, Options{}, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write([]byte(strings.Repeat("a", 4096)))
	}, req)

	if got := rec.Result().Header.Get("Content-Encoding"); got != "" {
		t.Fatalf("206 不该压：%q", got)
	}
}

func TestFlushStreaming(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/stream", nil)
	req.Header.Set("Accept-Encoding", "gzip")

	rec := serve(t, Options{}, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte(strings.Repeat("第一段", 300)))
		w.(http.Flusher).Flush()
		_, _ = w.Write([]byte(strings.Repeat("第二段", 300)))
	}, req)

	resp := rec.Result()
	if got := resp.Header.Get("Content-Encoding"); got != "gzip" {
		t.Fatalf("Content-Encoding = %q", got)
	}
	want := strings.Repeat("第一段", 300) + strings.Repeat("第二段", 300)
	if got := readBody(t, resp); got != want {
		t.Fatalf("流式内容不一致：%d vs %d", len(got), len(want))
	}
}

func TestDetectContentTypeWhenMissing(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Accept-Encoding", "gzip")

	rec := serve(t, Options{}, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"a":"` + strings.Repeat("b", 4000) + `"}`))
	}, req)

	if got := rec.Result().Header.Get("Content-Encoding"); got != "gzip" {
		t.Fatalf("没给 Content-Type 时按内容嗅探应能压：%q", got)
	}
}

func TestSkipOption(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Accept-Encoding", "gzip")

	rec := serve(t, Options{Skip: func(*http.Request) bool { return true }}, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(bigText()))
	}, req)

	if got := rec.Result().Header.Get("Content-Encoding"); got != "" {
		t.Fatalf("Skip 生效时不该压：%q", got)
	}
}

func TestNilHandler(t *testing.T) {
	if Handler(nil) != nil {
		t.Fatalf("nil handler 应返回 nil")
	}
}
