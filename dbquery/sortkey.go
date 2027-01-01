package dbquery

import (
	"fmt"
	"log/slog"

	"github.com/gomooth/framework/pager"
	"gorm.io/gorm"
)

// sortKey 一个排序键：数据库列名 + 方向
type sortKey struct {
	column string
	desc   bool
}

// text 生成 ORDER BY 片段文本，如 "id DESC"
func (k sortKey) text() string {
	return fmt.Sprintf("%s %s", k.column, sortDirectionName(k.desc))
}

// resolveSortKeys 把排序意图与映射解析为有序去重的键列表。
// spec 为 nil 或无 sorters：mapping 非 nil 返回 [缺省键]，mapping 为 nil 返回 nil（无排序上下文）。
// 有 sorters：mapping 为 nil 时按 NewSortMapping() 处理；未知字段严格报错、非严格 Warn 跳过（文案沿用既有形态）；
// 同列只保留首个；全部被跳过时回退 [缺省键]。
func resolveSortKeys(spec ISortSpec, mapping *SortMapping) ([]sortKey, error) {
	hasSorters := spec != nil && len(spec.Sorters()) > 0
	if !hasSorters {
		// 无排序上下文：mapping 为 nil 保持无排序，非 nil 回缺省键
		if mapping == nil {
			return nil, nil
		}
		col, desc := mapping.DefaultSortKey()
		return []sortKey{{column: col, desc: desc}}, nil
	}

	if mapping == nil {
		mapping = NewSortMapping()
	}
	sorters := spec.Sorters()

	keys := make([]sortKey, 0, len(sorters))
	seen := make(map[string]struct{}, len(sorters))
	for _, s := range sorters {
		col, ok := mapping.Resolve(s.Field)
		if !ok {
			if mapping.IsStrict() {
				return nil, fmt.Errorf("unknown sort field: %s", s.Field)
			}
			slog.Warn("dbquery: unknown sort field skipped",
				slog.String("component", "dbquery"),
				slog.String("field", s.Field),
			)
			continue
		}
		if _, dup := seen[col]; dup {
			continue
		}
		seen[col] = struct{}{}
		keys = append(keys, sortKey{column: col, desc: s.Sorted == pager.DESC})
	}
	if len(keys) == 0 {
		col, desc := mapping.DefaultSortKey()
		return []sortKey{{column: col, desc: desc}}, nil
	}
	return keys, nil
}

// applySortKeys 按键列表逐个追加 ORDER BY
func applySortKeys(db *gorm.DB, keys []sortKey) *gorm.DB {
	for _, k := range keys {
		db = db.Order(k.text())
	}
	return db
}

// cursorDirectionName 返回游标翻页方向的小写名称
func cursorDirectionName(d pager.CursorDirection) string {
	switch d {
	case pager.CursorAfter:
		return "after"
	case pager.CursorBefore:
		return "before"
	default:
		return "unknown"
	}
}

// sortDirectionName 返回排序方向的 SQL 关键字
func sortDirectionName(desc bool) string {
	if desc {
		return "DESC"
	}
	return "ASC"
}
