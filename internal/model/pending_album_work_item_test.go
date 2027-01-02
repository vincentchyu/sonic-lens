package model

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestGetPendingAlbumGroupsAndCreateWorkItem(t *testing.T) {
	db := newTrackResolutionTestDB(t, "pending_album_groups")
	ctx := context.Background()

	now := time.Date(2026, 3, 17, 12, 0, 0, 0, time.UTC)
	require.NoError(
		t,
		db.Create(
			&TrackPlayRecord{
				ID:          10,
				Artist:      "Yorushika",
				AlbumArtist: "Yorushika",
				Album:       "second person",
				Track:       "Become a cloud before",
				Source:      "Apple Music",
				PlayTime:    now,
			},
		).Error,
	)
	require.NoError(
		t,
		db.Create(
			&TrackPlayRecord{
				ID:          11,
				Artist:      "Yorushika",
				AlbumArtist: "Yorushika",
				Album:       "second person",
				Track:       "Forget it",
				Source:      "Apple Music",
				PlayTime:    now.Add(-time.Hour),
			},
		).Error,
	)
	require.NoError(
		t,
		db.Create(
			&TrackFavoriteEvent{
				ID:               20,
				Source:           TrackFavoriteEventSourceAppleMusic,
				Artist:           "Yorushika",
				AlbumArtist:      "Yorushika",
				Album:            "second person",
				Track:            "Forget it",
				ProviderFavorite: true,
			},
		).Error,
	)

	groups, err := GetPendingAlbumGroups(ctx, 10)
	require.NoError(t, err)
	require.Len(t, groups, 1)
	require.Equal(t, "second person", groups[0].Album)
	require.Equal(t, 2, groups[0].PlayRecordCount)
	require.Equal(t, 1, groups[0].FavoriteEventCount)
	require.ElementsMatch(t, []int64{10, 11}, groups[0].PlayRecordIDs)
	require.ElementsMatch(t, []int64{20}, groups[0].FavoriteEventIDs)

	item, err := CreateOrGetPendingAlbumWorkItem(ctx, groups[0].IdentityKey)
	require.NoError(t, err)
	require.Equal(t, PendingAlbumWorkItemStatusOpen, item.Status)

	detail, err := GetPendingAlbumWorkItemDetail(ctx, item.ID)
	require.NoError(t, err)
	require.Len(t, detail.PlayRecords, 2)
	require.Len(t, detail.FavoriteEvents, 1)
	require.Len(t, detail.ContextTracks, 2)
}

func TestGetPendingAlbumGroupsDeduplicatesFavoriteEventCount(t *testing.T) {
	db := newTrackResolutionTestDB(t, "pending_album_groups_fav_dedup")
	ctx := t.Context()

	now := time.Date(2026, 6, 18, 19, 42, 0, 0, time.UTC)
	require.NoError(
		t, db.Create(
			&TrackPlayRecord{
				ID:            6109,
				Artist:        "Neil Young",
				Album:         "Le Noise",
				AlbumSubtitle: "Deluxe Version",
				Track:         "Love and War",
				Source:        "Apple Music",
				PlayTime:      now,
			},
		).Error,
	)

	for _, item := range []struct {
		id     int64
		source string
		disc   int8
	}{
		{198, TrackFavoriteEventSourceAppleMusic, 1},
		{199, TrackFavoriteEventSourceLastFm, 1},
		{200, TrackFavoriteEventSourceAppleMusic, 1},
		{201, TrackFavoriteEventSourceLastFm, 1},
		{859, TrackFavoriteEventSourceAppleMusic, 0},
		{860, TrackFavoriteEventSourceLastFm, 1},
	} {
		require.NoError(
			t, db.Select("*").Create(
				&TrackFavoriteEvent{
					ID:               item.id,
					Source:           item.source,
					ProviderFavorite: true,
					Artist:           "Neil Young",
					Album:            "Le Noise",
					AlbumSubtitle:    "Deluxe Version",
					Track:            "Love and War",
					TrackNumber:      0,
					DiscNumber:       item.disc,
					ResolutionStatus: TrackFavoriteEventResolutionUnresolved,
					Applied:          false,
					CreatedAt:        now,
				},
			).Error,
		)
	}

	groups, err := GetPendingAlbumGroups(ctx, 10)
	require.NoError(t, err)
	require.Len(t, groups, 1)
	require.Equal(t, 2, groups[0].FavoriteEventCount)
	require.ElementsMatch(t, []int64{198, 199, 200, 201, 859, 860}, groups[0].FavoriteEventIDs)
}

func TestGetPendingAlbumGroupsSortByDeduplicatedFavoriteCount(t *testing.T) {
	db := newTrackResolutionTestDB(t, "pending_album_groups_sort_dedup_fav")
	ctx := t.Context()

	now := time.Date(2026, 6, 18, 19, 42, 0, 0, time.UTC)
	// A 组：6 条历史重复事件，但去重后只有 2 赞
	for i := int64(1); i <= 6; i++ {
		source := TrackFavoriteEventSourceAppleMusic
		if i%2 == 0 {
			source = TrackFavoriteEventSourceLastFm
		}
		require.NoError(
			t, db.Create(
				&TrackFavoriteEvent{
					ID:               i,
					Source:           source,
					ProviderFavorite: true,
					Artist:           "Neil Young",
					Album:            "Le Noise",
					Track:            "Love and War",
					DiscNumber:       1,
					ResolutionStatus: TrackFavoriteEventResolutionUnresolved,
					Applied:          false,
					CreatedAt:        now,
				},
			).Error,
		)
	}
	// B 组：4 条独立事件，去重后为 4 赞，应排在 A 组之前
	for i, item := range []struct {
		track  string
		source string
	}{
		{"Track 1", TrackFavoriteEventSourceAppleMusic},
		{"Track 1", TrackFavoriteEventSourceLastFm},
		{"Track 2", TrackFavoriteEventSourceAppleMusic},
		{"Track 2", TrackFavoriteEventSourceLastFm},
	} {
		require.NoError(
			t, db.Create(
				&TrackFavoriteEvent{
					ID:               int64(100 + i),
					Source:           item.source,
					ProviderFavorite: true,
					Artist:           "朱家明",
					Album:            "乡路",
					Track:            item.track,
					DiscNumber:       1,
					ResolutionStatus: TrackFavoriteEventResolutionUnresolved,
					Applied:          false,
					CreatedAt:        now.Add(-time.Hour),
				},
			).Error,
		)
	}

	groups, err := GetPendingAlbumGroups(ctx, 10)
	require.NoError(t, err)
	require.Len(t, groups, 2)
	require.Equal(t, "乡路", groups[0].Album)
	require.Equal(t, 4, groups[0].FavoriteEventCount)
	require.Equal(t, "Le Noise", groups[1].Album)
	require.Equal(t, 2, groups[1].FavoriteEventCount)
}

func TestPendingAlbumWorkItemDetailRefreshesStaleContext(t *testing.T) {
	db := newTrackResolutionTestDB(t, "pending_album_detail_refresh")
	ctx := context.Background()

	baseTime := time.Date(2026, 3, 17, 12, 0, 0, 0, time.UTC)
	require.NoError(
		t,
		db.Create(
			&TrackPlayRecord{
				ID:          10,
				Artist:      "Yorushika",
				AlbumArtist: "Yorushika",
				Album:       "second person",
				Track:       "Become a cloud before",
				Source:      "Apple Music",
				PlayTime:    baseTime,
			},
		).Error,
	)
	require.NoError(
		t,
		db.Create(
			&TrackPlayRecord{
				ID:          11,
				Artist:      "Yorushika",
				AlbumArtist: "Yorushika",
				Album:       "second person",
				Track:       "Forget it",
				Source:      "Apple Music",
				PlayTime:    baseTime.Add(-time.Hour),
			},
		).Error,
	)

	groups, err := GetPendingAlbumGroups(ctx, 10)
	require.NoError(t, err)
	require.Len(t, groups, 1)

	item, err := CreateOrGetPendingAlbumWorkItem(ctx, groups[0].IdentityKey)
	require.NoError(t, err)

	require.NoError(
		t,
		db.Create(
			&TrackPlayRecord{
				ID:          12,
				Artist:      "Yorushika",
				AlbumArtist: "Yorushika",
				Album:       "second person",
				Track:       "If I were a cloud",
				Source:      "Last.fm",
				PlayTime:    baseTime.Add(time.Minute),
			},
		).Error,
	)

	detail, err := GetPendingAlbumWorkItemDetail(ctx, item.ID)
	require.NoError(t, err)
	require.True(t, detail.ContextStale)
	require.NotNil(t, detail.LiveGroup)
	require.Equal(t, 3, detail.LiveGroup.PlayRecordCount)
	require.Len(t, detail.PlayRecords, 2)

	refreshed, err := RefreshPendingAlbumWorkItemContext(ctx, item.ID)
	require.NoError(t, err)
	require.Equal(t, PendingAlbumWorkItemStatusOpen, refreshed.Status)

	freshDetail, err := GetPendingAlbumWorkItemDetail(ctx, item.ID)
	require.NoError(t, err)
	require.False(t, freshDetail.ContextStale)
	require.NotNil(t, freshDetail.LiveGroup)
	require.Equal(t, 3, freshDetail.LiveGroup.PlayRecordCount)
	require.Len(t, freshDetail.PlayRecords, 3)
}

func TestPendingAlbumWorkItemDetailDoesNotFlagCompletedAsStale(t *testing.T) {
	db := newTrackResolutionTestDB(t, "pending_album_completed_detail")
	ctx := context.Background()

	baseTime := time.Date(2026, 3, 17, 12, 0, 0, 0, time.UTC)
	require.NoError(
		t,
		db.Create(
			&TrackPlayRecord{
				ID:          30,
				Artist:      "Yorushika",
				AlbumArtist: "Yorushika",
				Album:       "second person",
				Track:       "Become a cloud before",
				Source:      "Apple Music",
				PlayTime:    baseTime,
			},
		).Error,
	)

	groups, err := GetPendingAlbumGroups(ctx, 10)
	require.NoError(t, err)
	require.Len(t, groups, 1)

	item, err := CreateOrGetPendingAlbumWorkItem(ctx, groups[0].IdentityKey)
	require.NoError(t, err)

	require.NoError(t, UpdatePendingAlbumWorkItemProgress(ctx, item.ID, PendingAlbumWorkItemStatusCompleted, 123, ""))

	require.NoError(
		t,
		db.Create(
			&TrackPlayRecord{
				ID:          31,
				Artist:      "Yorushika",
				AlbumArtist: "Yorushika",
				Album:       "second person",
				Track:       "If I were a cloud",
				Source:      "Last.fm",
				PlayTime:    baseTime.Add(time.Minute),
			},
		).Error,
	)

	detail, err := GetPendingAlbumWorkItemDetail(ctx, item.ID)
	require.NoError(t, err)
	require.False(t, detail.ContextStale)
	require.Nil(t, detail.LiveGroup)
	require.Len(t, detail.PlayRecords, 1)
}

func TestResolveCanonicalAlbumForPendingContextTxKeepsVersionedAlbumSeparate(t *testing.T) {
	db := newTrackResolutionTestDB(t, "pending_album_canonical_versioned_album")

	require.NoError(
		t,
		db.Create(
			&Album{
				ID:          177,
				Name:        "The Dark Side of the Moon",
				Artist:      "Pink Floyd",
				ReleaseDate: "2016",
				SyncStatus:  3,
				TotalDiscs:  1,
				DiscInfos:   `{"1":10}`,
			},
		).Error,
	)

	var resolved *Album
	require.NoError(
		t,
		db.Transaction(
			func(tx *gorm.DB) error {
				var err error
				resolved, err = ResolveCanonicalAlbumForPendingContextTx(
					tx,
					&Album{
						Name:         "The Dark Side of the Moon",
						NameSubtitle: "(50th Anniversary) [Remastered]",
						Artist:       "Pink Floyd",
						ReleaseDate:  "2023-10-13",
						TotalDiscs:   1,
						DiscInfos:    `{"1":10}`,
					},
				)
				return err
			},
		),
	)

	require.NotNil(t, resolved)
	require.NotEqual(t, int64(177), resolved.ID)
	require.Equal(t, "(50th Anniversary) [Remastered]", resolved.NameSubtitle)
	require.Equal(t, "2023-10-13", resolved.ReleaseDate)

	var original Album
	require.NoError(t, db.First(&original, 177).Error)
	require.Equal(t, "", original.NameSubtitle)
	require.Equal(t, "2016", original.ReleaseDate)
}

func TestApplyTrackFavoriteEventsByIDs(t *testing.T) {
	db := newTrackResolutionTestDB(t, "pending_album_apply_favorite")
	ctx := context.Background()

	require.NoError(
		t,
		db.Create(
			&Track{
				ID:          1,
				Artist:      "Yorushika",
				AlbumArtist: "Yorushika",
				Album:       "second person",
				Track:       "Forget it",
				TrackNumber: 8,
				DiscNumber:  1,
				Version:     1,
			},
		).Error,
	)
	require.NoError(
		t,
		db.Create(
			&TrackFavoriteEvent{
				ID:               99,
				Source:           TrackFavoriteEventSourceAppleMusic,
				Artist:           "Yorushika",
				AlbumArtist:      "Yorushika",
				Album:            "second person",
				Track:            "Forget it",
				TrackNumber:      8,
				DiscNumber:       1,
				ProviderFavorite: true,
				ResolutionStatus: TrackFavoriteEventResolutionUnresolved,
			},
		).Error,
	)

	report, err := ApplyTrackFavoriteEventsByIDs(ctx, []int64{99})
	require.NoError(t, err)
	require.Equal(t, 1, report.AppliedCount)

	var event TrackFavoriteEvent
	require.NoError(t, db.First(&event, 99).Error)
	require.True(t, event.Applied)
	require.Equal(t, int64(1), event.ResolvedTrackID)
	require.Equal(t, TrackFavoriteEventResolutionResolved, event.ResolutionStatus)

	var track Track
	require.NoError(t, db.First(&track, 1).Error)
	require.True(t, track.IsAppleMusicFav)
}

func TestGetPendingAlbumGroupsSorting(t *testing.T) {
	db := newTrackResolutionTestDB(t, "pending_album_sorting")
	ctx := context.Background()

	now := time.Date(2026, 3, 17, 12, 0, 0, 0, time.UTC)

	// A: 0 favorites, 2 play records, Latest: now - 3h, Artist: A
	require.NoError(
		t, db.Create(
			&TrackPlayRecord{
				ID: 1, Artist: "A", Album: "A", AlbumArtist: "A", Track: "T1", PlayTime: now.Add(-time.Hour * 5),
			},
		).Error,
	)
	require.NoError(
		t, db.Create(
			&TrackPlayRecord{
				ID: 2, Artist: "A", Album: "A", AlbumArtist: "A", Track: "T2", PlayTime: now.Add(-time.Hour * 3),
			},
		).Error,
	)

	// B: 0 favorites, 3 play records, Latest: now - 5h, Artist: B
	require.NoError(
		t, db.Create(
			&TrackPlayRecord{
				ID: 3, Artist: "B", Album: "B", AlbumArtist: "B", Track: "T1", PlayTime: now.Add(-time.Hour * 7),
			},
		).Error,
	)
	require.NoError(
		t, db.Create(
			&TrackPlayRecord{
				ID: 4, Artist: "B", Album: "B", AlbumArtist: "B", Track: "T2", PlayTime: now.Add(-time.Hour * 6),
			},
		).Error,
	)
	require.NoError(
		t, db.Create(
			&TrackPlayRecord{
				ID: 5, Artist: "B", Album: "B", AlbumArtist: "B", Track: "T3", PlayTime: now.Add(-time.Hour * 5),
			},
		).Error,
	)

	// C: 0 favorites, 2 play records, Latest: now - 1h, Artist: C
	require.NoError(
		t, db.Create(
			&TrackPlayRecord{
				ID: 6, Artist: "C", Album: "C", AlbumArtist: "C", Track: "T1", PlayTime: now.Add(-time.Hour * 1),
			},
		).Error,
	)
	require.NoError(
		t, db.Create(
			&TrackPlayRecord{
				ID: 7, Artist: "C", Album: "C", AlbumArtist: "C", Track: "T2", PlayTime: now.Add(-time.Hour * 4),
			},
		).Error,
	)

	// D: 0 favorites, 2 play records, Latest: now - 1h, Artist: D
	require.NoError(
		t, db.Create(
			&TrackPlayRecord{
				ID: 8, Artist: "D", Album: "D", AlbumArtist: "D", Track: "T1", PlayTime: now.Add(-time.Hour * 1),
			},
		).Error,
	)
	require.NoError(
		t, db.Create(
			&TrackPlayRecord{
				ID: 9, Artist: "D", Album: "D", AlbumArtist: "D", Track: "T2", PlayTime: now.Add(-time.Hour * 4),
			},
		).Error,
	)

	// E: 1 favorite, 1 play record, Artist: E
	require.NoError(
		t, db.Create(
			&TrackPlayRecord{
				ID: 10, Artist: "E", Album: "E", AlbumArtist: "E", Track: "T1", PlayTime: now.Add(-time.Hour * 2),
			},
		).Error,
	)
	require.NoError(
		t, db.Create(
			&TrackFavoriteEvent{
				ID: 1, Artist: "E", Album: "E", AlbumArtist: "E", Track: "T1",
				ResolutionStatus: TrackFavoriteEventResolutionPending, Applied: false,
			},
		).Error,
	)

	// F: 2 favorites, 0 play records, Artist: F
	require.NoError(
		t, db.Create(
			&TrackFavoriteEvent{
				ID: 2, Artist: "F", Album: "F", AlbumArtist: "F", Track: "T1",
				ResolutionStatus: TrackFavoriteEventResolutionPending, Applied: false,
			},
		).Error,
	)
	require.NoError(
		t, db.Create(
			&TrackFavoriteEvent{
				ID: 3, Artist: "F", Album: "F", AlbumArtist: "F", Track: "T2",
				ResolutionStatus: TrackFavoriteEventResolutionPending, Applied: false,
			},
		).Error,
	)

	groups, err := GetPendingAlbumGroups(ctx, 0)
	require.NoError(t, err)

	// 预期顺序:
	// 1. F (2条点赞事件, 0条播放)
	// 2. E (1条点赞事件, 1条播放)
	// 3. B (0条点赞, 3条播放)
	// 4. C (0条点赞, 2条播放, 最后播放 -1h, ID: c||c)
	// 5. D (0条点赞, 2条播放, 最后播放 -1h, ID: d||d)
	// 6. A (0条点赞, 2条播放, 最后播放 -3h, ID: a||a)

	require.Len(t, groups, 6)
	require.Equal(t, "F", groups[0].Artist)
	require.Equal(t, "E", groups[1].Artist)
	require.Equal(t, "B", groups[2].Artist)
	require.Equal(t, "C", groups[3].Artist)
	require.Equal(t, "D", groups[4].Artist)
	require.Equal(t, "A", groups[5].Artist)
}

func TestGetPendingAlbumGroupsWithOptions_Filter(t *testing.T) {
	db := newTrackResolutionTestDB(t, "pending_album_filter_fill_limit")
	ctx := context.Background()

	now := time.Date(2026, 3, 17, 12, 0, 0, 0, time.UTC)

	// 构造 10 个专辑 (Album01 ~ Album10)，播放量从高到低 (10 次 ~ 1 次)
	for i := 1; i <= 10; i++ {
		albumName := fmt.Sprintf("Album%02d", i)
		for p := 0; p < (11 - i); p++ {
			require.NoError(
				t, db.Create(
					&TrackPlayRecord{
						Artist:      "ArtistX",
						AlbumArtist: "ArtistX",
						Album:       albumName,
						Track:       "Track1",
						PlayTime:    now.Add(time.Duration(-p) * time.Minute),
					},
				).Error,
			)
		}
	}

	// 为前 6 个专辑 (Album01 ~ Album06) 创建活跃工单 (status = open)
	for i := 1; i <= 6; i++ {
		albumName := fmt.Sprintf("Album%02d", i)
		identityKey := normalizePendingAlbumIdentity("ArtistX", "ArtistX", albumName, "")
		require.NoError(
			t, db.Create(
				&PendingAlbumWorkItem{
					Artist:                "ArtistX",
					AlbumArtist:           "ArtistX",
					Album:                 albumName,
					NormalizedIdentityKey: identityKey,
					Status:                PendingAlbumWorkItemStatusOpen,
				},
			).Error,
		)
	}

	// 测试 1: 请求 filter = "uncreated", limit = 3
	// 前 6 个热门专辑都已建单，过滤后应从后 4 个未建单专辑中精准返回 3 个 (Album07, Album08, Album09)
	uncreatedGroups, err := GetPendingAlbumGroupsWithOptions(
		ctx, PendingAlbumGroupQueryOptions{
			Filter: "uncreated",
			Limit:  3,
		},
	)
	require.NoError(t, err)
	require.Len(t, uncreatedGroups, 3, "未建单过滤必须填满请求的 limit 数量")
	for _, g := range uncreatedGroups {
		require.Equal(t, int64(0), g.OpenWorkItemID, "返回的分组必须未建单")
	}
	require.Equal(t, "Album07", uncreatedGroups[0].Album)
	require.Equal(t, "Album08", uncreatedGroups[1].Album)
	require.Equal(t, "Album09", uncreatedGroups[2].Album)

	// 测试 2: 请求 filter = "created", limit = 4
	createdGroups, err := GetPendingAlbumGroupsWithOptions(
		ctx, PendingAlbumGroupQueryOptions{
			Filter: "created",
			Limit:  4,
		},
	)
	require.NoError(t, err)
	require.Len(t, createdGroups, 4, "已建单过滤必须返回 4 条")
	for _, g := range createdGroups {
		require.Greater(t, g.OpenWorkItemID, int64(0), "返回的分组必须已建单")
	}
	require.Equal(t, "Album01", createdGroups[0].Album)
	require.Equal(t, "Album02", createdGroups[1].Album)
}

func TestGetPendingAlbumGroupsPageWithOptions_DeduplicationAndKeywordSearch(t *testing.T) {
	db := newTrackResolutionTestDB(t, "pending_album_dedup_search")
	ctx := t.Context()

	now := time.Date(2026, 12, 5, 22, 0, 0, 0, time.UTC)

	// 同一专辑下有繁简曲名与跨表事件（播放流水 + 收藏事件），应严格聚合为 1 个分组且曲名去重
	require.NoError(
		t, db.Create(
			&TrackPlayRecord{
				ID:          101,
				Artist:      "白象",
				AlbumArtist: "白象",
				Album:       "如意里",
				Track:       "午夜飛行",
				Source:      "Apple Music",
				PlayTime:    now.Add(-20 * time.Minute),
			},
		).Error,
	)
	require.NoError(
		t, db.Create(
			&TrackPlayRecord{
				ID:          102,
				Artist:      "白象",
				AlbumArtist: "白象",
				Album:       "如意里",
				Track:       "午夜飞行",
				Source:      "Apple Music",
				PlayTime:    now.Add(-10 * time.Minute),
			},
		).Error,
	)
	require.NoError(
		t, db.Create(
			&TrackPlayRecord{
				ID:          103,
				Artist:      "白象",
				AlbumArtist: "白象",
				Album:       "如意里",
				Track:       "洞",
				Source:      "Last.fm",
				PlayTime:    now,
			},
		).Error,
	)
	require.NoError(
		t, db.Create(
			&TrackFavoriteEvent{
				ID:               201,
				Source:           TrackFavoriteEventSourceAppleMusic,
				Artist:           "白象",
				AlbumArtist:      "白象",
				Album:            "如意里",
				Track:            "洞",
				ProviderFavorite: true,
				ResolutionStatus: TrackFavoriteEventResolutionUnresolved,
				CreatedAt:        now.Add(time.Minute),
			},
		).Error,
	)

	// 其他高赞干扰专辑
	require.NoError(
		t, db.Create(
			&TrackFavoriteEvent{
				ID:               202,
				Source:           TrackFavoriteEventSourceAppleMusic,
				Artist:           "OtherArtist",
				AlbumArtist:      "OtherArtist",
				Album:            "OtherAlbum",
				Track:            "OtherTrack1",
				ProviderFavorite: true,
				ResolutionStatus: TrackFavoriteEventResolutionPending,
				CreatedAt:        now.Add(-time.Hour),
			},
		).Error,
	)
	require.NoError(
		t, db.Create(
			&TrackFavoriteEvent{
				ID:               203,
				Source:           TrackFavoriteEventSourceLastFm,
				Artist:           "OtherArtist",
				AlbumArtist:      "OtherArtist",
				Album:            "OtherAlbum",
				Track:            "OtherTrack2",
				ProviderFavorite: true,
				ResolutionStatus: TrackFavoriteEventResolutionPending,
				CreatedAt:        now.Add(-time.Hour),
			},
		).Error,
	)

	// 1. 用简体关键词搜索“午夜飞行”，只应命中 1 个完整专辑分组，且保留全部 3 条流水、1 条赞与去重后的 2 个曲名
	groups, total, err := GetPendingAlbumGroupsPageWithOptions(
		ctx, PendingAlbumGroupQueryOptions{
			Keyword: "午夜飞行",
			Limit:   10,
			Offset:  0,
		},
	)
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Len(t, groups, 1)
	require.Equal(t, "白象||如意里||", groups[0].IdentityKey)
	require.Equal(t, 3, groups[0].PlayRecordCount)
	require.Equal(t, 1, groups[0].FavoriteEventCount)
	require.Len(t, groups[0].TrackNames, 2, "同专内繁简异体曲名应去重为 2 个")
	require.Equal(t, []string{"Apple Music", "Last.fm"}, groups[0].Sources)

	// 2. 用专辑名搜索也应返回完全一致的 1 个分组
	byAlbum, albumTotal, err := GetPendingAlbumGroupsPageWithOptions(
		ctx, PendingAlbumGroupQueryOptions{
			Keyword: "如意",
			Limit:   10,
			Offset:  0,
		},
	)
	require.NoError(t, err)
	require.Equal(t, int64(1), albumTotal)
	require.Len(t, byAlbum, 1)
	require.Equal(t, groups[0].IdentityKey, byAlbum[0].IdentityKey)
}

func TestGetPendingAlbumGroupsPageWithOptions_SortAndPaginationNoDuplicates(t *testing.T) {
	db := newTrackResolutionTestDB(t, "pending_album_sort_page")
	ctx := t.Context()

	now := time.Date(2026, 12, 5, 22, 0, 0, 0, time.UTC)

	// AlbumA: 2 favs, 1 play, 最新活跃 -3h
	require.NoError(
		t, db.Create(
			&TrackPlayRecord{
				ID: 1, Artist: "A", AlbumArtist: "A", Album: "AlbumA", Track: "T1", PlayTime: now.Add(-3 * time.Hour),
			},
		).Error,
	)
	require.NoError(
		t, db.Create(
			&TrackFavoriteEvent{
				ID: 1, Artist: "A", AlbumArtist: "A", Album: "AlbumA", Track: "T1",
				ResolutionStatus: TrackFavoriteEventResolutionPending, CreatedAt: now.Add(-3 * time.Hour),
			},
		).Error,
	)
	require.NoError(
		t, db.Create(
			&TrackFavoriteEvent{
				ID: 2, Artist: "A", AlbumArtist: "A", Album: "AlbumA", Track: "T2",
				ResolutionStatus: TrackFavoriteEventResolutionPending, CreatedAt: now.Add(-3 * time.Hour),
			},
		).Error,
	)

	// AlbumB: 0 favs, 4 plays, 最新活跃 -2h
	for i := int64(2); i <= 5; i++ {
		require.NoError(
			t, db.Create(
				&TrackPlayRecord{
					ID: i, Artist: "B", AlbumArtist: "B", Album: "AlbumB", Track: fmt.Sprintf("T%d", i),
					PlayTime: now.Add(-2 * time.Hour).Add(-time.Duration(i) * time.Minute),
				},
			).Error,
		)
	}

	// AlbumC: 1 fav, 2 plays, 最新活跃 -10m
	require.NoError(
		t, db.Create(
			&TrackPlayRecord{
				ID: 6, Artist: "C", AlbumArtist: "C", Album: "AlbumC", Track: "T1",
				PlayTime: now.Add(-20 * time.Minute),
			},
		).Error,
	)
	require.NoError(
		t, db.Create(
			&TrackPlayRecord{
				ID: 7, Artist: "C", AlbumArtist: "C", Album: "AlbumC", Track: "T2",
				PlayTime: now.Add(-10 * time.Minute),
			},
		).Error,
	)
	require.NoError(
		t, db.Create(
			&TrackFavoriteEvent{
				ID: 3, Artist: "C", AlbumArtist: "C", Album: "AlbumC", Track: "T2",
				ResolutionStatus: TrackFavoriteEventResolutionPending, CreatedAt: now.Add(-15 * time.Minute),
			},
		).Error,
	)

	// AlbumD: 仅 1 条最新收藏事件（无播放流水），最新活跃 -1m
	require.NoError(
		t, db.Create(
			&TrackFavoriteEvent{
				ID: 4, Artist: "D", AlbumArtist: "D", Album: "AlbumD", Track: "T1",
				ResolutionStatus: TrackFavoriteEventResolutionPending, CreatedAt: now.Add(-1 * time.Minute),
			},
		).Error,
	)

	// 1. 按 latest_play 排序（取前 4 验证：AlbumD > AlbumC > AlbumB > AlbumA）
	latestGroups, total, err := GetPendingAlbumGroupsPageWithOptions(
		ctx, PendingAlbumGroupQueryOptions{
			Sort:   "latest_play",
			Limit:  10,
			Offset: 0,
		},
	)
	require.NoError(t, err)
	require.Equal(t, int64(4), total)
	require.Equal(
		t, []string{"AlbumD", "AlbumC", "AlbumB", "AlbumA"}, []string{
			latestGroups[0].Album, latestGroups[1].Album, latestGroups[2].Album, latestGroups[3].Album,
		},
	)

	// 2. 按 play_count 排序（AlbumB[4] > AlbumC[2] > AlbumA[1] > AlbumD[0]）
	playCountGroups, total, err := GetPendingAlbumGroupsPageWithOptions(
		ctx, PendingAlbumGroupQueryOptions{
			Sort:   "play_count",
			Limit:  10,
			Offset: 0,
		},
	)
	require.NoError(t, err)
	require.Equal(t, int64(4), total)
	require.Equal(
		t, []string{"AlbumB", "AlbumC", "AlbumA", "AlbumD"}, []string{
			playCountGroups[0].Album, playCountGroups[1].Album, playCountGroups[2].Album, playCountGroups[3].Album,
		},
	)

	// 3. 分页拼接（limit=2, offset=0/2/4）应严格不重不漏
	page1, total1, err := GetPendingAlbumGroupsPageWithOptions(
		ctx, PendingAlbumGroupQueryOptions{Sort: "priority", Limit: 2, Offset: 0},
	)
	require.NoError(t, err)
	page2, total2, err := GetPendingAlbumGroupsPageWithOptions(
		ctx, PendingAlbumGroupQueryOptions{Sort: "priority", Limit: 2, Offset: 2},
	)
	require.NoError(t, err)
	page3, total3, err := GetPendingAlbumGroupsPageWithOptions(
		ctx, PendingAlbumGroupQueryOptions{Sort: "priority", Limit: 2, Offset: 4},
	)
	require.NoError(t, err)

	require.Equal(t, int64(4), total1)
	require.Equal(t, int64(4), total2)
	require.Equal(t, int64(4), total3)
	require.Len(t, page1, 2)
	require.Len(t, page2, 2)
	require.Empty(t, page3)

	seenKeys := make(map[string]struct{})
	for _, g := range append(page1, page2...) {
		_, dup := seenKeys[g.IdentityKey]
		require.False(t, dup, "分页结果出现重复 identity_key: %s", g.IdentityKey)
		seenKeys[g.IdentityKey] = struct{}{}
	}
	require.Len(t, seenKeys, 4)
}

func TestGetPendingAlbumGroupsMergesCompilationFallbacksSafely(t *testing.T) {
	db := newTrackResolutionTestDB(t, "pending_album_compilation_merge")
	ctx := t.Context()
	now := time.Date(2026, 12, 13, 22, 56, 0, 0, time.UTC)

	// 合辑信号（资料库播放读到 群星）
	require.NoError(
		t, db.Create(
			&TrackPlayRecord{
				ID: 1, Artist: "Low Roar", AlbumArtist: "群星", Album: "Death Stranding (Songs from the Video Game)",
				Track: "Bones (feat. Jofridur)", PlayTime: now,
			},
		).Error,
	)
	// 早期云播放缺失回退为各自单曲艺人
	require.NoError(
		t, db.Create(
			&TrackPlayRecord{
				ID: 2, Artist: "Low Roar", AlbumArtist: "Low Roar",
				Album: "Death Stranding (Songs from the Video Game)", Track: "I'm Leaving",
				PlayTime: now.Add(-2 * time.Hour),
			},
		).Error,
	)
	require.NoError(
		t, db.Create(
			&TrackPlayRecord{
				ID: 3, Artist: "SILENT POETS", AlbumArtist: "SILENT POETS",
				Album: "Death Stranding (Songs from the Video Game)", Track: "Asylums for the Feeling",
				PlayTime: now.Add(-3 * time.Hour),
			},
		).Error,
	)
	// 收藏事件缺失 album_artist
	require.NoError(
		t, db.Create(
			&TrackFavoriteEvent{
				ID: 4, Artist: "SILENT POETS", AlbumArtist: "", Album: "Death Stranding (Songs from the Video Game)",
				Track: "Asylums for the Feeling", ResolutionStatus: TrackFavoriteEventResolutionPending,
				CreatedAt: now.Add(-3 * time.Hour),
			},
		).Error,
	)

	// 无合辑信号的普通同名个人专辑不应被合并
	require.NoError(
		t, db.Create(
			&TrackPlayRecord{
				ID: 5, Artist: "Artist Alpha", AlbumArtist: "Artist Alpha", Album: "Self Titled", Track: "Intro",
				PlayTime: now.Add(-4 * time.Hour),
			},
		).Error,
	)
	require.NoError(
		t, db.Create(
			&TrackPlayRecord{
				ID: 6, Artist: "Artist Beta", AlbumArtist: "Artist Beta", Album: "Self Titled", Track: "Outro",
				PlayTime: now.Add(-5 * time.Hour),
			},
		).Error,
	)

	groups, total, err := GetPendingAlbumGroupsPageWithOptions(ctx, PendingAlbumGroupQueryOptions{Sort: "latest_play"})
	require.NoError(t, err)
	require.Equal(t, int64(3), total)
	require.Len(t, groups, 3)

	compGroup := groups[0]
	require.Equal(t, "Death Stranding (Songs from the Video Game)", compGroup.Album)
	require.Equal(t, "Various Artists", compGroup.AlbumArtist)
	require.Equal(t, 3, compGroup.PlayRecordCount)
	require.Equal(t, 1, compGroup.FavoriteEventCount)
	require.ElementsMatch(t, []int64{1, 2, 3}, compGroup.PlayRecordIDs)
	require.ElementsMatch(t, []int64{4}, compGroup.FavoriteEventIDs)
}

func TestGetPendingAlbumGroupsSortByTrackCount(t *testing.T) {
	db := newTrackResolutionTestDB(t, "pending_album_sort_track_count")
	ctx := context.Background()
	now := time.Date(2026, 3, 20, 12, 0, 0, 0, time.UTC)

	// 专辑 A：单曲循环 10 次，但去重后仅 1 首曲目
	for i := range 10 {
		require.NoError(
			t, db.Create(
				&TrackPlayRecord{
					ID: int64(100 + i), Artist: "Artist Loop", AlbumArtist: "Artist Loop",
					Album: "Single Loop Album", Track: "Only Song", Source: "Apple Music",
					PlayTime: now.Add(-time.Duration(i) * time.Minute),
				},
			).Error,
		)
	}

	// 专辑 B：听过 3 首不同曲目，总播放次数仅 3 次
	for i, title := range []string{"Track 1", "Track 2", "Track 3"} {
		require.NoError(
			t, db.Create(
				&TrackPlayRecord{
					ID: int64(200 + i), Artist: "Artist Cover", AlbumArtist: "Artist Cover",
					Album: "High Coverage Album", Track: title, Source: "Apple Music",
					PlayTime: now.Add(-time.Duration(i+1) * time.Hour),
				},
			).Error,
		)
	}

	groups, total, err := GetPendingAlbumGroupsPageWithOptions(
		ctx, PendingAlbumGroupQueryOptions{
			Sort: "track_count",
		},
	)
	require.NoError(t, err)
	require.Equal(t, int64(2), total)
	require.Len(t, groups, 2)
	require.Equal(t, "High Coverage Album", groups[0].Album)
	require.Len(t, groups[0].TrackNames, 3)
	require.Equal(t, "Single Loop Album", groups[1].Album)
	require.Len(t, groups[1].TrackNames, 1)
}
