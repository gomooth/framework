//go:build cgo

package dberror

import (
	"errors"

	"github.com/mattn/go-sqlite3"
)

// SQLite 扩展错误码：唯一约束 / 主键约束。
const (
	errorCodeSQLiteConstraintUnique = 2067
	errorCodeSQLiteConstraintPK     = 1555
)

// isSQLiteDuplicateEntry 判断 SQLite 唯一约束冲突（UNIQUE / PRIMARY KEY）。
func isSQLiteDuplicateEntry(err error) bool {
	var sqliteErr sqlite3.Error
	if errors.As(err, &sqliteErr) {
		return sqliteErr.ExtendedCode == errorCodeSQLiteConstraintUnique ||
			sqliteErr.ExtendedCode == errorCodeSQLiteConstraintPK
	}

	return false
}
