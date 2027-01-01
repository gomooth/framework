package redismanager

import "github.com/redis/go-redis/v9"

// IRedisManager Redis 连接管理器
type IRedisManager interface {
	// Register 注册 Redis 连接
	Register(name string, client *redis.Client) error
	// Unregister 注销 Redis 连接
	Unregister(name string) error
	// Get 获取 Redis 连接
	Get(name string) (*redis.Client, error)
	// CloseAll 关闭所有 Redis 连接并清空注册表；此后 Get 返回 not found
	CloseAll() error
	// List 返回所有已注册的 Redis 连接名
	List() []string
}
