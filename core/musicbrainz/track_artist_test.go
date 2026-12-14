package musicbrainz

import (
	"testing"

	"github.com/stretchr/testify/require"
	"go.uploadedlobster.com/musicbrainzws2"
)

func TestTrackPrimaryArtist(t *testing.T) {
	t.Run("single artist", func(t *testing.T) {
		track := musicbrainzws2.Track{
			ArtistCredit: musicbrainzws2.ArtistCredit{
				{Name: "Low Roar"},
			},
		}
		require.Equal(t, "Low Roar", TrackPrimaryArtist(track))
	})

	t.Run("strips feat collaborator already moved to title", func(t *testing.T) {
		track := musicbrainzws2.Track{
			ArtistCredit: musicbrainzws2.ArtistCredit{
				{Name: "Silent Poets", JoinPhrase: " feat. "},
				{Name: "Okay Kaya"},
			},
		}
		require.Equal(t, "Silent Poets", TrackPrimaryArtist(track))
	})

	t.Run("joins multiple primary artists before feat", func(t *testing.T) {
		track := musicbrainzws2.Track{
			ArtistCredit: musicbrainzws2.ArtistCredit{
				{Name: "Artist A", JoinPhrase: " & "},
				{Name: "Artist B", JoinPhrase: " feat. "},
				{Name: "Guest C"},
			},
		}
		require.Equal(t, "Artist A & Artist B", TrackPrimaryArtist(track))
	})

	t.Run("falls back to recording artist credit", func(t *testing.T) {
		track := musicbrainzws2.Track{
			Recording: musicbrainzws2.Recording{
				ArtistCredit: musicbrainzws2.ArtistCredit{
					{Name: "Apocalyptica"},
				},
			},
		}
		require.Equal(t, "Apocalyptica", TrackPrimaryArtist(track))
	})
}
