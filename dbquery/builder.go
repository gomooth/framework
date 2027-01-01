package dbquery

import (
	"fmt"
	"log/slog"

	"github.com/gomooth/framework/pager"
	"gorm.io/gorm"
)

// Build 将 IQuery 应用到 GORM DB 实例，一站式构建。
// 内部按顺序调用 ApplyFilter → ApplyPreloads → 排序 → 分页，
// 分页经排序键列表与游标对齐（见 ApplyPage 注释）；每个步骤也可独立调用。
func Build[F any](db *gorm.DB, q IQuery[F], opts ...BuildOption[F]) (*gorm.DB, error) {
	cfg := &buildConfig[F]{}
	for _, opt := range opts {
		opt(cfg)
	}

	// 1. 过滤条件
	db = ApplyFilter(db, q, cfg.filterTransfer)

	// 2. 预加载
	db = ApplyPreloads(db, q.Preloads())

	// 3. 排序
	keys, err := resolveSortKeys(q.Sort(), cfg.sortMapping)
	if err != nil {
		return db, err
	}
	db = applySortKeys(db, keys)

	// 4. 分页
	if q.Page() != nil && !cfg.skipPage {
		db, err = applyPage(db, q.Page(), keys, cfg.sortMapping)
		if err != nil {
			return db, err
		}
	}

	return db, nil
}

// --- 可独立调用的分解步骤 ---

// ApplyFilter 应用过滤条件到 GORM 查询
func ApplyFilter[F any](db *gorm.DB, q IQuery[F], transfer func(*F, *gorm.DB) *gorm.DB) *gorm.DB {
	if transfer != nil && q.Filter() != nil {
		db = transfer(q.Filter(), db)
	}
	return db
}

// ApplyPreloads 应用预加载
func ApplyPreloads(db *gorm.DB, preloads []string) *gorm.DB {
	for _, p := range preloads {
		db = db.Preload(p)
	}
	return db
}

// ApplySort 应用排序规则，使用 SortMapping 做字段映射和校验。
// 未知字段严格模式报错、宽松模式 Warn 跳过；同列只保留首个，全部被跳过时回退缺省排序。
func ApplySort(db *gorm.DB, spec ISortSpec, mapping *SortMapping) (*gorm.DB, error) {
	if mapping == nil {
		mapping = NewSortMapping()
	}

	keys, err := resolveSortKeys(spec, mapping)
	if err != nil {
		return db, err
	}
	return applySortKeys(db, keys), nil
}

// ApplyPage 应用分页（偏移量或游标）。
// 独立调用时无排序上下文：游标列按 Direction 自排，不与排序键对齐，可能与调用方已应用的排序同列双写；
// 经 Build 调用时按排序键列表对齐（去重、比较方向与排序方向一致、首批补 tie-breaker）。
func ApplyPage(db *gorm.DB, page IPageSpec) *gorm.DB {
	db, _ = applyPage(db, page, nil, nil)
	return db
}

// applyPage 分页内部实现。keys 为空（len == 0，不比 nil）即无排序上下文：游标不与排序键对齐、按 Direction 自排。
func applyPage(db *gorm.DB, page IPageSpec, keys []sortKey, mapping *SortMapping) (*gorm.DB, error) {
	switch p := page.(type) {
	case OffsetPage:
		db = db.Offset(p.Offset).Limit(p.Limit)
	case *CursorPageSpec:
		hasValue := len(p.Page.Value) > 0 && len(p.Column) > 0
		col, ok := p.Fields[p.Column]
		whitelisted := ok && col != ""
		if hasValue && !whitelisted {
			// 白名单是注入防线，映射为空列名视同未白名单：两种路径同口径，只 Warn + LIMIT（严格模式亦不升级为错误）
			slog.Warn("dbquery: unknown cursor field skipped",
				slog.String("component", "dbquery"),
				slog.String("field", p.Column),
			)
			return db.Limit(p.Page.Limit), nil
		}
		if len(keys) == 0 {
			// 无排序上下文：游标列按 Direction 自排，不与排序键对齐，可能与调用方已应用的排序同列双写
			if hasValue {
				if p.Page.Direction == pager.CursorBefore {
					db = db.Where(col+" < ?", p.Page.Value).Order(col + " DESC")
				} else {
					db = db.Where(col+" > ?", p.Page.Value).Order(col + " ASC")
				}
			}
			return db.Limit(p.Page.Limit), nil
		}

		// 有排序上下文：按数据库列名在键列表中定位游标列（非恒等 Fields 映射下逻辑名必然 miss）
		strict := mapping != nil && mapping.IsStrict()
		idx := -1
		for i, k := range keys {
			if k.column == col {
				idx = i
				break
			}
		}
		// 游标列不在键列表：补为末键 tie-breaker；严格模式仅后续批判错（首批无 WHERE 无矛盾）
		if idx == -1 && whitelisted {
			if strict && hasValue {
				return db, fmt.Errorf("cursor column %q is not a sort key", col)
			}
			tie := sortKey{column: col, desc: p.Page.Direction == pager.CursorBefore}
			db = db.Order(tie.text())
		}
		if idx > 0 && strict && hasValue {
			return db, fmt.Errorf("cursor column %q must be the first sort key", col)
		}
		if hasValue {
			// 比较方向取游标列在 ORDER BY 中的方向：在键列表即键方向，否则为刚补的 tie-breaker 方向
			desc := p.Page.Direction == pager.CursorBefore
			if idx != -1 {
				desc = keys[idx].desc
				if (p.Page.Direction == pager.CursorBefore) != desc {
					if strict {
						return db, fmt.Errorf("cursor direction %s conflicts with sort order %s of %q",
							cursorDirectionName(p.Page.Direction), sortDirectionName(desc), col)
					}
					slog.Warn("dbquery: cursor direction conflicts with sort, sort order wins",
						slog.String("component", "dbquery"),
						slog.String("column", col),
						slog.String("cursor_direction", cursorDirectionName(p.Page.Direction)),
						slog.String("sort_direction", sortDirectionName(desc)),
					)
				}
			}
			if desc {
				db = db.Where(col+" < ?", p.Page.Value)
			} else {
				db = db.Where(col+" > ?", p.Page.Value)
			}
		}
		db = db.Limit(p.Page.Limit)
	}
	return db, nil
}

// --- BuildOption 和 buildConfig ---

// BuildOption Build 函数的配置选项
type BuildOption[F any] func(*buildConfig[F])

type buildConfig[F any] struct {
	filterTransfer func(*F, *gorm.DB) *gorm.DB
	sortMapping    *SortMapping
	skipPage       bool
}

// WithFilterTransfer 设置过滤条件转换函数
func WithFilterTransfer[F any](fn func(*F, *gorm.DB) *gorm.DB) BuildOption[F] {
	return func(c *buildConfig[F]) {
		c.filterTransfer = fn
	}
}

// WithSortMapping 设置排序字段映射
func WithSortMapping[F any](m *SortMapping) BuildOption[F] {
	return func(c *buildConfig[F]) {
		c.sortMapping = m
	}
}

// WithSkipPage 跳过分页应用，用于 Count 查询等不需要 offset/limit 的场景
func WithSkipPage[F any]() BuildOption[F] {
	return func(c *buildConfig[F]) {
		c.skipPage = true
	}
}
