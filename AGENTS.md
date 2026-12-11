# csy 项目规则（作者令 2026-12-11）

csy 是个人 Go 通用库：module `github.com/front-ck996/csy`，远程 `git@github.com:rookiefront/csy.git`（仓库改名过，module 路径与仓库名不同，靠 GitHub 改名重定向解析）。

## 1. 配置：永远不用环境变量

所有需要配置的东西，一律从配置文件读取，不允许用环境变量做配置源或兜底：

- 在宿主项目的 `config/` 目录创建配置文件，或读取宿主项目根目录已有的配置文件；
- 代码里只写默认值（default 常量 / default 函数），配置文件字段为空时用默认值；
- 库代码（本仓库）只提供「读配置文件」的加载器（例如 `csy_file_save_util.LoadSaveConfig`），配置文件放哪由宿主服务决定；
- 例外：进程身份信息（如 `GOOS` 编译期、由父进程注入的子进程角色标记）不算配置。

## 2. 每个子包/目录都要有使用说明书

方便 agent（和人）快速使用：

- 每个 Go 包目录下放 `README.md`：包是干什么的、主要 API 一览、最小用法示例、注意事项；
- 新增包必须同时补 README；导出 API 变化时同步更新对应 README；
- 大部分 README 由 `tool/gen_pkg_readmes.ps1` 依据 `go doc` 生成（文件头带“自动生成”标记，重新生成跑一遍即可）；手写过的 README（无标记）脚本不会覆盖，例如 `utils/csy_file_save_util/README.md`。

## 3. 发布：打 tag 必推送，且更新 README

**调试期间一律用 `replace` 指到本地代码（作者令 2026-12-11）**：宿主项目的 `go.mod` 里加

```
replace github.com/front-ck996/csy => D:\code\go\csy
```

改完直接在本机宿主（8901 面板 / 站点）编译、部署、实测；这期间**不打 tag、不 `git push`、不用 `go get`**（也就绕开了 goproxy.cn 下载失败）。
本机实测通过之后，才删掉 `replace`、更新版本号打 tag 推送、宿主改回正式版本。

每次发布按这个顺序，缺一不算发完：

1. 改动过的包 `go vet` + `go test` 通过（仓库里有历史坏包，如 `browserSpider`、`0_test/cmd_run_start_exe`，不必顺手修，但别新增），代码提交；
2. 更新根 `README.md`：目录结构里带上新增/改动的包和一句话说明；
3. 打 tag 并推送（含 README 提交）：

```bat
git tag v0.0.XX
git push origin master
git push origin v0.0.XX
```

tag 递增规则：`git tag --sort=-v:refname` 取最新，patch +1。
