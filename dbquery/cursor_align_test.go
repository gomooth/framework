package dbquery

import (
	"fmt"
	"regexp"
	"strconv"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gomooth/framework/pager"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// cursorCase 一个矩阵用例；sql 为完整期望语句（QuoteMeta 精确匹配）
type cursorCase struct {
	name       string
	sorts      string // WithSorts；空为无用户排序
	mapping    *SortMapping
	spec       *CursorPageSpec
	sql        string // 期望完整 SQL（含 LIMIT ?）
	withCursor bool   // 期望串含游标 WHERE 条件（游标值非空且白名单放行）
	wantErr    string // 非空时期望错误包含
	wantLog    int    // 期望 Warn 条数
}

var cursorFields = map[string]string{"id": "id", "created_at": "created_at"}

func TestBuild_CursorAlign(t *testing.T) {
	idDesc := NewSortMapping(WithSortFields("id", "created_at"), WithDefaultSort("id"))
	strict := NewSortMapping(WithSortFields("id", "created_at"), WithDefaultSort("id"), WithStrictSort(true))
	base := "SELECT * FROM `test_models` WHERE `test_models`.`deleted_at` IS NULL"
	// gorm 把用户 WHERE 条件置于软删除条件之前，带游标条件的完整语句形态如下
	cursorBase := "SELECT * FROM `test_models` WHERE id < ? AND `test_models`.`deleted_at` IS NULL"
	cases := []cursorCase{
		{"same direction drops duplicate order", "", idDesc,
			&CursorPageSpec{Page: pager.CursorPage{Value: "81", Direction: pager.CursorBefore, Limit: 10}, Column: "id", Fields: cursorFields},
			cursorBase + " ORDER BY id DESC LIMIT ?", true, "", 0},
		{"conflicting direction lenient warns and sort wins", "", idDesc,
			&CursorPageSpec{Page: pager.CursorPage{Value: "81", Direction: pager.CursorAfter, Limit: 10}, Column: "id", Fields: cursorFields},
			cursorBase + " ORDER BY id DESC LIMIT ?", true, "", 1},
		{"conflicting direction strict errors", "", strict,
			&CursorPageSpec{Page: pager.CursorPage{Value: "81", Direction: pager.CursorAfter, Limit: 10}, Column: "id", Fields: cursorFields},
			"", false, "conflicts with sort order", 0},
		{"first page appends tie-breaker", "-created_at", idDesc,
			&CursorPageSpec{Page: pager.CursorPage{Direction: pager.CursorBefore, Limit: 10}, Column: "id", Fields: cursorFields},
			base + " ORDER BY created_at DESC,id DESC LIMIT ?", false, "", 0},
		{"later page keeps tie-breaker", "-created_at", idDesc,
			&CursorPageSpec{Page: pager.CursorPage{Value: "81", Direction: pager.CursorBefore, Limit: 10}, Column: "id", Fields: cursorFields},
			cursorBase + " ORDER BY created_at DESC,id DESC LIMIT ?", true, "", 0},
		{"first page tie-breaker follows direction", "-created_at", idDesc,
			&CursorPageSpec{Page: pager.CursorPage{Limit: 10}, Column: "id", Fields: cursorFields}, // Direction 零值 After
			base + " ORDER BY created_at DESC,id ASC LIMIT ?", false, "", 0},
		{"strict first page does not error on non-first key", "-created_at", strict,
			&CursorPageSpec{Page: pager.CursorPage{Direction: pager.CursorBefore, Limit: 10}, Column: "id", Fields: cursorFields},
			base + " ORDER BY created_at DESC,id DESC LIMIT ?", false, "", 0},
		{"strict later page errors when cursor not first key", "-created_at,id", strict,
			&CursorPageSpec{Page: pager.CursorPage{Value: "81", Direction: pager.CursorBefore, Limit: 10}, Column: "id", Fields: cursorFields},
			"", false, "must be the first sort key", 0},
		{"strict later page errors when cursor not a sort key", "-created_at", strict,
			&CursorPageSpec{Page: pager.CursorPage{Value: "81", Direction: pager.CursorBefore, Limit: 10}, Column: "id", Fields: cursorFields},
			"", false, "is not a sort key", 0},
		{"duplicate user sort dedups before cursor", "-id,id", idDesc,
			&CursorPageSpec{Page: pager.CursorPage{Value: "81", Direction: pager.CursorBefore, Limit: 10}, Column: "id", Fields: cursorFields},
			cursorBase + " ORDER BY id DESC LIMIT ?", true, "", 0},
		{"unknown sort lenient falls back to default", "-foo", idDesc,
			&CursorPageSpec{Page: pager.CursorPage{Value: "81", Direction: pager.CursorBefore, Limit: 10}, Column: "id", Fields: cursorFields},
			cursorBase + " ORDER BY id DESC LIMIT ?", true, "", 1},
		{"non-identity field map matches by column", "-id", idDesc,
			&CursorPageSpec{Page: pager.CursorPage{Value: "81", Direction: pager.CursorBefore, Limit: 10}, Column: "cursor", Fields: map[string]string{"cursor": "id"}},
			cursorBase + " ORDER BY id DESC LIMIT ?", true, "", 0},
		{"cursor column outside whitelist warns and only limits", "", idDesc,
			&CursorPageSpec{Page: pager.CursorPage{Value: "81", Direction: pager.CursorBefore, Limit: 10}, Column: "id", Fields: map[string]string{}},
			base + " ORDER BY id DESC LIMIT ?", false, "", 1},
		{"outside whitelist warns and only limits under strict too", "", strict,
			&CursorPageSpec{Page: pager.CursorPage{Value: "81", Direction: pager.CursorBefore, Limit: 10}, Column: "id", Fields: map[string]string{}},
			base + " ORDER BY id DESC LIMIT ?", false, "", 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			warns := captureWarns(t)
			db, mock := setupMockDB(t)
			// 错误分支不触达查询，期望仅在有成功 SQL 时登记
			if tc.wantErr == "" {
				// sqlmock 按正则部分匹配，锚定首尾才能断言无多余键、无重复列
				exp := mock.ExpectQuery("^" + regexp.QuoteMeta(tc.sql) + "$").WillReturnRows(sqlmock.NewRows([]string{"id", "name"}))
				if tc.withCursor {
					exp.WithArgs("81", 10)
				} else {
					exp.WithArgs(10)
				}
			}
			var opts []func(*queryOption[testFilter])
			if tc.sorts != "" {
				opts = append(opts, WithSorts[testFilter](tc.sorts))
			}
			opts = append(opts, WithCursorPage[testFilter](tc.spec.Page, tc.spec.Column, tc.spec.Fields))
			result, err := Build(db.Model(&testModel{}), NewQuery(testFilter{}, opts...), WithSortMapping[testFilter](tc.mapping))
			if tc.wantErr != "" {
				assert.ErrorContains(t, err, tc.wantErr)
				assert.Len(t, warns(), tc.wantLog)
				return
			}
			assert.NoError(t, err)
			var records []testModel
			_ = result.Find(&records).Error
			assert.NoError(t, mock.ExpectationsWereMet())
			assert.Len(t, warns(), tc.wantLog)
		})
	}
}

func TestBuild_CursorNoSortContext_Legacy(t *testing.T) {
	// 无 WithSortMapping、无 sorts → keys nil → 无排序上下文时的自排路径（修复前唯一路径）
	db, mock := setupMockDB(t)
	mock.ExpectQuery("^"+regexp.QuoteMeta("SELECT * FROM `test_models` WHERE id < ? AND `test_models`.`deleted_at` IS NULL ORDER BY id DESC LIMIT ?")+"$").
		WithArgs("81", 10).WillReturnRows(sqlmock.NewRows([]string{"id", "name"}))
	q := NewQuery(testFilter{}, WithCursorPage[testFilter](pager.CursorPage{Value: "81", Direction: pager.CursorBefore, Limit: 10}, "id", cursorFields))
	result, err := Build(db.Model(&testModel{}), q)
	assert.NoError(t, err)
	var records []testModel
	_ = result.Find(&records).Error
	assert.NoError(t, mock.ExpectationsWereMet())
}

// TestBuild_CursorPage_TieBreakerNoSkip 修复证据：created_at 同值 5 行、-created_at 排序、
// id 游标、limit 2 翻页，不重不漏还原 5..1。修复前首批无 tie-breaker 取 rowid 序 1,2 → 游标 2 →
// 后续 id < 2 只剩 1 → 漏 3,4,5。
func TestBuild_CursorPage_TieBreakerNoSkip(t *testing.T) {
	db := setupTestDB(t)
	ts := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := 1; i <= 5; i++ {
		require.NoError(t, db.Create(&testModel{Name: fmt.Sprintf("n%d", i), CreatedAt: ts}).Error)
	}
	mapping := NewSortMapping(WithSortFields("id", "created_at"), WithDefaultSort("id"))
	var got []uint
	cursor := ""
	for range 10 {
		q := NewQuery(testFilter{}, WithSorts[testFilter]("-created_at"),
			WithCursorPage[testFilter](pager.CursorPage{Value: cursor, Direction: pager.CursorBefore, Limit: 2}, "id", cursorFields))
		result, err := Build(db.Model(&testModel{}), q, WithFilterTransfer[testFilter](testFilterTransfer), WithSortMapping[testFilter](mapping))
		require.NoError(t, err)
		var rows []testModel
		require.NoError(t, result.Find(&rows).Error)
		if len(rows) == 0 {
			break
		}
		for _, r := range rows {
			got = append(got, r.ID)
		}
		cursor = strconv.FormatUint(uint64(rows[len(rows)-1].ID), 10)
	}
	assert.Equal(t, []uint{5, 4, 3, 2, 1}, got)
}
