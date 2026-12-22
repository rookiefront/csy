# csy

个人 Go 通用工具库（module `github.com/front-ck996/csy`）。放一些跨项目复用的小工具：
HTTP 接口代理、文件保存接口、下载、字符集/加解密、运行时端口/进程、安卓/JDK/Flutter 环境、
代理管理、面板共用小工具页面等。

- 远程：`git@github.com:rookiefront/csy.git`（仓库改过名，module 路径与仓库名不同，靠 GitHub 改名重定向解析）
- Go：`go 1.25`
- 规则见 [AGENTS.md](./AGENTS.md)：配置一律走配置文件（不用环境变量）、每个子包都有 README 说明书、发版打 tag 必推送并更新本 README。

## 目录结构

| 包 | 说明 |
|---|---|
| `utils/csy_file_save_util` | 前端文件保存 HTTP 接口：按 frontKey 定位可写根目录，`..`/绝对路径/盘符/UNC/软链逃逸全拒绝；配置文件读 token 与 roots |
| `utils/csy_api_proxy` | 可复用「接口代理」模块：按路径前缀反代到后端，带响应缓存、Mock、故障兜底，管理接口注册进传入的 gin.RouterGroup |
| `utils/csy_request_util` | HTTP 请求封装（resty） |
| `utils/csy_download_util` | 文件下载 |
| `utils/csy_archive` | 解压（Unzip） |
| `utils/csy_charset_util` | 字符集转换（转 UTF-8，chardet/mahonia） |
| `utils/csy_crypto_util` | MD5、AES-CBC 解密 |
| `utils/csy_string_util` | 字符串处理 / 随机串 |
| `utils/csy_number_util` | 区间随机数 |
| `utils/csy_slice_util` | 切片操作 |
| `utils/csy_deepcopy_util` / `0_extend/deepcopy` | 深拷贝 |
| `utils/csy_color_util` | 颜色处理 |
| `utils/csy_image_util` | 图片处理（imaging） |
| `utils/csy_qrcode_util` | 二维码生成（PNG / data URI / 终端字符画） |
| `utils/csy_mdns_util` | 局域网服务发现（mDNS / DNS-SD，不依赖 Bonjour） |
| `utils/csy_remote_sync_util` | 远程同步：SSH / SFTP 增量推拉目录（rsync 式，可删多余文件） |
| `utils/csy_ip_util` | IP 处理 |
| `utils/csy_domain_util` | 域名处理 |
| `utils/csy_env_util` | 本机环境变量读写小工具 |
| `utils/csy_proxy_util` | 命令行「全局代理」配置 |
| `utils/csy_sysproxy_util` | 把代理设为系统「全局」 |
| `utils/csy_runtime_util` | 端口占用/杀进程/取空闲端口/进程列表/主程序目录 |
| `utils/csy_socket_util` | websocket 小工具 |
| `utils/csy_turf_util` | GeoJSON bbox |
| `utils/csy_yaml_util` | YAML 读写 |
| `utils/csy_formatcode_util` | 代码格式化（多语言） |
| `utils/csy_assert_util` | 断言 |
| `utils/csy_art_util` | 字幕/时间轴小工具（SRT） |
| `utils/csy_device_util` | 打开 URL、是否锁屏 |
| `utils/csy_android_util` | Android SDK / AVD 模拟器、无线调试（配对码 / 二维码配对） |
| `utils/csy_jdk_util` | 本机 JDK 安装 / 切换 |
| `utils/csy_flutter_util` | Flutter 环境 |
| `utils/csy_apidoc_util` | 接口文档数据源：手写清单 / gin 路由表生成 + OpenAPI + Knife4j |
| `utils/csy_gzip_util` | 给 http.Handler 的响应补 gzip（上游没压时才压） |
| `browserSpider` | chromedp 浏览器抓取 |
| `proxy_service` | 通用代理服务（transport / 取响应体） |
| `common_handle/cmd` | 命令行执行 |
| `common_handle/cron` | 定时任务（robfig/cron） |
| `common_handle/file` | 文件大小格式化、Content-Type |
| `common_handle/req` | 请求处理辅助 |
| `common_handle/store` | bbolt 键值存储 |
| `define_api` | 统一 JSON 返回结构 |
| `gin_middleware` | gin 中间件：CORS、Basic Auth、swagger、模板文件 |
| `toolbox` | 面板共用小工具（Vue + go:embed，页面 + 接口）：环境变量 / Java / Flutter / 安卓模拟器 / 代理管理 / 远程同步，页面表格统一用 `components/EditableTable.vue`（编号 + 行内编辑 + 展开），`RegisterGroup(一个 gin.Group)` 整块挂载 |
| `csy_constant` | 常量 |
| `0_test` | 各工具的一次性试验 / 示例程序（package main） |

> 大部分包的 `README.md` 由 `tool/gen_pkg_readmes.ps1` 依据 `go doc` 自动生成；
> 导出 API 变了就重跑脚本。手写过的 README（如 `csy_file_save_util`）不会被覆盖。

## 发版

见 [AGENTS.md](./AGENTS.md) 第 3 条：`go vet`/`go test` 通过 → 提交 → 更新本 README →
`git tag v0.0.XX` → `git push origin master && git push origin v0.0.XX`。tag 取最新 patch +1。
