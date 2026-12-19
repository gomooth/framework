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

// SQLite 扩展错误码：外键约束 / 非空约束。
const (
	errorCodeSQLiteConstraintForeignKey = 787
	errorCodeSQLiteConstraintNotNull    = 1299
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

// isSQLiteForeignKeyViolation 判断 SQLite 外键约束违反。
func isSQLiteForeignKeyViolation(err error) bool {
	var sqliteErr sqlite3.Error
	if errors.As(err, &sqliteErr) {
		return sqliteErr.ExtendedCode == errorCodeSQLiteConstraintForeignKey
	}

	return false
}

// isSQLiteNotNullViolation 判断 SQLite 非空约束违反。
func isSQLiteNotNullViolation(err error) bool {
	var sqliteErr sqlite3.Error
	if errors.As(err, &sqliteErr) {
		return sqliteErr.ExtendedCode == errorCodeSQLiteConstraintNotNull
	}

	return false
}
