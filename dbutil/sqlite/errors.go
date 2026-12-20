// 派生自 gorm.io/driver/sqlite v1.6.0（MIT License, Copyright go-gorm Authors）。
// 本包相对上游的改动：驱动注册由 mattn/go-sqlite3 换为 modernc.org/sqlite（纯 Go，无 CGO）；
// 默认 DriverName 为 "sqlite"；Translate 断言 modernc 错误类型；DSN 缺省补 busy_timeout。
// 与上游同步：覆盖文件后重打上述四处补丁。
package sqlite

import "errors"

var (
	ErrConstraintsNotImplemented = errors.New("constraints not implemented on sqlite, consider using DisableForeignKeyConstraintWhenMigrating, more details https://github.com/go-gorm/gorm/wiki/GORM-V2-Release-Note-Draft#all-new-migrator")
)
