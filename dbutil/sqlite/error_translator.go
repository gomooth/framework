// 派生自 gorm.io/driver/sqlite v1.6.0（MIT License, Copyright go-gorm Authors）。
// 本包相对上游的改动：驱动注册由 mattn/go-sqlite3 换为 modernc.org/sqlite（纯 Go，无 CGO）；
// 默认 DriverName 为 "sqlite"；Translate 断言 modernc 错误类型；DSN 缺省补 busy_timeout。
// 与上游同步：覆盖文件后重打上述四处补丁；error_translator.go 另删一行过时上游注释。
package sqlite

import (
	"errors"

	"gorm.io/gorm"

	"modernc.org/sqlite"
)

// The error codes to map sqlite errors to gorm errors, here is a reference about error codes for sqlite https://www.sqlite.org/rescode.html.
var errCodes = map[int]error{
	1555: gorm.ErrDuplicatedKey,
	2067: gorm.ErrDuplicatedKey,
	787:  gorm.ErrForeignKeyViolated,
}

// Translate it will translate the error to native gorm errors.
func (dialector Dialector) Translate(err error) error {
	var sqliteErr *sqlite.Error
	if !errors.As(err, &sqliteErr) {
		return err
	}
	if translated, ok := errCodes[sqliteErr.Code()]; ok { // modernc 的 Code() 即扩展码
		return translated
	}
	return err
}
