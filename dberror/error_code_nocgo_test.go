//go:build !cgo

package dberror

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
)

// 非 cgo 构建下 go-sqlite3 只是打不开的桩驱动：空实现返回 false，且不做字符串匹配。
func TestIsSQLiteDuplicateEntryNocgo(t *testing.T) {
	assert.False(t, isSQLiteDuplicateEntry(nil))
	assert.False(t, isSQLiteDuplicateEntry(errors.New("UNIQUE constraint failed: users.username")))
}

// 非 cgo 下 FK / NOT NULL 同为空实现：false，不做字符串匹配。
func TestSQLiteOtherHelpersNocgo(t *testing.T) {
	plain := errors.New("FOREIGN KEY constraint failed")
	assert.False(t, isSQLiteForeignKeyViolation(nil))
	assert.False(t, isSQLiteForeignKeyViolation(plain))
	assert.False(t, isSQLiteNotNullViolation(nil))
	assert.False(t, isSQLiteNotNullViolation(plain))
}
