package sqlite

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestWithBusyTimeoutDefault(t *testing.T) {
	assert.Equal(t, "", withBusyTimeoutDefault(""), "空 DSN 原样返回，驱动显式报错")
	assert.Equal(t, "p.db?_busy_timeout=5000", withBusyTimeoutDefault("p.db"))
	assert.Equal(t, "file:x.db?_txlock=immediate&_busy_timeout=5000", withBusyTimeoutDefault("file:x.db?_txlock=immediate"))
	assert.Equal(t, "x.db?_busy_timeout=100", withBusyTimeoutDefault("x.db?_busy_timeout=100"), "显式给出即不动")
	assert.Equal(t, "x.db?_timeout=100", withBusyTimeoutDefault("x.db?_timeout=100"))
	assert.Equal(t, "x.db?_pragma=busy_timeout(100)", withBusyTimeoutDefault("x.db?_pragma=busy_timeout(100)"), "pragma 形态视同显式")
	assert.Equal(t, ":memory:", withBusyTimeoutDefault(":memory:"), "内存库不加")
}

func TestOpenAppliesBusyTimeoutDefault(t *testing.T) {
	db, err := gorm.Open(Open(filepath.Join(t.TempDir(), "k.db")), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	var ms int
	require.NoError(t, db.Raw("PRAGMA busy_timeout").Scan(&ms).Error)
	assert.Equal(t, 5000, ms)
}

func TestOpenKeepsExplicitBusyTimeout(t *testing.T) {
	db, err := gorm.Open(Open(filepath.Join(t.TempDir(), "k.db")+"?_busy_timeout=100"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	var ms int
	require.NoError(t, db.Raw("PRAGMA busy_timeout").Scan(&ms).Error)
	assert.Equal(t, 100, ms)
}

func TestOpenFileURI(t *testing.T) {
	db, err := gorm.Open(Open("file:"+filepath.Join(t.TempDir(), "uri.db")), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&roundTripRow{}))

	row := roundTripRow{Name: "uri"}
	require.NoError(t, db.Create(&row).Error)
	var got roundTripRow
	require.NoError(t, db.First(&got, row.ID).Error)
	assert.Equal(t, "uri", got.Name)
}

type roundTripRow struct {
	ID        uint `gorm:"primaryKey"`
	Name      string
	Active    bool
	CreatedAt time.Time
}

func TestTimeAndBoolRoundTrip(t *testing.T) {
	loc, err := time.LoadLocation("Asia/Shanghai")
	require.NoError(t, err)
	created := time.Date(2026, 12, 20, 8, 30, 15, 123456789, loc)

	db, err := gorm.Open(Open(filepath.Join(t.TempDir(), "rt.db")), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&roundTripRow{}))

	row := roundTripRow{Name: "rt", Active: true, CreatedAt: created}
	require.NoError(t, db.Create(&row).Error)

	var got roundTripRow
	require.NoError(t, db.First(&got, row.ID).Error)
	assert.True(t, got.Active)
	assert.True(t, got.CreatedAt.Equal(created), "want %v, got %v", created, got.CreatedAt)
}

func TestTranslateConstraintCodes(t *testing.T) {
	db, err := gorm.Open(Open(filepath.Join(t.TempDir(), "constraint.db")), &gorm.Config{
		Logger:         logger.Default.LogMode(logger.Silent),
		TranslateError: true,
	})
	require.NoError(t, err)

	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	sqlDB.SetMaxOpenConns(1)

	require.NoError(t, db.Exec(`CREATE TABLE deps (id integer PRIMARY KEY AUTOINCREMENT)`).Error)
	require.NoError(t, db.Exec(`CREATE TABLE users (id integer PRIMARY KEY, name text NOT NULL UNIQUE, dep_id integer NOT NULL REFERENCES deps(id))`).Error)
	require.NoError(t, db.Exec(`INSERT INTO deps (id) VALUES (1)`).Error)
	require.NoError(t, db.Exec(`PRAGMA foreign_keys = ON`).Error)

	// 重复 name → UNIQUE 冲突（2067）→ ErrDuplicatedKey
	require.NoError(t, db.Exec(`INSERT INTO users (id, name, dep_id) VALUES (1, 'a', 1)`).Error)
	err = db.Exec(`INSERT INTO users (id, name, dep_id) VALUES (2, 'a', 1)`).Error
	require.Error(t, err)
	assert.ErrorIs(t, err, gorm.ErrDuplicatedKey)

	// 重复主键（INSERT 指定已存在 id）→ 主键冲突（1555）→ ErrDuplicatedKey
	err = db.Exec(`INSERT INTO users (id, name, dep_id) VALUES (1, 'b', 1)`).Error
	require.Error(t, err)
	assert.ErrorIs(t, err, gorm.ErrDuplicatedKey)

	// 无效 dep_id → 外键违反（787）→ ErrForeignKeyViolated
	err = db.Exec(`INSERT INTO users (id, name, dep_id) VALUES (3, 'c', 999)`).Error
	require.Error(t, err)
	assert.ErrorIs(t, err, gorm.ErrForeignKeyViolated)

	// NOT NULL 违反（1299）→ 上游映射表不含，原样返回
	err = db.Exec(`INSERT INTO users (id, name, dep_id) VALUES (4, NULL, 1)`).Error
	require.Error(t, err)
	assert.NotErrorIs(t, err, gorm.ErrDuplicatedKey)
	assert.NotErrorIs(t, err, gorm.ErrForeignKeyViolated)
	assert.NotErrorIs(t, err, ErrConstraintsNotImplemented)
}
