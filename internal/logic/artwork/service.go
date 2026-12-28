package artwork

import (
	"cmp"
	"context"
	"errors"
	"net/url"
	"strings"
	"time"

	"go.uber.org/zap"
	"gorm.io/gorm"

	"github.com/vincentchyu/sonic-lens/common"
	artworkcore "github.com/vincentchyu/sonic-lens/core/artwork"
	"github.com/vincentchyu/sonic-lens/core/log"
	"github.com/vincentchyu/sonic-lens/core/objectstorage"
	"github.com/vincentchyu/sonic-lens/core/telemetry"
	"github.com/vincentchyu/sonic-lens/internal/model"
)

var (
	modelGetAlbum                        = model.GetAlbum
	modelGetAlbumByArtistAndName         = model.GetAlbumByArtistAndName
	modelGetAlbumByArtistNameAndSubtitle = model.GetAlbumByArtistNameAndSubtitle
	modelGetLatestCoverArtPathByAlbumID  = model.GetLatestCoverArtPathByAlbumID
	modelUpsertAlbumCoverByID            = model.UpsertAlbumCoverByID
	objectStorageGet                     = objectstorage.Get
)

// ResolveArtworkInput 描述封面解析请求参数。
type ResolveArtworkInput struct {
	AlbumID       int64
	AlbumArtist   string
	Artist        string
	Album         string
	AlbumSubtitle string
	ArtworkKey    string
}

// ResolveArtworkResult 描述封面解析输出。
type ResolveArtworkResult struct {
	Exists            bool   `json:"exists"`
	CoverArtURL       string `json:"cover_art_url"`
	CoverArtObjectKey string `json:"cover_art_object_key"`
}

// EnsureAlbumCoverInput 描述专辑封面补齐参数。
type EnsureAlbumCoverInput struct {
	AlbumID           int64
	AlbumArtist       string
	Artist            string
	Album             string
	AlbumSubtitle     string
	ArtworkKey        string
	CoverArtURL       string
	CoverArtMime      string
	CoverArtObjectKey string
}

// Service 定义封面解析业务能力。
type Service interface {
	Resolve(ctx context.Context, input ResolveArtworkInput) (ResolveArtworkResult, error)
	EnsureAlbumCover(ctx context.Context, input EnsureAlbumCoverInput) error
}

type service struct{}

// NewService 创建封面解析服务。
func NewService() Service {
	return &service{}
}

// EnsureAlbumCover 统一补齐专辑封面；优先写入调用方已拿到的封面，其次回退对象存储解析。
func EnsureAlbumCover(ctx context.Context, input EnsureAlbumCoverInput) error {
	return NewService().EnsureAlbumCover(ctx, input)
}

// Resolve 按专辑身份优先 + artwork key 兜底顺序解析封面对象。
func (s *service) Resolve(ctx context.Context, input ResolveArtworkInput) (ResolveArtworkResult, error) {
	return s.resolve(ctx, input, true)
}

func (s *service) resolve(
	ctx context.Context,
	input ResolveArtworkInput,
	enableAsyncBackfill bool,
) (ResolveArtworkResult, error) {
	result := ResolveArtworkResult{}
	normalized := normalizeResolveInput(input)
	log.Debug(
		ctx,
		"开始解析专辑封面",
		zap.Int64("album_id", normalized.AlbumID),
		zap.String("album_artist", normalized.AlbumArtist),
		zap.String("artist", normalized.Artist),
		zap.String("album", normalized.Album),
		zap.String("artwork_key", normalized.ArtworkKey),
	)
	if normalized.AlbumID <= 0 && normalized.Album == "" && normalized.ArtworkKey == "" {
		return result, nil
	}

	albumRecord, err := findCandidateAlbum(ctx, normalized)
	if err != nil {
		return result, err
	}
	if albumRecord != nil {
		if normalized.AlbumSubtitle == "" && strings.TrimSpace(albumRecord.NameSubtitle) != "" {
			normalized.AlbumSubtitle = strings.TrimSpace(albumRecord.NameSubtitle)
		}
		if normalized.Album == "" && strings.TrimSpace(albumRecord.Name) != "" {
			normalized.Album = strings.TrimSpace(albumRecord.Name)
		}
		if normalized.Artist == "" && strings.TrimSpace(albumRecord.Artist) != "" {
			normalized.Artist = strings.TrimSpace(albumRecord.Artist)
		}
	}

	if albumRecord != nil && strings.TrimSpace(albumRecord.CoverArtURL) != "" {
		log.Info(
			ctx,
			"从专辑记录命中封面",
			zap.Int64("album_id", albumRecord.ID),
			zap.String("cover_art_object_key", strings.TrimSpace(albumRecord.CoverArtObjectKey)),
		)
		return ResolveArtworkResult{
			Exists:            true,
			CoverArtURL:       strings.TrimSpace(albumRecord.CoverArtURL),
			CoverArtObjectKey: strings.TrimSpace(albumRecord.CoverArtObjectKey),
		}, nil
	}

	targetAlbumID := normalized.AlbumID
	if targetAlbumID <= 0 && albumRecord != nil {
		targetAlbumID = albumRecord.ID
	}

	obj := objectStorageGet()
	if obj != nil {
		if candidate, ok, checkErr := resolveByAlbumSeed(ctx, obj, normalized); checkErr != nil {
			return result, checkErr
		} else if ok {
			log.Info(
				ctx,
				"从对象存储命中封面",
				zap.Int64("album_id", targetAlbumID),
				zap.String("cover_art_object_key", candidate.CoverArtObjectKey),
			)
			if enableAsyncBackfill {
				asyncBackfillAlbumCover(ctx, targetAlbumID, candidate)
			}
			return candidate, nil
		}
	}

	if candidate, ok, checkErr := resolveByAlbumPlayRecordCover(ctx, obj, targetAlbumID); checkErr != nil {
		return result, checkErr
	} else if ok {
		log.Info(
			ctx,
			"从已归因流水命中历史封面",
			zap.Int64("album_id", targetAlbumID),
			zap.String("cover_art_object_key", candidate.CoverArtObjectKey),
		)
		if enableAsyncBackfill {
			asyncBackfillAlbumCover(ctx, targetAlbumID, candidate)
		}
		return candidate, nil
	}

	if obj == nil || normalized.ArtworkKey == "" {
		return result, nil
	}
	if candidate, ok, checkErr := resolveByArtworkKey(ctx, obj, normalized.ArtworkKey); checkErr != nil {
		return result, checkErr
	} else if ok {
		log.Info(
			ctx,
			"从 artwork key 命中封面",
			zap.Int64("album_id", targetAlbumID),
			zap.String("cover_art_object_key", candidate.CoverArtObjectKey),
		)
		if enableAsyncBackfill {
			asyncBackfillAlbumCover(ctx, targetAlbumID, candidate)
		}
		return candidate, nil
	}

	return result, nil
}

// EnsureAlbumCover 统一补齐专辑封面；优先写入调用方已拿到的封面，其次回退对象存储解析。
func (s *service) EnsureAlbumCover(ctx context.Context, input EnsureAlbumCoverInput) error {
	normalized := normalizeEnsureInput(input)
	albumID, err := resolveAlbumIDForEnsure(ctx, normalized)
	if err != nil || albumID <= 0 {
		if err != nil {
			log.Warn(
				ctx,
				"解析专辑封面目标专辑失败",
				zap.Int64("album_id", normalized.AlbumID),
				zap.String("album_artist", normalized.AlbumArtist),
				zap.String("album", normalized.Album),
				zap.Error(err),
			)
		}
		return err
	}

	directUpdate := model.AlbumCoverUpdate{
		CoverArtURL:       normalized.CoverArtURL,
		CoverArtMime:      normalized.CoverArtMime,
		CoverArtObjectKey: normalized.CoverArtObjectKey,
	}
	if strings.TrimSpace(directUpdate.CoverArtURL) != "" || strings.TrimSpace(directUpdate.CoverArtObjectKey) != "" {
		log.Info(
			ctx,
			"直接写入专辑封面信息",
			zap.Int64("album_id", albumID),
			zap.String("cover_art_object_key", directUpdate.CoverArtObjectKey),
		)
		return modelUpsertAlbumCoverByID(ctx, albumID, directUpdate)
	}

	resolved, err := s.ensureResolveWithoutBackfill(ctx, albumID, normalized)
	if err != nil || !resolved.Exists || strings.TrimSpace(resolved.CoverArtObjectKey) == "" {
		if err != nil {
			log.Warn(
				ctx,
				"回源解析专辑封面失败",
				zap.Int64("album_id", albumID),
				zap.Error(err),
			)
		}
		return err
	}
	log.Info(
		ctx,
		"回源解析到专辑封面",
		zap.Int64("album_id", albumID),
		zap.String("cover_art_object_key", resolved.CoverArtObjectKey),
	)
	return modelUpsertAlbumCoverByID(
		ctx,
		albumID,
		model.AlbumCoverUpdate{
			CoverArtURL: resolved.CoverArtURL,
			// CoverArtMime:      normalized.CoverArtMime,
			CoverArtObjectKey: resolved.CoverArtObjectKey,
		},
	)
}

func (s *service) ensureResolveWithoutBackfill(
	ctx context.Context,
	albumID int64,
	input EnsureAlbumCoverInput,
) (ResolveArtworkResult, error) {
	return s.resolve(
		ctx,
		ResolveArtworkInput{
			AlbumID:       albumID,
			AlbumArtist:   input.AlbumArtist,
			Artist:        input.Artist,
			Album:         input.Album,
			AlbumSubtitle: input.AlbumSubtitle,
			ArtworkKey:    input.ArtworkKey,
		},
		false,
	)
}

func normalizeResolveInput(input ResolveArtworkInput) ResolveArtworkInput {
	input.AlbumArtist = strings.TrimSpace(input.AlbumArtist)
	input.Artist = strings.TrimSpace(input.Artist)
	input.Album = strings.TrimSpace(input.Album)
	input.AlbumSubtitle = strings.TrimSpace(input.AlbumSubtitle)
	input.ArtworkKey = strings.TrimSpace(input.ArtworkKey)
	return input
}

func normalizeEnsureInput(input EnsureAlbumCoverInput) EnsureAlbumCoverInput {
	input.AlbumArtist = strings.TrimSpace(input.AlbumArtist)
	input.Artist = strings.TrimSpace(input.Artist)
	input.Album = strings.TrimSpace(input.Album)
	input.AlbumSubtitle = strings.TrimSpace(input.AlbumSubtitle)
	input.ArtworkKey = strings.TrimSpace(input.ArtworkKey)
	input.CoverArtURL = strings.TrimSpace(input.CoverArtURL)
	input.CoverArtMime = strings.TrimSpace(input.CoverArtMime)
	input.CoverArtObjectKey = strings.TrimSpace(input.CoverArtObjectKey)

	if len(input.CoverArtMime) == 0 {
		input.CoverArtMime = "image/jpeg" // 处理为空的情况
	}
	return input
}

func resolveAlbumIDForEnsure(ctx context.Context, input EnsureAlbumCoverInput) (int64, error) {
	if input.AlbumID > 0 {
		return input.AlbumID, nil
	}
	albumRecord, err := findCandidateAlbum(
		ctx,
		ResolveArtworkInput{
			AlbumArtist:   input.AlbumArtist,
			Artist:        input.Artist,
			Album:         input.Album,
			AlbumSubtitle: input.AlbumSubtitle,
		},
	)
	if err != nil || albumRecord == nil {
		return 0, err
	}
	return albumRecord.ID, nil
}

func findCandidateAlbum(ctx context.Context, input ResolveArtworkInput) (*model.Album, error) {
	if input.AlbumID > 0 {
		albumRecord, err := modelGetAlbum(ctx, input.AlbumID)
		if err == nil {
			return albumRecord, nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
	}

	if input.Album == "" {
		return nil, nil
	}
	candidates := buildArtistCandidates(input.AlbumArtist, input.Artist)
	for _, artist := range candidates {
		// 1. 若指定了副标题，优先精准匹配该版本专辑
		if input.AlbumSubtitle != "" {
			albumRecord, err := modelGetAlbumByArtistNameAndSubtitle(ctx, artist, input.Album, input.AlbumSubtitle)
			if err == nil {
				return albumRecord, nil
			}
			if !errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, err
			}
		}

		// 2. 无副标题或未精确命中副标题时，按歌手+专辑名回退查询
		albumRecord, err := modelGetAlbumByArtistAndName(ctx, artist, input.Album)
		if err == nil {
			return albumRecord, nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
	}
	return nil, nil
}

func buildArtistCandidates(albumArtist, artist string) []string {
	values := []string{strings.TrimSpace(albumArtist), strings.TrimSpace(artist)}
	candidates := make([]string, 0, len(values))
	seen := map[string]struct{}{}
	for _, value := range values {
		if value == "" {
			continue
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		candidates = append(candidates, value)
	}
	return candidates
}

func resolveByAlbumSeed(
	ctx context.Context, obj objectstorage.Provider, input ResolveArtworkInput,
) (ResolveArtworkResult, bool, error) {
	if input.Album == "" {
		return ResolveArtworkResult{}, false, nil
	}
	// 精准使用三元组（包含副标题）Seed，未听过的版本等待听歌自愈采集专属封面
	seed := artworkcore.BuildAlbumArtworkSeed(input.AlbumArtist, input.Artist, input.Album, input.AlbumSubtitle)
	return resolveBySeed(ctx, obj, seed)
}

func resolveByAlbumPlayRecordCover(
	ctx context.Context, obj objectstorage.Provider, albumID int64,
) (ResolveArtworkResult, bool, error) {
	if albumID <= 0 {
		return ResolveArtworkResult{}, false, nil
	}
	rawPath, err := modelGetLatestCoverArtPathByAlbumID(ctx, albumID)
	if err != nil {
		log.Warn(
			ctx,
			"查询专辑最新听歌流水封面失败",
			zap.Int64("album_id", albumID),
			zap.Error(err),
		)
		return ResolveArtworkResult{}, false, nil
	}
	objectKey := extractCoverObjectKeyFromPath(rawPath)
	if objectKey == "" {
		return ResolveArtworkResult{}, false, nil
	}
	if obj == nil {
		return ResolveArtworkResult{
			Exists:            true,
			CoverArtURL:       strings.TrimSpace(rawPath),
			CoverArtObjectKey: objectKey,
		}, true, nil
	}

	exists, _, err := obj.CheckObjectExists(ctx, objectKey)
	if err != nil {
		log.Warn(
			ctx,
			"校验流水历史封面对象是否存在失败",
			zap.Int64("album_id", albumID),
			zap.String("cover_art_object_key", objectKey),
			zap.Error(err),
		)
		return ResolveArtworkResult{}, false, nil
	}
	if !exists {
		return ResolveArtworkResult{}, false, nil
	}

	return ResolveArtworkResult{
		Exists:            true,
		CoverArtURL:       cmp.Or(obj.GetObjectCDNURL(objectKey), strings.TrimSpace(rawPath)),
		CoverArtObjectKey: objectKey,
	}, true, nil
}

func extractCoverObjectKeyFromPath(rawPath string) string {
	trimmed := strings.TrimSpace(rawPath)
	if trimmed == "" || strings.HasPrefix(trimmed, "/api/artwork/") {
		return ""
	}
	path := trimmed
	if strings.HasPrefix(trimmed, "http://") || strings.HasPrefix(trimmed, "https://") {
		parsed, err := url.Parse(trimmed)
		if err != nil {
			return ""
		}
		path = parsed.Path
	}
	path, _, _ = strings.Cut(path, "?")
	path, _, _ = strings.Cut(path, "#")
	if _, after, ok := strings.Cut(path, "v1/originals/"); ok {
		cleanSuffix := strings.Trim(after, "/")
		if cleanSuffix == "" {
			return ""
		}
		return "v1/originals/" + cleanSuffix
	}
	return ""
}

func resolveByArtworkKey(
	ctx context.Context, obj objectstorage.Provider, artworkKey string,
) (ResolveArtworkResult, bool, error) {
	if artworkKey == "" {
		return ResolveArtworkResult{}, false, nil
	}
	return resolveBySeed(ctx, obj, artworkKey)
}

func resolveBySeed(
	ctx context.Context, obj objectstorage.Provider, seed string,
) (ResolveArtworkResult, bool, error) {
	objectKey := obj.BuildOriginalObjectKey(common.ObjectBucketAlbum, seed)
	if objectKey == "" {
		return ResolveArtworkResult{}, false, nil
	}

	exists, _, err := obj.CheckObjectExists(ctx, objectKey)
	if err != nil {
		log.Warn(
			ctx,
			"ResolveArtwork check object err",
			zap.Error(err),
			zap.String("cover_art_object_key", objectKey),
		)
		return ResolveArtworkResult{}, false, err
	}
	if !exists {
		return ResolveArtworkResult{}, false, nil
	}

	return ResolveArtworkResult{
		Exists:            true,
		CoverArtURL:       obj.GetObjectCDNURL(objectKey),
		CoverArtObjectKey: objectKey,
	}, true, nil
}

func asyncBackfillAlbumCover(ctx context.Context, albumID int64, resolved ResolveArtworkResult) {
	if albumID <= 0 || !resolved.Exists || resolved.CoverArtURL == "" || resolved.CoverArtObjectKey == "" {
		return
	}

	telemetry.GoSafeDetached(
		ctx, "artwork.async_backfill_album_cover", func(asyncCtx context.Context) {
			dbCtx, cancel := context.WithTimeout(asyncCtx, 5*time.Second)
			defer cancel()

			if err := modelUpsertAlbumCoverByID(
				dbCtx,
				albumID,
				model.AlbumCoverUpdate{
					CoverArtURL:       resolved.CoverArtURL,
					CoverArtObjectKey: resolved.CoverArtObjectKey,
				},
			); err != nil {
				log.Warn(
					dbCtx,
					"ResolveArtwork async backfill album cover err",
					zap.Int64("album_id", albumID),
					zap.Error(err),
				)
			}
		},
	)
}
