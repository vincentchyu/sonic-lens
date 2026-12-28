package artistprofile

import (
	"slices"
	"testing"
)

func TestSortArtistCandidates(t *testing.T) {
	candidates := []TopArtistCandidate{
		{ArtistName: "已建档有头像-高播", HasProfile: true, HasAvatar: true, PlayCount: 500, TrackCount: 30},
		{ArtistName: "已建档无头像-高播", HasProfile: true, HasAvatar: false, PlayCount: 300, TrackCount: 20},
		{ArtistName: "未建档无头像-低播", HasProfile: false, HasAvatar: false, PlayCount: 10, TrackCount: 2},
		{ArtistName: "未建档无头像-高播", HasProfile: false, HasAvatar: false, PlayCount: 100, TrackCount: 8},
		{ArtistName: "已建档无头像-同播多曲", HasProfile: true, HasAvatar: false, PlayCount: 300, TrackCount: 25},
		{ArtistName: "已建档有头像-低播", HasProfile: true, HasAvatar: true, PlayCount: 50, TrackCount: 5},
		{ArtistName: "未建档无头像-同播同曲-B", HasProfile: false, HasAvatar: false, PlayCount: 100, TrackCount: 8},
	}

	sortArtistCandidates(candidates)

	got := make([]string, 0, len(candidates))
	for _, c := range candidates {
		got = append(got, c.ArtistName)
	}
	want := []string{
		"未建档无头像-同播同曲-B",
		"未建档无头像-高播",
		"未建档无头像-低播",
		"已建档无头像-同播多曲",
		"已建档无头像-高播",
		"已建档有头像-高播",
		"已建档有头像-低播",
	}

	if !slices.Equal(got, want) {
		t.Fatalf("排序结果不符合预期:\n got: %v\nwant: %v", got, want)
	}
}
