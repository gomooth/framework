package dberror

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/gomooth/framework/dbutil/sqlite"
)

// 用例一律取真实 sqlite 错误：经 dbutil/sqlite 建表后触发，不用合成结构体。
// stmts 依次执行，返回首个报错（触发约束的那条 INSERT）。
func sqliteConstraintErr(t *testing.T, stmts ...string) error {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "k.db")), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	require.NoError(t, db.Exec("PRAGMA foreign_keys = ON").Error)
	require.NoError(t, db.Exec("CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT UNIQUE, dep INTEGER NOT NULL REFERENCES deps(id))").Error)
	require.NoError(t, db.Exec("CREATE TABLE deps (id INTEGER PRIMARY KEY)").Error)
	// 预置父行，使 dep=1 合法：否则所有带 dep 的 INSERT 先撞外键，压不住唯一/主键约束
	require.NoError(t, db.Exec("INSERT INTO deps (id) VALUES (1)").Error)
	for _, stmt := range stmts {
		if err := db.Exec(stmt).Error; err != nil {
			return err
		}
	}
	return nil
}

func TestSQLiteDuplicateEntry(t *testing.T) {
	insert := "INSERT INTO users(name,dep) VALUES('a',1)"

	// 第二次同名插入触发唯一约束（扩展码 2067）
	dupErr := sqliteConstraintErr(t, insert, insert)
	require.Error(t, dupErr)
	assert.True(t, IsDuplicateEntry(dupErr))
	assert.False(t, IsForeignKeyViolation(dupErr))
	assert.False(t, IsNotNullViolation(dupErr))

	// 显式重复主键（扩展码 1555）同归唯一约束
	pkErr := sqliteConstraintErr(t, insert, "INSERT INTO users(id,name,dep) VALUES(1,'b',1)")
	require.Error(t, pkErr)
	assert.True(t, IsDuplicateEntry(pkErr))
}

func TestSQLiteForeignKeyAndNotNullViolation(t *testing.T) {
	// dep 指向不存在的 deps 行 → 外键约束（扩展码 787）
	fkErr := sqliteConstraintErr(t, "INSERT INTO users(id,name,dep) VALUES(10,'f',999)")
	require.Error(t, fkErr)
	assert.True(t, IsForeignKeyViolation(fkErr))
	// 交叉负向：各码只归自己的函数
	assert.False(t, IsDuplicateEntry(fkErr))
	assert.False(t, IsNotNullViolation(fkErr))

	// dep 缺省为 NULL → 非空约束（扩展码 1299）
	nnErr := sqliteConstraintErr(t, "INSERT INTO users(id,name) VALUES(11,'g')")
	require.Error(t, nnErr)
	assert.True(t, IsNotNullViolation(nnErr))
	assert.False(t, IsDuplicateEntry(nnErr))
	assert.False(t, IsForeignKeyViolation(nnErr))
}

func TestSQLiteErrorsWrapped(t *testing.T) {
	insert := "INSERT INTO users(name,dep) VALUES('a',1)"

	dupErr := sqliteConstraintErr(t, insert, insert)
	require.Error(t, dupErr)
	fkErr := sqliteConstraintErr(t, "INSERT INTO users(id,name,dep) VALUES(10,'f',999)")
	require.Error(t, fkErr)

	// errors.Join 包装后仍识别（errors.As 穿透包装链）
	assert.True(t, IsDuplicateEntry(errors.Join(errors.New("x"), dupErr)))
	assert.True(t, IsForeignKeyViolation(errors.Join(errors.New("x"), fkErr)))
}

func TestSQLiteNonConstraintNotMatched(t *testing.T) {
	// "no such table" 是 sqlite 错误但非约束码：三函数全 false，不做字符串匹配
	noTableErr := sqliteConstraintErr(t, "INSERT INTO missing(x) VALUES(1)")
	require.Error(t, noTableErr)
	assert.False(t, IsDuplicateEntry(noTableErr))
	assert.False(t, IsForeignKeyViolation(noTableErr))
	assert.False(t, IsNotNullViolation(noTableErr))
}
