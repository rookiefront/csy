# csy_apidoc_util

可复用的接口文档数据源：一份接口清单（方法 / 路径 / 分组 / 说明 / 示例请求体 /
查询参数 / 是否要登录），列表页、搜索、OpenAPI(swagger.json)、Knife4j 页面都由它生成。

清单有两种来源：

- **手写清单**（`Catalog()`）：对外提供、需要逐条写说明的接口，例如
  `ts_scrip_global_api_site` 的站点接口；
- **从 gin 路由表生成**（`CatalogFromGin`）：自己的服务 / 面板，接口就是代码里注册的那些，
  不用再手写一遍，也不会和实现对不上。

Knife4j 的静态资源（`doc.html` / `webjars` / `img`）用 `go:embed` 打在包里，
宿主项目不用再自己拷一份 `frontend/static/knife4j`。

## 用法一：手写清单（站点）

```go
import "github.com/front-ck996/csy/utils/csy_apidoc_util"

// 注册到自己的分组下：
//   GET /api/apidocs/list     分组清单（{code,msg,data:{groups,total}}）
//   GET /api/apidocs/openapi  OpenAPI 3.0 原文（可直接喂 Swagger UI / Knife4j）
csy_apidoc_util.RApi(r.Group("/api/apidocs"), csy_apidoc_util.Options{
    Title:       "global-api-site API",
    Description: "内部管理站点接口",
    CookieName:  "gapi_auth", // 需要登录的接口用哪个 cookie，空 = 不声明
})
```

## 用法二：从 gin 路由表生成（面板 / 本机服务）

```go
catalog := func() []csy_apidoc_util.Entry {
    return csy_apidoc_util.CatalogFromGin(engine, csy_apidoc_util.GinOptions{
        Prefixes: []string{"/api"},                       // 只收录这些前缀
        Tag:      func(path string) string { return "本机" }, // 可选：自定义分组
        Public:   func(path string) bool { return false }, // 可选：哪些不需要登录
        Skip:     func(path string) bool { return false }, // 可选：哪些不收录
        Summary:  func(method, path string) string { return "" }, // 可选：菜单标题
    })
}

// RApiWith：清单每次请求现取，后注册的路由也算
csy_apidoc_util.RApiWith(r.Group("/api/apidocs"), csy_apidoc_util.Options{Title: "local_server API"}, catalog)

// Knife4j 页面 + swagger.json 挂在同一个前缀下
csy_apidoc_util.MountKnife4j(r.Group("/api/apidocs"), "/ui", "local_server", func() map[string]any {
    return csy_apidoc_util.BuildOpenAPI(csy_apidoc_util.OpenAPIOptions{
        Title: "local_server API",
    }, catalog())
})
```

`CatalogFromGin` 默认按「前缀后第一段」分组（`/api/vbox/list` → `vbox`），
只有一个路径段的根级接口（`/api/ip`）归到「本机」。

## 只用数据、自己渲染

```go
entries := csy_apidoc_util.Catalog()                 // 手写清单
// entries := csy_apidoc_util.CatalogFromGin(engine, opts)
groups, total := csy_apidoc_util.Grouped()           // 手写清单按 tagOrder 分组
groups, total = csy_apidoc_util.GroupedEntries(entries, nil) // 任意清单，nil = 按出现顺序
spec := csy_apidoc_util.BuildOpenAPI(csy_apidoc_util.OpenAPIOptions{Title: "my api"}, entries)
```

## 类型

- `Entry`：Method / Path / Tag / Summary / Description / Login / Body / Query
- `Param`：Name / Required / Desc
- `Group`：Name / Items

## 注意

- 手写清单：新增接口就在 `Catalog()` 里加一行；分组顺序由 `tagOrder` 决定，未列出的 Tag 自动排后面。
- `BuildOpenAPI` 在 `Options.Tags` 为空时，按清单里第一次出现的顺序排 tag；`Summary` 为空时用 `Path` 当标题。
- 生成的 spec 一定带 `components`（`schemas` 为空对象）——Knife4j 4.5 少了它接口详情页会渲染成空白；
  `operationId` 由「方法 + 路径」生成（Knife4j 靠它定位详情），gin 的 `:id` / `*rest` 会转成 `{id}` / `{rest}`
  并生成 `in: path` 必填参数。
- Knife4j 在 springdoc 模式下按「页面目录 + `/v3/api-docs/swagger-config`」取配置，
  并且会把以 `/` 结尾的页面路径整段当目录，请求变成 `.../ui//v3/api-docs/...`（双斜杠）；
  `MountKnife4j` 已经折叠重复斜杠，并把不带斜杠的地址 301 到带斜杠，挂几层前缀都不会错。
- SQLite / 数据库等实现细节不在这里，本包只负责「清单 → JSON」。