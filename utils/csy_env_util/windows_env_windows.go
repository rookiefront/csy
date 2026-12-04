//go:build windows

package csy_env_util

import (
	"sort"

	"golang.org/x/sys/windows/registry"
)

const (
	systemEnvKeyPath = `SYSTEM\CurrentControlSet\Control\Session Manager\Environment`
	userEnvKeyPath   = `Environment`
)

// ReadWindowsEnvVars 只读读取 Windows 的「系统变量」「用户变量」。
// 两个都读一遍再返回，尽量把能读到的都带出来；错误只反映第一个失败。
func ReadWindowsEnvVars() (system, user []Pair, err error) {
	system, sysErr := readRegistryEnv(registry.LOCAL_MACHINE, systemEnvKeyPath)
	user, userErr := readRegistryEnv(registry.CURRENT_USER, userEnvKeyPath)
	if sysErr != nil {
		return system, user, sysErr
	}
	if userErr != nil {
		return system, user, userErr
	}
	return system, user, nil
}

func readRegistryEnv(root registry.Key, path string) ([]Pair, error) {
	key, err := registry.OpenKey(root, path, registry.QUERY_VALUE)
	if err != nil {
		return nil, err
	}
	defer key.Close()

	names, err := key.ReadValueNames(-1)
	if err != nil {
		return nil, err
	}
	list := make([]Pair, 0, len(names))
	for _, name := range names {
		value, _, err := key.GetStringValue(name)
		if err != nil {
			// 非字符串类型（如 REG_DWORD）跳过，环境变量通常都是字符串
			continue
		}
		list = append(list, Pair{Name: name, Value: value})
	}
	sort.Slice(list, func(i, j int) bool {
		return list[i].Name < list[j].Name
	})
	return list, nil
}