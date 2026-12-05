package dbcache

import (
	"context"
	"errors"
	"fmt"
	"path"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/eko/gocache/lib/v4/cache"
	libStore "github.com/eko/gocache/lib/v4/store"
	redisStore "github.com/eko/gocache/store/redis/v4"
	"github.com/gomooth/framework/dbquery"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
)

func newRedisCacheManager(t *testing.T) (*cache.Cache[string], *miniredis.Miniredis) {
	t.Helper()
	mr, err := miniredis.Run()
	assert.NoError(t, err)

	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	cacheStore := redisStore.NewRedis(rdb, libStore.WithExpiration(5*time.Minute))
	mgr := cache.New[string](cacheStore)

	return mgr, mr
}

func TestRedis_First_MissThenHit(t *testing.T) {
	mgr, mr := newRedisCacheManager(t)
	defer mr.Close()

	c := New[testEntity, testFilter]("test", mgr)

	callCount := 0
	entity := &testEntity{ID: 1, Name: "hello"}

	// 第一次 miss
	result, err := c.First(context.Background(), 1, func(_ context.Context) (*testEntity, error) {
		callCount++
		return entity, nil
	})
	assert.NoError(t, err)
	assert.Equal(t, entity.ID, result.ID)
	assert.Equal(t, 1, callCount)

	// 第二次 hit
	result, err = c.First(context.Background(), 1, func(_ context.Context) (*testEntity, error) {
		callCount++
		return entity, nil
	})
	assert.NoError(t, err)
	assert.Equal(t, entity.ID, result.ID)
	assert.Equal(t, 1, callCount, "should hit cache on second call")
}

func TestRedis_Remember_MissThenHit(t *testing.T) {
	mgr, mr := newRedisCacheManager(t)
	defer mr.Close()

	c := New[testEntity, testFilter]("test", mgr)

	callCount := 0
	data := []byte(`{"value":42}`)

	_, err := c.Remember(context.Background(), "rkey", func(_ context.Context) ([]byte, error) {
		callCount++
		return data, nil
	})
	assert.NoError(t, err)
	assert.Equal(t, 1, callCount)

	result, err := c.Remember(context.Background(), "rkey", func(_ context.Context) ([]byte, error) {
		callCount++
		return data, nil
	})
	assert.NoError(t, err)
	assert.Equal(t, data, result)
	assert.Equal(t, 1, callCount, "should hit cache on second call")
}

func TestRedis_ClearWithAll_InvalidatesCache(t *testing.T) {
	mgr, mr := newRedisCacheManager(t)
	defer mr.Close()

	c := New[testEntity, testFilter]("test", mgr)

	entity1 := &testEntity{ID: 1, Name: "one"}
	entity2 := &testEntity{ID: 2, Name: "two"}

	_, _ = c.First(context.Background(), 1, func(_ context.Context) (*testEntity, error) {
		return entity1, nil
	})
	_, _ = c.First(context.Background(), 2, func(_ context.Context) (*testEntity, error) {
		return entity2, nil
	})

	err := c.Clear(context.Background(), ClearWithAll(true))
	assert.NoError(t, err)

	callCount := 0
	_, _ = c.First(context.Background(), 1, func(_ context.Context) (*testEntity, error) {
		callCount++
		return entity1, nil
	})
	_, _ = c.First(context.Background(), 2, func(_ context.Context) (*testEntity, error) {
		callCount++
		return entity2, nil
	})
	assert.Equal(t, 2, callCount, "all cache entries should be invalidated")
}

func TestRedis_List_MissThenHit(t *testing.T) {
	mgr, mr := newRedisCacheManager(t)
	defer mr.Close()

	c := New[testEntity, testFilter]("test", mgr)

	records := []*testEntity{{ID: 1, Name: "foo"}}
	q := dbquery.NewQuery(testFilter{Name: "foo"})
	callCount := 0

	_, err := c.List(context.Background(), q, func(_ context.Context) ([]*testEntity, error) {
		callCount++
		return records, nil
	})
	assert.NoError(t, err)
	assert.Equal(t, 1, callCount)

	result, err := c.List(context.Background(), q, func(_ context.Context) ([]*testEntity, error) {
		callCount++
		return records, nil
	})
	assert.NoError(t, err)
	assert.Equal(t, 1, callCount, "should hit cache on second call")
	assert.Equal(t, records[0].ID, result[0].ID)
}

func TestRedis_Paginate_MissThenHit(t *testing.T) {
	mgr, mr := newRedisCacheManager(t)
	defer mr.Close()

	c := New[testEntity, testFilter]("test", mgr)

	records := []*testEntity{{ID: 1, Name: "foo"}}
	total := uint(1)
	q := dbquery.NewQuery(testFilter{Name: "foo"}, dbquery.WithOffsetPage[testFilter](0, 10))
	callCount := 0

	_, _, err := c.Paginate(context.Background(), q, func(_ context.Context) ([]*testEntity, uint, error) {
		callCount++
		return records, total, nil
	})
	assert.NoError(t, err)
	assert.Equal(t, 1, callCount)

	result, count, err := c.Paginate(context.Background(), q, func(_ context.Context) ([]*testEntity, uint, error) {
		callCount++
		return records, total, nil
	})
	assert.NoError(t, err)
	assert.Equal(t, 1, callCount, "should hit cache on second call")
	assert.Equal(t, total, count)
	assert.Equal(t, records[0].ID, result[0].ID)
}

// newRedisTagSweeper 构造与 WithTagSweeper 注入契约一致的扫删闭包：
// 扫删键集合双模式收窄——精确键 gocache_tag_<tagPrefix> ∪ 冒号前缀键
// gocache_tag_<tagPrefix>:*（宽前缀 gocache_tag_<tagPrefix>* 在实例名互为
// 前缀时会连带兄弟实例键族），逐键取 SMembers 成员（数据键）连同集合键
// 一并删除。
func newRedisTagSweeper(rdb *redis.Client) func(ctx context.Context, tagPrefix string) error {
	return func(ctx context.Context, tagPrefix string) error {
		tagKeys := []string{fmt.Sprintf(redisStore.RedisTagPattern, tagPrefix)}
		iter := rdb.Scan(ctx, 0, fmt.Sprintf(redisStore.RedisTagPattern, tagPrefix+":*"), 100).Iterator()
		for iter.Next(ctx) {
			tagKeys = append(tagKeys, iter.Val())
		}
		if err := iter.Err(); err != nil {
			return err
		}
		for _, tagKey := range tagKeys {
			members, err := rdb.SMembers(ctx, tagKey).Result()
			if err != nil {
				return err
			}
			if len(members) > 0 {
				if err := rdb.Del(ctx, members...).Err(); err != nil {
					return err
				}
			}
			if err := rdb.Del(ctx, tagKey).Err(); err != nil {
				return err
			}
		}
		return nil
	}
}

// keysMatching 返回 miniredis 中匹配 glob 模式的键（miniredis Keys 不支持模式参数）
func keysMatching(t *testing.T, mr *miniredis.Miniredis, pattern string) []string {
	t.Helper()
	var matched []string
	for _, k := range mr.Keys() {
		ok, err := path.Match(pattern, k)
		if err != nil {
			t.Fatalf("bad pattern %q: %v", pattern, err)
		}
		if ok {
			matched = append(matched, k)
		}
	}
	return matched
}

func TestClearWithAllSweeperZeroOwnFamily(t *testing.T) {
	mgr, mr := newRedisCacheManager(t)
	defer mr.Close()
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer rdb.Close()

	c := New[testEntity, testFilter]("test", mgr, WithTagSweeper(newRedisTagSweeper(rdb)))
	// 兄弟实例名与 test 互为前缀：宽前缀扫删的连坐对象（对照断言）
	sibling := New[testEntity, testFilter]("test2", mgr)

	// 经 First/Paginate/Remember 写入多层数据键与子 tag 集合键
	_, _ = c.First(context.Background(), 1, func(_ context.Context) (*testEntity, error) {
		return &testEntity{ID: 1, Name: "one"}, nil
	})
	_, _ = sibling.First(context.Background(), 2, func(_ context.Context) (*testEntity, error) {
		return &testEntity{ID: 2, Name: "two"}, nil
	})
	q := dbquery.NewQuery(testFilter{Name: "foo"}, dbquery.WithOffsetPage[testFilter](0, 10))
	_, _, _ = c.Paginate(context.Background(), q, func(_ context.Context) ([]*testEntity, uint, error) {
		return []*testEntity{{ID: 1, Name: "foo"}}, 1, nil
	})
	_, _ = c.Remember(context.Background(), "rkey", func(_ context.Context) ([]byte, error) {
		return []byte(`{"value":42}`), nil
	})

	// 前置：自有 tag 键族与数据键确实存在，避免空转断言
	assert.True(t, mr.Exists("gocache_tag_dbcache:test"), "own tag key should exist before Clear")
	assert.NotEmpty(t, keysMatching(t, mr, "gocache_tag_dbcache:test:*"), "own sub tag keys should exist before Clear")
	assert.NotEmpty(t, keysMatching(t, mr, "test:*"), "data keys should exist before Clear")

	err := c.Clear(context.Background(), ClearWithAll(true))
	assert.NoError(t, err)

	// 自有 tag 键族（ownTag 精确键 + 全部子 tag 键）清零
	assert.False(t, mr.Exists("gocache_tag_dbcache:test"), "own tag key should be swept")
	assert.Empty(t, keysMatching(t, mr, "gocache_tag_dbcache:test:*"), "own sub tag keys should be swept")
	// 数据键零残留
	assert.Empty(t, keysMatching(t, mr, "test:*"), "data keys should have no residue")
	// 兄弟实例键族不受波及（名互为前缀——宽前缀过匹配防护）
	assert.NotEmpty(t, keysMatching(t, mr, "gocache_tag_dbcache:test2*"), "sibling tag family keys should survive")
	assert.NotEmpty(t, keysMatching(t, mr, "test2:*"), "sibling data keys should survive")
}

func TestClearWithAllWithoutSweeperKeepsOwnInvalidate(t *testing.T) {
	mgr, mr := newRedisCacheManager(t)
	defer mr.Close()

	c := New[testEntity, testFilter]("test", mgr)

	_, _ = c.First(context.Background(), 1, func(_ context.Context) (*testEntity, error) {
		return &testEntity{ID: 1, Name: "one"}, nil
	})
	_, _ = c.Remember(context.Background(), "rkey", func(_ context.Context) ([]byte, error) {
		return []byte(`{"value":42}`), nil
	})

	err := c.Clear(context.Background(), ClearWithAll(true))
	assert.NoError(t, err)

	// 未注入 sweeper：ownTag 失效仍生效，数据键清空
	assert.Empty(t, keysMatching(t, mr, "test:*"), "data keys should be cleared by own tag invalidate")
	// ownTag 集合键本身被删（现状语义不回退）
	assert.False(t, mr.Exists("gocache_tag_dbcache:test"), "own tag key should be deleted")
}

func TestClearWithAllGeneralTagSurvives(t *testing.T) {
	mgr, mr := newRedisCacheManager(t)
	defer mr.Close()
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer rdb.Close()

	c := New[testEntity, testFilter]("test", mgr, WithTagSweeper(newRedisTagSweeper(rdb)))
	other := New[testEntity, testFilter]("other", mgr)

	_, _ = c.Remember(context.Background(), "rkey", func(_ context.Context) ([]byte, error) {
		return []byte(`{"value":42}`), nil
	})
	_, _ = other.Remember(context.Background(), "okey", func(_ context.Context) ([]byte, error) {
		return []byte(`{"value":7}`), nil
	})

	err := c.Clear(context.Background(), ClearWithAll(true))
	assert.NoError(t, err)

	// 通用 tag 集合键为跨实例共享键，ClearWithAll 只清本实例，不得波及
	assert.True(t, mr.Exists("gocache_tag_dbcache"), "general tag key must survive ClearWithAll")
	assert.True(t, mr.Exists("other:remember:okey"), "other instance data should be untouched")
}

// TestClearWithAllSweeperErrorKeepsOwnInvalidate 扫删失败错误路径：注入恒失败
// 闭包时 Clear 返回包装错误（注入错误可经 errors.Is 追溯），且先行的自身
// tag 失效效果保留（数据键已清、ownTag 集合键已删）——部分效果不回滚。
func TestClearWithAllSweeperErrorKeepsOwnInvalidate(t *testing.T) {
	mgr, mr := newRedisCacheManager(t)
	defer mr.Close()

	sweepErr := errors.New("sweep injected failure")
	c := New[testEntity, testFilter]("test", mgr,
		WithTagSweeper(func(_ context.Context, _ string) error { return sweepErr }))

	_, _ = c.First(context.Background(), 1, func(_ context.Context) (*testEntity, error) {
		return &testEntity{ID: 1, Name: "one"}, nil
	})
	_, _ = c.Remember(context.Background(), "rkey", func(_ context.Context) ([]byte, error) {
		return []byte(`{"value":42}`), nil
	})

	// 前置：数据键确实存在，避免空转断言
	assert.NotEmpty(t, keysMatching(t, mr, "test:*"), "data keys should exist before Clear")

	err := c.Clear(context.Background(), ClearWithAll(true))

	// 失败上抛且为包装形态：注入错误可追溯、消息含扫删语义
	assert.Error(t, err, "sweep failure should propagate")
	assert.ErrorIs(t, err, sweepErr, "wrapped sweep error should stay traceable")
	assert.Contains(t, err.Error(), "tag sweep failed")

	// 先行的自身 tag 失效不回滚：数据键已清、ownTag 集合键已删
	assert.Empty(t, keysMatching(t, mr, "test:*"), "completed own tag invalidate effect should be kept")
	assert.False(t, mr.Exists("gocache_tag_dbcache:test"), "own tag key should be deleted by own tag invalidate")
}
