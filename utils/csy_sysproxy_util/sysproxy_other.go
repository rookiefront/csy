//go:build !windows

package csy_sysproxy_util

import "fmt"

func applyPlatform(Config) error {
	return fmt.Errorf("当前系统不支持设置全局代理（只实现了 Windows）")
}

func clearPlatform() error {
	return fmt.Errorf("当前系统不支持设置全局代理（只实现了 Windows）")
}

func currentPlatform() (Status, error) {
	return Status{}, nil
}
