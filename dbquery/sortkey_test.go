package dbquery

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"testing"

	"github.com/gomooth/framework/pager"
	"github.com/stretchr/testify/assert"
)

// keysText 把键列表拼成 "id DESC,created_at ASC" 形态便于断言
func keysText(keys []sortKey) string {
	texts := make([]string, len(keys))
	for i, k := range keys {
		texts[i] = k.text()
	}
	return strings.Join(texts, ",")
}

func TestDefaultSortKey(t *testing.T) {
	t.Run("default field in whitelist", func(t *testing.T) {
		m := NewSortMapping(WithSortFields("id", "created_at"), WithDefaultSort("created_at", "asc"))
		col, desc := m.DefaultSortKey()
		assert.Equal(t, "created_at", col)
		assert.False(t, desc)
	})
	t.Run("default field not in whitelist falls back to id DESC", func(t *testing.T) {
		m := NewSortMapping(WithSortFields("name"))
		col, desc := m.DefaultSortKey()
		assert.Equal(t, "id", col)
		assert.True(t, desc)
	})
	t.Run("WithDefaultSort empty string leaves default untouched", func(t *testing.T) {
		m := NewSortMapping(WithDefaultSort(""))
		col, desc := m.DefaultSortKey()
		assert.Equal(t, "id", col)
		assert.True(t, desc)
	})
	t.Run("DefaultSort text is derived from key", func(t *testing.T) {
		m := NewSortMapping(WithSortFields("created_at"), WithDefaultSort("created_at", "ASC"))
		assert.Equal(t, "created_at ASC", m.DefaultSort())
		assert.Equal(t, "id DESC", NewSortMapping().DefaultSort())
	})
}

func TestResolveSortKeys(t *testing.T) {
	t.Run("nil spec with nil mapping yields nil", func(t *testing.T) {
		keys, err := resolveSortKeys(nil, nil)
		assert.NoError(t, err)
		assert.Nil(t, keys)
	})
	t.Run("nil spec with mapping yields default key", func(t *testing.T) {
		keys, err := resolveSortKeys(nil, NewSortMapping())
		assert.NoError(t, err)
		assert.Equal(t, "id DESC", keysText(keys))
	})
	t.Run("empty sorters with nil mapping yields nil", func(t *testing.T) {
		keys, err := resolveSortKeys(NewSortSpec([]pager.Sorter{}), nil)
		assert.NoError(t, err)
		assert.Nil(t, keys)
	})
	t.Run("empty sorters with mapping yields default key", func(t *testing.T) {
		keys, err := resolveSortKeys(NewSortSpec([]pager.Sorter{}), NewSortMapping())
		assert.NoError(t, err)
		assert.Equal(t, "id DESC", keysText(keys))
	})
	t.Run("duplicate column keeps first occurrence", func(t *testing.T) {
		keys, err := resolveSortKeys(NewSortSpec(pager.ParseSorts("-id,id")), NewSortMapping(WithSortFields("id")))
		assert.NoError(t, err)
		assert.Equal(t, "id DESC", keysText(keys))
	})
	t.Run("different aliases mapping to same column keeps first", func(t *testing.T) {
		keys, err := resolveSortKeys(NewSortSpec(pager.ParseSorts("-time,-created_at")),
			NewSortMapping(WithSortKeyMap(map[string]string{"time": "created_at"}), WithSortFields("created_at")))
		assert.NoError(t, err)
		assert.Equal(t, "created_at DESC", keysText(keys))
	})
	t.Run("key map resolves alias to column", func(t *testing.T) {
		keys, err := resolveSortKeys(NewSortSpec(pager.ParseSorts("-time,id")),
			NewSortMapping(WithSortKeyMap(map[string]string{"time": "created_at"}), WithSortFields("id")))
		assert.NoError(t, err)
		assert.Equal(t, "created_at DESC,id ASC", keysText(keys))
	})
	t.Run("custom sort maps to ASC", func(t *testing.T) {
		keys, err := resolveSortKeys(NewSortSpec([]pager.Sorter{{Field: "rank", Sorted: pager.Custom}}),
			NewSortMapping(WithSortFields("rank")))
		assert.NoError(t, err)
		assert.Equal(t, "rank ASC", keysText(keys))
	})
	t.Run("lenient unknown field falls back to default", func(t *testing.T) {
		warns := captureWarns(t)
		keys, err := resolveSortKeys(NewSortSpec(pager.ParseSorts("-foo")), NewSortMapping(WithSortFields("id")))
		assert.NoError(t, err)
		assert.Equal(t, "id DESC", keysText(keys))
		assert.Len(t, warns(), 1)
		assert.Contains(t, warns()[0], "unknown sort field")
	})
	t.Run("strict unknown field returns error", func(t *testing.T) {
		_, err := resolveSortKeys(NewSortSpec(pager.ParseSorts("-foo")),
			NewSortMapping(WithSortFields("id"), WithStrictSort(true)))
		assert.ErrorContains(t, err, "unknown sort field: foo")
	})
	t.Run("nil mapping with sorters resolves against empty whitelist", func(t *testing.T) {
		warns := captureWarns(t)
		keys, err := resolveSortKeys(NewSortSpec(pager.ParseSorts("-id")), nil)
		assert.NoError(t, err)
		assert.Equal(t, "id DESC", keysText(keys)) // 全跳过 → 回退缺省键
		assert.Len(t, warns(), 1)
	})
}

func TestDirectionNames(t *testing.T) {
	assert.Equal(t, "after", cursorDirectionName(pager.CursorAfter))
	assert.Equal(t, "before", cursorDirectionName(pager.CursorBefore))
	t.Run("unknown direction name", func(t *testing.T) {
		assert.Equal(t, "unknown", cursorDirectionName(pager.CursorDirection(2)))
	})
	assert.Equal(t, "DESC", sortDirectionName(true))
	assert.Equal(t, "ASC", sortDirectionName(false))
}

// captureWarns 把全局 slog 默认 logger 换成捕获 handler，返回读取已捕获 Warn 消息的函数
func captureWarns(t *testing.T) func() []string {
	t.Helper()

	mu := &sync.Mutex{}
	var msgs []string
	prev := slog.Default()
	slog.SetDefault(slog.New(&captureHandler{mu: mu, msgs: &msgs}))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return func() []string {
		mu.Lock()
		defer mu.Unlock()
		out := make([]string, len(msgs))
		copy(out, msgs)
		return out
	}
}

// captureHandler 捕获 slog 记录的 handler，仅保留 Warn 及以上的消息文本
type captureHandler struct {
	mu   *sync.Mutex
	msgs *[]string
}

func (h *captureHandler) Enabled(_ context.Context, _ slog.Level) bool { return true }

func (h *captureHandler) Handle(_ context.Context, r slog.Record) error {
	if r.Level >= slog.LevelWarn {
		h.mu.Lock()
		defer h.mu.Unlock()
		*h.msgs = append(*h.msgs, r.Message)
	}
	return nil
}

func (h *captureHandler) WithAttrs([]slog.Attr) slog.Handler { return h }

func (h *captureHandler) WithGroup(string) slog.Handler { return h }
