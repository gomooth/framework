//go:build !cgo

package dberror

// isSQLiteDuplicateEntry 的非 cgo 空实现：此构建下 go-sqlite3 只是桩驱动
// （连接即报错），不会产生约束冲突；SQLite 错误类型本身也不可用。
func isSQLiteDuplicateEntry(error) bool {
	return false
}

// 同为空实现：非 cgo 下 SQLite 约束错误不会产生。
func isSQLiteForeignKeyViolation(error) bool { return false }

// 同为空实现：非 cgo 下 SQLite 约束错误不会产生。
func isSQLiteNotNullViolation(error) bool { return false }
