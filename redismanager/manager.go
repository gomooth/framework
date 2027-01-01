package redismanager

import (
	"errors"
	"fmt"
	"sort"
	"sync"

	"github.com/gomooth/xerror"
	"github.com/redis/go-redis/v9"
)

// memoryManager 基于 sync.Map 的内存 Redis 连接管理器
type memoryManager struct {
	connections sync.Map
}

var _ IRedisManager = (*memoryManager)(nil)

// NewMemoryManager 创建内存 Redis 连接管理器
func NewMemoryManager() IRedisManager {
	return &memoryManager{}
}

// Register 注册 Redis 连接
func (m *memoryManager) Register(name string, client *redis.Client) error {
	if name == "" {
		return xerror.New(fmt.Sprintf("redismanager: connection name cannot be empty"))
	}
	if client == nil {
		return xerror.New(fmt.Sprintf("redismanager: redis client cannot be nil"))
	}
	m.connections.Store(name, client)
	return nil
}

// Get 获取 Redis 连接
func (m *memoryManager) Get(name string) (*redis.Client, error) {
	if name == "" {
		return nil, xerror.New(fmt.Sprintf("redismanager: connection name cannot be empty"))
	}
	val, ok := m.connections.Load(name)
	if !ok {
		return nil, xerror.New(fmt.Sprintf("redismanager: connection %q not found", name))
	}
	client, ok := val.(*redis.Client)
	if !ok {
		return nil, xerror.New(fmt.Sprintf("redismanager: connection %q has unexpected type", name))
	}
	return client, nil
}

// Unregister 注销 Redis 连接
func (m *memoryManager) Unregister(name string) error {
	if name == "" {
		return xerror.New(fmt.Sprintf("redismanager: connection name cannot be empty"))
	}
	m.connections.Delete(name)
	return nil
}

// CloseAll 关闭所有 Redis 连接并清空注册表；此后 Get 返回 not found（fail-fast，避免调用方拿到已关闭的死连接句柄）。
// 关闭错误经 fmt.Errorf %w 包装后由 errors.Join 聚合（仅单个错误时返回该错误本身），不保证 errors.As 到 XError。
func (m *memoryManager) CloseAll() error {
	var errs []error
	m.connections.Range(func(key, value any) bool {
		client, ok := value.(*redis.Client)
		if !ok {
			m.connections.Delete(key)
			return true
		}
		closeErr := client.Close()
		m.connections.Delete(key)
		if closeErr != nil {
			errs = append(errs, fmt.Errorf("redismanager: close connection %q: %w", key, closeErr))
		}
		return true
	})
	return errors.Join(errs...)
}

// List 返回所有已注册的 Redis 连接名（排序返回）
func (m *memoryManager) List() []string {
	var names []string
	m.connections.Range(func(key, _ any) bool {
		if name, ok := key.(string); ok {
			names = append(names, name)
		}
		return true
	})
	sort.Strings(names)
	return names
}
