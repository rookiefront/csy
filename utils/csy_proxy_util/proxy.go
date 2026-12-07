// Package csy_proxy_util 命令行「全局代理」配置：
//
//   - HTTP_PROXY / HTTPS_PROXY / NO_PROXY（大小写两套都写，Windows / Linux 通用）
//   - 校验代理地址、去空格、拼子进程环境
//
// 存哪、什么时候注入由项目决定（这里只管配置本身）。
package csy_proxy_util

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
)

const (
	EnvHTTPProxy  = "HTTP_PROXY"
	EnvHTTPSProxy = "HTTPS_PROXY"
	EnvNoProxy    = "NO_PROXY"
)

// Config 全局代理配置
type Config struct {
	HTTPProxy  string `json:"httpProxy"`
	HTTPSProxy string `json:"httpsProxy"`
	NoProxy    string `json:"noProxy"`
	// Username / Password 代理认证账号密码（可选）。
	// 代理地址里已经带了 user:pass 的，以地址里的为准。
	Username string `json:"username,omitempty"`
	Password string `json:"password,omitempty"`
}

// Empty 什么都没配
func (c Config) Empty() bool {
	return c.HTTPProxy == "" && c.HTTPSProxy == "" && c.NoProxy == "" &&
		c.Username == "" && c.Password == ""
}

// Normalize 去空格并校验：代理地址必须是 http / https / socks5 的 URL。
// 账号密码不裁剪空格（密码里可能本来就有空格）。
func (c *Config) Normalize() error {
	c.HTTPProxy = strings.TrimSpace(c.HTTPProxy)
	c.HTTPSProxy = strings.TrimSpace(c.HTTPSProxy)
	c.NoProxy = strings.TrimSpace(c.NoProxy)
	for _, raw := range []string{c.HTTPProxy, c.HTTPSProxy} {
		if raw == "" {
			continue
		}
		u, err := url.Parse(raw)
		if err != nil || u.Host == "" {
			return fmt.Errorf("代理地址不合法：%s（要写成 http://127.0.0.1:7890）", raw)
		}
		switch strings.ToLower(u.Scheme) {
		case "http", "https", "socks5", "socks5h":
		default:
			return fmt.Errorf("代理协议不支持：%s（只支持 http / https / socks5）", u.Scheme)
		}
	}
	return nil
}

// ProxyURL 把账号密码拼进代理地址（URL 编码）。地址里已经带认证的保持原样；
// 没配账号密码时原样返回。给子进程环境、http.Transport 等复用。
func (c Config) ProxyURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || (c.Username == "" && c.Password == "") {
		return raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil {
		return raw
	}
	u.User = url.UserPassword(c.Username, c.Password)
	return u.String()
}

// Env 返回要注入的环境变量（空项不写）。账号密码会拼进代理地址。
func (c Config) Env() map[string]string {
	out := make(map[string]string)
	if c.HTTPProxy != "" {
		v := c.ProxyURL(c.HTTPProxy)
		out[EnvHTTPProxy] = v
		out["http_proxy"] = v
	}
	if c.HTTPSProxy != "" {
		v := c.ProxyURL(c.HTTPSProxy)
		out[EnvHTTPSProxy] = v
		out["https_proxy"] = v
	}
	if c.NoProxy != "" {
		out[EnvNoProxy] = c.NoProxy
		out["no_proxy"] = c.NoProxy
	}
	return out
}

// Merge 把代理变量并进一份环境列表（同名的覆盖，大小写各一份）。
func (c Config) Merge(env []string) []string {
	vars := c.Env()
	if len(vars) == 0 {
		return env
	}
	out := make([]string, 0, len(env)+len(vars))
	for _, kv := range env {
		i := strings.IndexByte(kv, '=')
		if i > 0 {
			if _, override := vars[kv[:i]]; override {
				continue
			}
		}
		out = append(out, kv)
	}
	for k, v := range vars {
		out = append(out, k+"="+v)
	}
	return out
}

// Parse 从存下来的 JSON 读配置；空串当成空配置。
func Parse(raw string) (Config, error) {
	cfg := Config{}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return cfg, nil
	}
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return Config{}, fmt.Errorf("代理配置不是合法 JSON：%w", err)
	}
	return cfg, nil
}

// JSON 序列化成存库用的字符串。
func (c Config) JSON() string {
	raw, _ := json.Marshal(c)
	return string(raw)
}
