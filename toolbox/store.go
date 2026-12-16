package toolbox

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/front-ck996/csy/utils/csy_proxy_util"
)

const (
	storeKeyEnvVars     = "toolbox.env.vars"
	storeKeyProxies     = "toolbox.proxies"
	storeKeyProxyModule = "toolbox.proxy.modules"
	storeKeyProxyLegacy = "toolbox.proxy.legacy" // 旧的单代理配置，读取时迁移
	storeKeyGlobalProxy = "toolbox.global.proxy"
)

// migrateOnce 把 devenv.* 时代的数据挪到 toolbox.* 键下（只做一次）。
var migrateOnce sync.Once

func migrateStore() {
	migrateOnce.Do(func() {
		pairs := [][2]string{
			{"devenv.env.vars", storeKeyEnvVars},
			{"devenv.proxies", storeKeyProxies},
			{"devenv.proxy.modules", storeKeyProxyModule},
			{"devenv.proxy", storeKeyProxyLegacy},
		}
		for _, pair := range pairs {
			raw, ok, err := kv.Get(pair[0])
			if err != nil || !ok || strings.TrimSpace(raw) == "" {
				continue
			}
			if _, exists, _ := kv.Get(pair[1]); exists {
				continue
			}
			_ = kv.Set(pair[1], raw)
			_ = kv.Delete(pair[0])
		}
	})
}

// globalProxyID 当前「全局代理」用的代理 id（空 = 关闭）。
func globalProxyID() string {
	migrateStore()
	raw, ok, err := kv.Get(storeKeyGlobalProxy)
	if err != nil || !ok {
		return ""
	}
	return strings.TrimSpace(raw)
}

func setGlobalProxyID(id string) error {
	return kv.Set(storeKeyGlobalProxy, id)
}

// ProxyProfile 一条代理配置（可有多条，每个模块自己挑）
type ProxyProfile struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	HTTPProxy  string `json:"httpProxy"`
	HTTPSProxy string `json:"httpsProxy"`
	NoProxy    string `json:"noProxy"`
}

// ProxyModules 支持选择代理的模块（和页面上的开发环境一一对应）
var ProxyModules = []struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}{
	{"java", "Java / JDK"},
	{"flutter", "Flutter"},
	{"android", "安卓模拟器"},
}

func validProxyModule(module string) bool {
	for _, m := range ProxyModules {
		if m.Key == module {
			return true
		}
	}
	return false
}

func loadProxies() []ProxyProfile {
	migrateStore()
	raw, ok, err := kv.Get(storeKeyProxies)
	if err != nil || !ok || strings.TrimSpace(raw) == "" {
		return migrateLegacyProxy()
	}
	list := make([]ProxyProfile, 0)
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return []ProxyProfile{}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	return list
}

// migrateLegacyProxy 把旧版的「全局代理」配置转成一条代理记录，转完就不再读旧键。
func migrateLegacyProxy() []ProxyProfile {
	raw, ok, err := kv.Get(storeKeyProxyLegacy)
	if err != nil || !ok {
		return []ProxyProfile{}
	}
	cfg, err := csy_proxy_util.Parse(raw)
	if err != nil || cfg.Empty() {
		return []ProxyProfile{}
	}
	profile := ProxyProfile{
		ID:         newProxyID(),
		Name:       "默认代理",
		HTTPProxy:  cfg.HTTPProxy,
		HTTPSProxy: cfg.HTTPSProxy,
		NoProxy:    cfg.NoProxy,
	}
	list := []ProxyProfile{profile}
	_ = saveProxies(list)
	// 迁移后默认给所有模块用上，行为和以前一致
	modules := map[string]string{}
	for _, m := range ProxyModules {
		modules[m.Key] = profile.ID
	}
	_ = saveProxyModules(modules)
	_ = kv.Delete(storeKeyProxyLegacy)
	return list
}

func saveProxies(list []ProxyProfile) error {
	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	raw, err := json.Marshal(list)
	if err != nil {
		return err
	}
	return kv.Set(storeKeyProxies, string(raw))
}

func loadProxyModules() map[string]string {
	migrateStore()
	out := map[string]string{}
	raw, ok, err := kv.Get(storeKeyProxyModule)
	if err != nil || !ok || strings.TrimSpace(raw) == "" {
		return out
	}
	_ = json.Unmarshal([]byte(raw), &out)
	return out
}

func saveProxyModules(modules map[string]string) error {
	raw, err := json.Marshal(modules)
	if err != nil {
		return err
	}
	return kv.Set(storeKeyProxyModule, string(raw))
}

func findProxy(id string) (ProxyProfile, bool) {
	for _, p := range loadProxies() {
		if p.ID == id {
			return p, true
		}
	}
	return ProxyProfile{}, false
}

// proxyConfigFor 这个模块当前选的代理；没选 / 代理不存在 = 不用代理。
func proxyConfigFor(module string) csy_proxy_util.Config {
	id := loadProxyModules()[module]
	if id == "" {
		return csy_proxy_util.Config{}
	}
	profile, ok := findProxy(id)
	if !ok {
		return csy_proxy_util.Config{}
	}
	return csy_proxy_util.Config{
		HTTPProxy:  profile.HTTPProxy,
		HTTPSProxy: profile.HTTPSProxy,
		NoProxy:    profile.NoProxy,
	}
}

// proxyClientFor 给「下载类」操作（比如装 JDK）用的 HTTP 客户端：
// 选了这个模块的代理就走代理，否则用默认客户端。
func proxyClientFor(module string) *http.Client {
	cfg := proxyConfigFor(module)
	raw := cfg.HTTPSProxy
	if raw == "" {
		raw = cfg.HTTPProxy
	}
	if raw == "" {
		return &http.Client{Timeout: 30 * time.Minute}
	}
	proxyURL, err := url.Parse(raw)
	if err != nil {
		return &http.Client{Timeout: 30 * time.Minute}
	}
	return &http.Client{
		Timeout:   120 * time.Second,
		Transport: &http.Transport{Proxy: http.ProxyURL(proxyURL)},
	}
}

func newProxyID() string {
	return fmt.Sprintf("p%d", time.Now().UnixNano())
}

// ---------------- 环境变量 ----------------

// EnvVar 一条项目环境变量
type EnvVar struct {
	Name        string `json:"name"`
	Value       string `json:"value"`
	Description string `json:"description"`
	UpdatedAt   string `json:"updatedAt"`
}

func loadEnvVars() ([]EnvVar, error) {
	migrateStore()
	raw, ok, err := kv.Get(storeKeyEnvVars)
	if err != nil || !ok || strings.TrimSpace(raw) == "" {
		return []EnvVar{}, err
	}
	list := make([]EnvVar, 0)
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return []EnvVar{}, nil
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	return list, nil
}

func saveEnvVars(list []EnvVar) error {
	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	raw, err := json.Marshal(list)
	if err != nil {
		return err
	}
	return kv.Set(storeKeyEnvVars, string(raw))
}

func saveEnvVar(name, value, description string) error {
	list, err := loadEnvVars()
	if err != nil {
		return err
	}
	now := time.Now().Format("2006-01-02 15:04:05")
	replaced := false
	for i := range list {
		if list[i].Name == name {
			list[i].Value = value
			list[i].Description = description
			list[i].UpdatedAt = now
			replaced = true
			break
		}
	}
	if !replaced {
		list = append(list, EnvVar{Name: name, Value: value, Description: description, UpdatedAt: now})
	}
	return saveEnvVars(list)
}

func deleteEnvVar(name string) error {
	list, err := loadEnvVars()
	if err != nil {
		return err
	}
	out := list[:0]
	for _, item := range list {
		if item.Name != name {
			out = append(out, item)
		}
	}
	return saveEnvVars(out)
}

func envMap() (map[string]string, error) {
	list, err := loadEnvVars()
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(list))
	for _, item := range list {
		out[item.Name] = item.Value
	}
	return out, nil
}

// envProvider 实现 csy_env_util.MapProvider
type envProvider struct{}

func (envProvider) EnvMap() (map[string]string, error) { return envMap() }
