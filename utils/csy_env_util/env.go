// Package csy_env_util 本机环境变量的小工具：
//
//   - 读取 Windows 的「系统变量 / 用户变量」（含 Path 拆分），只读不写
//   - 把「进程环境变量 + 业务库里的变量」合并成子进程用的环境（后者覆盖前者）
//   - 变量名校验
//
// 业务库里怎么存（SQLite / 文件 / 内存）不归这里管：只要求实现 MapProvider。
package csy_env_util

import (
	"os"
	"regexp"
	"sort"
	"strings"
)

// Pair 一条环境变量
type Pair struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// MapProvider 提供「业务库里保存的环境变量」。
// 项目自己的 store 实现这个方法即可（读不到返回 nil, nil 也行）。
type MapProvider interface {
	EnvMap() (map[string]string, error)
}

var namePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// ValidName 变量名是否合法：字母 / 数字 / 下划线，且不能以数字开头。
func ValidName(name string) bool {
	return namePattern.MatchString(strings.TrimSpace(name))
}

// Value 取值顺序：业务库 → 进程环境 → fallback。
func Value(p MapProvider, key, fallback string) string {
	if p != nil {
		if vars, err := p.EnvMap(); err == nil {
			if v, ok := vars[key]; ok && v != "" {
				return v
			}
		}
	}
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// CommandEnv 子进程用的环境：进程环境打底，业务库里的覆盖，按名字排序。
func CommandEnv(p MapProvider) []string {
	merged := make(map[string]string)
	for _, kv := range os.Environ() {
		if i := strings.IndexByte(kv, '='); i > 0 {
			merged[kv[:i]] = kv[i+1:]
		}
	}
	if p != nil {
		if vars, err := p.EnvMap(); err == nil {
			for k, v := range vars {
				merged[k] = v
			}
		}
	}
	out := make([]string, 0, len(merged))
	for k, v := range merged {
		out = append(out, k+"="+v)
	}
	sort.Strings(out)
	return out
}

// SplitPathVars 把 Path 变量按分隔符拆成多条，其余变量原样返回。
// 只给页面展示用（Windows 的 Path 一条里塞几十个目录，不拆开没法看）。
func SplitPathVars(list []Pair, separator string) (paths []string, rest []Pair) {
	if separator == "" {
		separator = ";"
	}
	entries := make([]string, 0)
	rest = make([]Pair, 0, len(list))
	for _, item := range list {
		if !strings.EqualFold(item.Name, "Path") {
			rest = append(rest, item)
			continue
		}
		for _, part := range strings.Split(item.Value, separator) {
			if part = strings.TrimSpace(part); part != "" {
				entries = append(entries, part)
			}
		}
	}
	return entries, rest
}