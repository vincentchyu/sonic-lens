package objectstorage

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/vincentchyu/sonic-lens/config"
)

func TestBuildPublicURL(t *testing.T) {
	orig := config.ConfigObj.ObjectStorage
	t.Cleanup(func() { config.ConfigObj.ObjectStorage = orig })

	t.Run("相对路径在配置CDN域名时拼接绝对URL", func(t *testing.T) {
		config.ConfigObj.ObjectStorage = config.ObjectStorageConfig{
			CDNURL:   "https://cdn.example.com/album",
			Endpoint: "http://127.0.0.1:9000",
		}
		require.Equal(t, "https://cdn.example.com/album/v1/originals/abc", BuildPublicURL("/album/v1/originals/abc"))
		require.Equal(t, "https://cdn.example.com/album/v1/originals/abc", BuildPublicURL("album/v1/originals/abc"))
	})

	t.Run("历史回环URL在配置非回环CDN时替换origin", func(t *testing.T) {
		config.ConfigObj.ObjectStorage = config.ObjectStorageConfig{
			CDNURL: "https://cdn.example.com",
		}
		require.Equal(t, "https://cdn.example.com/album/v1/originals/abc?v=1", BuildPublicURL("http://127.0.0.1:9000/album/v1/originals/abc?v=1"))
		require.Equal(t, "https://cdn.example.com/artist/v1/originals/def", BuildPublicURL("http://localhost:9000/artist/v1/originals/def"))
		require.Equal(t, "https://cdn.example.com/artist/v1/originals/def", BuildPublicURL("http://[::1]:9000/artist/v1/originals/def"))
	})

	t.Run("本机回环配置下保留回环URL及端口不误剥离", func(t *testing.T) {
		config.ConfigObj.ObjectStorage = config.ObjectStorageConfig{
			Endpoint: "http://127.0.0.1:9000",
		}
		require.Equal(t, "http://127.0.0.1:9000/album/v1/originals/abc", BuildPublicURL("http://127.0.0.1:9000/album/v1/originals/abc"))
		require.Equal(t, "http://127.0.0.1:9000/album/v1/originals/abc", BuildPublicURL("/album/v1/originals/abc"))
	})

	t.Run("外部绝对URL、静态种子路径、data、blob与空值原样返回", func(t *testing.T) {
		config.ConfigObj.ObjectStorage = config.ObjectStorageConfig{
			CDNURL: "https://cdn.example.com",
		}
		require.Equal(t, "https://lastfm.freetls.fastly.net/i/u/300x300/x.jpg", BuildPublicURL("https://lastfm.freetls.fastly.net/i/u/300x300/x.jpg"))
		require.Equal(t, "/static/seed/covers/album_4645.jpg", BuildPublicURL("/static/seed/covers/album_4645.jpg"))
		require.Equal(t, "/static/seed/avatars/artist_1.jpg", BuildPublicURL("/static/seed/avatars/artist_1.jpg"))
		require.Equal(t, "data:image/png;base64,abc", BuildPublicURL("data:image/png;base64,abc"))
		require.Equal(t, "blob:https://example.com/123", BuildPublicURL("blob:https://example.com/123"))
		require.Equal(t, "", BuildPublicURL("   "))
	})

	t.Run("未配置公开origin时保留相对路径", func(t *testing.T) {
		config.ConfigObj.ObjectStorage = config.ObjectStorageConfig{}
		require.Equal(t, "/album/v1/originals/abc", BuildPublicURL("/album/v1/originals/abc"))
	})
}

func TestBuildPublicURLWithBase(t *testing.T) {
	require.Equal(t, "https://cdn.example.com/album/v1/originals/abc", BuildPublicURLWithBase("/album/v1/originals/abc", "https://cdn.example.com/"))
	require.Equal(t, "https://cdn.example.com/artist/v1/originals/def", BuildPublicURLWithBase("http://127.0.0.1:9000/artist/v1/originals/def", "https://cdn.example.com"))
	require.Equal(t, "http://127.0.0.1:9000/album/v1/originals/abc", BuildPublicURLWithBase("http://127.0.0.1:9000/album/v1/originals/abc", "http://127.0.0.1:9000"))
	require.Equal(t, "/album/v1/originals/abc", BuildPublicURLWithBase("/album/v1/originals/abc", ""))
}

func TestParseBucketAndKeyMultiBucket(t *testing.T) {
	p := &S3Provider{
		cfg: config.ObjectStorageConfig{
			Buckets:        []string{"album", "artist", "podcast"},
			BasePrefix:     "v1",
			OriginalPrefix: "originals/",
		},
		buckets: map[string]struct{}{
			"album":   {},
			"artist":  {},
			"podcast": {},
		},
	}

	bucket, key, err := p.parseBucketAndKey("album/v1/originals/abc123")
	require.NoError(t, err)
	require.Equal(t, "album", bucket)
	require.Equal(t, "v1/originals/abc123", key)

	bucket, key, err = p.parseBucketAndKey("artist/v1/originals/def456")
	require.NoError(t, err)
	require.Equal(t, "artist", bucket)
	require.Equal(t, "v1/originals/def456", key)

	bucket, key, err = p.parseBucketAndKey("podcast/ep/001.jpg")
	require.NoError(t, err)
	require.Equal(t, "podcast", bucket)
	require.Equal(t, "ep/001.jpg", key)

	// 缺少 bucket 前缀应报错。
	_, _, err = p.parseBucketAndKey("v1/originals/abc123")
	require.Error(t, err)

	// 未在配置中声明的 bucket 应报错。
	_, _, err = p.parseBucketAndKey("video/ep/001.mp4")
	require.Error(t, err)

	// BuildOriginalObjectKey 统一生成 <bucket>/<basePrefix>/<originalPrefix>/<sha1>。
	albumKey := p.BuildOriginalObjectKey("album", "Radiohead|In Rainbows")
	require.True(t, len(albumKey) > len("album/v1/originals/"))
	require.Equal(t, "album/v1/originals/", albumKey[:len("album/v1/originals/")])

	artistKey := p.BuildOriginalObjectKey("artist", "Radiohead")
	require.Equal(t, "artist/v1/originals/", artistKey[:len("artist/v1/originals/")])

	require.Equal(t, "", p.BuildOriginalObjectKey("   ", "seed"))
}

func TestBuildObjectCDNURLMultiBucket(t *testing.T) {
	// 无 CDNURL 或纯域名 CDNURL：直接返回 /<bucket>/<key>。
	cfgNoPath := config.ObjectStorageConfig{Buckets: []string{"album", "artist"}}
	require.Equal(t, "/album/v1/originals/abc", BuildObjectCDNURL(cfgNoPath, "album/v1/originals/abc"))
	require.Equal(t, "/artist/v1/originals/def", BuildObjectCDNURL(cfgNoPath, "artist/v1/originals/def"))

	cfgOriginOnly := config.ObjectStorageConfig{Buckets: []string{"album", "artist"}, CDNURL: "https://cdn.example.com"}
	require.Equal(t, "/artist/v1/originals/def", BuildObjectCDNURL(cfgOriginOnly, "artist/v1/originals/def"))

	// 带自定义路径前缀的 CDNURL：返回 /media/<bucket>/<key>，不同 bucket 互不撞车。
	cfgMediaPath := config.ObjectStorageConfig{Buckets: []string{"album", "artist"}, CDNURL: "https://cdn.example.com/media"}
	require.Equal(t, "/media/album/v1/originals/abc", BuildObjectCDNURL(cfgMediaPath, "album/v1/originals/abc"))
	require.Equal(t, "/media/artist/v1/originals/def", BuildObjectCDNURL(cfgMediaPath, "artist/v1/originals/def"))

	// 兼容历史单 bucket 风格 CDNURL（/album）：不重复拼成 /album/album/...。
	cfgLegacyAlbum := config.ObjectStorageConfig{Buckets: []string{"album", "artist"}, CDNURL: "/album"}
	require.Equal(t, "/album/v1/originals/abc", BuildObjectCDNURL(cfgLegacyAlbum, "album/v1/originals/abc"))
	require.Equal(t, "/album/artist/v1/originals/def", BuildObjectCDNURL(cfgLegacyAlbum, "artist/v1/originals/def"))

	// 非法 key 返回空。
	require.Equal(t, "", BuildObjectCDNURL(cfgNoPath, "onlykey"))
}
