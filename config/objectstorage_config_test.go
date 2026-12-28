package config

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestObjectStorageConfigNormalizedBuckets(t *testing.T) {
	cfg := ObjectStorageConfig{
		Buckets: []string{
			" album ",
			"/artist/",
			"album",
			"",
			"   ",
			"podcast/",
		},
	}

	require.Equal(t, []string{"album", "artist", "podcast"}, cfg.NormalizedBuckets())

	emptyCfg := ObjectStorageConfig{}
	require.Nil(t, emptyCfg.NormalizedBuckets())

	blankCfg := ObjectStorageConfig{Buckets: []string{"", " / "}}
	require.Nil(t, blankCfg.NormalizedBuckets())
}
