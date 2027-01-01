package redismanager

import (
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/gomooth/xerror"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
)

// newTestClient 创建仅用于句柄存取测试的客户端（不 Ping，不要求真实 Redis）
func newTestClient() *redis.Client {
	return redis.NewClient(&redis.Options{Addr: "127.0.0.1:0"})
}

func TestNewMemoryManager(t *testing.T) {
	manager := NewMemoryManager()
	assert.Implements(t, (*IRedisManager)(nil), manager)
}

func TestRegisterAndGet(t *testing.T) {
	manager := NewMemoryManager()

	// 创建测试客户端（不连接真实 Redis）
	client := newTestClient()

	// 测试注册后能正常获取
	err := manager.Register("test_redis", client)
	assert.NoError(t, err)

	retrievedClient, err := manager.Get("test_redis")
	assert.NoError(t, err)
	assert.NotNil(t, retrievedClient)
	assert.Equal(t, client, retrievedClient)
}

func TestGetNotFound(t *testing.T) {
	manager := NewMemoryManager()

	// 测试获取不存在的 Redis 连接
	_, err := manager.Get("nonexistent_redis")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), `connection "nonexistent_redis" not found`)
}

func TestGetEmptyName(t *testing.T) {
	manager := NewMemoryManager()

	_, err := manager.Get("")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "connection name cannot be empty")
}

func TestRegisterEmptyName(t *testing.T) {
	manager := NewMemoryManager()

	// 测试注册空名称
	err := manager.Register("", newTestClient())
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "connection name cannot be empty")

	var target xerror.XError
	assert.True(t, errors.As(err, &target))
}

func TestRegisterNilClient(t *testing.T) {
	manager := NewMemoryManager()

	// 测试注册 nil 客户端
	err := manager.Register("test_redis", nil)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "client cannot be nil")

	var target xerror.XError
	assert.True(t, errors.As(err, &target))
}

func TestRegisterDuplicate(t *testing.T) {
	manager := NewMemoryManager()

	// 创建第一个客户端
	client1 := newTestClient()

	// 创建第二个客户端
	client2 := newTestClient()

	// 第一次注册
	err := manager.Register("test_redis", client1)
	assert.NoError(t, err)

	// 重复注册同名连接（应该不报错）
	err = manager.Register("test_redis", client2)
	assert.NoError(t, err)

	// 获取的应该是最新注册的客户端
	retrievedClient, err := manager.Get("test_redis")
	assert.NoError(t, err)
	assert.Equal(t, client2, retrievedClient)
	assert.NotEqual(t, client1, retrievedClient)
}

func TestCloseAll(t *testing.T) {
	manager := NewMemoryManager()

	clientA := newTestClient()
	clientB := newTestClient()
	assert.NoError(t, manager.Register("alpha", clientA))
	assert.NoError(t, manager.Register("beta", clientB))

	assert.NoError(t, manager.CloseAll())

	// CloseAll 关闭所有连接并清空注册表：Get 返回 not found（fail-fast，死连接句柄比报错更危险）、List 为空
	_, err := manager.Get("alpha")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), `connection "alpha" not found`)

	names := manager.List()
	assert.Equal(t, 0, len(names))
}

func TestCloseAllEmpty(t *testing.T) {
	manager := NewMemoryManager()

	// 空注册表关闭也应无错误
	assert.NoError(t, manager.CloseAll())
}

func TestConcurrentAccess(t *testing.T) {
	manager := NewMemoryManager()
	const numGoroutines = 100
	const numClients = 5
	var wg sync.WaitGroup
	errChan := make(chan error, numGoroutines)

	// 创建测试客户端
	clients := make([]*redis.Client, numClients)
	for i := 0; i < numClients; i++ {
		clients[i] = newTestClient()
	}

	// 启动100个goroutine并发执行Register和Get
	for i := 0; i < numGoroutines; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()

			clientIndex := id % numClients
			clientName := fmt.Sprintf("redis_%d", clientIndex)

			// 执行Register和Get操作
			err := manager.Register(clientName, clients[clientIndex])
			if err != nil {
				errChan <- err
				return
			}

			retrievedClient, err := manager.Get(clientName)
			if err != nil {
				errChan <- err
				return
			}

			// 确保获取到正确的客户端
			if retrievedClient != clients[clientIndex] {
				errChan <- fmt.Errorf("expected client %d, got different one", clientIndex)
				return
			}
		}(i)
	}

	wg.Wait()
	close(errChan)

	// 检查是否有错误发生
	for err := range errChan {
		assert.NoError(t, err)
	}
}

func TestList_Empty(t *testing.T) {
	manager := NewMemoryManager()
	names := manager.List()
	assert.Equal(t, 0, len(names))
}

func TestList_WithConnections(t *testing.T) {
	manager := NewMemoryManager()

	// 乱序注册，验证排序返回
	err := manager.Register("beta", newTestClient())
	assert.NoError(t, err)
	err = manager.Register("alpha", newTestClient())
	assert.NoError(t, err)

	names := manager.List()
	assert.Equal(t, []string{"alpha", "beta"}, names)
}

func TestList_AfterUnregister(t *testing.T) {
	manager := NewMemoryManager()

	err := manager.Register("alpha", newTestClient())
	assert.NoError(t, err)
	err = manager.Register("beta", newTestClient())
	assert.NoError(t, err)

	_ = manager.Unregister("alpha")
	names := manager.List()
	assert.Equal(t, []string{"beta"}, names)
}
