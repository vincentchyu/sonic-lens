package admin

import (
	"testing"

	"github.com/stretchr/testify/require"
	"go.uploadedlobster.com/musicbrainzws2"
)

func TestSummarizeMBMediaAndExtractLabels(t *testing.T) {
	t.Run("3xDigital Media 11+11+12", func(t *testing.T) {
		fmtSum, trackSum, discs, total := summarizeMBMedia(musicbrainzws2.MediaList{
			{Format: "Digital Media", TrackCount: 11},
			{Format: "Digital Media", TrackCount: 11},
			{Format: "Digital Media", TrackCount: 12},
		})
		require.Equal(t, "3×Digital Media", fmtSum)
		require.Equal(t, "11 + 11 + 12", trackSum)
		require.Equal(t, 3, discs)
		require.Equal(t, 34, total)
	})

	t.Run("单碟 Digital Media 34", func(t *testing.T) {
		fmtSum, trackSum, discs, total := summarizeMBMedia(musicbrainzws2.MediaList{
			{Format: "Digital Media", TrackCount: 34},
		})
		require.Equal(t, "Digital Media", fmtSum)
		require.Equal(t, "34", trackSum)
		require.Equal(t, 1, discs)
		require.Equal(t, 34, total)
	})

	t.Run("混合介质 2xCD + DVD", func(t *testing.T) {
		fmtSum, trackSum, discs, total := summarizeMBMedia(musicbrainzws2.MediaList{
			{Format: "CD", TrackCount: 10},
			{Format: "CD", TrackCount: 11},
			{Format: "DVD", TrackCount: 5},
		})
		require.Equal(t, "2×CD + DVD", fmtSum)
		require.Equal(t, "10 + 11 + 5", trackSum)
		require.Equal(t, 3, discs)
		require.Equal(t, 26, total)
	})

	t.Run("厂牌去重", func(t *testing.T) {
		labels := extractMBLabels([]musicbrainzws2.LabelInfo{
			{Label: musicbrainzws2.Label{Name: "Beat Records"}},
			{Label: musicbrainzws2.Label{Name: "XL Recordings"}},
			{Label: musicbrainzws2.Label{Name: "Beat Records"}},
		})
		require.Equal(t, []string{"Beat Records", "XL Recordings"}, labels)
	})
}
