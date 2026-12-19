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
