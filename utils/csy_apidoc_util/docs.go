// Package csy_apidoc_util 是可复用的「接口文档」数据源：
// 一份接口清单（方法 / 路径 / 分组 / 说明 / 示例请求体 / 查询参数 / 是否要登录），
// 列表页、搜索、OpenAPI(swagger.json)、Knife4j 页面都由这一份生成，避免文档和实现各写一遍。
//
// 清单有两种来源：
//
//   - 手写清单 Catalog()：对外提供、需要逐条写说明的接口（如 ts_scrip_global_api_site）；
//   - 路由表生成 CatalogFromGin()：自己的服务 / 面板，接口就是代码里注册的那些。
//
// 注册到宿主项目：
//
//	// 手写清单
//	csy_apidoc_util.RApi(r.Group("/apidocs"), csy_apidoc_util.Options{Title: "site API", CookieName: "gapi_auth"})
//
//	// 路由表生成（清单每次请求现取）
//	csy_apidoc_util.RApiWith(r.Group("/apidocs"), csy_apidoc_util.Options{Title: "panel API"},
//	    func() []csy_apidoc_util.Entry {
//	        return csy_apidoc_util.CatalogFromGin(engine, csy_apidoc_util.GinOptions{Prefixes: []string{"/api"}})
//	    })
//
//	// Knife4j 页面 + swagger.json 挂在同一前缀下
//	csy_apidoc_util.MountKnife4j(r.Group("/apidocs"), "/ui", "panel", spec)
//
// 注册后得到 GET .../list（分组清单）和 GET .../openapi（OpenAPI 3.0）。
package csy_apidoc_util

import (
	"net/http"
	"strings"

	"github.com/front-ck996/csy/define_api"
	"github.com/gin-gonic/gin"
)

// Param 一个查询参数
type Param struct {
	Name     string `json:"name"`
	Required bool   `json:"required"`
	Desc     string `json:"desc"`
}

// Entry 一条接口
type Entry struct {
	Method      string  `json:"method"`
	Path        string  `json:"path"`
	Tag         string  `json:"tag"`
	Summary     string  `json:"summary"`
	Description string  `json:"description"`
	Login       bool    `json:"login"`
	Body        string  `json:"body"`
	Query       []Param `json:"query"`
}

// Group 一组接口（按 Tag 归组）
type Group struct {
	Name  string  `json:"name"`
	Items []Entry `json:"items"`
}

// tagOrder 分组展示顺序；不在列表里的 Tag 自动排到后面
var tagOrder = []string{"认证", "微信", "工具", "系统", "文档"}

// Catalog 接口清单的唯一数据源。
func Catalog() []Entry {
	return []Entry{
		{Method: "GET", Path: "/login", Tag: "认证", Summary: "登录页", Login: false},
		{Method: "POST", Path: "/login", Tag: "认证", Summary: "账号密码登录", Description: "密码为「固定前缀 + 当天 YYYYMMDD」，每天变化。", Login: false, Body: `{"username":"admin","password":"GlobalApiSite@Admin-Login-YYYYMMDD"}`},
		{Method: "POST", Path: "/logout", Tag: "认证", Summary: "退出登录", Login: false},
		{Method: "GET", Path: "/quick.login.023", Tag: "认证", Summary: "快速登录", Description: "仅内网使用，写入登录 cookie 后跳转首页。", Login: false},
		{Method: "GET", Path: "/", Tag: "认证", Summary: "控制台首页", Login: true},

		{Method: "GET", Path: "/wx/gzh/menu", Tag: "微信", Summary: "自定义菜单页面", Login: true},
		{Method: "GET", Path: "/wx/gzh/signature", Tag: "微信", Summary: "JS-SDK 签名页面", Login: true},
		{Method: "GET", Path: "/wx/gzh/signature.json", Tag: "微信", Summary: "生成 JS-SDK 签名", Description: "用公众号 AppID/AppSecret 获取 jsapi_ticket，再对页面 URL 签名。可用 X-Wx-AppId 请求头选择公众号。", Login: true, Query: []Param{{Name: "url", Required: true, Desc: "页面完整地址，不含 #"}}},
		{Method: "GET", Path: "/wx/gzh/js-signature", Tag: "微信", Summary: "生成 JS-SDK 签名（公开）", Description: "供 H5 页面直接调用，不需要登录；appId 可选，默认第一个公众号。", Login: false, Query: []Param{{Name: "url", Required: true, Desc: "页面完整地址，不含 #"}, {Name: "appId", Desc: "公众号 AppID"}}},
		{Method: "GET", Path: "/wx/gzh/accounts", Tag: "微信", Summary: "公众号列表", Description: "返回公众号 ID、名称、AppID，AppSecret 已脱敏。", Login: true},
		{Method: "POST", Path: "/wx/gzh/account.save", Tag: "微信", Summary: "新增 / 编辑公众号", Login: true, Body: `{"id":0,"name":"默认公众号","appId":"wx...","appSecret":"..."}`},
		{Method: "POST", Path: "/wx/gzh/account.delete", Tag: "微信", Summary: "删除公众号及其草稿", Login: true, Body: `{"id":1}`},
		{Method: "POST", Path: "/wx/gzh/menu.get", Tag: "微信", Summary: "读取线上菜单", Login: true, Body: `{}`},
		{Method: "POST", Path: "/wx/gzh/menu.create", Tag: "微信", Summary: "发布菜单到微信", Login: true, Body: `{"menuJson":"{...}"}`},
		{Method: "POST", Path: "/wx/gzh/menu.delete", Tag: "微信", Summary: "删除全部线上菜单", Login: true},
		{Method: "POST", Path: "/wx/gzh/menu.draft.get", Tag: "微信", Summary: "读取本地菜单草稿", Login: true},
		{Method: "POST", Path: "/wx/gzh/menu.draft.save", Tag: "微信", Summary: "保存菜单草稿到 SQLite", Login: true, Body: `{"menuJson":"{...}"}`},
		{Method: "GET", Path: "/wx/gzh/menu.history", Tag: "微信", Summary: "菜单操作记录", Description: "最近 30 条操作审计。", Login: true},

		{Method: "GET", Path: "/tools/pdf", Tag: "工具", Summary: "PDF 合并页面", Login: true},
		{Method: "POST", Path: "/tools/pdf/merge", Tag: "工具", Summary: "合并并下载 PDF", Description: "multipart/form-data，可上传多个 PDF。", Login: true},
		{Method: "POST", Path: "/tools/image/compress", Tag: "工具", Summary: "压缩图片", Description: "multipart/form-data 上传一张图（≤25MB），可选 quality=50~100（默认 92），生成 1920/1280/800/400 四种宽度（只缩不放，等于原宽时保留「原尺寸」档）；文件落在 data/tmp/image-compress/<token>/，3 天后由后台任务删除。", Login: true},
		{Method: "GET", Path: "/tools/image/compress/download", Tag: "工具", Summary: "下载压缩后的图片", Description: "参数 token、name，返回附件；不存在或过期返回错误。", Login: true},
		{Method: "POST", Path: "/tools/image/compress/clean", Tag: "工具", Summary: "立即清理过期临时图片", Description: "删除超过 3 天的 token 目录，返回删除数量。", Login: true},
		{Method: "GET", Path: "/tools/image/compress/history", Tag: "工具", Summary: "压缩历史记录", Description: "列出 data/tmp/image-compress 下未过期的记录（含档位、画质、生成时间、剩余天数），按时间倒序，最多 50 条。", Login: true},
		{Method: "POST", Path: "/tools/image/compress/activate", Tag: "工具", Summary: "复用并重置有效期", Description: "把该记录的临时目录 mtime 刷新为当前时间，过期时间顺延 3 天。Body: {\"token\":\"...\"}。", Login: true},
		{Method: "POST", Path: "/tools/image/compress/delete", Tag: "工具", Summary: "删除一条压缩记录", Description: "立即删除该 token 的临时目录。Body: {\"token\":\"...\"}。", Login: true},
		{Method: "GET", Path: "/tools/android", Tag: "工具", Summary: "安卓模拟器页面", Login: true},
		{Method: "GET", Path: "/tools/android/list", Tag: "工具", Summary: "模拟器列表", Login: true},
		{Method: "POST", Path: "/tools/android/launch", Tag: "工具", Summary: "启动模拟器", Login: true, Body: `{"name":"avd-name"}`},
		{Method: "POST", Path: "/tools/android/apk", Tag: "工具", Summary: "解析 APK 信息", Login: true},
		{Method: "GET", Path: "/tools/android/create-options", Tag: "工具", Summary: "可创建的系统镜像 / 预设", Login: true},
		{Method: "POST", Path: "/tools/android/create", Tag: "工具", Summary: "创建模拟器", Login: true},
		{Method: "POST", Path: "/tools/android/delete", Tag: "工具", Summary: "删除模拟器", Login: true, Body: `{"name":"avd-name"}`},
		{Method: "GET", Path: "/tools/dev", Tag: "工具", Summary: "开发工具箱页面", Login: true},
		{Method: "GET", Path: "/tools/frp", Tag: "工具", Summary: "FRP 映射页面", Login: true},
		{Method: "GET", Path: "/tools/frp/status", Tag: "工具", Summary: "FRP 运行状态", Login: true},
		{Method: "GET", Path: "/tools/frp/logs", Tag: "工具", Summary: "FRP 运行日志", Description: "最近 800 行。", Login: true},
		{Method: "POST", Path: "/tools/frp/logs/clear", Tag: "工具", Summary: "清空 FRP 日志", Login: true},
		{Method: "GET", Path: "/tools/frp/config", Tag: "工具", Summary: "读取 FRP 配置", Description: "配置来自 SQLite。", Login: true},
		{Method: "POST", Path: "/tools/frp/config", Tag: "工具", Summary: "保存 FRP 配置", Description: "端口映射可以为空，空配置保存时会停止 FRP。", Login: true, Body: `{"config":{"serverAddr":"","serverPort":9300,"auth":{"token":""},"proxies":[]}}`},
		{Method: "POST", Path: "/tools/frp/start", Tag: "工具", Summary: "启动 FRP", Login: true},
		{Method: "POST", Path: "/tools/frp/stop", Tag: "工具", Summary: "停止 FRP", Login: true},
		{Method: "POST", Path: "/tools/frp/restart", Tag: "工具", Summary: "重启 FRP", Login: true},
		{Method: "GET", Path: "/tools/projects", Tag: "工具", Summary: "项目列表页面", Login: true},
		{Method: "POST", Path: "/tools/browsers/index", Tag: "工具", Summary: "低版本浏览器索引", Description: "Body: {user,pass}（账号密码只随请求发送，不落库）。拉取远端 Chromium 索引，按「内核版本 + 架构」去重，返回年份/内核/架构/安卓版本/WebView 内核/大小/下载地址，并标记本地是否已下载。索引地址存 SQLite 环境变量 BROWSERS_INDEX_URL。", Login: true},
		{Method: "POST", Path: "/tools/browsers/index/url", Tag: "工具", Summary: "保存索引地址", Description: "Body: {url}；写入 SQLite 环境变量 BROWSERS_INDEX_URL，传空则恢复默认。", Login: true},
		{Method: "POST", Path: "/tools/browsers/download", Tag: "工具", Summary: "下载并解压指定版本", Description: "Body: {tag,revision,file,user,pass}；服务端带 Basic Auth 拉 zip 到 data/browsers，解压到 <tag> 目录。", Login: true},
		{Method: "GET", Path: "/tools/browsers/download/status", Tag: "工具", Summary: "下载进度", Description: "参数 job；返回 state（downloading/extracting/done/error）、percent、message。", Login: true},
		{Method: "GET", Path: "/tools/projects/icon.svg", Tag: "工具", Summary: "项目图标（favicon）", Description: "生成「项目名首字 + 颜色」的 SVG，供项目页面区分标签页；参数 id、name。", Login: false},
		{Method: "GET", Path: "/tools/projects/list", Tag: "工具", Summary: "项目列表和运行状态", Login: true},
		{Method: "POST", Path: "/tools/projects/save", Tag: "工具", Summary: "新增 / 编辑项目", Description: "项目配置保存在 SQLite。", Login: true, Body: `{"project":{"id":0,"name":"项目名","executeDir":"D:\\project\\dist","mode":"static","prefix":"/","openPath":"/","port":3000,"host":"0.0.0.0","https":false,"proxies":[{"target":"http://127.0.0.1:8080","prefixes":["/api","/ossfile"]}]}}`},
		{Method: "POST", Path: "/tools/projects/delete", Tag: "工具", Summary: "删除项目", Login: true, Body: `{"id":1}`},
		{Method: "POST", Path: "/tools/projects/doc", Tag: "工具", Summary: "保存项目文档", Description: "只更新 Markdown 文档（front_projects.doc），不影响项目运行状态；单条上限 512KB。", Login: true, Body: `{"id":1,"doc":"# 项目说明\n\n- 部署目录：D:\\project\\dist"}`},
		{Method: "POST", Path: "/tools/projects/start", Tag: "工具", Summary: "启动项目静态服务", Login: true, Body: `{"id":1}`},
		{Method: "POST", Path: "/tools/projects/stop", Tag: "工具", Summary: "停止项目静态服务", Login: true, Body: `{"id":1}`},
		{Method: "GET", Path: "/tools/projects/status", Tag: "工具", Summary: "项目运行状态", Login: true},
		{Method: "GET", Path: "/tools/projects/mocks/list", Tag: "工具", Summary: "接口拦截规则列表", Description: "命中规则的请求直接返回固定响应，不再代理到上游。", Login: true},
		{Method: "POST", Path: "/tools/projects/mocks/save", Tag: "工具", Summary: "新增 / 编辑接口拦截", Description: "Content-Type 为 JSON 时会校验响应体格式。", Login: true, Body: `{"mock":{"id":0,"projectId":1,"method":"GET","path":"/api/user/info","matchMode":"exact","queryContains":"","status":200,"contentType":"application/json; charset=utf-8","body":"{\"code\":200,\"data\":[]}","enabled":true,"note":""}}`},
		{Method: "POST", Path: "/tools/projects/mocks/delete", Tag: "工具", Summary: "删除接口拦截", Login: true, Body: `{"projectId":1,"id":1}`},
		{Method: "GET", Path: "/tools/network", Tag: "工具", Summary: "网络配置页面", Login: true},
		{Method: "GET", Path: "/tools/network/adapters", Tag: "工具", Summary: "网卡与 IP 配置", Login: true},
		{Method: "POST", Path: "/tools/network/ip", Tag: "工具", Summary: "设置静态 IP / DHCP", Login: true},
		{Method: "POST", Path: "/tools/network/mac", Tag: "工具", Summary: "修改网卡 MAC", Login: true},
		{Method: "POST", Path: "/tools/network/mac/auto", Tag: "工具", Summary: "恢复默认 MAC", Login: true},
		{Method: "POST", Path: "/tools/network/dns", Tag: "工具", Summary: "设置 DNS", Login: true},
		{Method: "POST", Path: "/tools/network/open-settings", Tag: "工具", Summary: "打开 Windows 网络设置", Login: true},
		{Method: "GET", Path: "/tools/network/routes", Tag: "工具", Summary: "路由表（全部字段）", Login: true},
		{Method: "GET", Path: "/tools/network/route/print", Tag: "工具", Summary: "route print（支持通配符过滤）", Login: true, Query: []Param{{Name: "filter", Desc: "例如 192.168.*"}}},
		{Method: "POST", Path: "/tools/network/route/add", Tag: "工具", Summary: "添加路由（支持永久路由）", Login: true, Body: `{"destination":"172.18.94.0/24","gateway":"10.59.201.1","ifIndex":15,"metric":0,"persistent":true}`},
		{Method: "POST", Path: "/tools/network/route/delete", Tag: "工具", Summary: "删除路由", Login: true, Body: `{"destination":"172.18.94.27"}`},
		{Method: "GET", Path: "/tools/commands", Tag: "工具", Summary: "常用命令页面", Login: true},
		{Method: "GET", Path: "/tools/commands/list", Tag: "工具", Summary: "预设命令列表", Login: true},
		{Method: "POST", Path: "/tools/commands/run", Tag: "工具", Summary: "执行常用命令（注入代理环境变量）", Login: true, Body: `{"key":"ipconfig"}`},
		{Method: "POST", Path: "/tools/commands/port-check", Tag: "工具", Summary: "测试 TCP 端口是否开放", Login: true, Body: `{"host":"192.168.1.10","port":8080,"timeoutMs":3000}`},
		{Method: "GET", Path: "/tools/troubleshoot/list", Tag: "工具", Summary: "本机疑难杂症修复项列表", Login: true},
		{Method: "POST", Path: "/tools/troubleshoot/run", Tag: "工具", Summary: "执行疑难杂症修复（需管理员的自动走 UAC）", Login: true, Body: `{"key":"ime-restart"}`},
		{Method: "GET", Path: "/tools/everything/status", Tag: "工具", Summary: "Everything 状态（DLL / 服务 / 索引）", Login: true},
		{Method: "GET", Path: "/tools/everything/config", Tag: "工具", Summary: "读取 Everything 目录 / DLL 路径配置", Login: true},
		{Method: "POST", Path: "/tools/everything/config", Tag: "工具", Summary: "保存 Everything 目录或 DLL 路径并重连", Login: true, Body: `{"path":"C:\\Program Files\\Everything"}`},
		{Method: "GET", Path: "/tools/everything/search", Tag: "工具", Summary: "Everything 文件搜索（支持限定目录）", Login: true, Query: []Param{{Name: "q", Desc: "关键字，可用 Everything 语法"}, {Name: "path", Desc: "限定搜索目录"}, {Name: "limit", Desc: "返回条数，默认 200，最大 2000"}, {Name: "sort", Desc: "name / path / size / mtime"}, {Name: "regex", Desc: "1 表示按正则搜索"}}},
		{Method: "POST", Path: "/tools/everything/reveal", Tag: "工具", Summary: "在资源管理器打开 / 选中搜索结果", Login: true, Body: `{"path":"D:\\demo.txt"}`},
		{Method: "GET", Path: "/tools/content-search/status", Tag: "工具", Summary: "ripgrep 状态（是否可用 / 版本）", Login: true},
		{Method: "POST", Path: "/tools/content-search/config", Tag: "工具", Summary: "保存 rg.exe 路径", Login: true, Body: `{"path":"D:\\by_liujun\\soft\\ripgrep\\rg.exe"}`},
		{Method: "GET", Path: "/tools/content-search/search", Tag: "工具", Summary: "文件内容搜索（ripgrep）", Login: true, Query: []Param{{Name: "q", Required: true, Desc: "关键字或正则"}, {Name: "path", Required: true, Desc: "搜索目录，D:\\ 表示整盘"}, {Name: "regex", Desc: "1 表示按正则"}, {Name: "ignoreCase", Desc: "1 忽略大小写"}, {Name: "glob", Desc: "文件名过滤，如 *.go,*.vue"}, {Name: "all", Desc: "1 连 .gitignore 忽略的文件一起搜"}, {Name: "exclude", Desc: "忽略的目录，逗号分隔，如 node_modules,dist"}, {Name: "limit", Desc: "最多条数，默认 300，最大 2000"}}},
		{Method: "GET", Path: "/tools/content-search/filters", Tag: "工具", Summary: "内容搜索的忽略目录 / 文件类型", Login: true},
		{Method: "POST", Path: "/tools/content-search/filters", Tag: "工具", Summary: "保存忽略目录 / 文件类型", Login: true, Body: `{"excludes":["node_modules","dist","build"],"globs":["*.go","*.vue","*.ts"]}`},
		{Method: "GET", Path: "/tools/files/read", Tag: "工具", Summary: "读取文本文件（Ace 编辑器查看命中行）", Login: true, Query: []Param{{Name: "path", Required: true, Desc: "文件绝对路径"}, {Name: "maxBytes", Desc: "最多读取字节，默认 1MB，上限 5MB"}}},
		{Method: "POST", Path: "/file/save", Tag: "工具", Summary: "前端项目文件保存", Description: "header X-File-Save-Token 校验（token/roots 配在根目录 file_save_roots.json）；frontKey 先查该文件 roots 映射，再匹配项目管理；dir/name 不允许越出根目录（拒绝 ..、绝对路径、盘符、UNC）。", Login: false, Body: `{"frontKey":"origin-maptalk-three-package","dir":"0006_流体模拟/区域数据","name":"x.geojson","content":"{}","overwrite":true}`},
		{Method: "GET", Path: "/tools/flutter/config", Tag: "工具", Summary: "Flutter SDK 根目录", Login: true},
		{Method: "POST", Path: "/tools/flutter/config", Tag: "工具", Summary: "保存 Flutter SDK 根目录", Login: true, Body: `{"root":"D:\\by_liujun\\soft\\flutter"}`},
		{Method: "GET", Path: "/tools/flutter/releases", Tag: "工具", Summary: "可下载的 Flutter Windows 版本", Login: true, Query: []Param{{Name: "channel", Desc: "stable / beta / all"}, {Name: "refresh", Desc: "1 强制刷新缓存"}}},
		{Method: "GET", Path: "/tools/flutter/installed", Tag: "工具", Summary: "已解压的 Flutter SDK 列表", Login: true},
		{Method: "POST", Path: "/tools/flutter/download", Tag: "工具", Summary: "下载并解压 Flutter SDK（后台任务）", Login: true, Body: `{"version":"3.24.0"}`},
		{Method: "GET", Path: "/tools/flutter/task", Tag: "工具", Summary: "下载 / 解压进度", Login: true, Query: []Param{{Name: "id", Desc: "任务 id，不传返回最近一个"}}},
		{Method: "POST", Path: "/tools/flutter/cancel", Tag: "工具", Summary: "取消下载 / 解压", Login: true, Query: []Param{{Name: "id", Required: true}}},
		{Method: "GET", Path: "/tools/flutter/path", Tag: "工具", Summary: "当前生效 SDK / 系统+用户 PATH 里的 flutter bin", Login: true},
		{Method: "POST", Path: "/tools/flutter/path", Tag: "工具", Summary: "把指定 SDK 的 bin 注入系统+用户 PATH（设为默认，新终端生效）", Login: true, Body: `{"path":"D:\\by_liujun\\soft\\flutter\\3.24.4"}`},
		{Method: "POST", Path: "/tools/flutter/path/clear", Tag: "工具", Summary: "从系统+用户 PATH 移除 flutter bin", Login: true},
		{Method: "GET", Path: "/tools/projects/flutter/info", Tag: "工具", Summary: "Flutter 项目信息（目录 / 当前 SDK / 已装 SDK 列表）", Login: true, Query: []Param{{Name: "id", Required: true}}},
		{Method: "POST", Path: "/tools/projects/flutter/sdk", Tag: "工具", Summary: "给单个项目指定 Flutter SDK", Login: true, Body: `{"id":1,"sdkDir":"D:\\flutter\\3.24.4"}`},
		{Method: "POST", Path: "/tools/projects/flutter/exec", Tag: "工具", Summary: "执行项目 flutter 命令（pubget / build-web / build-apk / build-apk-debug / clean / create / custom）", Login: true, Body: `{"id":1,"action":"pubget"}`},
		{Method: "GET", Path: "/tools/projects/flutter/task", Tag: "工具", Summary: "项目 flutter 任务状态与输出", Login: true, Query: []Param{{Name: "id", Required: true}}},
		{Method: "GET", Path: "/tools/projects/flutter/stream", Tag: "工具", Summary: "项目 flutter 任务实时输出（SSE：chunk / done 事件）", Login: true, Query: []Param{{Name: "id", Required: true}, {Name: "offset", Desc: "已收到的字节数，默认 0"}}},
		{Method: "GET", Path: "/tools/projects/flutter/apks", Tag: "工具", Summary: "列出已打包的 APK（dist / flutter-apk）", Login: true, Query: []Param{{Name: "id", Required: true}}},
		{Method: "GET", Path: "/tools/projects/flutter/adb-devices", Tag: "工具", Summary: "adb devices -l 设备列表", Login: true},
		{Method: "POST", Path: "/tools/projects/flutter/install", Tag: "工具", Summary: "adb install -r 安装 APK 到指定设备", Login: true, Body: `{"id":1,"apk":"D:\\app\\android\\dist\\x-release.apk","serial":"10AD5X2YFB003TD"}`},
		{Method: "GET", Path: "/tools/projects/java/info", Tag: "工具", Summary: "Java 项目信息（自动识别 Maven / Gradle、JDK）", Login: true, Query: []Param{{Name: "id", Required: true}}},
		{Method: "POST", Path: "/tools/projects/java/exec", Tag: "工具", Summary: "执行 Java 常用命令（compile / package / test / run / clean / custom）", Login: true, Body: `{"id":1,"action":"package"}`},
		{Method: "GET", Path: "/tools/projects/harmony/info", Tag: "工具", Summary: "鸿蒙工程信息（DevEco 工具链 / 设备 / HAP 产物）", Login: true, Query: []Param{{Name: "id", Required: true}}},
		{Method: "POST", Path: "/tools/projects/harmony/exec", Tag: "工具", Summary: "执行鸿蒙命令（sync / build-debug / build-release / clean / devices / install / custom）", Login: true, Body: `{"id":1,"action":"build-debug"}`},
		{Method: "GET", Path: "/tools/projects/harmony/task", Tag: "工具", Summary: "鸿蒙任务状态与输出", Login: true, Query: []Param{{Name: "id", Required: true}}},
		{Method: "GET", Path: "/tools/projects/harmony/stream", Tag: "工具", Summary: "鸿蒙任务实时输出（SSE）", Login: true, Query: []Param{{Name: "id", Required: true}, {Name: "offset", Desc: "已收到的字节数，默认 0"}}},
		{Method: "POST", Path: "/tools/projects/harmony/cancel", Tag: "工具", Summary: "取消鸿蒙任务", Login: true, Query: []Param{{Name: "id", Required: true}}},
		{Method: "GET", Path: "/tools/projects/java/task", Tag: "工具", Summary: "Java 任务状态与输出", Login: true, Query: []Param{{Name: "id", Required: true}}},
		{Method: "GET", Path: "/tools/projects/java/stream", Tag: "工具", Summary: "Java 任务实时输出（SSE：chunk / done 事件）", Login: true, Query: []Param{{Name: "id", Required: true}, {Name: "offset", Desc: "已收到的字节数，默认 0"}}},
		{Method: "POST", Path: "/tools/projects/java/cancel", Tag: "工具", Summary: "取消 Java 任务（按进程树杀）", Login: true, Query: []Param{{Name: "id", Required: true}}},
		{Method: "POST", Path: "/tools/projects/java/config", Tag: "工具", Summary: "保存项目级 JDK / Maven settings / 本地仓库（空=自动识别）", Login: true, Body: `{"id":1,"javaHome":"D:\\\\jdk21","mavenSettings":"D:\\\\maven\\\\settings.xml","mavenRepo":"D:\\\\Repository\\\\mavenRepository"}`},
		{Method: "GET", Path: "/tools/projects/java/artifacts", Tag: "工具", Summary: "列出打包产物 jar（target/*.jar、build/libs/*.jar）", Login: true, Query: []Param{{Name: "id", Required: true}}},
		{Method: "POST", Path: "/tools/projects/java/run-jar", Tag: "工具", Summary: "本地运行 jar（后台任务，输出走 /java/stream）", Login: true, Body: `{"id":1,"jar":"D:\\\\proj\\\\target\\\\app.jar","args":"--server.port=8081"}`},
		{Method: "POST", Path: "/tools/projects/flutter/cancel", Tag: "工具", Summary: "取消项目 flutter 任务", Login: true, Query: []Param{{Name: "id", Required: true}}},
		{Method: "POST", Path: "/tools/projects/flutter/logo", Tag: "工具", Summary: "一键换 Logo：上传一张图，自动生成各尺寸图标写进项目", Description: "multipart/form-data：id=项目ID，file=图片（png/jpg/webp/gif，≤40MB），targets=android,ios,web（逗号分隔，默认 android,web）。直接覆盖，不生成 .bak，并清理 res 下历史 .bak。", Login: true},
		{Method: "POST", Path: "/tools/projects/flutter/splash", Tag: "工具", Summary: "配置启动页：纯色 / 渐变 / 背景图 + 可调大小位置的 logo（Android 含 Android 12 启动画面 / iOS LaunchScreen）", Description: "multipart/form-data：id=项目ID，bgMode=color|gradient|image，color=#RRGGBB（兜底色），gradientFrom/gradientTo=#RRGGBB，gradientAngle=0/45/90/.../315（CSS 角度，0=向上），file=logo（可空），bg=背景图（bgMode=image 时用），logoWidth=占屏宽百分比 10~80，logoAlign=top|center|bottom，targets=android,ios。资源由 flutter_native_splash 生成（项目需依赖该包，否则退回内置生成器）。", Login: true},
		{Method: "GET", Path: "/tools/projects/flutter/splash/asset", Tag: "工具", Summary: "预览用：返回项目现有的启动页背景图 / logo", Login: true, Query: []Param{{Name: "id", Required: true}, {Name: "kind", Desc: "bg 或 logo，默认 logo"}}},
		{Method: "GET", Path: "/tools/projects/flutter/android/info", Tag: "工具", Summary: "安卓工程信息：包名 / 证书 / gradle 类型", Login: true, Query: []Param{{Name: "id", Required: true}}},
		{Method: "POST", Path: "/tools/projects/flutter/android/package", Tag: "工具", Summary: "一键改包名（namespace / applicationId / Kotlin 源码目录）", Login: true, Body: `{"id":1,"package":"com.acme.weather"}`},
		{Method: "POST", Path: "/tools/projects/flutter/android/keystore", Tag: "工具", Summary: "生成签名证书（单 App：.jks + key.properties；多 App：apps/signing/<id>.jks 并刷新 apps.gradle）", Login: true, Body: `{"id":1,"app":"changzhi","alias":"changzhi","password":"123456","keyPassword":"123456","validity":10000,"cn":"Changzhi","ou":"Dev","org":"Acme","city":"Changzhi","province":"Shanxi","country":"CN","force":false}`},
		{Method: "POST", Path: "/tools/projects/flutter/app", Tag: "工具", Summary: "多 App 工程切换当前 App 标签（apps/apps.yaml 的 id）", Login: true, Body: `{"id":1,"app":"changzhi"}`},
		{Method: "GET", Path: "/tools/projects/flutter/devices", Tag: "工具", Summary: "项目可用的 Flutter 设备（flutter devices --machine）", Login: true, Query: []Param{{Name: "id", Required: true}}},
		{Method: "GET", Path: "/tools/projects/code/tree", Tag: "工具", Summary: "项目文件树（懒加载一层，跳过 .git/node_modules/build）", Login: true, Query: []Param{{Name: "id", Required: true}, {Name: "path", Desc: "绝对路径或相对项目根目录，空=根"}}},
		{Method: "GET", Path: "/tools/projects/code/read", Tag: "工具", Summary: "读项目文本文件（≤4MB，自动识别 GBK）", Login: true, Query: []Param{{Name: "id", Required: true}, {Name: "path", Required: true}}},
		{Method: "POST", Path: "/tools/projects/code/save", Tag: "工具", Summary: "保存项目文件（第一次覆盖前留 .bak，res 目录不留；并记录修改历史）", Login: true, Body: `{"id":1,"path":"D:\\\\proj\\\\lib\\\\main.dart","content":"..."}`},
		{Method: "GET", Path: "/tools/projects/code/history", Tag: "工具", Summary: "某个文件的修改历史（新的在前，每文件最多 100 条）", Login: true, Query: []Param{{Name: "id", Required: true}, {Name: "path", Required: true}, {Name: "limit", Desc: "默认 100"}}},
		{Method: "GET", Path: "/tools/projects/code/history/item", Tag: "工具", Summary: "取某个历史版本的完整内容", Login: true, Query: []Param{{Name: "id", Required: true}, {Name: "revId", Required: true}}},
		{Method: "GET", Path: "/tools/projects/code/history/recent", Tag: "工具", Summary: "最近改过的文件（按最后修改时间倒序）", Login: true, Query: []Param{{Name: "id", Required: true}, {Name: "limit", Desc: "默认 50"}}},
		{Method: "POST", Path: "/tools/projects/code/history/restore", Tag: "工具", Summary: "回滚到某个历史版本（回滚也会记一条新历史）", Login: true, Body: `{"id":1,"revId":12}`},
		{Method: "GET", Path: "/tools/projects/code/file", Tag: "工具", Summary: "预览项目文件（图片/视频/PDF 等，支持 Range）", Login: true, Query: []Param{{Name: "id", Required: true}, {Name: "path", Required: true}, {Name: "inline", Desc: "1 浏览器内联打开"}}},
		{Method: "GET", Path: "/tools/projects/code/search", Tag: "工具", Summary: "项目内搜索（文件名 / 内容，可限定目录、排除文件夹）", Login: true, Query: []Param{{Name: "id", Required: true}, {Name: "q", Required: true}, {Name: "mode", Desc: "name（默认）/ content"}, {Name: "dir", Desc: "限定项目内相对目录，空=全项目"}, {Name: "exclude", Desc: `排除项 JSON 数组，如 ["build","lib/generated"]`}}},
		{Method: "POST", Path: "/tools/projects/code/open", Tag: "工具", Summary: "用系统默认程序打开项目文件；reveal=true 在资源管理器选中", Login: true, Body: `{"id":1,"path":"D:\\\\proj\\\\a.pdf","reveal":false}`},
		{Method: "POST", Path: "/tools/projects/code/copy", Tag: "工具", Summary: "复制文件/目录到项目内某个目录（重名自动加「- 副本」）", Login: true, Body: `{"id":1,"from":"D:\\\\any\\\\x.png","toDir":"D:\\\\proj\\\\assets"}`},
		{Method: "POST", Path: "/tools/projects/code/rename", Tag: "工具", Summary: "项目内重命名", Login: true, Body: `{"id":1,"path":"D:\\\\proj\\\\a.txt","name":"b.txt"}`},
		{Method: "POST", Path: "/tools/projects/code/mkdir", Tag: "工具", Summary: "项目内新建文件夹", Login: true, Body: `{"id":1,"dir":"D:\\\\proj","name":"assets"}`},
		{Method: "POST", Path: "/tools/clipboard/files", Tag: "工具", Summary: "把文件放进系统剪贴板（可在资源管理器直接粘贴）", Login: true, Body: `{"paths":["D:\\\\proj\\\\pubspec.yaml"]}`},
		{Method: "GET", Path: "/tools/clipboard/files", Tag: "工具", Summary: "读系统剪贴板里的文件列表", Login: true},
		{Method: "GET", Path: "/tools/library/config", Tag: "工具", Summary: "素材库根目录", Login: true},
		{Method: "POST", Path: "/tools/library/config", Tag: "工具", Summary: "设置素材库根目录（必须已存在的目录）", Login: true, Body: `{"root":"D:\\素材"}`},
		{Method: "GET", Path: "/tools/library/list", Tag: "工具", Summary: "列目录（限制在根目录内）", Login: true, Query: []Param{{Name: "path", Desc: "绝对路径或相对根目录，默认根目录"}, {Name: "q", Desc: "按文件名过滤"}, {Name: "hidden", Desc: "1 显示隐藏文件"}}},
		{Method: "GET", Path: "/tools/library/stat", Tag: "工具", Summary: "单个文件信息", Login: true, Query: []Param{{Name: "path", Required: true}}},
		{Method: "GET", Path: "/tools/library/file", Tag: "工具", Summary: "读取文件（支持 Range，可预览/下载）", Login: true, Query: []Param{{Name: "path", Required: true}, {Name: "download", Desc: "1 强制下载"}, {Name: "inline", Desc: "1 浏览器内联打开"}}},
		{Method: "GET", Path: "/tools/library/text", Tag: "工具", Summary: "文本类文件内容（≤4MB）", Login: true, Query: []Param{{Name: "path", Required: true}}},
		{Method: "GET", Path: "/tools/library/search", Tag: "工具", Summary: "全库按文件名搜索", Login: true, Query: []Param{{Name: "q", Required: true}, {Name: "limit", Desc: "默认 200，上限 1000"}}},
		{Method: "POST", Path: "/tools/library/open", Tag: "工具", Summary: "用系统默认程序打开 / 在文件夹中显示", Login: true, Body: `{"path":"D:\\素材\\a.pdf","reveal":false}`},
		{Method: "POST", Path: "/tools/library/mkdir", Tag: "工具", Summary: "新建文件夹", Login: true, Body: `{"dir":"D:\\素材","name":"新建文件夹"}`},
		{Method: "POST", Path: "/tools/library/rename", Tag: "工具", Summary: "重命名", Login: true, Body: `{"path":"D:\\素材\\a.pdf","name":"b.pdf"}`},
		{Method: "POST", Path: "/tools/library/delete", Tag: "工具", Summary: "永久删除（需要 force=true）", Login: true, Body: `{"path":"D:\\素材\\a.pdf","force":true}`},
		{Method: "GET", Path: "/tools/java/list", Tag: "工具", Summary: "本机 JDK 列表（版本 / 厂商 / 是否当前）", Login: true},
		{Method: "GET", Path: "/tools/java/info", Tag: "工具", Summary: "当前默认 JDK", Login: true},
		{Method: "POST", Path: "/tools/java/use", Tag: "工具", Summary: "设为默认 JDK（写 JAVA_HOME + PATH）", Login: true, Body: `{"path":"C:\\Users\\Administrator\\.jdks\\ms-17.0.18"}`},
		{Method: "GET", Path: "/tools/java/root", Tag: "工具", Summary: "JDK 下载目录", Login: true},
		{Method: "POST", Path: "/tools/java/root", Tag: "工具", Summary: "保存 JDK 下载目录", Login: true, Body: `{"root":"D:\\by_liujun\\soft\\java"}`},
		{Method: "GET", Path: "/tools/java/releases", Tag: "工具", Summary: "可下载的 JDK（Adoptium Temurin，默认读本地缓存）", Login: true, Query: []Param{{Name: "refresh", Desc: "1 强制联网刷新"}}},
		{Method: "POST", Path: "/tools/java/download", Tag: "工具", Summary: "下载并解压 JDK（后台任务）", Login: true, Body: `{"url":"https://...zip","name":"temurin-17.0.21"}`},
		{Method: "GET", Path: "/tools/java/task", Tag: "工具", Summary: "JDK 下载进度", Login: true, Query: []Param{{Name: "id", Desc: "不传返回最近一个"}}},
		{Method: "POST", Path: "/tools/java/cancel", Tag: "工具", Summary: "取消 JDK 下载", Login: true, Query: []Param{{Name: "id", Required: true}}},
		{Method: "POST", Path: "/tools/java/delete", Tag: "工具", Summary: "删除 JDK（仅限下载目录内）", Login: true, Body: `{"path":"D:\\by_liujun\\soft\\java\\temurin-17.0.21"}`},
		{Method: "GET", Path: "/tools/gradle/info", Tag: "工具", Summary: "已缓存的 Gradle 发行版 + GRADLE_USER_HOME", Login: true},
		{Method: "GET", Path: "/tools/gradle/releases", Tag: "工具", Summary: "可下载的 Gradle 版本（默认读本地缓存）", Login: true, Query: []Param{{Name: "refresh", Desc: "1 强制联网刷新"}}},
		{Method: "POST", Path: "/tools/gradle/download", Tag: "工具", Summary: "下载 Gradle 到 wrapper 缓存（自动按哈希目录放好）", Login: true, Body: `{"version":"9.5.0","type":"all"}`},
		{Method: "GET", Path: "/tools/gradle/task", Tag: "工具", Summary: "Gradle 下载进度", Login: true, Query: []Param{{Name: "id", Desc: "不传返回最近一个"}}},
		{Method: "POST", Path: "/tools/gradle/cancel", Tag: "工具", Summary: "取消 Gradle 下载", Login: true, Query: []Param{{Name: "id", Required: true}}},
		{Method: "POST", Path: "/tools/gradle/delete", Tag: "工具", Summary: "删除 wrapper 缓存里的 Gradle", Login: true, Body: `{"path":"D:\\by_liujun\\soft\\android\\gradle\\home\\wrapper\\dists\\gradle-9.5.0-all\\1rsjz3joo2ioxecfvvnmxyd43"}`},
		{Method: "POST", Path: "/tools/gradle/use-project", Tag: "工具", Summary: "把项目的 gradle-wrapper 指到指定版本（走镜像）", Login: true, Body: `{"projectDir":"D:\\code\\app","version":"9.5.0","type":"all"}`},
		{Method: "POST", Path: "/tools/flutter/java", Tag: "工具", Summary: "给某个 Flutter SDK 指定 JDK（空 = 跟随全局）", Login: true, Body: `{"name":"3.24.4","javaHome":"C:\\Users\\Administrator\\.jdks\\ms-17.0.18"}`},
		{Method: "POST", Path: "/tools/everything/process", Tag: "工具", Summary: "启动 / 停止 / 重启 everything.exe（不注册开机自启）", Login: true, Body: `{"action":"start"}`},
		{Method: "GET", Path: "/tools/search-history/list", Tag: "工具", Summary: "搜索历史（可带 mode=name|content）", Login: true},
		{Method: "POST", Path: "/tools/search-history/add", Tag: "工具", Summary: "记录一条搜索历史", Login: true, Body: `{"mode":"content","keyword":"handleFoo","path":"D:\\code"}`},
		{Method: "POST", Path: "/tools/search-history/delete", Tag: "工具", Summary: "删除一条搜索历史", Login: true, Body: `{"mode":"content","keyword":"handleFoo","path":"D:\\code"}`},
		{Method: "POST", Path: "/tools/search-history/clear", Tag: "工具", Summary: "清空搜索历史（可带 ?mode=）", Login: true},
		{Method: "GET", Path: "/tools/traceroute", Tag: "工具", Summary: "链路追踪页面", Login: true},
		{Method: "GET", Path: "/tools/traceroute/stream", Tag: "工具", Summary: "链路追踪实时输出（SSE）", Login: true, Query: []Param{{Name: "host", Required: true, Desc: "目标主机"}, {Name: "maxHops", Desc: "最大跳数，默认 30"}, {Name: "timeoutMs", Desc: "每跳超时毫秒，默认 1000"}}},
		{Method: "GET", Path: "/tools/commands/proxy", Tag: "工具", Summary: "读取命令行代理配置", Login: true},
		{Method: "POST", Path: "/tools/commands/proxy", Tag: "工具", Summary: "保存命令行代理配置", Login: true, Body: `{"httpProxy":"http://127.0.0.1:7890","httpsProxy":"http://127.0.0.1:7890","noProxy":"localhost,127.0.0.1"}`},

		{Method: "GET", Path: "/system/env", Tag: "系统", Summary: "环境变量页面", Login: true},
		{Method: "GET", Path: "/system/env/list", Tag: "系统", Summary: "环境变量列表", Login: true},
		{Method: "GET", Path: "/system/env/windows", Tag: "系统", Summary: "Windows Path 拆分", Login: true},
		{Method: "POST", Path: "/system/env/save", Tag: "系统", Summary: "保存环境变量", Login: true},
		{Method: "POST", Path: "/system/env/delete", Tag: "系统", Summary: "删除环境变量", Login: true},
		{Method: "GET", Path: "/system/menu", Tag: "系统", Summary: "侧边栏菜单配置", Login: true},
		{Method: "POST", Path: "/system/menu", Tag: "系统", Summary: "保存侧边栏分组 / 顺序", Login: true, Body: `{"groups":[{"key":"local","label":"本机"}],"items":[{"title":"PDF 合并","path":"/tools/pdf","group":"local"}]}`},
		{Method: "GET", Path: "/system/proxies", Tag: "系统", Summary: "全局代理列表（供模块下拉选择）", Login: true},
		{Method: "POST", Path: "/system/proxies", Tag: "系统", Summary: "保存全局代理列表", Login: true, Body: `{"items":[{"id":"p1","name":"公司代理","server":"127.0.0.1:7890","username":"","password":""}]}`},
		{Method: "GET", Path: "/system/online", Tag: "系统", Summary: "在线用户页面", Login: true},
		{Method: "GET", Path: "/system/sessions/list", Tag: "系统", Summary: "在线会话列表", Login: true},
		{Method: "POST", Path: "/system/sessions/kick", Tag: "系统", Summary: "强制下线会话", Login: true},
		{Method: "GET", Path: "/system/bans/list", Tag: "系统", Summary: "IP 封禁列表", Login: true},
		{Method: "POST", Path: "/system/bans/add", Tag: "系统", Summary: "封禁 IP", Login: true},
		{Method: "POST", Path: "/system/bans/remove", Tag: "系统", Summary: "解除 IP 封禁", Login: true},

		{Method: "GET", Path: "/api", Tag: "文档", Summary: "接口列表页面", Description: "本页面，列出所有接口、作用及是否需要登录。", Login: true},
		{Method: "GET", Path: "/doc.html", Tag: "文档", Summary: "接口文档（Knife4j）", Description: "Knife4j 文档界面，支持搜索、调试和当前登录 cookie。", Login: true},
		{Method: "GET", Path: "/swagger.json", Tag: "文档", Summary: "OpenAPI 文档", Login: true},
		{Method: "GET", Path: "/v3/api-docs/swagger-config", Tag: "文档", Summary: "Knife4j 配置", Description: "模拟 springdoc 的 swagger-config，指向 /swagger.json。", Login: true},
	}
}

// Grouped 按 Tag 归组，返回分组和接口总数。
func Grouped() ([]Group, int) {
	return GroupedEntries(Catalog(), tagOrder)
}

// GroupedEntries 按 Tag 归组；order 里的分组排前面（顺序固定），
// 其它分组按第一次出现的顺序追加。order 为空时全按出现顺序。
func GroupedEntries(entries []Entry, order []string) ([]Group, int) {
	groups := make([]Group, 0, len(order))
	index := make(map[string]int, len(order))
	for _, name := range order {
		index[name] = len(groups)
		groups = append(groups, Group{Name: name})
	}
	total := 0
	for _, item := range entries {
		i, ok := index[item.Tag]
		if !ok {
			groups = append(groups, Group{Name: item.Tag})
			i = len(groups) - 1
			index[item.Tag] = i
		}
		groups[i].Items = append(groups[i].Items, item)
		total++
	}
	// 空分组（某一类暂时没有接口）不返回
	out := make([]Group, 0, len(groups))
	for _, g := range groups {
		if len(g.Items) > 0 {
			out = append(out, g)
		}
	}
	return out, total
}

// OpenAPIOptions 生成 OpenAPI 时的站点信息。
type OpenAPIOptions struct {
	Title       string
	Description string
	Version     string
	// CookieName 需要登录的接口用哪个 cookie；空表示不声明 securityScheme
	CookieName string
	Tags       []string
}

// BuildOpenAPI 由清单生成 OpenAPI 3.0 文档。
func BuildOpenAPI(opts OpenAPIOptions, entries []Entry) map[string]any {
	if opts.Title == "" {
		opts.Title = "API"
	}
	if opts.Version == "" {
		opts.Version = "1.0.0"
	}

	paths := make(map[string]any)
	for _, item := range entries {
		if item.Method == "" || item.Method == "OPTIONS" {
			continue
		}
		summary := item.Summary
		if summary == "" {
			// 从路由表生成的清单没有手写说明，直接用路径当标题
			summary = item.Path
		}
		description := item.Description
		if description == "" && item.Login {
			description = "需要登录（面板 Basic Auth）后调用。"
		}
		if !item.Login {
			if description == "" {
				description = "无需登录。"
			} else if !strings.Contains(description, "登录") {
				description = strings.TrimSpace(description + " 无需登录。")
			}
		}

		specPath := openAPIPath(item.Path)
		op := map[string]any{
			"tags":        []string{item.Tag},
			"summary":     summary,
			"operationId": operationID(item.Method, specPath),
			"description": description,
			"responses": map[string]any{
				"200": map[string]any{
					"description": "成功",
					"content": map[string]any{
						"application/json": map[string]any{
							"schema": map[string]any{"type": "object"},
						},
					},
				},
			},
		}
		if pathParams := pathParamsOf(specPath); len(pathParams) > 0 {
			op["parameters"] = pathParams
		}
		if item.Login && opts.CookieName != "" {
			op["security"] = []any{map[string]any{"cookieAuth": []string{}}}
		} else {
			op["security"] = []any{}
		}
		if item.Body != "" {
			op["requestBody"] = map[string]any{
				"description": "请求 JSON 示例：" + item.Body,
				"content": map[string]any{
					"application/json": map[string]any{
						"schema": map[string]any{"type": "object"},
					},
				},
			}
		} else if m := strings.ToUpper(item.Method); m == "POST" || m == "PUT" || m == "PATCH" {
			// 没有手写示例的写接口也给一个空对象，Knife4j 调试时才默认按 JSON 发
			op["requestBody"] = map[string]any{
				"content": map[string]any{
					"application/json": map[string]any{
						"schema": map[string]any{"type": "object"},
					},
				},
			}
		}
		params, _ := op["parameters"].([]any)
		for _, q := range item.Query {
			params = append(params, map[string]any{
				"name":        q.Name,
				"in":          "query",
				"required":    q.Required,
				"description": q.Desc,
				"schema":      map[string]any{"type": "string"},
			})
		}
		if len(params) > 0 {
			op["parameters"] = params
		}

		pathItem, _ := paths[specPath].(map[string]any)
		if pathItem == nil {
			pathItem = make(map[string]any)
			paths[specPath] = pathItem
		}
		pathItem[strings.ToLower(item.Method)] = op
	}

	tags := opts.Tags
	if len(tags) == 0 {
		// 按清单里第一次出现的顺序排 tag：站点手写清单本身就是按分类排好的，
		// 面板这种从路由表生成的清单也不会混进空分类。
		seen := make(map[string]bool, len(entries))
		for _, item := range entries {
			if !seen[item.Tag] {
				seen[item.Tag] = true
				tags = append(tags, item.Tag)
			}
		}
	}
	tagItems := make([]any, 0, len(tags))
	for _, name := range tags {
		tagItems = append(tagItems, map[string]any{"name": name})
	}

	spec := map[string]any{
		"openapi": "3.0.3",
		"info": map[string]any{
			"title":       opts.Title,
			"description": opts.Description,
			"version":     opts.Version,
		},
		"servers": []any{map[string]any{"url": "/"}},
		"tags":    tagItems,
		"paths":   paths,
	}
	// Knife4j 4.5 没有 components 时接口详情页会渲染成空白，这里总是带上；
	// 需要登录时再补 securitySchemes。
	schemas := map[string]any{"schemas": map[string]any{}}
	if opts.CookieName != "" {
		schemas["securitySchemes"] = map[string]any{
			"cookieAuth": map[string]any{
				"type": "apiKey",
				"in":   "cookie",
				"name": opts.CookieName,
			},
		}
	}
	spec["components"] = schemas
	return spec
}

// operationID 生成稳定、唯一的 operationId（Knife4j 靠它定位接口详情）。
//
//	GET /api/firewall/china → get_api_firewall_china
func operationID(method, path string) string {
	replacer := strings.NewReplacer("/", "_", "-", "_", ".", "_", "{", "", "}", "", "*", "", ":", "")
	return strings.ToLower(method) + replacer.Replace(path)
}

// openAPIPath 把 gin 的路径参数写法转成 OpenAPI 的写法：
// /api/x/:id → /api/x/{id}，/api/x/*rest → /api/x/{rest}。
// 不转的话 Knife4j 解析不了，整个接口详情页会是空白。
func openAPIPath(path string) string {
	segs := strings.Split(path, "/")
	for i, seg := range segs {
		if strings.HasPrefix(seg, ":") || strings.HasPrefix(seg, "*") {
			segs[i] = "{" + strings.TrimLeft(seg, ":*") + "}"
		}
	}
	return strings.Join(segs, "/")
}

// pathParamsOf 为 {xxx} 形式的路径参数生成 OpenAPI 参数定义（in: path，必填）。
func pathParamsOf(path string) []any {
	var out []any
	for _, seg := range strings.Split(path, "/") {
		if len(seg) > 2 && strings.HasPrefix(seg, "{") && strings.HasSuffix(seg, "}") {
			out = append(out, map[string]any{
				"name":     strings.TrimSuffix(strings.TrimPrefix(seg, "{"), "}"),
				"in":       "path",
				"required": true,
				"schema":   map[string]any{"type": "string"},
			})
		}
	}
	return out
}

// Options 注册接口时的站点信息。
type Options struct {
	Title       string
	Description string
	Version     string
	CookieName  string
	Tags        []string
}

// RApi 把文档接口注册到调用方传入的分组下：
//
//	GET <group>/list     分组清单（页面用）
//	GET <group>/openapi  OpenAPI 3.0 文档
//
// 清单来自手写的 Catalog。
func RApi(r *gin.RouterGroup, opts Options) {
	RApiWith(r, opts, Catalog)
}

// RApiWith 和 RApi 一样，但清单由调用方提供（例如 CatalogFromGin 从路由表生成）。
// 清单在每次请求时现取，后注册的路由也会算进去。
func RApiWith(r *gin.RouterGroup, opts Options, catalog func() []Entry) {
	if catalog == nil {
		catalog = Catalog
	}
	r.GET("/list", define_api.WrapHandler(func(c *define_api.BasicContext) {
		groups, total := GroupedEntries(catalog(), opts.Tags)
		c.SendJsonOk(gin.H{"groups": groups, "total": total})
	}))

	r.GET("/openapi", define_api.WrapHandler(func(c *define_api.BasicContext) {
		// OpenAPI 直接返回原始 JSON，方便直接喂给 Swagger UI / Knife4j
		c.JSON(http.StatusOK, BuildOpenAPI(OpenAPIOptions{
			Title:       opts.Title,
			Description: opts.Description,
			Version:     opts.Version,
			CookieName:  opts.CookieName,
			Tags:        opts.Tags,
		}, catalog()))
	}))
}
