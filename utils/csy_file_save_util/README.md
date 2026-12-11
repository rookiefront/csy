# utils/csy_file_save_util — 前端文件保存接口（带根目录 containment）

给「前端项目往服务器写文件」的 HTTP 接口用：按 frontKey 定位一个可写根目录，
所有写入被限制在根目录以内，`..`、绝对路径、盘符、UNC、符号链接逃逸全部拒绝。

- 导入：`import "github.com/front-ck996/csy/utils/csy_file_save_util"`
- 只用标准库；`NewSaveHandler` 返回 `http.HandlerFunc`，net/http 直接挂，gin 里 `(handler)(c.Writer, c.Request)` 调。
- 配置只从 JSON 配置文件读（`LoadSaveConfig`），**不读环境变量**（csy 规则1）。

## 请求/响应约定

`POST`，头 `X-File-Save-Token: <token>`（头名可配），体：

```json
{ "frontKey": "my-project", "dir": "sub/relative", "name": "a.json", "content": "...", "overwrite": true }
```

响应统一 `{ "code": ..., "msg": ..., "data": ... }`：

| code | 含义 |
|---|---|
| 200 | 写入成功，`data={path,size,created}` |
| 400 | 参数非法（空 name、非法字符、保留名、frontKey 无映射等） |
| 401 | token 不对（常数时间比较） |
| 403 | 路径越界（`..`、绝对路径、盘符、UNC、软链指向根外） |
| 409 | 文件已存在且 `overwrite=false` |
| 413 | 内容超过 MaxBytes（默认 20MB） |
| 503 | 服务端没配 token（接口禁用） |

## 配置文件格式（LoadSaveConfig）

放在服务根目录，文件名由宿主服务定（如 `file_save_roots.json`）：

```json
{
  "token": "xxxxxx",
  "maxSizeMB": 20,
  "roots": { "frontKey1": "G:\\path\\to\\writable\\root" }
}
```

- 文件不存在：按传入的默认值（代码里给）写盘并返回；
- 兼容旧格式：顶层直接是 `frontKey -> 根目录` 的 map；
- 字段为空时用默认值补齐。

## 典型接法（gin）

```go
cfg, err := csy_file_save_util.LoadSaveConfig("file_save_roots.json",
    csy_file_save_util.SaveConfig{Token: defaultToken, MaxSizeMB: 20})
if err != nil { /* 配置文件坏了，500 */ }
opts := cfg.Options(func(frontKey string) (string, error) {
    return "", fmt.Errorf("frontKey %q 没有对应的根目录", frontKey) // 兜底：查项目表等
})
opts.Audit = func(frontKey, dir, name, path string, size int64) { log.Printf(...) }
engine.POST("/file/save", func(c *gin.Context) {
    csy_file_save_util.NewSaveHandler(opts)(c.Writer, c.Request)
})
```

## API

- `SaveUnderRoot(root, dir, name, content, overwrite) (path, size, created, error)`：核心落盘，逐级校验 + 落盘前解析符号链接复核。
- `JoinUnderRoot` / `EnsureInside` / `SanitizeDirPath` / `SanitizeFileName`：校验与拼接的分级 API。
- `NewSaveHandler(SaveOptions)`：HTTP 处理器；`SaveOptions.ResolveRoot` 由宿主提供 frontKey→根目录 解析。
- `SaveConfig` / `LoadSaveConfig` / `SaveConfig.Options` / `SaveConfig.RootFor`：配置文件加载与组装。
- 错误哨兵：`ErrOutsideRoot`(403)、`ErrInvalidInput`(400)、`ErrExists`(409)。

## 注意

- `dir` 必须是根内相对路径（可有层级），`name` 不能带分隔符；Windows 保留名、结尾点/空格、控制字符都拒绝。
- 根目录本身必须是已存在目录；`dir` 里不存在的层级会自动 MkdirAll。
- 安全边界是「frontKey 根目录 containment」，不是权限系统：token 泄露=该 root 全开，token 要保密。
