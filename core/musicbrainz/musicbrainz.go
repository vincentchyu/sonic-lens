package musicbrainz

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
	"go.uploadedlobster.com/mbtypes"
	"go.uploadedlobster.com/musicbrainzws2"

	"github.com/vincentchyu/sonic-lens/core/telemetry"
)

var musicbrainzClient *musicbrainzws2.Client
var one sync.Once

const tracerName = "sonic-lens/core/musicbrainz"

func InitClient() {
	one.Do(
		func() {
			musicbrainzClient = musicbrainzws2.NewClient(
				musicbrainzws2.AppInfo{
					Name:    "sonic-lens",
					Version: "1.0",
					URL:     "https://blog-vincent.chyu.org/web/sonic-lens/",
				},
			)
		},
	)
}

func GetClient() *musicbrainzws2.Client {
	return musicbrainzClient
}

// SearchReleases 包装 MusicBrainz Release 搜索，接入 24 小时读穿缓存与标准客户端 span。
func SearchReleases(
	ctx context.Context, filter musicbrainzws2.SearchFilter, paginator musicbrainzws2.Paginator,
) (musicbrainzws2.SearchReleasesResult, error) {
	spanCtx, span := telemetry.StartSpanForTracerName(
		ctx,
		tracerName,
		"musicbrainz.search_releases",
		trace.WithSpanKind(trace.SpanKindClient),
	)
	span.SetAttributes(
		attribute.String("external.system", "musicbrainz"),
		attribute.String("musicbrainz.operation", "search_releases"),
		attribute.Int("page.limit", paginator.Limit),
		attribute.Int("page.offset", paginator.Offset),
	)
	defer span.End()

	key := buildSearchKey("releases", filter, paginator)
	result, cacheHit, err := cachedFetch(
		spanCtx, key, CacheTTLSearch, func(loadCtx context.Context) (musicbrainzws2.SearchReleasesResult, error) {
			client := GetClient()
			if client == nil {
				return musicbrainzws2.SearchReleasesResult{}, fmt.Errorf("musicbrainz client is not initialized")
			}
			return client.SearchReleases(loadCtx, filter, paginator)
		},
	)
	span.SetAttributes(attribute.Bool("musicbrainz.cache_hit", cacheHit))
	if err != nil {
		if !errors.Is(err, ErrCacheMiss) {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
		}
		return musicbrainzws2.SearchReleasesResult{}, err
	}

	span.SetAttributes(attribute.Int("musicbrainz.result_count", len(result.Releases)))
	return result, nil
}

// LookupRelease 包装 MusicBrainz Release 详情查询，接入 7 天读穿缓存、singleflight 与标准客户端 span。
func LookupRelease(
	ctx context.Context, id mbtypes.MBID, filter musicbrainzws2.IncludesFilter,
) (musicbrainzws2.Release, error) {
	spanCtx, span := telemetry.StartSpanForTracerName(
		ctx,
		tracerName,
		"musicbrainz.lookup_release",
		trace.WithSpanKind(trace.SpanKindClient),
	)
	span.SetAttributes(
		attribute.String("external.system", "musicbrainz"),
		attribute.String("musicbrainz.operation", "lookup_release"),
		attribute.String("musicbrainz.release_mbid", string(id)),
		attribute.Int("musicbrainz.includes_count", len(filter.Includes)),
	)
	defer span.End()

	key := buildReleaseLookupKey(id, filter)
	result, cacheHit, err := cachedFetch(
		spanCtx, key, CacheTTLEntity, func(loadCtx context.Context) (musicbrainzws2.Release, error) {
			client := GetClient()
			if client == nil {
				return musicbrainzws2.Release{}, fmt.Errorf("musicbrainz client is not initialized")
			}
			return client.LookupRelease(loadCtx, id, filter)
		},
	)
	span.SetAttributes(attribute.Bool("musicbrainz.cache_hit", cacheHit))
	if err != nil {
		if !errors.Is(err, ErrCacheMiss) {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
		}
		return musicbrainzws2.Release{}, err
	}

	return result, nil
}

// SearchArtists 包装 MusicBrainz Artist 搜索，接入 24 小时读穿缓存与标准客户端 span。
func SearchArtists(
	ctx context.Context, filter musicbrainzws2.SearchFilter, paginator musicbrainzws2.Paginator,
) (musicbrainzws2.SearchArtistsResult, error) {
	spanCtx, span := telemetry.StartSpanForTracerName(
		ctx,
		tracerName,
		"musicbrainz.search_artists",
		trace.WithSpanKind(trace.SpanKindClient),
	)
	span.SetAttributes(
		attribute.String("external.system", "musicbrainz"),
		attribute.String("musicbrainz.operation", "search_artists"),
		attribute.Int("page.limit", paginator.Limit),
		attribute.Int("page.offset", paginator.Offset),
	)
	defer span.End()

	key := buildSearchKey("artists", filter, paginator)
	result, cacheHit, err := cachedFetch(
		spanCtx, key, CacheTTLSearch, func(loadCtx context.Context) (musicbrainzws2.SearchArtistsResult, error) {
			client := GetClient()
			if client == nil {
				return musicbrainzws2.SearchArtistsResult{}, fmt.Errorf("musicbrainz client is not initialized")
			}
			return client.SearchArtists(loadCtx, filter, paginator)
		},
	)
	span.SetAttributes(attribute.Bool("musicbrainz.cache_hit", cacheHit))
	if err != nil {
		if !errors.Is(err, ErrCacheMiss) {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
		}
		return musicbrainzws2.SearchArtistsResult{}, err
	}

	span.SetAttributes(attribute.Int("musicbrainz.result_count", len(result.Artists)))
	return result, nil
}

// LookupArtistWithAliases 查询指定 MBID 的艺术家详情及多语言 aliases，接入 7 天读穿缓存与标准客户端 span。
func LookupArtistWithAliases(
	ctx context.Context, id mbtypes.MBID,
) (musicbrainzws2.Artist, error) {
	spanCtx, span := telemetry.StartSpanForTracerName(
		ctx,
		tracerName,
		"musicbrainz.lookup_artist_aliases",
		trace.WithSpanKind(trace.SpanKindClient),
	)
	span.SetAttributes(
		attribute.String("external.system", "musicbrainz"),
		attribute.String("musicbrainz.operation", "lookup_artist_aliases"),
		attribute.String("musicbrainz.artist_mbid", string(id)),
	)
	defer span.End()

	key := buildArtistAliasesKey(id)
	result, cacheHit, err := cachedFetch(
		spanCtx, key, CacheTTLEntity, func(loadCtx context.Context) (musicbrainzws2.Artist, error) {
			client := GetClient()
			if client == nil {
				return musicbrainzws2.Artist{}, fmt.Errorf("musicbrainz client is not initialized")
			}
			return client.LookupArtist(
				loadCtx, id, musicbrainzws2.IncludesFilter{
					Includes: []string{"aliases"},
				},
			)
		},
	)
	span.SetAttributes(attribute.Bool("musicbrainz.cache_hit", cacheHit))
	if err != nil {
		if !errors.Is(err, ErrCacheMiss) {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
		}
		return musicbrainzws2.Artist{}, err
	}

	span.SetAttributes(attribute.Int("musicbrainz.alias_count", len(result.Aliases)))
	return result, nil
}

// LookupArtistWithURLRels 查询指定 MBID 的艺术家详情及其外部 URL 关系（含 Wikidata / Wikipedia），接入 7 天读穿缓存与标准客户端 span。
func LookupArtistWithURLRels(
	ctx context.Context, id mbtypes.MBID,
) (musicbrainzws2.Artist, error) {
	spanCtx, span := telemetry.StartSpanForTracerName(
		ctx,
		tracerName,
		"musicbrainz.lookup_artist_url_rels",
		trace.WithSpanKind(trace.SpanKindClient),
	)
	span.SetAttributes(
		attribute.String("external.system", "musicbrainz"),
		attribute.String("musicbrainz.operation", "lookup_artist_url_rels"),
		attribute.String("musicbrainz.artist_mbid", string(id)),
	)
	defer span.End()

	key := buildArtistURLRelsKey(id)
	result, cacheHit, err := cachedFetch(
		spanCtx, key, CacheTTLEntity, func(loadCtx context.Context) (musicbrainzws2.Artist, error) {
			client := GetClient()
			if client == nil {
				return musicbrainzws2.Artist{}, fmt.Errorf("musicbrainz client is not initialized")
			}
			return client.LookupArtist(
				loadCtx, id, musicbrainzws2.IncludesFilter{
					Includes: []string{"url-rels"},
				},
			)
		},
	)
	span.SetAttributes(attribute.Bool("musicbrainz.cache_hit", cacheHit))
	if err != nil {
		if !errors.Is(err, ErrCacheMiss) {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
		}
		return musicbrainzws2.Artist{}, err
	}

	span.SetAttributes(attribute.Int("musicbrainz.relation_count", len(result.Relations)))
	return result, nil
}

// SearchReleaseGroups 包装 MusicBrainz Release Group 搜索，接入 24 小时读穿缓存与标准客户端 span。
func SearchReleaseGroups(
	ctx context.Context, filter musicbrainzws2.SearchFilter, paginator musicbrainzws2.Paginator,
) (musicbrainzws2.SearchReleaseGroupsResult, error) {
	spanCtx, span := telemetry.StartSpanForTracerName(
		ctx,
		tracerName,
		"musicbrainz.search_release_groups",
		trace.WithSpanKind(trace.SpanKindClient),
	)
	span.SetAttributes(
		attribute.String("external.system", "musicbrainz"),
		attribute.String("musicbrainz.operation", "search_release_groups"),
		attribute.Int("page.limit", paginator.Limit),
		attribute.Int("page.offset", paginator.Offset),
	)
	defer span.End()

	key := buildSearchKey("release_groups", filter, paginator)
	result, cacheHit, err := cachedFetch(
		spanCtx, key, CacheTTLSearch, func(loadCtx context.Context) (musicbrainzws2.SearchReleaseGroupsResult, error) {
			client := GetClient()
			if client == nil {
				return musicbrainzws2.SearchReleaseGroupsResult{}, fmt.Errorf("musicbrainz client is not initialized")
			}
			return client.SearchReleaseGroups(loadCtx, filter, paginator)
		},
	)
	span.SetAttributes(attribute.Bool("musicbrainz.cache_hit", cacheHit))
	if err != nil {
		if !errors.Is(err, ErrCacheMiss) {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
		}
		return musicbrainzws2.SearchReleaseGroupsResult{}, err
	}

	span.SetAttributes(attribute.Int("musicbrainz.result_count", len(result.ReleaseGroups)))
	return result, nil
}

// BrowseReleasesByReleaseGroup 按 Release Group MBID 浏览其全部发行版，接入 7 天读穿缓存与 singleflight。
func BrowseReleasesByReleaseGroup(
	ctx context.Context, releaseGroupMBID mbtypes.MBID, limit int,
) (musicbrainzws2.BrowseReleasesResult, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 100 {
		limit = 100
	}

	spanCtx, span := telemetry.StartSpanForTracerName(
		ctx,
		tracerName,
		"musicbrainz.browse_releases_by_group",
		trace.WithSpanKind(trace.SpanKindClient),
	)
	span.SetAttributes(
		attribute.String("external.system", "musicbrainz"),
		attribute.String("musicbrainz.operation", "browse_releases_by_group"),
		attribute.String("musicbrainz.release_group_mbid", string(releaseGroupMBID)),
		attribute.Int("page.limit", limit),
	)
	defer span.End()

	key := buildReleaseGroupBrowseKey(releaseGroupMBID, limit)
	result, cacheHit, err := cachedFetch(
		spanCtx, key, CacheTTLEntity, func(loadCtx context.Context) (musicbrainzws2.BrowseReleasesResult, error) {
			client := GetClient()
			if client == nil {
				return musicbrainzws2.BrowseReleasesResult{}, fmt.Errorf("musicbrainz client is not initialized")
			}
			return client.BrowseReleases(
				loadCtx,
				musicbrainzws2.ReleaseFilter{
					ReleaseGroupMBID: releaseGroupMBID,
					Includes:         []string{"media", "labels", "release-groups"},
				},
				musicbrainzws2.Paginator{Limit: limit, Offset: 0},
			)
		},
	)
	span.SetAttributes(attribute.Bool("musicbrainz.cache_hit", cacheHit))
	if err != nil {
		if !errors.Is(err, ErrCacheMiss) {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
		}
		return musicbrainzws2.BrowseReleasesResult{}, err
	}

	span.SetAttributes(attribute.Int("musicbrainz.result_count", len(result.Releases)))
	return result, nil
}

// Close
func Close(ctx context.Context) {
	if musicbrainzClient != nil {
		err := musicbrainzClient.Close()
		if err != nil {
			fmt.Println("error closing musicbrainz client", err)
		}
	}
}

// TrackTitleWithFeat 检查 Track 的 ArtistCredit 是否包含 feat 合作者，
// 如果包含，将其格式化为 Title(feat.ArtistName) 的形式，否则返回原 Title。
// Hikky Burr (feat. Bill Cosby)
func TrackTitleWithFeat(track musicbrainzws2.Track) string {
	title := track.Title
	if len(track.ArtistCredit) <= 1 {
		return title
	}

	for i := 0; i < len(track.ArtistCredit)-1; i++ {
		joinPhrase := strings.ToLower(strings.TrimSpace(track.ArtistCredit[i].JoinPhrase))
		if strings.Contains(joinPhrase, "feat") || strings.Contains(joinPhrase, "ft") {
			// 找到 feat，提取下一个艺术家作为合作者
			featArtist := track.ArtistCredit[i+1].Name
			title = fmt.Sprintf("%s(feat.%s)", title, featArtist)
		}
	}

	return title
}

// TrackPrimaryArtist 提取 MusicBrainz 单曲的主艺术家名称（自动剥离已由 TrackTitleWithFeat 提取的 feat 合作者）。
func TrackPrimaryArtist(track musicbrainzws2.Track) string {
	credits := track.ArtistCredit
	if len(credits) == 0 {
		credits = track.Recording.ArtistCredit
	}
	if len(credits) == 0 {
		return ""
	}

	var builder strings.Builder
	for i, credit := range credits {
		name := strings.TrimSpace(credit.Name)
		if name == "" {
			name = strings.TrimSpace(credit.Artist.Name)
		}
		if name == "" {
			continue
		}
		builder.WriteString(name)
		if i == len(credits)-1 {
			break
		}
		joinLower := strings.ToLower(strings.TrimSpace(credit.JoinPhrase))
		if strings.Contains(joinLower, "feat") || strings.Contains(joinLower, "ft") {
			break
		}
		builder.WriteString(credit.JoinPhrase)
	}
	return strings.TrimSpace(builder.String())
}
