package track

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"github.com/vincentchyu/sonic-lens/core/scrobbleprovider"
	"github.com/vincentchyu/sonic-lens/internal/model"
)

type stubOutboxProvider struct {
	name       scrobbleprovider.ProviderName
	batchErr   error
	batchCalls int
	batchSizes []int
}

func (s *stubOutboxProvider) Name() scrobbleprovider.ProviderName { return s.name }
func (s *stubOutboxProvider) Capabilities() scrobbleprovider.Capabilities {
	return scrobbleprovider.Capabilities{Scrobble: true, BatchImport: true, FavoriteWrite: true}
}
func (s *stubOutboxProvider) IsFavoriteAvailable() bool                               { return true }
func (s *stubOutboxProvider) UpdateNowPlaying(context.Context, scrobbleprovider.TrackPayload) error { return nil }
func (s *stubOutboxProvider) Scrobble(context.Context, scrobbleprovider.TrackPayload) error         { return nil }
func (s *stubOutboxProvider) ScrobbleBatch(_ context.Context, reqs []scrobbleprovider.TrackPayload) error {
	s.batchCalls++
	s.batchSizes = append(s.batchSizes, len(reqs))
	return s.batchErr
}
func (s *stubOutboxProvider) IsFavorite(context.Context, scrobbleprovider.TrackPayload) (bool, error) {
	return false, nil
}
func (s *stubOutboxProvider) SetFavorite(context.Context, scrobbleprovider.TrackPayload, bool) error {
	return nil
}

func TestProcessDueScrobbleOutboxBatchesAndUpdatesScrobbled(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file::memory:?cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.Exec(`DROP TABLE IF EXISTS scrobble_outbox`).Error)
	require.NoError(t, db.Exec(`
		CREATE TABLE scrobble_outbox (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			provider TEXT NOT NULL,
			op_type TEXT NOT NULL,
			ref_id INTEGER NOT NULL,
			payload_json TEXT NOT NULL,
			status TEXT NOT NULL DEFAULT 'pending',
			retry_count INTEGER NOT NULL DEFAULT 0,
			next_retry_at DATETIME NOT NULL,
			last_error TEXT,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			UNIQUE(provider, op_type, ref_id)
		)
	`).Error)

	origDB := model.GlobalDBForMysql
	origDispatcher := scrobbleprovider.DefaultDispatcher()
	origBatchUpdate := modelBatchUpdateScrobbledStatus
	origNow := timeNow
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	timeNow = func() time.Time { return now }
	model.GlobalDBForMysql = db
	t.Cleanup(func() {
		model.GlobalDBForMysql = origDB
		scrobbleprovider.SetDefaultDispatcher(origDispatcher)
		modelBatchUpdateScrobbledStatus = origBatchUpdate
		timeNow = origNow
		if sqlDB, sqlErr := db.DB(); sqlErr == nil {
			_ = sqlDB.Close()
		}
	})

	var updatedIDs []int64
	modelBatchUpdateScrobbledStatus = func(ctx context.Context, ids []int64, scrobbled bool) error {
		require.True(t, scrobbled)
		updatedIDs = append(updatedIDs, ids...)
		return nil
	}

	stub := &stubOutboxProvider{name: scrobbleprovider.ProviderListenBrainz}
	scrobbleprovider.SetDefaultDispatcher(scrobbleprovider.NewDispatcher(
		map[scrobbleprovider.ProviderName]scrobbleprovider.Provider{scrobbleprovider.ProviderListenBrainz: stub},
		scrobbleprovider.DispatcherConfig{ScrobbleTargets: []scrobbleprovider.ProviderName{scrobbleprovider.ProviderListenBrainz}},
	))

	for _, refID := range []int64{1001, 1002} {
		raw, _ := json.Marshal(scrobbleOutboxPayload{
			Track: scrobbleprovider.TrackPayload{Artist: "Jeff Buckley", Album: "Grace", Track: "Grace", PlayedAt: now},
		})
		require.NoError(t, model.UpsertScrobbleOutbox(t.Context(), &model.ScrobbleOutbox{
			Provider:    string(scrobbleprovider.ProviderListenBrainz),
			OpType:      model.ScrobbleOutboxOpScrobble,
			RefID:       refID,
			PayloadJSON: string(raw),
			Status:      model.ScrobbleOutboxStatusPending,
			NextRetryAt: now.Add(-time.Second),
		}))
	}

	// 第一次模拟远端失败，验证重试递增且不标 scrobbled。
	stub.batchErr = errors.New("500 error")
	require.Equal(t, 0, ProcessDueScrobbleOutbox(t.Context()))
	require.Equal(t, 1, stub.batchCalls)
	require.Empty(t, updatedIDs)

	var items []model.ScrobbleOutbox
	require.NoError(t, db.Find(&items).Error)
	require.Len(t, items, 2)
	require.Equal(t, 1, items[0].RetryCount)
	require.True(t, items[0].NextRetryAt.After(now))

	// 推进时间并恢复服务，验证两条被聚合为 1 次 batch import 补推。
	now = now.Add(10 * time.Minute)
	stub.batchErr = nil
	require.Equal(t, 2, ProcessDueScrobbleOutbox(t.Context()))
	require.Equal(t, 2, stub.batchCalls)
	require.Equal(t, []int{2, 2}, stub.batchSizes)
	require.ElementsMatch(t, []int64{1001, 1002}, updatedIDs)
}

func TestProcessDueScrobbleOutboxCircuitOpenDoesNotIncrementRetry(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file::memory:?cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.Exec(`DROP TABLE IF EXISTS scrobble_outbox`).Error)
	require.NoError(t, db.Exec(`
		CREATE TABLE scrobble_outbox (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			provider TEXT NOT NULL,
			op_type TEXT NOT NULL,
			ref_id INTEGER NOT NULL,
			payload_json TEXT NOT NULL,
			status TEXT NOT NULL DEFAULT 'pending',
			retry_count INTEGER NOT NULL DEFAULT 0,
			next_retry_at DATETIME NOT NULL,
			last_error TEXT,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			UNIQUE(provider, op_type, ref_id)
		)
	`).Error)

	origDB := model.GlobalDBForMysql
	origDispatcher := scrobbleprovider.DefaultDispatcher()
	origNow := timeNow
	now := time.Date(2026, 12, 23, 18, 0, 0, 0, time.UTC)
	timeNow = func() time.Time { return now }
	model.GlobalDBForMysql = db
	t.Cleanup(func() {
		model.GlobalDBForMysql = origDB
		scrobbleprovider.SetDefaultDispatcher(origDispatcher)
		timeNow = origNow
		if sqlDB, sqlErr := db.DB(); sqlErr == nil {
			_ = sqlDB.Close()
		}
	})

	stub := &stubOutboxProvider{
		name:     scrobbleprovider.ProviderLastFM,
		batchErr: scrobbleprovider.ErrCircuitOpen,
	}
	scrobbleprovider.SetDefaultDispatcher(scrobbleprovider.NewDispatcher(
		map[scrobbleprovider.ProviderName]scrobbleprovider.Provider{scrobbleprovider.ProviderLastFM: stub},
		scrobbleprovider.DispatcherConfig{ScrobbleTargets: []scrobbleprovider.ProviderName{scrobbleprovider.ProviderLastFM}},
	))

	dueAt := now.Add(-time.Second)
	raw, _ := json.Marshal(scrobbleOutboxPayload{
		Track: scrobbleprovider.TrackPayload{Artist: "Artist", Album: "Album", Track: "Track", PlayedAt: now},
	})
	require.NoError(t, model.UpsertScrobbleOutbox(t.Context(), &model.ScrobbleOutbox{
		Provider:    string(scrobbleprovider.ProviderLastFM),
		OpType:      model.ScrobbleOutboxOpScrobble,
		RefID:       2001,
		PayloadJSON: string(raw),
		Status:      model.ScrobbleOutboxStatusPending,
		RetryCount:  1,
		NextRetryAt: dueAt,
	}))

	require.Equal(t, 0, ProcessDueScrobbleOutbox(t.Context()))

	var item model.ScrobbleOutbox
	require.NoError(t, db.First(&item).Error)
	require.Equal(t, model.ScrobbleOutboxStatusPending, item.Status)
	require.Equal(t, 1, item.RetryCount, "熔断短路错误不应递增 retry_count")
	require.Equal(t, dueAt.Unix(), item.NextRetryAt.Unix(), "熔断短路错误不应触发指数退避延后")
}

func TestFavoriteOutboxRefIDWithinJSSafeInteger(t *testing.T) {
	const jsMaxSafeInt int64 = 9007199254740991 // 2^53 - 1
	id1 := favoriteOutboxRefID("Jeff Buckley", "Grace", "Grace", 2, 1)
	id2 := favoriteOutboxRefID("Jeff Buckley", "Grace", "Grace", 2, 1)
	id3 := favoriteOutboxRefID("Jeff Buckley", "Grace", "Last Goodbye", 3, 1)

	require.Equal(t, id1, id2, "同一曲目身份应生成稳定幂等的 ref_id")
	require.NotEqual(t, id1, id3, "不同曲目应生成不同 ref_id")
	require.Positive(t, id1)
	require.LessOrEqual(t, id1, jsMaxSafeInt, "ref_id 应在 JS 安全整数范围内")
}

type stubFavOutboxProvider struct {
	stubOutboxProvider
	setFavErr error
}

func (s *stubFavOutboxProvider) SetFavorite(context.Context, scrobbleprovider.TrackPayload, bool) error {
	return s.setFavErr
}

func TestProcessDueScrobbleOutboxFavoritePathsAndDeadPayload(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file::memory:?cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.Exec(`DROP TABLE IF EXISTS scrobble_outbox`).Error)
	require.NoError(t, db.Exec(`
		CREATE TABLE scrobble_outbox (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			provider TEXT NOT NULL,
			op_type TEXT NOT NULL,
			ref_id INTEGER NOT NULL,
			payload_json TEXT NOT NULL,
			status TEXT NOT NULL DEFAULT 'pending',
			retry_count INTEGER NOT NULL DEFAULT 0,
			next_retry_at DATETIME NOT NULL,
			last_error TEXT,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			UNIQUE(provider, op_type, ref_id)
		)
	`).Error)

	origDB := model.GlobalDBForMysql
	origDispatcher := scrobbleprovider.DefaultDispatcher()
	origModelLBZ := modelSetListenBrainzFavorite
	origNow := timeNow
	now := time.Date(2026, 12, 23, 18, 0, 0, 0, time.UTC)
	timeNow = func() time.Time { return now }
	model.GlobalDBForMysql = db
	t.Cleanup(func() {
		model.GlobalDBForMysql = origDB
		scrobbleprovider.SetDefaultDispatcher(origDispatcher)
		modelSetListenBrainzFavorite = origModelLBZ
		timeNow = origNow
		if sqlDB, sqlErr := db.DB(); sqlErr == nil {
			_ = sqlDB.Close()
		}
	})

	lbzLocalCalls := 0
	modelSetListenBrainzFavorite = func(params model.SetFavoriteParams) error {
		lbzLocalCalls++
		require.True(t, params.IsFavorite)
		return nil
	}

	lbzStub := &stubFavOutboxProvider{stubOutboxProvider: stubOutboxProvider{name: scrobbleprovider.ProviderListenBrainz}}
	lfmStub := &stubFavOutboxProvider{
		stubOutboxProvider: stubOutboxProvider{name: scrobbleprovider.ProviderLastFM},
		setFavErr:          scrobbleprovider.ErrFavoriteUnsupported,
	}
	scrobbleprovider.SetDefaultDispatcher(scrobbleprovider.NewDispatcher(
		map[scrobbleprovider.ProviderName]scrobbleprovider.Provider{
			scrobbleprovider.ProviderListenBrainz: lbzStub,
			scrobbleprovider.ProviderLastFM:       lfmStub,
		},
		scrobbleprovider.DispatcherConfig{
			FavoriteTargets: []scrobbleprovider.ProviderName{scrobbleprovider.ProviderListenBrainz, scrobbleprovider.ProviderLastFM},
		},
	))

	// 1. ListenBrainz 收藏成功：应回写本地收藏并标记 done。
	okPayload, _ := json.Marshal(scrobbleOutboxPayload{
		Track:     scrobbleprovider.TrackPayload{Artist: "Jeff Buckley", Album: "Grace", Track: "Grace", RecordingMBID: "rec-1"},
		Favorited: true,
		SetParams: &outboxFavoriteMeta{Artist: "Jeff Buckley", Album: "Grace", Track: "Grace"},
	})
	require.NoError(t, model.UpsertScrobbleOutbox(t.Context(), &model.ScrobbleOutbox{
		Provider: string(scrobbleprovider.ProviderListenBrainz), OpType: model.ScrobbleOutboxOpFavorite, RefID: 3001,
		PayloadJSON: string(okPayload), Status: model.ScrobbleOutboxStatusPending, NextRetryAt: now.Add(-time.Second),
	}))
	// 2. Last.fm 降级（Pro 限制）：应直接标记 done 停止无效重试。
	require.NoError(t, model.UpsertScrobbleOutbox(t.Context(), &model.ScrobbleOutbox{
		Provider: string(scrobbleprovider.ProviderLastFM), OpType: model.ScrobbleOutboxOpFavorite, RefID: 3002,
		PayloadJSON: string(okPayload), Status: model.ScrobbleOutboxStatusPending, NextRetryAt: now.Add(-time.Second),
	}))
	// 3. 坏 JSON：应直接标记 dead。
	require.NoError(t, model.UpsertScrobbleOutbox(t.Context(), &model.ScrobbleOutbox{
		Provider: string(scrobbleprovider.ProviderListenBrainz), OpType: model.ScrobbleOutboxOpFavorite, RefID: 3003,
		PayloadJSON: `{invalid`, Status: model.ScrobbleOutboxStatusPending, NextRetryAt: now.Add(-time.Second),
	}))

	require.Equal(t, 2, ProcessDueScrobbleOutbox(t.Context()))
	require.Equal(t, 1, lbzLocalCalls)

	var deadItem model.ScrobbleOutbox
	require.NoError(t, db.Where("ref_id = ?", 3003).First(&deadItem).Error)
	require.Equal(t, model.ScrobbleOutboxStatusDead, deadItem.Status)

	// 退避梯度边界校验（含 ±10% 抖动）。
	d1 := computeOutboxNextRetry(now, 1).Sub(now)
	dMax := computeOutboxNextRetry(now, 99).Sub(now)
	require.GreaterOrEqual(t, d1, 54*time.Second)
	require.LessOrEqual(t, d1, 66*time.Second)
	require.GreaterOrEqual(t, dMax, 5*time.Hour+24*time.Minute)
	require.LessOrEqual(t, dMax, 6*time.Hour+36*time.Minute)
}

type stubFavoriteOutboxProvider struct {
	stubOutboxProvider
	setErr error
	calls  int
}

func (s *stubFavoriteOutboxProvider) SetFavorite(context.Context, scrobbleprovider.TrackPayload, bool) error {
	s.calls++
	return s.setErr
}

func TestProcessOutboxFavoriteBatchOutcomesAndEnqueue(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file::memory:?cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.Exec(`DROP TABLE IF EXISTS scrobble_outbox`).Error)
	require.NoError(t, db.Exec(`
		CREATE TABLE scrobble_outbox (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			provider TEXT NOT NULL,
			op_type TEXT NOT NULL,
			ref_id INTEGER NOT NULL,
			payload_json TEXT NOT NULL,
			status TEXT NOT NULL DEFAULT 'pending',
			retry_count INTEGER NOT NULL DEFAULT 0,
			next_retry_at DATETIME NOT NULL,
			last_error TEXT,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			UNIQUE(provider, op_type, ref_id)
		)
	`).Error)

	origDB := model.GlobalDBForMysql
	origDispatcher := scrobbleprovider.DefaultDispatcher()
	origModelSetLBZ := modelSetListenBrainzFavorite
	origNow := timeNow
	now := time.Date(2026, 12, 23, 14, 0, 0, 0, time.UTC)
	timeNow = func() time.Time { return now }
	model.GlobalDBForMysql = db
	t.Cleanup(func() {
		model.GlobalDBForMysql = origDB
		scrobbleprovider.SetDefaultDispatcher(origDispatcher)
		modelSetListenBrainzFavorite = origModelSetLBZ
		timeNow = origNow
		if sqlDB, sqlErr := db.DB(); sqlErr == nil {
			_ = sqlDB.Close()
		}
	})

	lbzCalls := 0
	modelSetListenBrainzFavorite = func(params model.SetFavoriteParams) error {
		lbzCalls++
		return nil
	}

	stub := &stubFavoriteOutboxProvider{stubOutboxProvider: stubOutboxProvider{name: scrobbleprovider.ProviderListenBrainz}}
	scrobbleprovider.SetDefaultDispatcher(scrobbleprovider.NewDispatcher(
		map[scrobbleprovider.ProviderName]scrobbleprovider.Provider{scrobbleprovider.ProviderListenBrainz: stub},
		scrobbleprovider.DispatcherConfig{FavoriteTargets: []scrobbleprovider.ProviderName{scrobbleprovider.ProviderListenBrainz}},
	))

	// 通过 enqueueScrobbleOutbox 写入一条合法收藏任务。
	enqueueScrobbleOutbox(
		t.Context(),
		scrobbleprovider.ProviderListenBrainz,
		model.ScrobbleOutboxOpFavorite,
		2001,
		scrobbleOutboxPayload{
			Track:     scrobbleprovider.TrackPayload{Artist: "Roger Waters", Album: "Album", Track: "Deja Vu", RecordingMBID: "rec-1"},
			Favorited: true,
			SetParams: &outboxFavoriteMeta{Artist: "Roger Waters", Album: "Album", Track: "Deja Vu"},
		},
		errors.New("temporary 503"),
	)
	// 手工插入一条坏 JSON 任务，验证被标记为 dead。
	require.NoError(t, db.Exec(
		`INSERT INTO scrobble_outbox (provider, op_type, ref_id, payload_json, status, retry_count, next_retry_at, created_at) VALUES (?, ?, ?, ?, 'pending', 0, ?, ?)`,
		string(scrobbleprovider.ProviderListenBrainz), model.ScrobbleOutboxOpFavorite, 2002, "{bad-json", now.Add(-time.Second), now,
	).Error)

	// 推进时间使 enqueue 写入的任务到期；先模拟瞬时失败 -> retry_count=1。
	now = now.Add(5 * time.Minute)
	stub.setErr = errors.New("500")
	require.Equal(t, 0, ProcessDueScrobbleOutbox(t.Context()))
	require.Equal(t, 1, stub.calls)

	var badItem model.ScrobbleOutbox
	require.NoError(t, db.Where("ref_id = ?", 2002).First(&badItem).Error)
	require.Equal(t, model.ScrobbleOutboxStatusDead, badItem.Status)

	// 再推进时间并恢复成功 -> 回写本地 LB 收藏并标记 done。
	now = now.Add(15 * time.Minute)
	stub.setErr = nil
	require.Equal(t, 1, ProcessDueScrobbleOutbox(t.Context()))
	require.Equal(t, 1, lbzCalls)

	var okItem model.ScrobbleOutbox
	require.NoError(t, db.Where("ref_id = ?", 2001).First(&okItem).Error)
	require.Equal(t, model.ScrobbleOutboxStatusDone, okItem.Status)
}
