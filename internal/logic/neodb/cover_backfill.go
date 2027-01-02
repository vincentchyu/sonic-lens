package neodb

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"go.uber.org/zap"
	"gorm.io/gorm"

	"github.com/vincentchyu/sonic-lens/common"
	"github.com/vincentchyu/sonic-lens/core/log"
	"github.com/vincentchyu/sonic-lens/core/objectstorage"
	"github.com/vincentchyu/sonic-lens/core/telemetry"
	"github.com/vincentchyu/sonic-lens/internal/model"
)

const (
	neodbCoverDownloadTimeout = 10 * time.Second
	neodbCoverMaxBytes        = 10 << 20 // 10 MiB
)

var (
	objectStorageGet   = objectstorage.Get
	downloadNeoDBCover = defaultDownloadNeoDBCover
)

// extractCoverImageURLFromRawJSON 从 NeoDB 条目原始快照 JSON 中提取 cover_image_url。
func extractCoverImageURLFromRawJSON(rawJSON string) string {
	trimmed := strings.TrimSpace(rawJSON)
	if trimmed == "" {
		return ""
	}
	var payload struct {
		CoverImageURL string `json:"cover_image_url"`
	}
	if err := json.Unmarshal([]byte(trimmed), &payload); err != nil {
		return ""
	}
	return strings.TrimSpace(payload.CoverImageURL)
}

func isValidHTTPImageURL(raw string) bool {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return false
	}
	scheme := strings.ToLower(parsed.Scheme)
	return (scheme == "https" || scheme == "http") && strings.TrimSpace(parsed.Hostname()) != ""
}

func defaultDownloadNeoDBCover(ctx context.Context, rawURL string) ([]byte, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("User-Agent", "sonic-lens/1.0")
	client := telemetry.WrapHTTPClient(&http.Client{Timeout: neodbCoverDownloadTimeout})
	resp, err := client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("unexpected status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, neodbCoverMaxBytes+1))
	if err != nil {
		return nil, "", err
	}
	if len(body) == 0 {
		return nil, "", errors.New("empty image body")
	}
	if len(body) > neodbCoverMaxBytes {
		return nil, "", errors.New("image body exceeds size limit")
	}
	mimeType := strings.TrimSpace(strings.Split(resp.Header.Get("Content-Type"), ";")[0])
	if !strings.HasPrefix(strings.ToLower(mimeType), "image/") {
		mimeType = http.DetectContentType(body)
	}
	if !strings.HasPrefix(strings.ToLower(mimeType), "image/") {
		return nil, "", fmt.Errorf("unsupported content type %q", mimeType)
	}
	return body, mimeType, nil
}

// tryBackfillAlbumCoverFromNeoDB 仅在专辑当前无任何封面时，尽力将 NeoDB 封面转存至自家对象存储并回写 album 表。
// 任何异常均仅记日志并返回 false，绝不阻塞 NeoDB 绑定主流程。
func (s *serviceImpl) tryBackfillAlbumCoverFromNeoDB(
	ctx context.Context, album *model.Album, coverImageURL string,
) bool {
	if album == nil || album.ID <= 0 {
		return false
	}
	if strings.TrimSpace(album.CoverArtURL) != "" || strings.TrimSpace(album.CoverArtObjectKey) != "" {
		return false
	}
	targetURL := strings.TrimSpace(coverImageURL)
	if targetURL == "" || !isValidHTTPImageURL(targetURL) {
		return false
	}
	provider := objectStorageGet()
	if provider == nil {
		log.Warn(ctx, "对象存储未启用，跳过 NeoDB 专辑封面自动补全", zap.Int64("album_id", album.ID))
		return false
	}

	dlCtx, cancel := context.WithTimeout(ctx, neodbCoverDownloadTimeout)
	defer cancel()
	payload, mimeType, err := downloadNeoDBCover(dlCtx, targetURL)
	if err != nil {
		log.Warn(
			ctx, "下载 NeoDB 专辑封面失败，已跳过自动补全",
			zap.Int64("album_id", album.ID),
			zap.String("cover_image_url", targetURL),
			zap.Error(err),
		)
		return false
	}

	seed := fmt.Sprintf("neodb|%d|%s", album.ID, targetURL)
	objectKey := provider.BuildOriginalObjectKey(common.ObjectBucketAlbum, seed)
	if strings.TrimSpace(objectKey) == "" {
		log.Warn(ctx, "构建 NeoDB 专辑封面对象键失败", zap.Int64("album_id", album.ID))
		return false
	}
	if err := provider.UploadBytesToObject(ctx, objectKey, payload, mimeType); err != nil {
		log.Warn(
			ctx, "上传 NeoDB 专辑封面至对象存储失败",
			zap.Int64("album_id", album.ID),
			zap.String("object_key", objectKey),
			zap.Error(err),
		)
		return false
	}

	update := model.AlbumCoverUpdate{
		CoverArtURL:       strings.TrimSpace(provider.GetObjectCDNURL(objectKey)),
		CoverArtMime:      mimeType,
		CoverArtObjectKey: objectKey,
	}
	if err := model.UpsertAlbumCoverByID(ctx, album.ID, update); err != nil {
		log.Warn(
			ctx, "回写 NeoDB 专辑封面字段失败",
			zap.Int64("album_id", album.ID),
			zap.String("object_key", objectKey),
			zap.Error(err),
		)
		return false
	}
	log.Info(
		ctx, "已使用 NeoDB 封面补全缺失的专辑封面",
		zap.Int64("album_id", album.ID),
		zap.String("object_key", objectKey),
	)
	return true
}

// BackfillAlbumCover 为已绑定 NeoDB 但仍缺失封面的专辑手动触发一次封面转存补全（绝不覆盖已有封面）。
func (s *serviceImpl) BackfillAlbumCover(ctx context.Context, albumID int64) (*AlbumNeoDBView, error) {
	if albumID <= 0 {
		return nil, ErrInvalidAlbumID
	}
	album, err := model.GetAlbum(ctx, albumID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrAlbumNotFound
		}
		return nil, err
	}
	if album.SyncStatus == 4 {
		return nil, ErrAlbumLocked
	}
	record, err := model.GetAlbumNeoDBByAlbumID(ctx, albumID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrAlbumNotBound
		}
		return nil, err
	}
	view := toAlbumNeoDBView(record)
	view.CoverBackfilled = s.tryBackfillAlbumCoverFromNeoDB(ctx, album, view.CoverImageURL)
	return view, nil
}
