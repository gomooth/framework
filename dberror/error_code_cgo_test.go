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

// FK / NOT NULL 的 SQLite 识别未实现：两函数对 SQLite 约束错误恒 false。
func TestSQLiteOtherViolationsNotDetected(t *testing.T) {
	fk := sqlite3.Error{Code: sqlite3.ErrConstraint, ExtendedCode: sqlite3.ErrConstraintForeignKey}
	notNull := sqlite3.Error{Code: sqlite3.ErrConstraint, ExtendedCode: sqlite3.ErrConstraintNotNull}
	assert.False(t, IsForeignKeyViolation(fk))
	assert.False(t, IsNotNullViolation(notNull))
}
