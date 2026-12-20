package dbutil

import (
	"strings"

	"github.com/gomooth/framework/dbutil/sqlite"
	"github.com/gomooth/xerror"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func toDialect(driver, dsn string) (gorm.Dialector, error) {
	driver = strings.ToLower(driver)
	switch driver {
	case "mysql", "tidb":
		return mysql.New(mysql.Config{
			DSN:                       dsn,   // DSN data source name
			DefaultStringSize:         256,   // string 类型字段的默认长度
			DisableDatetimePrecision:  true,  // 禁用 datetime 精度，MySQL 5.6 之前的数据库不支持
			DontSupportRenameIndex:    true,  // 重命名索引时采用删除并新建的方式，MySQL 5.7 之前的数据库和 MariaDB 不支持重命名索引
			DontSupportRenameColumn:   true,  // 用 `change` 重命名列，MySQL 8 之前的数据库和 MariaDB 不支持重命名列
			SkipInitializeWithVersion: false, // 根据当前 MySQL 版本自动配置
		}), nil
	case "sqlite", "sqlite3":
		return sqlite.Open(dsn), nil
	case "postgres":
		return postgres.Open(dsn), nil
	default:
		return nil, xerror.New("dialect convert undefined, please use `dbutil.ConnectWithXXXDialector`")
	}
}
