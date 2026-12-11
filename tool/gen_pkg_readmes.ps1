# tool/gen_pkg_readmes.ps1
# 按 csy 规则2：给每个 Go 包生成 README.md 使用说明书（内容来自 go doc）。
# 只覆盖带“自动生成”标记的文件；手写 README 不会被覆盖。根 README 手写，跳过。
$ErrorActionPreference = "Stop"
[Console]::OutputEncoding = [Text.Encoding]::UTF8
$root = Split-Path -Parent $PSScriptRoot
Push-Location $root
try {
    $mod = (go mod edit -json | ConvertFrom-Json).Module.Path
    $pkgs = go list ./...
    $tpl = @'
# %%REL%%（package %%NAME%%）

> 本文件由 tool/gen_pkg_readmes.ps1 自动生成（go doc 输出）；导出 API 变化后重新运行该脚本。
> 用法总览见包文档与下方 API 列表；手写补充请看无“自动生成”标记的 README。

导入：`import "%%IMPORT%%"`

## API 一览

```
%%DOC%%
```
'@
    foreach ($p in $pkgs) {
        if ($p -eq $mod) { continue }
        $rel = $p.Substring($mod.Length + 1) -replace '/', '\'
        $dir = Join-Path $root $rel
        $readme = Join-Path $dir 'README.md'
        if (Test-Path $readme) {
            $head = (Get-Content $readme -TotalCount 3 -Encoding UTF8) -join "`n"
            if ($head -notmatch '自动生成') { Write-Output "skip(手写) $rel"; continue }
        }
        $doc = ((& go doc $p 2>&1) | Out-String).TrimEnd()
        $name = Split-Path -Leaf $rel
        $text = $tpl.Replace('%%REL%%', $rel).Replace('%%NAME%%', $name).Replace('%%IMPORT%%', $p).Replace('%%DOC%%', $doc)
        [IO.File]::WriteAllText($readme, $text + "`r`n", (New-Object Text.UTF8Encoding($false)))
        Write-Output "生成 $rel"
    }
}
finally { Pop-Location }
