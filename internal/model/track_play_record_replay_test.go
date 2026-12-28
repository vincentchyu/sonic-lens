package model

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestReplayTrackPlayRecordsRepairsStaleReferences(t *testing.T) {
	db := newTrackResolutionTestDB(t, "replay_stale_references")
	album := Album{ID: 4821, Artist: "绚香", Name: "Wonder!", SyncStatus: 3}
	require.NoError(t, db.Create(&album).Error)
	tracks := []Track{
		{
			ID: 306, Artist: album.Artist, Album: album.Name, Track: "Versailles – ベルサイユ –", TrackNumber: 4,
			DiscNumber: 1, PlayCount: 1,
		},
		{ID: 310, Artist: album.Artist, Album: album.Name, Track: "Feelin' goo-good", DiscNumber: 1, PlayCount: 1},
		{ID: 6596, Artist: album.Artist, Album: album.Name, Track: "Feelin' goo‐good", TrackNumber: 8, DiscNumber: 1},
		{
			ID: 313, Artist: album.Artist, Album: album.Name, Track: "Versailles – ベルサイユ – Piano version",
			TrackNumber: 11, DiscNumber: 1,
		},
	}
	require.NoError(t, db.Create(&tracks).Error)
	for _, index := range []int{0, 2, 3} {
		track := tracks[index]
		require.NoError(
			t, db.Create(
				&TrackAlbum{
					AlbumID: album.ID, TrackID: track.ID, TrackNumber: track.TrackNumber, DiscNumber: 1,
				},
			).Error,
		)
	}
	records := []TrackPlayRecord{
		{ID: 341, Track: "Versailles - ベルサイユ -", ResolvedTrackID: 306},
		{ID: 345, Track: "Feelin' goo-good", ResolvedTrackID: 310},
		{ID: 348, Track: "Versailles - ベルサイユ - Piano version", ResolvedTrackID: 9999},
	}
	for i := range records {
		r := &records[i]
		r.Artist, r.Album, r.AlbumID = album.Artist, album.Name, 162
		r.DiscNumber, r.Source, r.PlayTime = 1, "Apple Music", modelTestNow
		r.ResolutionStatus, r.Scrobbled = TrackPlayRecordResolutionUnresolved, true
		require.NoError(t, db.Create(r).Error)
	}
	params := ReplayTrackPlayRecordsParams{Ctx: t.Context(), RecordIDs: []int64{341, 345, 348}, DryRun: true}
	preview, err := ReplayTrackPlayRecords(params)
	require.NoError(t, err)
	require.Len(t, preview.Results, 3)
	require.Contains(t, preview.Results[1].Reason, "归因到曲目 #6596")
	require.EqualValues(t, album.ID, preview.Results[1].AfterAlbumID)
	var unchanged TrackPlayRecord
	require.NoError(t, db.First(&unchanged, 345).Error)
	require.EqualValues(t, 310, unchanged.ResolvedTrackID)

	params.DryRun = false
	report, err := ReplayTrackPlayRecords(params)
	require.NoError(t, err)
	require.Len(t, report.Results, 3)
	for i, want := range []struct {
		trackID int64
		number  int8
	}{{306, 4}, {6596, 8}, {313, 11}} {
		result := report.Results[i]
		require.True(t, result.AfterApplied)
		require.Equal(t, want.trackID, result.ResolvedTrackID)
		require.Equal(t, album.ID, result.AfterAlbumID)
		require.Contains(t, result.Reason, "旧专辑 #162 不存在")
		var stored TrackPlayRecord
		require.NoError(t, db.First(&stored, result.ID).Error)
		require.Equal(t, want.number, stored.TrackNumber)
		require.True(t, stored.Scrobbled)
	}
	require.Contains(t, report.Results[1].Reason, "旧曲目 #310 与专辑 #4821 的有效曲目绑定不符")
	require.Contains(t, report.Results[2].Reason, "旧曲目 #9999 不存在")
	again, err := ReplayTrackPlayRecords(params)
	require.NoError(t, err)
	require.Empty(t, again.Results)
	for id, want := range map[int64]int64{306: 1, 310: 0, 6596: 1, 313: 1} {
		track, err := GetTrackByIDTx(db, id)
		require.NoError(t, err)
		require.EqualValues(t, want, track.PlayCount)
	}
	storedAlbum, err := GetAlbumTx(db, album.ID)
	require.NoError(t, err)
	require.EqualValues(t, 3, storedAlbum.PlayCount)
}

func TestReplayTrackPlayRecordsLeavesUnconfirmedReferencesUnapplied(t *testing.T) {
	db := newTrackResolutionTestDB(t, "replay_unconfirmed_references")
	albums := []Album{
		{ID: 1, Artist: "艺人", Name: "同名专辑", ReleaseDate: "2001-01-01"},
		{ID: 2, Artist: "艺人", Name: "同名专辑", ReleaseDate: "2025-01-01"},
		{ID: 3, Artist: "艺人", Name: "已有专辑"},
	}
	require.NoError(t, db.Create(&albums).Error)
	track := Track{ID: 4, Artist: "艺人", Album: "同名专辑", Track: "重名曲目", TrackNumber: 1, DiscNumber: 1}
	require.NoError(t, db.Create(&track).Error)
	for _, albumID := range []int64{1, 2} {
		require.NoError(
			t, db.Create(&TrackAlbum{AlbumID: albumID, TrackID: track.ID, TrackNumber: 1, DiscNumber: 1}).Error,
		)
	}
	for _, tc := range []struct {
		name, album, title, status, reason string
		wantAlbum                          int64
	}{
		{"版本歧义", "同名专辑", track.Track, TrackPlayRecordResolutionAmbiguous, "找到 2 个匹配的专辑曲目位置", 0},
		{
			"仅确认专辑", "已有专辑", "缺失曲目", TrackPlayRecordResolutionUnresolved,
			"专辑 #3 的曲目表未找到匹配的曲目绑定", 3,
		},
		{"都找不到", "缺失专辑", "缺失曲目", TrackPlayRecordResolutionUnresolved, "资料库中未找到匹配的专辑", 0},
	} {
		t.Run(
			tc.name, func(t *testing.T) {
				r := TrackPlayRecord{
					Artist: "艺人", Album: tc.album, Track: tc.title, AlbumID: 900, ResolvedTrackID: 901, DiscNumber: 1,
					Source: "Apple Music", PlayTime: modelTestNow,
				}
				require.NoError(t, db.Create(&r).Error)
				report, err := ReplayTrackPlayRecords(
					ReplayTrackPlayRecordsParams{
						Ctx: t.Context(), RecordIDs: []int64{r.ID},
					},
				)
				require.NoError(t, err)
				require.Len(t, report.Results, 1)
				result := report.Results[0]
				require.False(t, result.AfterApplied)
				require.Equal(t, tc.status, result.AfterStatus)
				require.Contains(t, result.Reason, tc.reason)
				require.Contains(t, result.Reason, "旧曲目 #901 不存在")
				require.Contains(t, result.Reason, "清空旧曲目引用")
				var stored TrackPlayRecord
				require.NoError(t, db.First(&stored, r.ID).Error)
				require.Equal(t, tc.wantAlbum, stored.AlbumID)
				require.Zero(t, stored.ResolvedTrackID)
			},
		)
	}
}

func TestReplayTrackPlayRecordsMatchesAuthoritativePositionAndDuration(t *testing.T) {
	db := newTrackResolutionTestDB(t, "replay_position_duration")
	album := Album{ID: 4687, Artist: "Chinese Football", Name: "Chinese Football", SyncStatus: 3}
	track := Track{
		ID: 5563, Artist: album.Artist, Album: album.Name, Track: "地球上最后一个EMO男孩",
		TrackNumber: 8, DiscNumber: 1, Duration: 348,
	}
	require.NoError(t, db.Create(&album).Error)
	require.NoError(t, db.Create(&track).Error)
	require.NoError(
		t, db.Create(
			&TrackAlbum{
				AlbumID: album.ID, TrackID: track.ID, TrackNumber: 8, DiscNumber: 1,
			},
		).Error,
	)
	record := TrackPlayRecord{
		Artist: "Chinese Football", Album: "Chinese Football", Track: "The Last Emo Boy on Earth",
		AlbumID: album.ID, TrackNumber: 8, DiscNumber: 1, Duration: 348,
		Source: "Apple Music", PlayTime: modelTestNow,
	}
	require.NoError(t, db.Create(&record).Error)

	params := ReplayTrackPlayRecordsParams{Ctx: t.Context(), RecordIDs: []int64{record.ID}, DryRun: true}
	preview, err := ReplayTrackPlayRecords(params)
	require.NoError(t, err)
	require.Len(t, preview.Results, 1)
	require.Equal(t, track.ID, preview.Results[0].ResolvedTrackID)
	require.True(t, preview.Results[0].AfterApplied)
	require.Contains(t, preview.Results[0].Reason, "已确认专辑与曲目绑定")

	params.DryRun = false
	report, err := ReplayTrackPlayRecords(params)
	require.NoError(t, err)
	require.Len(t, report.Results, 1)
	require.Equal(t, track.ID, report.Results[0].ResolvedTrackID)
	require.True(t, report.Results[0].AfterApplied)
	stored, err := GetTrackPlayRecordByID(t.Context(), record.ID)
	require.NoError(t, err)
	require.Equal(t, track.ID, stored.ResolvedTrackID)
	require.Equal(t, album.ID, stored.AlbumID)
	require.Equal(t, int8(8), stored.TrackNumber)
	updatedTrack, err := GetTrackByIDTx(db, track.ID)
	require.NoError(t, err)
	require.Equal(t, 1, updatedTrack.PlayCount)
}

func TestReplayTrackPlayRecordsDoesNotMergeDifferentAlbumVersionEdition(t *testing.T) {
	db := newTrackResolutionTestDB(t, "replay_distinct_album_version_edition")
	album := Album{ID: 4679, Artist: "Sigur Rós", Name: "( )", NameSubtitle: "2022 Remaster", SyncStatus: 3}
	track := Track{
		ID: 5461, Artist: album.Artist, Album: album.Name, AlbumSubtitle: album.NameSubtitle,
		Track: "Untitled #1", TrackNumber: 1, DiscNumber: 1, Duration: 395,
	}
	require.NoError(t, db.Create(&album).Error)
	require.NoError(t, db.Create(&track).Error)
	require.NoError(
		t, db.Create(
			&TrackAlbum{
				AlbumID: album.ID, TrackID: track.ID, TrackNumber: 1, DiscNumber: 1,
			},
		).Error,
	)
	// Apple Music 中 "( ) [Deluxe] [2022 Remaster]" 与 "( ) [2022 Remaster]" 是两张不同专辑。
	record := TrackPlayRecord{
		Artist: "Sigur Rós", AlbumArtist: "Sigur Rós", Album: "( ) [Deluxe]", AlbumSubtitle: "2022 Remaster",
		Track: "Untitled #1 (2022 Remaster)", AlbumID: album.ID, TrackNumber: 1, DiscNumber: 1, Duration: 395,
		Source: "Apple Music", PlayTime: modelTestNow,
	}
	require.NoError(t, db.Create(&record).Error)

	params := ReplayTrackPlayRecordsParams{Ctx: t.Context(), RecordIDs: []int64{record.ID}, DryRun: true}
	preview, err := ReplayTrackPlayRecords(params)
	require.NoError(t, err)
	require.Len(t, preview.Results, 1)
	require.Zero(t, preview.Results[0].AfterAlbumID)
	require.Zero(t, preview.Results[0].ResolvedTrackID)
	require.False(t, preview.Results[0].AfterApplied)
	require.Contains(t, preview.Results[0].Reason, "旧专辑 #4679 与流水的专辑身份不符")
	require.Contains(t, preview.Results[0].Reason, "资料库中未找到匹配的专辑")

	params.DryRun = false
	report, err := ReplayTrackPlayRecords(params)
	require.NoError(t, err)
	require.Len(t, report.Results, 1)
	require.Zero(t, report.Results[0].AfterAlbumID)
	require.Zero(t, report.Results[0].ResolvedTrackID)
	require.False(t, report.Results[0].AfterApplied)
	stored, err := GetTrackPlayRecordByID(t.Context(), record.ID)
	require.NoError(t, err)
	require.Zero(t, stored.AlbumID)
	require.Zero(t, stored.ResolvedTrackID)
	require.False(t, stored.LibraryApplied)
	updatedTrack, err := GetTrackByIDTx(db, track.ID)
	require.NoError(t, err)
	require.Equal(t, 0, updatedTrack.PlayCount)
}

func TestReplayTrackPlayRecordsDisambiguatesMultiDiscByDiscAndTrackNumber(t *testing.T) {
	db := newTrackResolutionTestDB(t, "replay_multidisc_disambiguate")
	album := Album{ID: 1037, Artist: "李志", Name: "Best Selection Songs 2004~2018 (Volume.2)", SyncStatus: 3}
	disc1Track := Track{
		ID: 1694, Artist: album.Artist, Album: album.Name, Track: "被禁忌的游戏",
		DiscNumber: 1, TrackNumber: 1, Duration: 376,
	}
	disc2Track := Track{
		ID: 1873, Artist: album.Artist, Album: album.Name, Track: "被禁忌的游戏",
		DiscNumber: 2, TrackNumber: 1, Duration: 334,
	}
	require.NoError(t, db.Create(&album).Error)
	require.NoError(t, db.Create(&[]Track{disc1Track, disc2Track}).Error)
	require.NoError(
		t, db.Create(
			&[]TrackAlbum{
				{AlbumID: album.ID, TrackID: disc1Track.ID, DiscNumber: 1, TrackNumber: 1},
				{AlbumID: album.ID, TrackID: disc2Track.ID, DiscNumber: 2, TrackNumber: 1},
			},
		).Error,
	)

	record := TrackPlayRecord{
		ID: 2206, Artist: album.Artist, Album: album.Name, Track: "被禁忌的游戏",
		AlbumID: album.ID, DiscNumber: 1, TrackNumber: 1, Duration: 376,
		ResolutionStatus: TrackPlayRecordResolutionAmbiguous, Source: "Audirvana", PlayTime: modelTestNow,
	}
	require.NoError(t, db.Create(&record).Error)

	params := ReplayTrackPlayRecordsParams{Ctx: t.Context(), RecordIDs: []int64{record.ID}, DryRun: true}
	preview, err := ReplayTrackPlayRecords(params)
	require.NoError(t, err)
	require.Len(t, preview.Results, 1)
	require.True(t, preview.Results[0].AfterApplied)
	require.Equal(t, disc1Track.ID, preview.Results[0].ResolvedTrackID)
	require.Equal(t, album.ID, preview.Results[0].AfterAlbumID)

	params.DryRun = false
	report, err := ReplayTrackPlayRecords(params)
	require.NoError(t, err)
	require.Len(t, report.Results, 1)
	require.True(t, report.Results[0].AfterApplied)
	require.Equal(t, disc1Track.ID, report.Results[0].ResolvedTrackID)
	stored, err := GetTrackPlayRecordByID(t.Context(), record.ID)
	require.NoError(t, err)
	require.Equal(t, disc1Track.ID, stored.ResolvedTrackID)
	require.Equal(t, TrackPlayRecordResolutionResolved, stored.ResolutionStatus)
	require.True(t, stored.LibraryApplied)
	updated1, err := GetTrackByIDTx(db, disc1Track.ID)
	require.NoError(t, err)
	require.Equal(t, 1, updated1.PlayCount)
	updated2, err := GetTrackByIDTx(db, disc2Track.ID)
	require.NoError(t, err)
	require.Equal(t, 0, updated2.PlayCount)
}
