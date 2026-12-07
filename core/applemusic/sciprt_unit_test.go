package applemusic

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/vincentchyu/sonic-lens/common"
)

func TestTrackInfoToTrackMetadata(t *testing.T) {
	relDate := time.Date(1973, 3, 1, 0, 0, 0, 0, time.UTC)
	info := &TrackInfo{
		TrackBase: TrackBase{
			Title:            "Time",
			Album:            "The Dark Side of the Moon",
			Artist:           "Pink Floyd",
			AlbumArtist:      "Pink Floyd",
			TrackNumber:      4,
			DiscNumber:       1,
			Duration:         425,
			Genre:            "Progressive Rock",
			Composer:         "David Gilmour, Nick Mason, Roger Waters, Richard Wright",
			ReleaseDate:      relDate,
			BundleIdentifier: "com.apple.Music",
			UniqueIdentifier: 987654321,
		},
	}

	metadata := info.ToTrackMetadata()
	assert.Equal(t, "Pink Floyd", metadata.AlbumArtist)
	assert.Equal(t, int8(4), metadata.TrackNumber)
	assert.Equal(t, int64(425), metadata.Duration)
	assert.Equal(t, "Progressive Rock", metadata.Genre)
	assert.Equal(t, "David Gilmour, Nick Mason, Roger Waters, Richard Wright", metadata.Composer)
	assert.Equal(t, "1973-03-01", metadata.ReleaseDate)
	assert.Equal(t, "Apple Music", metadata.Source)
	assert.Equal(t, "com.apple.Music", metadata.BundleID)
	assert.Equal(t, "987654321", metadata.UniqueID)
}

func TestTrackInfoFields(t *testing.T) {
	relDate := time.Date(2000, 10, 2, 0, 0, 0, 0, time.UTC)

	info := &TrackInfo{
		TrackBase: TrackBase{
			Title:            "Everything in Its Right Place",
			Album:            "Kid A",
			Artist:           "Radiohead",
			AlbumArtist:      "Radiohead",
			TrackNumber:      1,
			DiscNumber:       1,
			Duration:         251,
			Position:         12.5,
			SampleRate:       44100,
			Genre:            "Electronic / Experimental",
			Composer:         "Thom Yorke",
			ReleaseDate:      relDate,
			BundleIdentifier: "com.apple.Music",
			UniqueIdentifier: 123456,
		},
	}

	assert.Equal(t, "Everything in Its Right Place", info.Title)
	assert.Equal(t, "Kid A", info.Album)
	assert.Equal(t, "Radiohead", info.Artist)
	assert.Equal(t, "Radiohead", info.AlbumArtist)
	assert.Equal(t, 1, info.TrackNumber)
	assert.Equal(t, 1, info.DiscNumber)
	assert.Equal(t, int64(251), info.Duration)
	assert.Equal(t, 12.5, info.Position)
	assert.Equal(t, 44100, info.SampleRate)
	assert.Equal(t, "Electronic / Experimental", info.Genre)
	assert.Equal(t, "Thom Yorke", info.Composer)
	assert.Equal(t, "com.apple.Music", info.BundleIdentifier)
	assert.Equal(t, int64(123456), info.UniqueIdentifier)
}

func TestAppleMusicIsRunning(t *testing.T) {
	orig := runAppleScriptFn
	defer func() { runAppleScriptFn = orig }()

	t.Run("运行中返回true", func(t *testing.T) {
		runAppleScriptFn = func(ctx context.Context, command string) (string, error) {
			assert.Contains(t, command, `application "Music" is running`)
			return "true", nil
		}
		assert.True(t, IsRunning(t.Context()))
	})

	t.Run("未运行返回false", func(t *testing.T) {
		runAppleScriptFn = func(ctx context.Context, command string) (string, error) {
			return "false", nil
		}
		assert.False(t, IsRunning(t.Context()))
	})

	t.Run("执行出错返回false", func(t *testing.T) {
		runAppleScriptFn = func(ctx context.Context, command string) (string, error) {
			return "", errors.New("osascript timeout")
		}
		assert.False(t, IsRunning(t.Context()))
	})
}

func TestAppleMusicGetState(t *testing.T) {
	orig := runAppleScriptFn
	defer func() { runAppleScriptFn = orig }()

	t.Run("playing映射为PlayerStatePlaying", func(t *testing.T) {
		runAppleScriptFn = func(ctx context.Context, command string) (string, error) {
			return "playing", nil
		}
		state, err := GetState(t.Context())
		require.NoError(t, err)
		assert.Equal(t, common.PlayerState(common.PlayerStatePlaying), state)
	})

	t.Run("paused映射为PlayerStatePaused", func(t *testing.T) {
		runAppleScriptFn = func(ctx context.Context, command string) (string, error) {
			return "paused", nil
		}
		state, err := GetState(t.Context())
		require.NoError(t, err)
		assert.Equal(t, common.PlayerState(common.PlayerStatePaused), state)
	})

	t.Run("stopped原样透传", func(t *testing.T) {
		runAppleScriptFn = func(ctx context.Context, command string) (string, error) {
			return "stopped", nil
		}
		state, err := GetState(t.Context())
		require.NoError(t, err)
		assert.Equal(t, common.PlayerState("stopped"), state)
	})

	t.Run("执行失败返回错误", func(t *testing.T) {
		runAppleScriptFn = func(ctx context.Context, command string) (string, error) {
			return "", errors.New("exec error")
		}
		state, err := GetState(t.Context())
		require.Error(t, err)
		assert.Empty(t, state)
	})
}

func TestAppleMusicGetNowPlayingTrackInfoV2(t *testing.T) {
	orig := runAppleScriptFn
	defer func() { runAppleScriptFn = orig }()

	t.Run("正常返回JSON且仅触发单次osascript", func(t *testing.T) {
		calls := 0
		runAppleScriptFn = func(ctx context.Context, command string) (string, error) {
			calls++
			return `{
				"name":"十万毫升泪水",
				"album":"天使与魔鬼的对话",
				"artist":"蔡健雅",
				"albumArtist":"蔡健雅",
				"duration":"267.5",
				"playerPosition":"53.2",
				"databaseID":"90123",
				"composer":"蔡健雅",
				"discCount":"1",
				"discNumber":"1",
				"genre":"國語流行",
				"kind":"Apple Music AAC 音频文件",
				"favorited":"true",
				"releaseDate":"2013-09-24T00:00:00",
				"sampleRate":"44100",
				"trackCount":"10",
				"trackNumber":"5",
				"year":"2013"
			}`, nil
		}

		info := GetNowPlayingTrackInfoV2(t.Context())
		require.NotNil(t, info)
		assert.Equal(t, 1, calls)
		assert.True(t, info.IsMusicApp)
		assert.Equal(t, "十万毫升泪水", info.Title)
		assert.Equal(t, "天使与魔鬼的对话", info.Album)
		assert.Equal(t, "蔡健雅", info.Artist)
		assert.Equal(t, "蔡健雅", info.AlbumArtist)
		assert.Equal(t, int64(267), info.Duration)
		assert.InDelta(t, 53.2, info.Position, 0.001)
		assert.Equal(t, 90123, info.DatabaseID)
		assert.Equal(t, 1, info.DiscNumber)
		assert.Equal(t, 5, info.TrackNumber)
		assert.Equal(t, "国语流行", info.Genre)
		assert.Equal(t, "Apple Music AAC 音频文件", info.Kind)
		assert.Equal(t, 44100, info.SampleRate)
		assert.True(t, info.Favorited)
		assert.Equal(t, time.Date(2013, 9, 24, 0, 0, 0, 0, time.UTC), info.ReleaseDate)
	})

	t.Run("非播放态返回空字符串时返回nil", func(t *testing.T) {
		runAppleScriptFn = func(ctx context.Context, command string) (string, error) {
			return "", nil
		}
		assert.Nil(t, GetNowPlayingTrackInfoV2(t.Context()))
	})

	t.Run("脚本内部错误JSON返回nil", func(t *testing.T) {
		runAppleScriptFn = func(ctx context.Context, command string) (string, error) {
			return `{"error":"Music got an error: Connection is invalid."}`, nil
		}
		assert.Nil(t, GetNowPlayingTrackInfoV2(t.Context()))
	})

	t.Run("底层执行错误返回nil", func(t *testing.T) {
		runAppleScriptFn = func(ctx context.Context, command string) (string, error) {
			return "", errors.New("context deadline exceeded")
		}
		assert.Nil(t, GetNowPlayingTrackInfoV2(t.Context()))
	})
}

func TestAppleMusicPlaybackControl(t *testing.T) {
	orig := runAppleScriptFn
	defer func() { runAppleScriptFn = orig }()

	t.Run("Play下发play指令", func(t *testing.T) {
		runAppleScriptFn = func(ctx context.Context, command string) (string, error) {
			assert.Equal(t, `tell application "Music" to play`, command)
			return "", nil
		}
		require.NoError(t, Play(t.Context()))
	})

	t.Run("Pause下发pause指令", func(t *testing.T) {
		runAppleScriptFn = func(ctx context.Context, command string) (string, error) {
			assert.Equal(t, `tell application "Music" to pause`, command)
			return "", nil
		}
		require.NoError(t, Pause(t.Context()))
	})

	t.Run("PlayPause下发playpause指令并透传错误", func(t *testing.T) {
		runAppleScriptFn = func(ctx context.Context, command string) (string, error) {
			assert.Equal(t, `tell application "Music" to playpause`, command)
			return "", errors.New("script failed")
		}
		err := PlayPause(t.Context())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "script failed")
	})
}
