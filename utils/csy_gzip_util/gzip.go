// Package csy_gzip_util 给任意 http.Handler 的响应加 gzip 压缩。
//
// 只有「客户端 Accept-Encoding 带 gzip、上游响应本身没压缩、内容是文本类」时才压，
// 其余情况原样透传，所以可以直接套在 httputil.ReverseProxy 这类 handler 外面。
//
// 用法：
//
//	proxy := httputil.NewSingleHostReverseProxy(target)
//	h := csy_gzip_util.Handler(proxy)
//	http.ListenAndServe(":8080", h)
package csy_gzip_util

import (
	"bufio"
	"compress/gzip"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
)

// DefaultMinSize 已知 Content-Length 且小于它时不压：压缩小响应反而更大。
const DefaultMinSize = 1024

// Options 可选参数，零值即默认行为。
type Options struct {
	// MinSize 已知长度小于它就不压；<=0 用 DefaultMinSize。
	MinSize int
	// Level 压缩级别；0 用 gzip.DefaultCompression。
	Level int
	// Skip 返回 true 时本次请求不压缩（例如自己已经处理过的场景）。
	Skip func(*http.Request) bool
}

// Handler 包一层 gzip。
func Handler(next http.Handler) http.Handler {
	return HandlerWith(next, Options{})
}

// HandlerWith 带参数版本；next 为 nil 时直接返回 nil。
func HandlerWith(next http.Handler, opt Options) http.Handler {
	if next == nil {
		return nil
	}
	if opt.MinSize <= 0 {
		opt.MinSize = DefaultMinSize
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !acceptsGzip(r.Header.Get("Accept-Encoding")) || skipRequest(r, opt) {
			next.ServeHTTP(w, r)
			return
		}
		gw := &gzipWriter{ResponseWriter: w, opt: opt}
		defer gw.Close()
		next.ServeHTTP(gw, r)
	})
}

// skipRequest 判断这条请求是否根本不考虑压缩。
func skipRequest(r *http.Request, opt Options) bool {
	if opt.Skip != nil && opt.Skip(r) {
		return true
	}
	// websocket / h2c 升级：走 Hijack，压缩会破坏握手
	if r.Header.Get("Upgrade") != "" {
		return true
	}
	// 断点续传：响应是 206 分片，不能改编码
	if r.Header.Get("Range") != "" {
		return true
	}
	// HEAD 没有响应体，改了 Content-Encoding 反而误导客户端
	if r.Method == http.MethodHead {
		return true
	}
	return false
}

// acceptsGzip 解析 Accept-Encoding，识别 gzip / * 以及 q=0 排除。
func acceptsGzip(header string) bool {
	for _, part := range strings.Split(header, ",") {
		fields := strings.Split(strings.TrimSpace(part), ";")
		name := strings.ToLower(strings.TrimSpace(fields[0]))
		if name != "gzip" && name != "*" {
			continue
		}
		q := 1.0
		for _, param := range fields[1:] {
			param = strings.TrimSpace(param)
			if len(param) > 2 && strings.EqualFold(param[:2], "q=") {
				if v, err := strconv.ParseFloat(strings.TrimSpace(param[2:]), 64); err == nil {
					q = v
				}
			}
		}
		if q > 0 {
			return true
		}
	}
	return false
}

// compressibleType 只压文本类，图片 / 视频 / 压缩包这些压了也白压。
func compressibleType(contentType string) bool {
	ct := strings.ToLower(strings.TrimSpace(contentType))
	if i := strings.IndexByte(ct, ';'); i >= 0 {
		ct = strings.TrimSpace(ct[:i])
	}
	switch ct {
	case "":
		return false
	case "text/event-stream":
		// SSE：压了也得每次 flush，得不偿失
		return false
	case "application/json", "application/javascript", "application/x-javascript",
		"application/xml", "application/xhtml+xml", "application/manifest+json",
		"image/svg+xml", "application/wasm":
		return true
	}
	if strings.HasPrefix(ct, "text/") {
		return true
	}
	return strings.HasSuffix(ct, "+json") || strings.HasSuffix(ct, "+xml")
}

// addVary 追加 Vary: Accept-Encoding，已有就不重复加。
func addVary(h http.Header) {
	for _, value := range h.Values("Vary") {
		for _, part := range strings.Split(value, ",") {
			if strings.EqualFold(strings.TrimSpace(part), "Accept-Encoding") {
				return
			}
		}
	}
	h.Add("Vary", "Accept-Encoding")
}

// gzipWriter 延迟决定压不压：
//   - 上游的 Content-Type / Content-Length / Content-Encoding 只有写响应头时才确定；
//   - 长度未知时先缓冲到 MinSize，攒够了才压，小响应原样发出。
type gzipWriter struct {
	http.ResponseWriter
	opt Options

	buf        []byte
	gz         *gzip.Writer
	headerSeen bool
	decided    bool
	compress   bool
	started    bool
	hijacked   bool
	status     int
}

func (w *gzipWriter) minSize() int {
	if w.opt.MinSize > 0 {
		return w.opt.MinSize
	}
	return DefaultMinSize
}

// WriteHeader 只记下状态码：真正写头推迟到 decided（需要先看长度 / 内容）。
func (w *gzipWriter) WriteHeader(code int) {
	if w.headerSeen || w.started {
		return
	}
	w.status = code
	w.headerSeen = true
}

func (w *gzipWriter) Write(p []byte) (int, error) {
	if !w.decided && len(w.buf)+len(p) < w.minSize() {
		w.buf = append(w.buf, p...)
		return len(p), nil
	}
	if !w.decided {
		peek := p
		if len(w.buf) > 0 {
			peek = w.buf
		}
		w.compress = w.shouldCompress(peek)
		w.decided = true
	}
	w.start()
	if len(w.buf) > 0 {
		if _, err := w.writeOut(w.buf); err != nil {
			return 0, err
		}
		w.buf = nil
	}
	return w.writeOut(p)
}

func (w *gzipWriter) writeOut(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if w.gz != nil {
		return w.gz.Write(p)
	}
	return w.ResponseWriter.Write(p)
}

func (w *gzipWriter) shouldCompress(peek []byte) bool {
	h := w.Header()
	if strings.TrimSpace(h.Get("Content-Encoding")) != "" {
		return false
	}
	if h.Get("Content-Range") != "" || h.Get("Content-MD5") != "" {
		return false
	}
	switch {
	case w.status == 0:
		// 还没 WriteHeader，按 200 处理
	case w.status < 200, w.status == http.StatusNoContent, w.status == http.StatusNotModified:
		return false
	}
	ct := h.Get("Content-Type")
	if ct == "" && len(peek) > 0 {
		ct = http.DetectContentType(peek)
	}
	if !compressibleType(ct) {
		return false
	}
	size := -1
	if raw := h.Get("Content-Length"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil {
			size = n
		}
	}
	if size < 0 && len(peek) > 0 {
		// 长度未知时用已缓冲 / 首段数据的长度判断
		size = len(peek)
	}
	if size >= 0 && size < w.minSize() {
		return false
	}
	return true
}

// start 真正写响应头，压缩时顺手去掉 Content-Length（长度会变）。
func (w *gzipWriter) start() {
	if w.started || w.hijacked {
		return
	}
	w.started = true
	if w.status == 0 {
		w.status = http.StatusOK
	}
	if w.compress {
		h := w.Header()
		h.Del("Content-Length")
		h.Set("Content-Encoding", "gzip")
		addVary(h)
		level := w.opt.Level
		if level == 0 {
			level = gzip.DefaultCompression
		}
		gz, err := gzip.NewWriterLevel(w.ResponseWriter, level)
		if err != nil {
			// 级别不合法就当不压，别把响应搞坏
			w.compress = false
			h.Del("Content-Encoding")
		} else {
			w.gz = gz
		}
	}
	w.ResponseWriter.WriteHeader(w.status)
}

// Close 收尾：把缓冲和 gzip 尾部写完。由 Handler 在 next.ServeHTTP 返回后调用。
func (w *gzipWriter) Close() {
	if w.hijacked {
		return
	}
	if !w.decided {
		w.compress = w.shouldCompress(w.buf)
		w.decided = true
	}
	w.start()
	if len(w.buf) > 0 {
		_, _ = w.writeOut(w.buf)
		w.buf = nil
	}
	if w.gz != nil {
		_ = w.gz.Close()
		w.gz = nil
	}
}

func (w *gzipWriter) Flush() {
	if !w.decided {
		w.compress = w.shouldCompress(w.buf)
		w.decided = true
	}
	w.start()
	if len(w.buf) > 0 {
		_, _ = w.writeOut(w.buf)
		w.buf = nil
	}
	if w.gz != nil {
		_ = w.gz.Flush()
	}
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Hijack 透传给底层，websocket 之类的升级握手才不会被破坏。
func (w *gzipWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	hj, ok := w.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, fmt.Errorf("csy_gzip_util: 底层 ResponseWriter 不支持 Hijack")
	}
	w.hijacked = true
	return hj.Hijack()
}

// Unwrap 让 http.NewResponseController 能拿到原始 writer。
func (w *gzipWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}
