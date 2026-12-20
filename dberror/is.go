// Package dberror 按驱动错误类型识别数据库约束冲突（MySQL / PostgreSQL / SQLite）。
//
// SQLite 判断断言 modernc.org/sqlite 错误类型（纯 Go，无构建约束）。
package dberror

import (
	"errors"

	"github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5/pgconn"
)

// IsDuplicateEntry 判断是否为唯一约束冲突（重复条目）错误，支持 MySQL、PostgreSQL 和 SQLite
func IsDuplicateEntry(err error) bool {
	// MySQL
	var mysqlErr *mysql.MySQLError
	if errors.As(err, &mysqlErr) {
		return mysqlErr.Number == errorCodeMySQLDuplicateEntry ||
			mysqlErr.Number == errorCodeMySQLDuplicateEntryWithKeyName
	}

	// PostgreSQL
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code == errorCodePostgresUniqueViolation
	}

	// SQLite
	return isSQLiteDuplicateEntry(err)
}

// IsForeignKeyViolation 判断是否为外键约束违反错误
func IsForeignKeyViolation(err error) bool {
	// MySQL
	var mysqlErr *mysql.MySQLError
	if errors.As(err, &mysqlErr) {
		return mysqlErr.Number == errorCodeMySQLForeignKeyViolation
	}

	// PostgreSQL
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code == errorCodePostgresForeignKeyViolation
	}

	return isSQLiteForeignKeyViolation(err)
}

// IsNotNullViolation 判断是否为非空约束违反错误
func IsNotNullViolation(err error) bool {
	// MySQL
	var mysqlErr *mysql.MySQLError
	if errors.As(err, &mysqlErr) {
		return mysqlErr.Number == errorCodeMySQLNotNullViolation
	}

	// PostgreSQL
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code == errorCodePostgresNotNullViolation
	}

	return isSQLiteNotNullViolation(err)
}
