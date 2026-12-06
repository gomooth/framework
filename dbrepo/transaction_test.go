package dbrepo

import (
	"context"
	"errors"
	"testing"

	"github.com/gomooth/xerror"
	"github.com/gomooth/xerror/xcode"
	"github.com/stretchr/testify/assert"
	"gorm.io/gorm"
)

func TestRunInTx_Commit(t *testing.T) {
	db := setupTestDB(t)
	ctx := context.Background()

	err := RunInTx(ctx, db, func(tx *gorm.DB) error {
		return tx.Create(&testModel{Name: "Alice", Email: "alice@example.com"}).Error
	})
	assert.NoError(t, err)

	// Record should exist after commit
	var record testModel
	err = db.Where("name = ?", "Alice").First(&record).Error
	assert.NoError(t, err)
	assert.Equal(t, "Alice", record.Name)
	assert.Equal(t, "alice@example.com", record.Email)
}

func TestRunInTx_Rollback(t *testing.T) {
	db := setupTestDB(t)
	ctx := context.Background()

	err := RunInTx(ctx, db, func(tx *gorm.DB) error {
		if err := tx.Create(&testModel{Name: "TxRollback", Email: "txrb@example.com"}).Error; err != nil {
			return err
		}
		return errors.New("something went wrong")
	})
	assert.Error(t, err)
	assert.Equal(t, "something went wrong", err.Error())

	// Record should NOT exist after rollback
	var count int64
	db.Model(&testModel{}).Where("name = ?", "TxRollback").Count(&count)
	assert.Equal(t, int64(0), count)
}

func TestRunInTx_NilDB(t *testing.T) {
	ctx := context.Background()
	err := RunInTx(ctx, nil, func(tx *gorm.DB) error {
		return nil
	})
	assert.Error(t, err)
	assert.True(t, xerror.IsXCode(err, xcode.DBRequestParamError))
}

func TestRunInTx_NilFn(t *testing.T) {
	db := setupTestDB(t)
	ctx := context.Background()
	err := RunInTx(ctx, db, nil)
	assert.Error(t, err)
	assert.True(t, xerror.IsXCode(err, xcode.DBRequestParamError))
}

func TestRunInTx_NestedSavepoint(t *testing.T) {
	db := setupTestDB(t)
	ctx := context.Background()

	err := RunInTx(ctx, db, func(tx *gorm.DB) error {
		// Create outer record
		if err := tx.Create(&testModel{Name: "Outer", Email: "outer@example.com"}).Error; err != nil {
			return err
		}

		// Nested RunInTx — should use Savepoint since tx is already in a transaction
		return RunInTx(ctx, tx, func(tx2 *gorm.DB) error {
			return tx2.Create(&testModel{Name: "Inner", Email: "inner@example.com"}).Error
		})
	})
	assert.NoError(t, err)

	// Both records should exist
	var outer testModel
	err = db.Where("name = ?", "Outer").First(&outer).Error
	assert.NoError(t, err)
	assert.Equal(t, "Outer", outer.Name)

	var inner testModel
	err = db.Where("name = ?", "Inner").First(&inner).Error
	assert.NoError(t, err)
	assert.Equal(t, "Inner", inner.Name)
}

func TestRunInTx_NestedSavepointRollback(t *testing.T) {
	db := setupTestDB(t)
	ctx := context.Background()

	err := RunInTx(ctx, db, func(tx *gorm.DB) error {
		// Create outer record
		if err := tx.Create(&testModel{Name: "Outer2", Email: "outer2@example.com"}).Error; err != nil {
			return err
		}

		// Nested RunInTx that fails — should rollback to savepoint but not affect outer transaction
		nestedErr := RunInTx(ctx, tx, func(tx2 *gorm.DB) error {
			if err := tx2.Create(&testModel{Name: "InnerFail", Email: "innerfail@example.com"}).Error; err != nil {
				return err
			}
			return errors.New("nested failure")
		})
		assert.Error(t, nestedErr, "nested RunInTx should return error")

		// Outer transaction continues — create another record
		return tx.Create(&testModel{Name: "Outer3", Email: "outer3@example.com"}).Error
	})
	assert.NoError(t, err)

	// Outer records should exist
	var outer2 testModel
	err = db.Where("name = ?", "Outer2").First(&outer2).Error
	assert.NoError(t, err)

	var outer3 testModel
	err = db.Where("name = ?", "Outer3").First(&outer3).Error
	assert.NoError(t, err)

	// InnerFail record should NOT exist (rolled back to savepoint)
	var count int64
	db.Model(&testModel{}).Where("name = ?", "InnerFail").Count(&count)
	assert.Equal(t, int64(0), count)
}

// TestRunInTxNestedRollbackToOuterAnchor pins the nesting guarantees of the
// RunInTx savepoint frames: when the outer frame fails after an inner frame
// succeeded, the rollback must unwind to the OUTER frame's anchor (everything
// written after it, including the inner frame's already-finished work, is
// rolled back), and a successful frame must release its savepoint.
//
// Dialect note (exercised on this repo's SQLite test backend): reusing one
// savepoint name across nesting levels shadows the outer anchor. SQLite
// stacks duplicate savepoint names and ROLLBACK TO resolves to the most
// recent match, so an outer failure only rolls back to the inner anchor
// (partial rollback). MySQL is stricter still: SAVEPOINT with an existing
// name deletes and redefines it, so the outer anchor is destroyed outright.
// Unique per-transaction naming fixes both dialects.
func TestRunInTxNestedRollbackToOuterAnchor(t *testing.T) {
	db := setupTestDB(t)
	ctx := context.Background()

	// The top-level transaction commits on purpose: a partial rollback caused
	// by a misplaced anchor is only observable on committed rows.
	err := RunInTx(ctx, db, func(tx *gorm.DB) error {
		if err := tx.Create(&testModel{Name: "AnchorKeep", Email: "anchorkeep@example.com"}).Error; err != nil {
			return err
		}

		// Outer savepoint frame (depth 1): writes past its own anchor, then fails.
		outerFrameErr := RunInTx(ctx, tx, func(tx2 *gorm.DB) error {
			if err := tx2.Create(&testModel{Name: "AnchorMid", Email: "anchormid@example.com"}).Error; err != nil {
				return err
			}

			// Inner savepoint frame (depth 2): succeeds — its savepoint must be
			// released afterwards.
			innerErr := RunInTx(ctx, tx2, func(tx3 *gorm.DB) error {
				return tx3.Create(&testModel{Name: "AnchorInner", Email: "anchorinner@example.com"}).Error
			})
			if innerErr != nil {
				return innerErr
			}

			// Release observability (SQLite dialect behavior): releasing an
			// already-released savepoint reports "no such savepoint", so this
			// second RELEASE must error. The probe targets the depth-based name
			// sp_dbrepo_2, which keeps it side-effect free against the old
			// fixed-name scheme; the failing signal comes from the row-count
			// assertions below.
			probeErr := tx2.Exec("RELEASE SAVEPOINT sp_dbrepo_2").Error
			assert.Error(t, probeErr, "inner savepoint sp_dbrepo_2 should be RELEASEd on success")

			if err := tx2.Create(&testModel{Name: "AnchorMid2", Email: "anchormid2@example.com"}).Error; err != nil {
				return err
			}
			return errors.New("outer savepoint frame fails")
		})
		assert.Error(t, outerFrameErr, "outer savepoint frame should fail")

		return tx.Create(&testModel{Name: "AnchorAfter", Email: "anchorafter@example.com"}).Error
	})
	assert.NoError(t, err)

	// Rows written outside the failing frame survive the commit.
	assertRowExistsByName(t, db, "AnchorKeep")
	assertRowExistsByName(t, db, "AnchorAfter")

	// Everything written after the outer frame's anchor must be gone,
	// including the inner frame's already-released work. With a fixed
	// savepoint name the outer rollback lands on the inner anchor and these
	// rows survive instead (partial rollback).
	assertRowCountByName(t, db, "AnchorMid", 0)
	assertRowCountByName(t, db, "AnchorMid2", 0)
	assertRowCountByName(t, db, "AnchorInner", 0)
}

func TestRunInTx_Panic(t *testing.T) {
	db := setupTestDB(t)
	ctx := context.Background()

	defer func() {
		r := recover()
		assert.NotNil(t, r, "should re-panic")
		assert.Equal(t, "boom", r)

		// Record should NOT exist (rolled back)
		var count int64
		db.Model(&testModel{}).Where("name = ?", "Panic").Count(&count)
		assert.Equal(t, int64(0), count)
	}()

	_ = RunInTx(ctx, db, func(tx *gorm.DB) error {
		if err := tx.Create(&testModel{Name: "Panic", Email: "panic@example.com"}).Error; err != nil {
			return err
		}
		panic("boom")
	})
}

// assertRowExistsByName asserts that at least one row with the given name
// exists (existence instead of exact count: the shared in-memory test
// database keeps rows across reruns within one test process).
func assertRowExistsByName(t *testing.T, db *gorm.DB, name string) {
	t.Helper()
	var record testModel
	err := db.Where("name = ?", name).First(&record).Error
	assert.NoError(t, err, "expected committed row for name %q", name)
}

// assertRowCountByName asserts the exact number of rows with the given name.
func assertRowCountByName(t *testing.T, db *gorm.DB, name string, want int64) {
	t.Helper()
	var count int64
	err := db.Model(&testModel{}).Where("name = ?", name).Count(&count).Error
	assert.NoError(t, err)
	assert.Equal(t, want, count, "unexpected row count for name %q", name)
}
