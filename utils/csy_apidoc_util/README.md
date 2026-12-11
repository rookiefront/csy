# csy_apidoc_util

可复用的接口文档数据源：一份接口清单（方法 / 路径 / 分组 / 说明 / 示例请求体 /
查询参数 / 是否要登录），页面列表与 OpenAPI(swagger.json) 都由它生成。

原来这套清单在 `ts_scrip_global_api_site` 的 `server/api_docs.go` 里，
2026-12-11 移到 csy，站点与 local_server（8901）共用。

## 用法

```go
import "github.com/front-ck996/csy/utils/csy_apidoc_util"

// 注册到自己的分组下：
//   GET /api/apidocs/list     分组清单（{code,msg,data:{groups,total}}）
//   GET /api/apidocs/openapi  OpenAPI 3.0 原文（可直接喂 Swagger UI / Knife4j）
csy_apidoc_util.RApi(r.Group("/api/apidocs"), csy_apidoc_util.Options{
    Title:       "local_server API",
    Description: "面板接口文档",
    CookieName:  "gapi_auth", // 需要登录的接口用哪个 cookie，空 = 不声明
})
```

只想取数据、自己渲染时用：

```go
entries := csy_apidoc_util.Catalog()          // []Entry
groups, total := csy_apidoc_util.Grouped()    // 按 Tag 分组
spec := csy_apidoc_util.BuildOpenAPI(csy_apidoc_util.OpenAPIOptions{
    Title: "my api",
}, entries)
```

## 类型

- `Entry`：Method / Path / Tag / Summary / Description / Login / Body / Query
- `Param`：Name / Required / Desc
- `Group`：Name / Items

新增接口就在 `Catalog()` 里加一行；分组顺序由 `tagOrder` 决定，未列出的 Tag 自动排后面。