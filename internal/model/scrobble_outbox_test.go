package model

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func newOutboxTestDB(t *testing.T) {
	t.Helper()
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

	orig := GlobalDBForMysql
	GlobalDBForMysql = db
	t.Cleanup(func() {
		GlobalDBForMysql = orig
		if sqlDB, sqlErr := db.DB(); sqlErr == nil {
			_ = sqlDB.Close()
		}
	})
}

func TestScrobbleOutboxCRUDAndStats(t *testing.T) {
	newOutboxTestDB(t)
	now := time.Now().UTC()

	// 幂等 Upsert 不重复插入。
	item := &ScrobbleOutbox{
		Provider:    "listenbrainz",
		OpType:      ScrobbleOutboxOpScrobble,
		RefID:       101,
		PayloadJSON: `{"track":{"Artist":"A","Track":"T"}}`,
		NextRetryAt: now.Add(-time.Minute),
		LastError:   "500",
	}
	require.NoError(t, UpsertScrobbleOutbox(t.Context(), item))
	require.NoError(t, UpsertScrobbleOutbox(t.Context(), &ScrobbleOutbox{
		Provider:    "listenbrainz",
		OpType:      ScrobbleOutboxOpScrobble,
		RefID:       101,
		PayloadJSON: `{"track":{"Artist":"A","Track":"T2"}}`,
		NextRetryAt: now.Add(-time.Minute),
		LastError:   "timeout",
	}))

	due, err := ListDueScrobbleOutbox(t.Context(), now, 10)
	require.NoError(t, err)
	require.Len(t, due, 1)
	require.Contains(t, due[0].PayloadJSON, "T2")

	hasPending, err := HasPendingScrobbleOutboxForRef(t.Context(), ScrobbleOutboxOpScrobble, 101)
	require.NoError(t, err)
	require.True(t, hasPending)

	require.NoError(t, MarkScrobbleOutboxRetry(t.Context(), due[0].ID, 20, now.Add(time.Hour), "exhausted", true))
	stats, err := GetScrobbleOutboxStats(t.Context())
	require.NoError(t, err)
	require.Equal(t, int64(1), stats["listenbrainz"].Dead)

	// 插入第二条并标记 done。
	require.NoError(t, UpsertScrobbleOutbox(t.Context(), &ScrobbleOutbox{
		Provider:    "listenbrainz",
		OpType:      ScrobbleOutboxOpScrobble,
		RefID:       102,
		PayloadJSON: `{}`,
		NextRetryAt: now.Add(-time.Second),
	}))
	due, err = ListDueScrobbleOutbox(t.Context(), now, 10)
	require.NoError(t, err)
	require.Len(t, due, 1)
	require.NoError(t, MarkScrobbleOutboxDone(t.Context(), []int64{due[0].ID}))

	hasPending, err = HasPendingScrobbleOutboxForRef(t.Context(), ScrobbleOutboxOpScrobble, 102)
	require.NoError(t, err)
	require.False(t, hasPending)
}
