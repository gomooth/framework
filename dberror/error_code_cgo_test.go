//go:build cgo

package dberror

import (
	"errors"
	"testing"

	"github.com/mattn/go-sqlite3"
	"github.com/stretchr/testify/assert"
)

// 用例一律取值形态 sqlite3.Error：go-sqlite3 返回的就是值。
func TestIsDuplicateEntrySQLite(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"UniqueViolation", sqlite3.Error{Code: sqlite3.ErrConstraint, ExtendedCode: sqlite3.ErrConstraintUnique}, true},
		{"PrimaryKey", sqlite3.Error{Code: sqlite3.ErrConstraint, ExtendedCode: sqlite3.ErrConstraintPrimaryKey}, true},
		{"NotNull", sqlite3.Error{Code: sqlite3.ErrConstraint, ExtendedCode: sqlite3.ErrConstraintNotNull}, false},
		{"ForeignKey", sqlite3.Error{Code: sqlite3.ErrConstraint, ExtendedCode: sqlite3.ErrConstraintForeignKey}, false},
		{"UniqueViolation_wrapped", errors.Join(errors.New("insert failed"), sqlite3.Error{Code: sqlite3.ErrConstraint, ExtendedCode: sqlite3.ErrConstraintUnique}), true},
		// 既有行为：指针形态与 errors.As 的值类型目标不匹配，保持不变
		{"UniqueViolation_pointer", &sqlite3.Error{Code: sqlite3.ErrConstraint, ExtendedCode: sqlite3.ErrConstraintUnique}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) { assert.Equal(t, c.want, IsDuplicateEntry(c.err)) })
	}
}

// TestSQLiteForeignKeyAndNotNullViolation：SQLite 外键 / 非空约束识别。
// 断言自 false 翻转为 true 是本批有意的行为变更（2026-12-19，feat(dberror)）。
func TestSQLiteForeignKeyAndNotNullViolation(t *testing.T) {
	fk := sqlite3.Error{Code: sqlite3.ErrConstraint, ExtendedCode: sqlite3.ErrConstraintForeignKey}
	notNull := sqlite3.Error{Code: sqlite3.ErrConstraint, ExtendedCode: sqlite3.ErrConstraintNotNull}
	unique := sqlite3.Error{Code: sqlite3.ErrConstraint, ExtendedCode: sqlite3.ErrConstraintUnique}

	assert.True(t, IsForeignKeyViolation(fk))
	assert.True(t, IsNotNullViolation(notNull))
	// 交叉负向：各码只归自己的函数
	assert.False(t, IsForeignKeyViolation(notNull))
	assert.False(t, IsNotNullViolation(fk))
	assert.False(t, IsForeignKeyViolation(unique))
	assert.False(t, IsNotNullViolation(unique))
}
