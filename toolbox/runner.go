package toolbox

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/front-ck996/csy/utils/csy_charset_util"
	"github.com/front-ck996/csy/utils/csy_env_util"
)

// envValue 项目环境变量优先，其次进程环境。
func envValue(key, fallback string) string {
	return csy_env_util.Value(envProvider{}, key, fallback)
}

// commandEnvFor 子进程环境：进程环境 + 项目变量 + 这个模块选的代理。
func commandEnvFor(module string) []string {
	env := csy_env_util.CommandEnv(envProvider{})
	return proxyConfigFor(module).Merge(env)
}

// runner 实现 csy_android_util.Runner / 执行命令；module 决定用哪个代理。
type runner struct{ module string }

func (r runner) Run(input, exe string, args ...string) (string, error) {
	resolved, err := resolveExecutable(exe)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	var cmd *exec.Cmd
	if runtime.GOOS == "windows" && isBatchFile(resolved) {
		cmd = exec.CommandContext(ctx, "cmd", "/c", buildWindowsCommandLine(resolved, args))
	} else {
		cmd = exec.CommandContext(ctx, resolved, args...)
	}
	cmd.Env = commandEnvFor(r.module)
	if input != "" {
		cmd.Stdin = strings.NewReader(input)
	}
	out, err := cmd.CombinedOutput()
	text := decodeCommandOutput(out)
	if ctx.Err() == context.DeadlineExceeded {
		return text, fmt.Errorf("命令执行超时（90 秒）")
	}
	return text, err
}

func (r runner) Start(exe string, args ...string) error {
	resolved, err := resolveExecutable(exe)
	if err != nil {
		return err
	}
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" && isBatchFile(resolved) {
		cmd = exec.Command("cmd", "/c", buildWindowsCommandLine(resolved, args))
	} else {
		cmd = exec.Command(resolved, args...)
	}
	cmd.Env = commandEnvFor(r.module)
	return cmd.Start()
}

func (runner) LookPath(name string) (string, error) {
	return exec.LookPath(name)
}

// flutterRunner 适配 csy_flutter_util.Runner（它的 Run 没有 stdin 参数）。
type flutterRunner struct{ module string }

func (r flutterRunner) Run(exe string, args ...string) (string, error) {
	return runner{module: r.module}.Run("", exe, args...)
}

func resolveExecutable(exe string) (string, error) {
	exe = strings.TrimSpace(exe)
	if exe == "" {
		return "", fmt.Errorf("命令不能为空")
	}
	if filepath.IsAbs(exe) || strings.ContainsAny(exe, `/\`) {
		if _, err := os.Stat(exe); err != nil {
			return "", fmt.Errorf("找不到可执行文件: %s", exe)
		}
		return exe, nil
	}
	p, err := exec.LookPath(exe)
	if err != nil {
		return "", fmt.Errorf("找不到命令 %q，请检查 PATH，或在「开发环境 / 环境变量」里配置", exe)
	}
	return p, nil
}

func isBatchFile(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	return ext == ".bat" || ext == ".cmd"
}

func buildWindowsCommandLine(exe string, args []string) string {
	parts := make([]string, 0, len(args)+1)
	parts = append(parts, quoteWindowsArg(exe))
	for _, arg := range args {
		parts = append(parts, quoteWindowsArg(arg))
	}
	return strings.Join(parts, " ")
}

func quoteWindowsArg(s string) string {
	if s == "" {
		return `""`
	}
	if !strings.ContainsAny(s, " \t\"&|<>^") {
		return s
	}
	return `"` + strings.ReplaceAll(s, `"`, `\"`) + `"`
}

// decodeCommandOutput Windows 控制台输出可能是 GBK，统一转 UTF-8。
func decodeCommandOutput(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	if text, err := csy_charset_util.ConvCharsetToUtf8(b); err == nil {
		return strings.TrimSpace(text)
	}
	return strings.TrimSpace(string(b))
}
