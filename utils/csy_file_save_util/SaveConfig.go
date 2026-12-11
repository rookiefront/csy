package csy_file_save_util

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// SaveConfig 文件保存接口的配置，从服务根目录的 JSON 配置文件读取。
// csy 规则：一律不读环境变量，配置只来自配置文件，默认值写在调用方代码里。
//
// 配置文件格式（新格式）：
//
//	{
//	  "token": "xxxx",                 // X-File-Save-Token 的校验值；为空则接口禁用
//	  "tokenHeader": "X-File-Save-Token", // 可选，自定义请求头名
//	  "maxSizeMB": 20,                 // 可选，单次保存内容上限
//	  "roots": { "frontKey": "根目录", ... } // frontKey -> 允许写入的根目录
//	}
//
// 兼容旧格式：顶层直接就是 frontKey -> 根目录 的 map（无 token 等字段），
// 读取时自动当作 roots 处理。
type SaveConfig struct {
	Token       string            `json:"token"`
	TokenHeader string            `json:"tokenHeader,omitempty"`
	MaxSizeMB   int               `json:"maxSizeMB,omitempty"`
	Roots       map[string]string `json:"roots,omitempty"`
}

// RootFor 按 frontKey 查允许写入的根目录（忽略大小写与首尾空白）。
func (c SaveConfig) RootFor(frontKey string) (string, bool) {
	key := strings.TrimSpace(frontKey)
	if key == "" || c.Roots == nil {
		return "", false
	}
	for k, v := range c.Roots {
		if strings.EqualFold(strings.TrimSpace(k), key) {
			if v = strings.TrimSpace(v); v != "" {
				return v, true
			}
		}
	}
	return "", false
}

// Options 组装 SaveOptions。roots 里查不到 frontKey 时交给 fallback（例如再查项目表）；
// fallback 可为 nil。MaxSizeMB 无效时用 DefaultSaveMaxBytes。
func (c SaveConfig) Options(fallback func(frontKey string) (string, error)) SaveOptions {
	self := c
	opts := SaveOptions{
		Token:       self.Token,
		TokenHeader: self.TokenHeader,
		ResolveRoot: func(frontKey string) (string, error) {
			if root, ok := self.RootFor(frontKey); ok {
				return root, nil
			}
			if fallback != nil {
				return fallback(frontKey)
			}
			return "", fmt.Errorf("frontKey %q 没有对应的根目录：配置文件 roots 里没有这个键", frontKey)
		},
	}
	if self.MaxSizeMB > 0 {
		opts.MaxBytes = int64(self.MaxSizeMB) << 20
	}
	return opts
}

// LoadSaveConfig 读取 path 处的 JSON 配置文件。
// 文件不存在时把 def 以新格式写盘（目录会自动创建）并返回 def；
// 文件存在时解析之（自动兼容旧格式），其中为空的 token / maxSizeMB 用 def 补齐。
// def 里的默认值应由调用方代码给出（不来自环境变量）。
func LoadSaveConfig(path string, def SaveConfig) (SaveConfig, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if !os.IsNotExist(err) {
			return SaveConfig{}, fmt.Errorf("读取配置文件失败 %s: %w", path, err)
		}
		cfg := def
		if cfg.MaxSizeMB <= 0 {
			cfg.MaxSizeMB = int(DefaultSaveMaxBytes >> 20)
		}
		if out, jerr := json.MarshalIndent(cfg, "", "  "); jerr == nil {
			_ = os.MkdirAll(filepath.Dir(path), 0o755)
			_ = os.WriteFile(path, out, 0o644)
		}
		return cfg, nil
	}

	var cfg SaveConfig
	var top map[string]json.RawMessage
	if err := json.Unmarshal(raw, &top); err != nil {
		return SaveConfig{}, fmt.Errorf("解析配置文件失败 %s: %w", path, err)
	}
	if _, ok := top["roots"]; ok {
		if err := json.Unmarshal(raw, &cfg); err != nil {
			return SaveConfig{}, fmt.Errorf("解析配置文件失败 %s: %w", path, err)
		}
	} else {
		// 旧格式：顶层直接是 frontKey -> 根目录
		roots := map[string]string{}
		if err := json.Unmarshal(raw, &roots); err != nil {
			return SaveConfig{}, fmt.Errorf("解析配置文件失败 %s: %w", path, err)
		}
		cfg.Roots = roots
	}
	if strings.TrimSpace(cfg.Token) == "" {
		cfg.Token = def.Token
	}
	if cfg.MaxSizeMB <= 0 {
		if def.MaxSizeMB > 0 {
			cfg.MaxSizeMB = def.MaxSizeMB
		} else {
			cfg.MaxSizeMB = int(DefaultSaveMaxBytes >> 20)
		}
	}
	return cfg, nil
}
