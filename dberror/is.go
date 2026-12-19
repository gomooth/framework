// Package dberror 按驱动错误类型识别数据库约束冲突（MySQL / PostgreSQL / SQLite）。
//
// 驱动专属类型的引用受构建约束影响：go-sqlite3 的错误类型只在 cgo 构建下存在，
// 因此 SQLite 判断放在带 cgo 构建约束的文件里，非 cgo 构建走空实现。
// 新增其他驱动专属类型时遵守同一规则。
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
