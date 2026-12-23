package admin

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/vincentchyu/sonic-lens/internal/model"
	"github.com/vincentchyu/sonic-lens/internal/testutil"
)

func TestBumpLibraryChangeLog_ClearsOverviewCache(t *testing.T) {
	db := testutil.NewMemoryDB(
		t,
		`CREATE TABLE library_change_log (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			entity_type TEXT NOT NULL,
			entity_id INTEGER NOT NULL,
			operation TEXT NOT NULL,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)`,
	)
	testutil.SetupTestGlobalMySQL(t, db)

	svc := NewService(Dependencies{})
	ctx := t.Context()

	beforeVer, err := model.GetLatestLibraryChangeVersion(ctx)
	require.NoError(t, err)

	// 预先填充总览内存缓存，模拟 /api/admin/overview 的 30s 缓存命中场景。
	svc.overviewMu.Lock()
	svc.overviewCache = &OverviewResponse{LatestChangeVer: beforeVer}
	svc.overviewMu.Unlock()

	require.NoError(t, svc.BumpLibraryChangeLog(ctx, model.LibraryEntityAlbum, 4800, model.LibraryOpUpsert))

	// 验证总览缓存已被立即清空。
	svc.overviewMu.RLock()
	cached := svc.overviewCache
	svc.overviewMu.RUnlock()
	assert.Nil(t, cached)

	// 验证数据库中的最新版本已真实递增。
	afterVer, err := model.GetLatestLibraryChangeVersion(ctx)
	require.NoError(t, err)
	assert.Greater(t, afterVer, beforeVer)
}
