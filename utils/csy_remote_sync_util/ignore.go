package csy_remote_sync_util

import (
	"path"
	"strings"
)

// ignored 判断相对路径（斜杠分隔）是否命中忽略规则：
//
//	*.log          不带 / 的规则按文件名匹配，任意层级都算
//	node_modules   同上，命中的是目录就整棵跳过
//	tmp/**         带 / 的规则按相对路径匹配，** 表示任意层
//	build/         结尾带 / 表示只匹配目录
//	#开头           注释，忽略
func ignored(patterns []string, rel string, isDir bool) bool {
	rel = strings.TrimPrefix(strings.TrimSpace(rel), "./")
	if rel == "" {
		return false
	}
	for _, raw := range patterns {
		pattern := strings.TrimSpace(raw)
		if pattern == "" || strings.HasPrefix(pattern, "#") {
			continue
		}
		pattern = strings.TrimPrefix(pattern, "./")
		dirOnly := strings.HasSuffix(pattern, "/")
		pattern = strings.TrimSuffix(pattern, "/")
		if pattern == "" {
			continue
		}
		if dirOnly && !isDir {
			continue
		}
		if strings.Contains(pattern, "/") {
			if matchPath(pattern, rel) {
				return true
			}
			continue
		}
		if matchSegment(pattern, path.Base(rel)) {
			return true
		}
	}
	return false
}

// matchSegment 单段通配（* ? [a-b]）。
func matchSegment(pattern, name string) bool {
	ok, err := path.Match(pattern, name)
	return err == nil && ok
}

// matchPath 整条相对路径匹配，支持 ** 吃任意多段。
func matchPath(pattern, rel string) bool {
	return matchParts(strings.Split(pattern, "/"), strings.Split(rel, "/"))
}

func matchParts(patterns, parts []string) bool {
	if len(patterns) == 0 {
		return len(parts) == 0
	}
	if patterns[0] == "**" {
		for i := 0; i <= len(parts); i++ {
			if matchParts(patterns[1:], parts[i:]) {
				return true
			}
		}
		return false
	}
	if len(parts) == 0 {
		return false
	}
	if !matchSegment(patterns[0], parts[0]) {
		return false
	}
	return matchParts(patterns[1:], parts[1:])
}
