package dbrepo

import (
	"context"
	"database/sql"
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/gomooth/xerror"
	"github.com/gomooth/xerror/xcode"
	"gorm.io/gorm"
)

// savepointDepth 按事务身份（*sql.Tx）登记当前打开的保存点帧深度，
// 用于生成事务内唯一的保存点名（sp_dbrepo_1/sp_dbrepo_2/...）。
// 每个保存点帧退出时递减，归零即删除登记；RunInTx 顶层事务收尾时
// 兜底清理，防止计数跨事务残留（*sql.Tx 地址复用时串号）。
var savepointDepth sync.Map // key: *sql.Tx → value: *atomic.Int64

// savepointFallbackSeq 在无法识别事务身份时退化为全局自增序列，
// 保证保存点名在任何情形下不重名。
var savepointFallbackSeq atomic.Uint64

// RunInTx 在数据库事务中执行 fn，自动处理 Commit/Rollback。
//
// 行为：
//   - fn 返回 nil → Commit
//   - fn 返回 error → Rollback + 返回 error
//   - fn panic → Rollback + re-panic
//   - 嵌套调用（db 已在事务中）→ 自动创建 Savepoint（事务内唯一命名，
//     成功后执行 RELEASE SAVEPOINT，失败回滚到本层锚点后释放）
func RunInTx(ctx context.Context, db *gorm.DB, fn func(tx *gorm.DB) error) error {
	if db == nil {
		return xerror.NewXCode(xcode.DBRequestParamError, "dbrepo: RunInTx called with nil *gorm.DB")
	}
	if fn == nil {
		return xerror.NewXCode(xcode.DBRequestParamError, "dbrepo: RunInTx called with nil fn")
	}

	// 检测是否已在事务中（嵌套调用 → Savepoint）
	if isInTransaction(db) {
		return runInSavepoint(ctx, db, fn)
	}

	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 事务收尾（含 fn panic 展开路径）兜底清理本事务的保存点深度登记，
		// 防止嵌套帧异常退出后计数残留
		defer forgetSavepointDepth(tx)
		return fn(tx)
	})
}

// isInTransaction 检测 db 是否已在事务中
func isInTransaction(db *gorm.DB) bool {
	if db.Statement == nil || db.Statement.ConnPool == nil {
		return false
	}
	_, ok := db.Statement.ConnPool.(*sql.Tx)
	return ok
}

// runInSavepoint 在已有事务中创建唯一命名的 Savepoint 执行 fn。
//
// 保存点名按事务内深度计数生成（sp_dbrepo_1/sp_dbrepo_2/...）。固定名
// 在多层嵌套时会被内层同名保存点遮蔽：MySQL 会删除并重建同名保存点
// （外层锚点丢失），SQLite/PostgreSQL 同名叠栈后 ROLLBACK TO 命中最近
// 同名者——两者都导致外层失败回滚只退到内层锚点（部分回滚）。因此
// 每个帧使用事务内唯一名字，成功后 RELEASE，失败回滚到自身锚点后释放。
func runInSavepoint(ctx context.Context, tx *gorm.DB, fn func(tx *gorm.DB) error) error {
	savepointName, leaveFrame := beginSavepointFrame(tx)

	if err := tx.WithContext(ctx).SavePoint(savepointName).Error; err != nil {
		leaveFrame()
		return xerror.WrapWithXCode(err, xcode.DBFailed)
	}
	// 帧退出（含 panic 展开路径）一律归还深度，防止计数只增不减
	defer leaveFrame()

	if err := fn(tx); err != nil {
		// 回滚到本层锚点。ROLLBACK TO 的标准语义是保留保存点标记，
		// 因此随后显式 RELEASE 清理，避免标记残留到事务结束
		_ = tx.WithContext(ctx).RollbackTo(savepointName).Error
		_ = releaseSavepoint(ctx, tx, savepointName)
		return err
	}

	// 成功路径释放保存点：帧内工作并入父帧，标记随 RELEASE 消失
	if err := releaseSavepoint(ctx, tx, savepointName); err != nil {
		return xerror.WrapWithXCode(err, xcode.DBFailed)
	}
	return nil
}

// beginSavepointFrame 登记一个保存点帧：按事务身份取深度计数并 +1，
// 返回唯一保存点名与帧退出函数（深度 -1，归零删除登记）。
func beginSavepointFrame(tx *gorm.DB) (string, func()) {
	// runInSavepoint 仅在 isInTransaction 判真后可达，ConnPool 必为
	// *sql.Tx；防御性兜底：身份识别失败时用全局自增序列命名，确保不重名
	sqlTx, ok := tx.Statement.ConnPool.(*sql.Tx)
	if !ok || sqlTx == nil {
		return fmt.Sprintf("sp_dbrepo_g%d", savepointFallbackSeq.Add(1)), func() {}
	}

	counter, _ := savepointDepth.LoadOrStore(sqlTx, &atomic.Int64{})
	name := fmt.Sprintf("sp_dbrepo_%d", counter.(*atomic.Int64).Add(1))
	return name, func() {
		if counter.(*atomic.Int64).Add(-1) <= 0 {
			savepointDepth.Delete(sqlTx)
		}
	}
}

// releaseSavepoint 释放保存点。gorm 未暴露 Release API，比照各方言驱动
// SavePoint 的实现形态执行原生语句：MySQL/SQLite/PostgreSQL 均支持
// RELEASE SAVEPOINT。名称由本包内部生成（无外部输入拼接），无注入面。
func releaseSavepoint(ctx context.Context, tx *gorm.DB, name string) error {
	return tx.WithContext(ctx).Exec("RELEASE SAVEPOINT " + name).Error
}

// forgetSavepointDepth 删除事务的保存点深度登记（RunInTx 顶层收尾兜底）
func forgetSavepointDepth(tx *gorm.DB) {
	if tx == nil || tx.Statement == nil {
		return
	}
	if sqlTx, ok := tx.Statement.ConnPool.(*sql.Tx); ok {
		savepointDepth.Delete(sqlTx)
	}
}
