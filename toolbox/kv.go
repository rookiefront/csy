package toolbox

import "sync"

// KV 工具箱的键值存储：环境变量、代理配置都存这里。
//
// 默认用进程内存（重启就丢），只适合试用；生产环境用 WithStore 把宿主自己的
// 存储接进来（面板接的是 SQLite 的 kv 表，键名和以前一样是 toolbox.*，
// 所以老数据能直接读出来）。
type KV interface {
	Get(key string) (value string, ok bool, err error)
	Set(key, value string) error
	Delete(key string) error
}

// kv 当前使用的存储；RegisterGroup 时按 Option 换掉。
var kv KV = newMemoryKV()

type memoryKV struct {
	mu sync.RWMutex
	m  map[string]string
}

func newMemoryKV() *memoryKV {
	return &memoryKV{m: make(map[string]string)}
}

func (s *memoryKV) Get(key string) (string, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.m[key]
	return v, ok, nil
}

func (s *memoryKV) Set(key, value string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.m[key] = value
	return nil
}

func (s *memoryKV) Delete(key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.m, key)
	return nil
}

// storeKV 把三个函数包成 KV：宿主的存储包（例如 SQLite 的 Get/Set/Delete）
// 不需要改动，直接传进来就行。
type storeKV struct {
	get func(key string) (value string, ok bool, err error)
	set func(key, value string) error
	del func(key string) error
}

func (s storeKV) Get(key string) (string, bool, error) { return s.get(key) }
func (s storeKV) Set(key, value string) error          { return s.set(key, value) }
func (s storeKV) Delete(key string) error              { return s.del(key) }
