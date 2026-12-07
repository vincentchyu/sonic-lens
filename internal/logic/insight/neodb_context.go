package insight

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"go.uber.org/zap"
	"gorm.io/gorm"

	"github.com/vincentchyu/sonic-lens/core/ai"
	"github.com/vincentchyu/sonic-lens/core/log"
	neodblogic "github.com/vincentchyu/sonic-lens/internal/logic/neodb"
	"github.com/vincentchyu/sonic-lens/internal/model"
)

const (
	externalContextModeAuto     = "auto"
	externalContextModeCustom   = "custom"
	externalContextModeDisabled = "disabled"

	maxNeoDBDescriptionRunes     = 1200
	maxNeoDBCommentRunes         = 200
	maxNeoDBReviewRunes          = 600
	autoModeCommentLimit         = 6
	autoModeReviewLimit          = 1
	maxTrackNeoDBDescriptionRunes = 550
	maxTrackNeoDBTags             = 8
)

// AlbumExternalContextOptions 描述创建专辑音眸任务时携带的外部上下文筛选策略。
type AlbumExternalContextOptions struct {
	Mode               string   `json:"mode,omitempty"`
	NeoDBUUID          string   `json:"neodb_uuid,omitempty"`
	IncludeDescription *bool    `json:"include_description,omitempty"`
	IncludeMeta        *bool    `json:"include_meta,omitempty"`
	SelectedCommentIDs []string `json:"selected_comment_ids,omitempty"`
	SelectedReviewIDs  []string `json:"selected_review_ids,omitempty"`
}

func marshalAlbumExternalContextOptions(opts *AlbumExternalContextOptions) string {
	if opts == nil {
		return ""
	}
	raw, err := json.Marshal(opts)
	if err != nil {
		return ""
	}
	return string(raw)
}

func unmarshalAlbumExternalContextOptions(raw string) *AlbumExternalContextOptions {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "null" {
		return nil
	}
	var opts AlbumExternalContextOptions
	if err := json.Unmarshal([]byte(trimmed), &opts); err != nil {
		return nil
	}
	return &opts
}

// resolveAlbumExternalContext 解析并裁剪专辑分析可用的 NeoDB 外部上下文，失败或未绑定时静默降级。
func resolveAlbumExternalContext(
	ctx context.Context,
	neodbSvc neodblogic.Service,
	albumID int64,
	opts *AlbumExternalContextOptions,
) (*ai.AlbumExternalContext, map[string]any) {
	if neodbSvc == nil || albumID <= 0 {
		return nil, nil
	}

	mode := externalContextModeAuto
	if opts != nil {
		if normalized := strings.ToLower(strings.TrimSpace(opts.Mode)); normalized != "" {
			mode = normalized
		}
	}
	if mode == externalContextModeDisabled {
		return nil, nil
	}

	preview, err := neodbSvc.BuildContextPreview(ctx, albumID, 12, 5)
	if err != nil {
		log.Warn(ctx, "读取专辑 NeoDB 上下文失败，将静默降级继续分析", zap.Int64("album_id", albumID), zap.Error(err))
		return nil, nil
	}
	if preview == nil || !preview.Bound || preview.Album == nil {
		return nil, nil
	}

	includeDesc := true
	includeMeta := true
	var selectedComments []ai.AlbumExternalComment
	var selectedReviews []ai.AlbumExternalComment

	if mode == externalContextModeCustom && opts != nil {
		if opts.IncludeDescription != nil {
			includeDesc = *opts.IncludeDescription
		}
		if opts.IncludeMeta != nil {
			includeMeta = *opts.IncludeMeta
		}
		selectedComments = filterPostComments(preview.Comments, opts.SelectedCommentIDs, maxNeoDBCommentRunes)
		selectedReviews = filterPostComments(preview.Reviews, opts.SelectedReviewIDs, maxNeoDBReviewRunes)
	} else {
		mode = externalContextModeAuto
		selectedComments = takeTopComments(preview.Comments, autoModeCommentLimit, maxNeoDBCommentRunes)
		selectedReviews = takeTopComments(preview.Reviews, autoModeReviewLimit, maxNeoDBReviewRunes)
	}

	description := ""
	if includeDesc {
		description = truncateRunes(preview.Album.Description, maxNeoDBDescriptionRunes)
	}

	if description == "" && !includeMeta && len(selectedComments) == 0 && len(selectedReviews) == 0 {
		return nil, nil
	}

	extCtx := &ai.AlbumExternalContext{
		Source:     "neodb",
		SourceUUID: preview.Album.NeoDBUUID,
		SourceURL:  preview.Album.NeoDBURL,
		Title:      preview.Album.Title,
		Comments:   selectedComments,
		Reviews:    selectedReviews,
	}
	if description != "" {
		extCtx.Description = description
	}
	if includeMeta {
		extCtx.Company = preview.Album.Company
		extCtx.ReleaseDate = preview.Album.ReleaseDate
		extCtx.Rating = preview.Album.Rating
		extCtx.RatingCount = preview.Album.RatingCount
		extCtx.RatingDistribution = preview.Album.RatingDistribution
		extCtx.Tags = preview.Album.Tags
	}

	auditMeta := map[string]any{
		"source":               "neodb",
		"source_uuid":          preview.Album.NeoDBUUID,
		"source_url":           preview.Album.NeoDBURL,
		"mode":                 mode,
		"included_description": description != "",
		"included_meta":        includeMeta,
		"comment_count":        len(selectedComments),
		"review_count":         len(selectedReviews),
		"filtered_self_count":  preview.FilteredSelfCount,
	}
	return extCtx, auditMeta
}

func takeTopComments(posts []neodblogic.PostContextItem, limit, maxRunes int) []ai.AlbumExternalComment {
	if len(posts) == 0 || limit <= 0 {
		return nil
	}
	out := make([]ai.AlbumExternalComment, 0, min(limit, len(posts)))
	for _, post := range posts {
		if len(out) >= limit {
			break
		}
		if item, ok := buildExternalComment(post, maxRunes); ok {
			out = append(out, item)
		}
	}
	return out
}

func filterPostComments(posts []neodblogic.PostContextItem, selectedIDs []string, maxRunes int) []ai.AlbumExternalComment {
	if len(posts) == 0 || len(selectedIDs) == 0 {
		return nil
	}
	out := make([]ai.AlbumExternalComment, 0, len(selectedIDs))
	for _, post := range posts {
		if !slices.Contains(selectedIDs, post.PostID) {
			continue
		}
		if item, ok := buildExternalComment(post, maxRunes); ok {
			out = append(out, item)
		}
	}
	return out
}

func buildExternalComment(post neodblogic.PostContextItem, maxRunes int) (ai.AlbumExternalComment, bool) {
	content := truncateRunes(post.Content, maxRunes)
	if content == "" {
		return ai.AlbumExternalComment{}, false
	}
	return ai.AlbumExternalComment{
		Kind:            cmp.Or(post.Kind, "comment"),
		Author:          post.Author,
		Rating:          post.Rating,
		FavouritesCount: post.FavouritesCount,
		Content:         content,
	}, true
}

func truncateRunes(raw string, maxRunes int) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || maxRunes <= 0 {
		return trimmed
	}
	runes := []rune(trimmed)
	if len(runes) <= maxRunes {
		return trimmed
	}
	return string(runes[:maxRunes]) + "…"
}

// resolveTrackAlbumContext 仅从本地持久化库读取所属专辑及 album_neodb 快照，零网络调用为单曲分析提供背景底色。
func resolveTrackAlbumContext(
	ctx context.Context,
	trackObj *model.Track,
	artist string,
	albumName string,
) (*ai.TrackAlbumContext, map[string]any) {
	albumObj := resolveAlbumForTrack(ctx, trackObj, artist, albumName)
	if albumObj == nil || albumObj.ID <= 0 {
		return nil, nil
	}

	neodbRecord, err := model.GetAlbumNeoDBByAlbumID(ctx, albumObj.ID)
	if err != nil {
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			log.Warn(ctx, "读取单曲所属专辑 NeoDB 快照失败", zap.Int64("album_id", albumObj.ID), zap.Error(err))
		}
		return nil, nil
	}

	releaseDate := strings.TrimSpace(cmp.Or(albumObj.OriginalReleaseDate, albumObj.ReleaseDate, neodbRecord.ReleaseDate))
	company := strings.TrimSpace(neodbRecord.Company)
	desc := truncateRunes(neodbRecord.Description, maxTrackNeoDBDescriptionRunes)
	tags := decodeTrimmedTags(neodbRecord.TagsJSON, maxTrackNeoDBTags)

	if releaseDate == "" && company == "" && desc == "" && len(tags) == 0 {
		return nil, nil
	}

	trackAlbumCtx := &ai.TrackAlbumContext{
		Source:      "neodb",
		AlbumID:     albumObj.ID,
		NeoDBUUID:   neodbRecord.NeoDBUUID,
		AlbumTitle:  cmp.Or(strings.TrimSpace(neodbRecord.Title), strings.TrimSpace(albumObj.Name)),
		ReleaseDate: releaseDate,
		Company:     company,
		Tags:        tags,
		Description: desc,
	}
	auditMeta := map[string]any{
		"source":               "neodb",
		"album_id":             albumObj.ID,
		"neodb_uuid":           neodbRecord.NeoDBUUID,
		"included_description": desc != "",
	}
	return trackAlbumCtx, auditMeta
}

func resolveAlbumForTrack(ctx context.Context, trackObj *model.Track, artist, albumName string) *model.Album {
	if trackObj != nil && trackObj.ID > 0 {
		if link, err := model.GetTrackAlbumByTrackID(ctx, trackObj.ID); err == nil && link != nil && link.AlbumID > 0 {
			if albumObj, albumErr := model.GetAlbum(ctx, link.AlbumID); albumErr == nil && albumObj != nil {
				return albumObj
			}
		}
	}
	if strings.TrimSpace(artist) != "" && strings.TrimSpace(albumName) != "" {
		if albumObj, err := model.GetAlbumByArtistAndName(ctx, artist, albumName); err == nil && albumObj != nil {
			return albumObj
		}
	}
	return nil
}

func decodeTrimmedTags(tagsJSON string, maxCount int) []string {
	trimmed := strings.TrimSpace(tagsJSON)
	if trimmed == "" || trimmed == "null" {
		return nil
	}
	var rawTags []string
	if err := json.Unmarshal([]byte(trimmed), &rawTags); err != nil {
		return nil
	}
	out := make([]string, 0, min(len(rawTags), maxCount))
	for _, tag := range rawTags {
		if clean := strings.TrimSpace(tag); clean != "" {
			out = append(out, clean)
			if maxCount > 0 && len(out) >= maxCount {
				break
			}
		}
	}
	return out
}
