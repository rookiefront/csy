//go:build !windows

package csy_env_util

import "fmt"

// ReadWindowsEnvVars 只有 Windows 有「系统变量 / 用户变量」这一说。
// 其他平台返回空列表，让调用方统一按空处理，不用在每个页面里判断 GOOS。
func ReadWindowsEnvVars() (system, user []Pair, err error) {
	return nil, nil, fmt.Errorf("当前系统不是 Windows，没有系统变量 / 用户变量")
}