# csy_gzip_util

给任意 `http.Handler` 的响应补 gzip。典型场景：反向代理后面挂着一个自己不做压缩的老服务。

```go
proxy := httputil.NewSingleHostReverseProxy(target)
http.ListenAndServe(":8080", csy_gzip_util.Handler(proxy))
```

## 什么时候压

同时满足才压：

- 请求 `Accept-Encoding` 带 `gzip`（`gzip;q=0` 视为不要）；`*` 也认；
- 上游响应没有 `Content-Encoding`（已经压过就原样透传，不会再压一层）；
- 状态码允许带响应体（不是 1xx / 204 / 304，也没有 `Content-Range`）；
- `Content-Type` 是文本类：`text/*`（`text/event-stream` 除外）、`application/json`、
  `application/javascript`、`application/xml`、`application/xhtml+xml`、`image/svg+xml`、
  `application/wasm`、`*+json` / `*+xml`；没给 `Content-Type` 时按首段内容嗅探；
- 长度至少 `DefaultMinSize`（1024）：`Content-Length` 已知就按它，未知时先缓冲到 1 KB 再决定，
  小响应原样发出，避免「压了反而更大」。

不处理的情况：`HEAD` 请求、带 `Range` 的断点续传、`Upgrade`（websocket）握手。

## 细节

- 压的时候会去掉 `Content-Length`、加上 `Content-Encoding: gzip` 和 `Vary: Accept-Encoding`。
- 保留 `Flush`（SSE / 流式）和 `Hijack`（websocket），并实现 `Unwrap`，`http.NewResponseController` 也能用。
- `Options.MinSize` / `Options.Level` / `Options.Skip` 可调；`Skip` 返回 true 表示这次请求不压缩。
