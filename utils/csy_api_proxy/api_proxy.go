// Package csy_api_proxy 可复用的「接口代理」小模块：按路径前缀把请求反代到后端服务，
// 带响应缓存、Mock、故障兜底，并把管理接口一起注册到调用方传进来的 gin.RouterGroup。
//
// 典型用法（接口前缀由调用方决定）：
//
//	m := csy_api_proxy.New(csy_api_proxy.Options{Store: myStore})
//	engine.Use(m.Handler())        // 命中前缀的请求走代理，其余继续往下走
//	m.RApi(engine.Group("/tools")) // 注册 /tools/api-proxy/... 管理接口
//
// 存储只要求实现 Store（规则 / Mock 的增删查）；不传就用内存存储，
// 调用方可以用 SQLite / bbolt / 文件随便实现，方便各项目复用。
package csy_api_proxy

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/front-ck996/csy/define_api"
	"github.com/gin-gonic/gin"
)

// Rule 一条接口代理规则
type Rule struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Prefixes []string `json:"prefixes"`
	Target   string   `json:"target"`
	// CacheTTL 缓存有效期（秒），0 = 不缓存
	CacheTTL int `json:"cacheTtl"`
}

// Mock 一条 Mock 规则：命中后直接返回，不去请求后端
type Mock struct {
	ID      string            `json:"id"`
	RuleID  string            `json:"ruleId"`
	Method  string            `json:"method"` // 空 = 不限制
	Path    string            `json:"path"`
	Status  int               `json:"status"`
	Headers map[string]string `json:"headers"`
	Body    string            `json:"body"`
	DelayMs int               `json:"delayMs"`
}

// Store 规则 / Mock 的存储
type Store interface {
	ListRules() ([]Rule, error)
	SaveRule(Rule) error
	DeleteRule(id string) error
	ListMocks() ([]Mock, error)
	SaveMock(Mock) error
	DeleteMock(id string) error
}

// Options 初始化参数
type Options struct {
	Store Store
	// Client 请求后端的 HTTP 客户端，nil 用默认（30 秒超时）
	Client *http.Client
	// HeaderTimeout 等后端响应头的超时（0 = 不额外限制）
	HeaderTimeout time.Duration
	// OnError 代理失败时的回调，可为 nil
	OnError func(rule Rule, err error)
}

type cacheEntry struct {
	status      int
	contentType string
	headers     http.Header
	body        []byte
	createdAt   time.Time
}

// Manager 代理管理器
type Manager struct {
	store  Store
	client *http.Client
	opts   Options

	mu    sync.RWMutex
	cache map[string]cacheEntry
	rules []Rule
	mocks []Mock
}

// New 创建管理器
func New(opts Options) *Manager {
	if opts.Store == nil {
		opts.Store = NewMemoryStore()
	}
	if opts.Client == nil {
		opts.Client = &http.Client{Timeout: 30 * time.Second}
	}
	m := &Manager{store: opts.Store, client: opts.Client, opts: opts, cache: make(map[string]cacheEntry)}
	m.reload()
	return m
}

func (m *Manager) reload() {
	rules, _ := m.store.ListRules()
	mocks, _ := m.store.ListMocks()
	m.mu.Lock()
	m.rules = rules
	m.mocks = mocks
	m.mu.Unlock()
}

// Handler 前缀匹配中间件：命中规则就代理，没命中就交给后面的处理器。
func (m *Manager) Handler() gin.HandlerFunc {
	return func(c *gin.Context) {
		rule, ok := m.matchRule(c.Request.URL.Path)
		if !ok {
			c.Next()
			return
		}
		m.serve(c, rule)
		c.Abort()
	}
}

func (m *Manager) matchRule(path string) (Rule, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	best := Rule{}
	bestLen := -1
	for _, rule := range m.rules {
		for _, prefix := range rule.Prefixes {
			prefix = strings.TrimSpace(prefix)
			if prefix == "" || !strings.HasPrefix(path, prefix) {
				continue
			}
			// 同长度时后面的规则覆盖前面的，方便临时调整
			if len(prefix) >= bestLen {
				best, bestLen = rule, len(prefix)
			}
		}
	}
	return best, bestLen >= 0
}

func (m *Manager) serve(c *gin.Context, rule Rule) {
	if mock, ok := m.matchMock(rule, c.Request.Method, c.Request.URL.Path); ok {
		if mock.DelayMs > 0 {
			time.Sleep(time.Duration(mock.DelayMs) * time.Millisecond)
		}
		for k, v := range mock.Headers {
			c.Header(k, v)
		}
		status := mock.Status
		if status == 0 {
			status = http.StatusOK
		}
		c.Data(status, contentTypeOf(mock.Headers), []byte(mock.Body))
		return
	}

	key := cacheKey(rule, c.Request)
	if rule.CacheTTL > 0 {
		if entry, ok := m.cached(key, rule.CacheTTL); ok {
			writeEntry(c, entry)
			return
		}
	}

	resp, err := m.doRequest(rule, c.Request)
	if err != nil {
		if m.opts.OnError != nil {
			m.opts.OnError(rule, err)
		}
		// 后端挂了：有旧缓存就给旧缓存（标注 X-Proxy-Cache: stale）
		if entry, ok := m.cached(key, 0); ok {
			c.Header("X-Proxy-Cache", "stale")
			writeEntry(c, entry)
			return
		}
		c.String(http.StatusBadGateway, "代理请求失败: %v", err)
		return
	}
	defer resp.Body.Close()

	body, readErr := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if readErr != nil {
		c.String(http.StatusBadGateway, "读取后端响应失败: %v", readErr)
		return
	}
	// 后端 5xx：有旧缓存就用旧的，避免页面直接白
	if resp.StatusCode >= 500 && rule.CacheTTL > 0 {
		if entry, ok := m.cached(key, 0); ok {
			c.Header("X-Proxy-Cache", "stale")
			writeEntry(c, entry)
			return
		}
	}

	copyHeaders(c.Writer.Header(), resp.Header)
	if rule.CacheTTL > 0 && resp.StatusCode == http.StatusOK {
		m.put(key, resp.StatusCode, resp.Header, body)
	}
	c.Status(resp.StatusCode)
	_, _ = c.Writer.Write(body)
}

func (m *Manager) matchMock(rule Rule, method, path string) (Mock, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, mock := range m.mocks {
		if mock.RuleID != "" && mock.RuleID != rule.ID {
			continue
		}
		if mock.Method != "" && !strings.EqualFold(mock.Method, method) {
			continue
		}
		p := strings.TrimSpace(mock.Path)
		if p == "" {
			continue
		}
		if strings.HasSuffix(p, "*") {
			if strings.HasPrefix(path, strings.TrimSuffix(p, "*")) {
				return mock, true
			}
			continue
		}
		if path == p {
			return mock, true
		}
	}
	return Mock{}, false
}

func (m *Manager) doRequest(rule Rule, r *http.Request) (*http.Response, error) {
	target := strings.TrimRight(strings.TrimSpace(rule.Target), "/")
	if target == "" {
		return nil, fmt.Errorf("规则 %s 没有配置目标地址", rule.ID)
	}
	base, err := url.Parse(target)
	if err != nil {
		return nil, fmt.Errorf("目标地址不合法: %w", err)
	}
	if !strings.HasPrefix(base.Scheme, "http") {
		return nil, fmt.Errorf("目标地址只支持 http/https: %s", target)
	}

	u := *r.URL
	u.Scheme = base.Scheme
	u.Host = base.Host
	if base.Path != "" && base.Path != "/" {
		u.Path = strings.TrimRight(base.Path, "/") + r.URL.Path
	}
	req, err := http.NewRequestWithContext(r.Context(), r.Method, u.String(), r.Body)
	if err != nil {
		return nil, err
	}
	req.Header = r.Header.Clone()
	req.ContentLength = r.ContentLength
	req.Header.Set("X-Forwarded-Host", r.Host)
	req.Header.Set("X-Forwarded-Proto", schemeOf(r))
	req.Header.Set("X-Forwarded-For", clientIP(r))

	if m.opts.HeaderTimeout > 0 {
		ctx, cancel := context.WithTimeout(r.Context(), m.opts.HeaderTimeout)
		defer cancel()
		req = req.WithContext(ctx)
	}
	return m.client.Do(req)
}

func (m *Manager) cached(key string, ttl int) (cacheEntry, bool) {
	m.mu.RLock()
	entry, ok := m.cache[key]
	m.mu.RUnlock()
	if !ok {
		return cacheEntry{}, false
	}
	if ttl > 0 && time.Since(entry.createdAt) > time.Duration(ttl)*time.Second {
		return cacheEntry{}, false
	}
	return entry, true
}

func (m *Manager) put(key string, status int, headers http.Header, body []byte) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.cache) > 2000 {
		for k := range m.cache {
			delete(m.cache, k)
			if len(m.cache) <= 1500 {
				break
			}
		}
	}
	m.cache[key] = cacheEntry{
		status:      status,
		contentType: headers.Get("Content-Type"),
		headers:     headers.Clone(),
		body:        body,
		createdAt:   time.Now(),
	}
}

// ClearCache 清空缓存；key 为空时清全部。
func (m *Manager) ClearCache(key string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if key == "" {
		m.cache = make(map[string]cacheEntry)
		return
	}
	delete(m.cache, key)
}

// CacheKeys 当前缓存里的 key（管理页面展示用）。
func (m *Manager) CacheKeys() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	keys := make([]string, 0, len(m.cache))
	for k := range m.cache {
		keys = append(keys, k)
	}
	return keys
}

// ---------------- 管理接口 ----------------

// RApi 把管理接口注册到调用方给的 group 下（默认前缀 /api-proxy）。
func (m *Manager) RApi(r *gin.RouterGroup) {
	g := r.Group("/api-proxy")

	g.GET("/rules", define_api.WrapHandler(func(c *define_api.BasicContext) {
		rules, err := m.store.ListRules()
		if err != nil {
			c.SendJsonErr(err)
			return
		}
		c.SendJsonOk(gin.H{"rules": rules, "count": len(rules)})
	}))

	g.POST("/rules/save", define_api.WrapHandler(func(c *define_api.BasicContext) {
		var rule Rule
		if err := c.ShouldBindJSON(&rule); err != nil {
			c.SendJsonErr("请求 JSON 解析失败: " + err.Error())
			return
		}
		rule.Name = strings.TrimSpace(rule.Name)
		rule.Target = strings.TrimSpace(rule.Target)
		prefixes := make([]string, 0, len(rule.Prefixes))
		for _, p := range rule.Prefixes {
			if p = strings.TrimSpace(p); p != "" {
				prefixes = append(prefixes, p)
			}
		}
		rule.Prefixes = prefixes
		if len(prefixes) == 0 {
			c.SendJsonErr("至少配置一个接口前缀")
			return
		}
		if rule.Target == "" {
			c.SendJsonErr("目标地址必填")
			return
		}
		if rule.ID == "" {
			rule.ID = newID()
		}
		if err := m.store.SaveRule(rule); err != nil {
			c.SendJsonErr(err)
			return
		}
		m.reload()
		c.SendJsonOk(rule)
	}))

	g.POST("/rules/delete", define_api.WrapHandler(func(c *define_api.BasicContext) {
		var req struct {
			ID string `json:"id"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.SendJsonErr("请求 JSON 解析失败: " + err.Error())
			return
		}
		if err := m.store.DeleteRule(req.ID); err != nil {
			c.SendJsonErr(err)
			return
		}
		m.reload()
		c.SendJsonOk(gin.H{"deleted": true})
	}))

	g.GET("/mocks", define_api.WrapHandler(func(c *define_api.BasicContext) {
		mocks, err := m.store.ListMocks()
		if err != nil {
			c.SendJsonErr(err)
			return
		}
		c.SendJsonOk(gin.H{"mocks": mocks, "count": len(mocks)})
	}))

	g.POST("/mocks/save", define_api.WrapHandler(func(c *define_api.BasicContext) {
		var mock Mock
		if err := c.ShouldBindJSON(&mock); err != nil {
			c.SendJsonErr("请求 JSON 解析失败: " + err.Error())
			return
		}
		mock.Path = strings.TrimSpace(mock.Path)
		if mock.Path == "" {
			c.SendJsonErr("Mock 路径必填")
			return
		}
		if mock.ID == "" {
			mock.ID = newID()
		}
		if err := m.store.SaveMock(mock); err != nil {
			c.SendJsonErr(err)
			return
		}
		m.reload()
		c.SendJsonOk(mock)
	}))

	g.POST("/mocks/delete", define_api.WrapHandler(func(c *define_api.BasicContext) {
		var req struct {
			ID string `json:"id"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.SendJsonErr("请求 JSON 解析失败: " + err.Error())
			return
		}
		if err := m.store.DeleteMock(req.ID); err != nil {
			c.SendJsonErr(err)
			return
		}
		m.reload()
		c.SendJsonOk(gin.H{"deleted": true})
	}))

	g.GET("/cache/list", define_api.WrapHandler(func(c *define_api.BasicContext) {
		keys := m.CacheKeys()
		c.SendJsonOk(gin.H{"keys": keys, "count": len(keys)})
	}))

	g.POST("/cache/clear", define_api.WrapHandler(func(c *define_api.BasicContext) {
		var req struct {
			Key string `json:"key"`
		}
		_ = c.ShouldBindJSON(&req)
		m.ClearCache(strings.TrimSpace(req.Key))
		c.SendJsonOk(gin.H{"cleared": true})
	}))
}

// ---------------- 小工具 ----------------

func cacheKey(rule Rule, r *http.Request) string {
	sum := sha256.Sum256([]byte(rule.ID + "|" + r.Method + "|" + r.URL.Path + "?" + r.URL.RawQuery))
	return rule.ID + ":" + hex.EncodeToString(sum[:8])
}

func writeEntry(c *gin.Context, entry cacheEntry) {
	copyHeaders(c.Writer.Header(), entry.headers)
	c.Status(entry.status)
	_, _ = c.Writer.Write(entry.body)
}

func copyHeaders(dst, src http.Header) {
	for k, values := range src {
		switch strings.ToLower(k) {
		case "connection", "keep-alive", "transfer-encoding", "content-length":
			continue
		}
		for _, v := range values {
			dst.Add(k, v)
		}
	}
}

func contentTypeOf(headers map[string]string) string {
	for k, v := range headers {
		if strings.EqualFold(k, "Content-Type") {
			return v
		}
	}
	return "application/json; charset=utf-8"
}

func schemeOf(r *http.Request) string {
	if r.TLS != nil {
		return "https"
	}
	if v := r.Header.Get("X-Forwarded-Proto"); v != "" {
		return v
	}
	return "http"
}

func clientIP(r *http.Request) string {
	if v := r.Header.Get("X-Forwarded-For"); v != "" {
		return v
	}
	return r.RemoteAddr
}

func newID() string {
	return fmt.Sprintf("r%d", time.Now().UnixNano())
}

// ---------------- 内存存储 ----------------

// MemoryStore 默认存储：进程内保存，重启即丢；适合测试或单实例临时使用。
type MemoryStore struct {
	mu    sync.RWMutex
	rules []Rule
	mocks []Mock
}

// NewMemoryStore 创建内存存储
func NewMemoryStore() *MemoryStore { return &MemoryStore{} }

func (s *MemoryStore) ListRules() ([]Rule, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]Rule(nil), s.rules...), nil
}

func (s *MemoryStore) SaveRule(rule Rule) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.rules {
		if s.rules[i].ID == rule.ID {
			s.rules[i] = rule
			return nil
		}
	}
	s.rules = append(s.rules, rule)
	return nil
}

func (s *MemoryStore) DeleteRule(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.rules[:0]
	for _, rule := range s.rules {
		if rule.ID != id {
			out = append(out, rule)
		}
	}
	s.rules = out
	return nil
}

func (s *MemoryStore) ListMocks() ([]Mock, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]Mock(nil), s.mocks...), nil
}

func (s *MemoryStore) SaveMock(mock Mock) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.mocks {
		if s.mocks[i].ID == mock.ID {
			s.mocks[i] = mock
			return nil
		}
	}
	s.mocks = append(s.mocks, mock)
	return nil
}

func (s *MemoryStore) DeleteMock(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.mocks[:0]
	for _, mock := range s.mocks {
		if mock.ID != id {
			out = append(out, mock)
		}
	}
	s.mocks = out
	return nil
}

var _ = bytes.MinRead