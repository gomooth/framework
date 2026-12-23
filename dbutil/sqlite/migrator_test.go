package sqlite

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// 测试模型一律显式 TableName：gorm 缺省按结构体名取表名，视图引用的表名须与模型一致。

// migUser 镜像业务侧用户表形态：NOT NULL string 带 size、带 default ”、可空 string、带 default 的 int、带 default 的时间列。
type migUser struct {
	ID           uint      `gorm:"primaryKey"`
	CheckedGenre uint8     `gorm:"not null"`
	Account      string    `gorm:"not null;size:32;uniqueIndex"`
	Nickname     string    `gorm:"not null;size:32;default:''"`
	State        int8      `gorm:"not null;default:0"`
	LastLoginIP  string    `gorm:"size:32"`
	CreatedAt    time.Time `gorm:"not null;default:current_timestamp"`
}

func (migUser) TableName() string { return "mig_users" }

// migUserUnique：state 加 unique 约束 → AutoMigrate 走 CreateConstraint 重建路径。
type migUserUnique struct {
	ID           uint      `gorm:"primaryKey"`
	CheckedGenre uint8     `gorm:"not null"`
	Account      string    `gorm:"not null;size:32;uniqueIndex"`
	Nickname     string    `gorm:"not null;size:32;default:''"`
	State        int8      `gorm:"not null;default:0;unique"`
	LastLoginIP  string    `gorm:"size:32"`
	CreatedAt    time.Time `gorm:"not null;default:current_timestamp"`
}

func (migUserUnique) TableName() string { return "mig_users" }

// 以下三模型同表 mig_var_users，仅 nickname 声明类型不同，用于驱动真实列类型/长度变更。
type migUserVarchar struct {
	ID        uint      `gorm:"primaryKey"`
	Account   string    `gorm:"not null;size:32;uniqueIndex"`
	Nickname  string    `gorm:"not null;type:varchar(64)"`
	CreatedAt time.Time `gorm:"not null;default:current_timestamp"`
}

func (migUserVarchar) TableName() string { return "mig_var_users" }

type migUserText struct {
	ID        uint      `gorm:"primaryKey"`
	Account   string    `gorm:"not null;size:32;uniqueIndex"`
	Nickname  string    `gorm:"not null;type:text"`
	CreatedAt time.Time `gorm:"not null;default:current_timestamp"`
}

func (migUserText) TableName() string { return "mig_var_users" }

type migUserWide struct {
	ID        uint      `gorm:"primaryKey"`
	Account   string    `gorm:"not null;size:32;uniqueIndex"`
	Nickname  string    `gorm:"not null;type:varchar(128)"`
	CreatedAt time.Time `gorm:"not null;default:current_timestamp"`
}

func (migUserWide) TableName() string { return "mig_var_users" }

// migUserView 映射视图 vw_mig_users，用于 ColumnTypes 的「DDL 未匹配」路径。
type migUserView struct {
	ID       uint
	Account  string
	Nickname string
}

func (migUserView) TableName() string { return "vw_mig_users" }

func openMigDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(Open(filepath.Join(t.TempDir(), "mig.db")), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	return db
}

func createMigView(t *testing.T, db *gorm.DB, table string) {
	t.Helper()
	require.NoError(t, db.Exec("CREATE VIEW vw_mig_users AS SELECT u.* FROM "+table+" AS u").Error)
}

func tableDDL(t *testing.T, db *gorm.DB, table string) string {
	t.Helper()
	var ddl string
	require.NoError(t, db.Raw("SELECT sql FROM sqlite_master WHERE type = 'table' AND name = ?", table).Scan(&ddl).Error)
	require.NotEmpty(t, ddl, "表 %s 的建表语句不得为空", table)
	return ddl
}

func viewCount(t *testing.T, db *gorm.DB) int64 {
	t.Helper()
	var n int64
	require.NoError(t, db.Raw("SELECT count(*) FROM vw_mig_users").Scan(&n).Error)
	return n
}

func columnLengths(t *testing.T, db *gorm.DB, model any) map[string]string {
	t.Helper()
	cts, err := db.Migrator().ColumnTypes(model)
	require.NoError(t, err)
	out := make(map[string]string, len(cts))
	for _, ct := range cts {
		l, ok := ct.Length()
		out[ct.Name()] = fmt.Sprintf("%d/%v", l, ok)
	}
	return out
}

// 驱动按首行值回推列长度曾让同一张表在空表与有数据时返回不同长度；
// 列长度只认 DDL 声明：声明 varchar(N) 取 N，其余一律未知。
func TestColumnTypesLengthIsDataIndependent(t *testing.T) {
	db := openMigDB(t)
	require.NoError(t, db.AutoMigrate(&migUser{}, &migUserVarchar{}))

	empty := columnLengths(t, db, &migUser{})
	emptyVar := columnLengths(t, db, &migUserVarchar{})

	require.NoError(t, db.Create(&migUser{CheckedGenre: 1, Account: "admin", Nickname: "boss", State: 1, LastLoginIP: "127.0.0.1"}).Error)
	require.NoError(t, db.Create(&migUserVarchar{Account: "admin", Nickname: "boss"}).Error)

	filled := columnLengths(t, db, &migUser{})
	filledVar := columnLengths(t, db, &migUserVarchar{})
	assert.Equal(t, empty, filled, "有数据后列长度不得变化")
	assert.Equal(t, emptyVar, filledVar, "有数据后列长度不得变化")
	assert.Equal(t, map[string]string{
		"id": "0/false", "checked_genre": "0/false", "account": "0/false", "nickname": "0/false",
		"state": "0/false", "last_login_ip": "0/false", "created_at": "0/false",
	}, filled)
	assert.Equal(t, "64/true", filledVar["nickname"], "声明 varchar(64) 的长度取声明值")
}

func schemaVersion(t *testing.T, db *gorm.DB) int64 {
	t.Helper()
	var v int64
	require.NoError(t, db.Raw("PRAGMA schema_version").Scan(&v).Error)
	return v
}

// 表有数据 + 依赖视图时，二次 AutoMigrate 必须幂等：不改 DDL、不丢行、视图可查。
// DDL 断言抓不住「重建出逐字相同 DDL」的假差异回归（重建产物与原表一致），
// schema_version 只在 DDL 时递增（纯 DML/查询不变）——两者并用才钉死「无重建」。
func TestAutoMigrateIdempotentWithDataAndDependentView(t *testing.T) {
	db := openMigDB(t)
	require.NoError(t, db.AutoMigrate(&migUser{}))
	createMigView(t, db, "mig_users")
	require.NoError(t, db.Create(&migUser{CheckedGenre: 1, Account: "admin", Nickname: "boss", State: 1}).Error)
	before := tableDDL(t, db, "mig_users")
	schemaVersionBefore := schemaVersion(t, db)

	require.NoError(t, db.AutoMigrate(&migUser{}), "有数据时二次 AutoMigrate 不得重建表")

	assert.Equal(t, before, tableDDL(t, db, "mig_users"), "二次迁移不得改变建表语句")
	assert.Equal(t, schemaVersionBefore, schemaVersion(t, db), "二次迁移不得重建任何表（schema_version 不得变化）")
	assert.Equal(t, int64(1), viewCount(t, db), "依赖视图须仍可查询")
}

// 真实变更驱动的重建（AlterColumn / DropColumn / CreateConstraint）在依赖视图存在时也不得失败：
// 重建不走 ALTER TABLE RENAME——SQLite 会重解析引用被改名表的视图，DROP 后视图悬空即报错。
func TestRecreateTableKeepsDependentView(t *testing.T) {
	cases := []struct {
		name  string
		setup func(t *testing.T, db *gorm.DB)
		act   func(t *testing.T, db *gorm.DB)
		check func(t *testing.T, db *gorm.DB)
	}{
		{
			name: "alter column",
			setup: func(t *testing.T, db *gorm.DB) {
				require.NoError(t, db.AutoMigrate(&migUserVarchar{}))
				createMigView(t, db, "mig_var_users")
				require.NoError(t, db.Create(&migUserVarchar{Account: "admin", Nickname: "boss"}).Error)
			},
			act: func(t *testing.T, db *gorm.DB) {
				require.NoError(t, db.AutoMigrate(&migUserText{}))
			},
			check: func(t *testing.T, db *gorm.DB) {
				assert.Contains(t, tableDDL(t, db, "mig_var_users"), "`nickname` text")
				var n int64
				require.NoError(t, db.Model(&migUserText{}).Count(&n).Error)
				assert.Equal(t, int64(1), n, "数据须保留")
				assert.Equal(t, int64(1), viewCount(t, db), "依赖视图须仍可查询")
				assert.True(t, db.Migrator().HasIndex(&migUserText{}, "idx_mig_var_users_account"), "AutoMigrate 须重建索引")
				next := &migUserText{Account: "second", Nickname: "x"}
				require.NoError(t, db.Create(next).Error)
				assert.Greater(t, next.ID, uint(1), "自增水位须保留")
			},
		},
		{
			name: "drop column",
			setup: func(t *testing.T, db *gorm.DB) {
				require.NoError(t, db.AutoMigrate(&migUser{}))
				createMigView(t, db, "mig_users")
				require.NoError(t, db.Create(&migUser{CheckedGenre: 1, Account: "admin", Nickname: "boss", State: 1, LastLoginIP: "127.0.0.1"}).Error)
			},
			act: func(t *testing.T, db *gorm.DB) {
				require.NoError(t, db.Migrator().DropColumn(&migUser{}, "last_login_ip"))
			},
			check: func(t *testing.T, db *gorm.DB) {
				assert.False(t, db.Migrator().HasColumn(&migUser{}, "last_login_ip"))
				assert.Equal(t, int64(1), viewCount(t, db), "u.* 视图随列集变化，须仍可查询")
			},
		},
		{
			// 边界钉住：视图引用了被删的列，迁移本身成功（不拦），视图在查询时报错——
			// 缓解手段是迁后重建视图。
			name: "drop column referenced by view",
			setup: func(t *testing.T, db *gorm.DB) {
				require.NoError(t, db.AutoMigrate(&migUser{}))
				require.NoError(t, db.Exec("CREATE VIEW vw_mig_users AS SELECT id, last_login_ip FROM mig_users").Error)
				require.NoError(t, db.Create(&migUser{CheckedGenre: 1, Account: "admin", Nickname: "boss", State: 1, LastLoginIP: "127.0.0.1"}).Error)
			},
			act: func(t *testing.T, db *gorm.DB) {
				require.NoError(t, db.Migrator().DropColumn(&migUser{}, "last_login_ip"))
			},
			check: func(t *testing.T, db *gorm.DB) {
				var n int64
				// 钉住「表已重新解析、仅列缺失」（no such column）这一边界：
				// no such table 意味着视图没能重新解析表，是另一回事。
				assert.ErrorContains(t, db.Raw("SELECT count(*) FROM vw_mig_users").Scan(&n).Error, "no such column")
			},
		},
		{
			name: "create constraint",
			setup: func(t *testing.T, db *gorm.DB) {
				require.NoError(t, db.AutoMigrate(&migUser{}))
				createMigView(t, db, "mig_users")
				require.NoError(t, db.Create(&migUser{CheckedGenre: 1, Account: "admin", Nickname: "boss", State: 1}).Error)
			},
			act: func(t *testing.T, db *gorm.DB) {
				require.NoError(t, db.AutoMigrate(&migUserUnique{}))
			},
			check: func(t *testing.T, db *gorm.DB) {
				assert.True(t, db.Migrator().HasConstraint(&migUserUnique{}, "uni_mig_users_state"))
				assert.Equal(t, int64(1), viewCount(t, db))
			},
		},
		{
			name: "empty table",
			setup: func(t *testing.T, db *gorm.DB) {
				require.NoError(t, db.AutoMigrate(&migUser{}))
				createMigView(t, db, "mig_users")
			},
			act: func(t *testing.T, db *gorm.DB) {
				require.NoError(t, db.Migrator().DropColumn(&migUser{}, "last_login_ip"))
			},
			check: func(t *testing.T, db *gorm.DB) {
				assert.False(t, db.Migrator().HasColumn(&migUser{}, "last_login_ip"))
				assert.Equal(t, int64(0), viewCount(t, db))
			},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			db := openMigDB(t)
			c.setup(t, db)
			c.act(t, db)
			c.check(t, db)
		})
	}
}

// 防过头：声明长度的真实变化仍须触发重建（Length 取声明值，而非恒未知）。
func TestDeclaredLengthStillDrivesAlter(t *testing.T) {
	db := openMigDB(t)
	require.NoError(t, db.AutoMigrate(&migUserVarchar{}))
	require.NoError(t, db.Create(&migUserVarchar{Account: "admin", Nickname: "boss"}).Error)

	require.NoError(t, db.AutoMigrate(&migUserWide{}))

	assert.Contains(t, tableDDL(t, db, "mig_var_users"), "`nickname` varchar(128)", "声明长度变化仍须触发重建")
}

// 视图自身的 ColumnTypes（DDL 未匹配路径）：列名来自驱动结果集，长度恒未知。
func TestColumnTypesOnViewKeepsNames(t *testing.T) {
	db := openMigDB(t)
	require.NoError(t, db.AutoMigrate(&migUser{}))
	createMigView(t, db, "mig_users")
	require.NoError(t, db.Create(&migUser{CheckedGenre: 1, Account: "admin", Nickname: "boss", State: 1}).Error)

	cts, err := db.Migrator().ColumnTypes(&migUserView{})
	require.NoError(t, err)
	names := make([]string, 0, len(cts))
	for _, ct := range cts {
		names = append(names, ct.Name())
		l, ok := ct.Length()
		assert.Equal(t, int64(0), l, "列 %s 长度未知", ct.Name())
		assert.False(t, ok, "列 %s 长度未知", ct.Name())
	}
	assert.Equal(t, []string{"id", "checked_genre", "account", "nickname", "state", "last_login_ip", "created_at"}, names)
}
