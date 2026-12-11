# tool

仓库维护脚本目录。

- `gen_pkg_readmes.ps1`：按 csy 规则2，为每个 Go 包重新生成 `README.md`（内容取自 `go doc`）。
  只覆盖带“自动生成”标记的文件；手写 README 会被跳过。运行：
  `powershell -NoProfile -ExecutionPolicy Bypass -File tool\gen_pkg_readmes.ps1`
