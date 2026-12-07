package model

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func setupAlbumNeoDBTestDB(t *testing.T, name string) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open(fmt.Sprintf("file:%s?mode=memory&cache=shared", name)), &gorm.Config{})
	require.NoError(t, err)

	require.NoError(
		t, db.Exec(`
			CREATE TABLE album_neodb (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				album_id INTEGER NOT NULL UNIQUE,
				neodb_uuid TEXT NOT NULL,
				neodb_url TEXT,
				confirmed INTEGER DEFAULT 0,
				title TEXT,
				description TEXT,
				company TEXT,
				release_date TEXT,
				rating REAL DEFAULT 0,
				rating_count INTEGER DEFAULT 0,
				rating_distribution_json TEXT,
				tags_json TEXT,
				external_resources_json TEXT,
				track_list TEXT,
				raw_json TEXT,
				fetched_at DATETIME,
				created_at DATETIME,
				updated_at DATETIME
			)
		`).Error,
	)

	prevDB := GlobalDBForMysql
	GlobalDBForMysql = db
	sqlDB, _ := db.DB()
	t.Cleanup(func() {
		GlobalDBForMysql = prevDB
		if sqlDB != nil {
			_ = sqlDB.Close()
		}
	})
	return db
}

func TestAlbumNeoDBLifecycle(t *testing.T) {
	setupAlbumNeoDBTestDB(t, t.Name())
	ctx := t.Context()

	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	first := &AlbumNeoDB{
		AlbumID:     42,
		NeoDBUUID:   "7VVMknuzuiYJnk9bunjO4A",
		NeoDBURL:    "https://neodb.social/album/7VVMknuzuiYJnk9bunjO4A",
		Confirmed:   true,
		Title:       "如意里",
		Description: "白象乐队专辑",
		Company:     "兵马司唱片 Maybe Mars",
		ReleaseDate: "2020-01-13",
		Rating:      8.0,
		RatingCount: 23,
		FetchedAt:   now,
	}
	require.NoError(t, UpsertAlbumNeoDB(ctx, first))
	require.Positive(t, first.ID)

	loaded, err := GetAlbumNeoDBByAlbumID(ctx, 42)
	require.NoError(t, err)
	require.Equal(t, "7VVMknuzuiYJnk9bunjO4A", loaded.NeoDBUUID)
	require.Equal(t, "如意里", loaded.Title)
	require.True(t, loaded.Confirmed)

	// 二次 Upsert 应复用同一主键并更新评分字段
	second := &AlbumNeoDB{
		AlbumID:     42,
		NeoDBUUID:   "7VVMknuzuiYJnk9bunjO4A",
		NeoDBURL:    "https://neodb.social/album/7VVMknuzuiYJnk9bunjO4A",
		Confirmed:   true,
		Title:       "如意里",
		Rating:      8.3,
		RatingCount: 30,
		FetchedAt:   now.Add(time.Hour),
	}
	require.NoError(t, UpsertAlbumNeoDB(ctx, second))
	require.Equal(t, first.ID, second.ID)

	updated, err := GetAlbumNeoDBByAlbumID(ctx, 42)
	require.NoError(t, err)
	require.Equal(t, 8.3, updated.Rating)
	require.Equal(t, 30, updated.RatingCount)

	require.NoError(t, DeleteAlbumNeoDBByAlbumID(ctx, 42))
	_, err = GetAlbumNeoDBByAlbumID(ctx, 42)
	require.True(t, errors.Is(err, gorm.ErrRecordNotFound))
}
