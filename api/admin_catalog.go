package api

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/vincentchyu/sonic-lens/internal/cache"
	"github.com/vincentchyu/sonic-lens/internal/logic/admin"
	"github.com/vincentchyu/sonic-lens/internal/logic/artistprofile"
	"github.com/vincentchyu/sonic-lens/internal/model"
)

type adminMergeRequest struct {
	SourceID int64 `json:"source_id"`
	TargetID int64 `json:"target_id"`
	DryRun   bool  `json:"dry_run"`
}

type adminBatchUpdateRequest struct {
	IDs           []int64        `json:"ids"`
	Fields        map[string]any `json:"fields"`
	SkipNormalize bool           `json:"skip_normalize"`
}

func registerAdminCatalogRoutes(r gin.IRoutes, adminService *admin.Service) {
	// 1. album 管理（Tier 1：严禁物理 DELETE）
	r.GET(
		"/api/admin/albums", func(c *gin.Context) {
			limit, offset := parseAdminPagination(c)
			filter := model.AdminAlbumFilter{
				Keyword:      c.Query("keyword"),
				SyncStatus:   parseOptionalIntQuery(c, "sync_status"),
				ReleaseType:  c.Query("release_type"),
				Genre:        c.Query("genre"),
				MissingCover: c.Query("missing_cover") == "1" || c.Query("missing_cover") == "true",
				MissingGenre: c.Query("missing_genre") == "1" || c.Query("missing_genre") == "true",
				NeoDBFilter:  c.Query("neodb"),
				SortBy:       c.Query("sort_by"),
				SortOrder:    c.Query("sort_order"),
				Limit:        limit,
				Offset:       offset,
			}
			items, total, err := adminService.ListAlbums(c.Request.Context(), filter)
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}
			respondAdminList(c, items, total, limit, offset)
		},
	)

	r.GET(
		"/api/admin/albums/:id", func(c *gin.Context) {
			id, ok := parseAdminIDParam(c, "id")
			if !ok {
				return
			}
			item, err := adminService.GetAlbum(c.Request.Context(), id)
			if err != nil {
				status := http.StatusInternalServerError
				if errors.Is(err, gorm.ErrRecordNotFound) {
					status = http.StatusNotFound
				}
				c.JSON(status, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusOK, item)
		},
	)

	r.POST(
		"/api/admin/albums", func(c *gin.Context) {
			var req struct {
				model.Album
				SkipNormalize bool `json:"skip_normalize"`
			}
			if err := c.ShouldBindJSON(&req); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数格式错误"})
				return
			}
			created, err := adminService.CreateAlbum(c.Request.Context(), &req.Album, req.SkipNormalize)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusCreated, created)
		},
	)

	r.PUT(
		"/api/admin/albums/:id", func(c *gin.Context) {
			id, ok := parseAdminIDParam(c, "id")
			if !ok {
				return
			}
			var fields map[string]any
			if err := c.ShouldBindJSON(&fields); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数格式错误"})
				return
			}
			skip := extractSkipNormalize(fields)
			updated, err := adminService.UpdateAlbum(c.Request.Context(), id, fields, skip)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			_ = cache.GetAlbumAliasCache().RefreshFromDB(c.Request.Context())
			c.JSON(http.StatusOK, updated)
		},
	)

	r.POST(
		"/api/admin/albums/merge", func(c *gin.Context) {
			var req adminMergeRequest
			if err := c.ShouldBindJSON(&req); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数格式错误"})
				return
			}
			report, err := adminService.MergeAlbums(c.Request.Context(), req.SourceID, req.TargetID, req.DryRun)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			if !req.DryRun {
				_ = cache.GetAlbumAliasCache().RefreshFromDB(c.Request.Context())
			}
			c.JSON(http.StatusOK, report)
		},
	)

	// 2. track 管理（Tier 1：严禁物理 DELETE）
	parseTrackFilter := func(c *gin.Context) (model.AdminTrackFilter, int, int) {
		limit, offset := parseAdminPagination(c)
		albumID, _ := strconv.ParseInt(c.Query("album_id"), 10, 64)
		return model.AdminTrackFilter{
			Keyword:      c.Query("keyword"),
			Source:       c.Query("source"),
			Genre:        c.Query("genre"),
			OrphanOnly:   c.Query("orphan") == "1" || c.Query("orphan") == "true",
			MissingGenre: c.Query("missing_genre") == "1" || c.Query("missing_genre") == "true",
			FavoriteOnly: c.Query("favorite") == "1" || c.Query("favorite") == "true",
			AlbumID:      albumID,
			SortBy:       c.Query("sort_by"),
			SortOrder:    c.Query("sort_order"),
			Limit:        limit,
			Offset:       offset,
		}, limit, offset
	}

	r.GET(
		"/api/admin/tracks", func(c *gin.Context) {
			filter, limit, offset := parseTrackFilter(c)
			items, total, err := adminService.ListTracks(c.Request.Context(), filter)
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}
			respondAdminList(c, items, total, limit, offset)
		},
	)

	r.GET(
		"/api/admin/tracks/grouped-by-album", func(c *gin.Context) {
			filter, limit, offset := parseTrackFilter(c)
			items, total, err := adminService.ListTrackAlbumGroups(c.Request.Context(), filter)
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}
			respondAdminList(c, items, total, limit, offset)
		},
	)

	r.GET(
		"/api/admin/tracks/:id", func(c *gin.Context) {
			id, ok := parseAdminIDParam(c, "id")
			if !ok {
				return
			}
			item, err := adminService.GetTrack(c.Request.Context(), id)
			if err != nil {
				status := http.StatusInternalServerError
				if errors.Is(err, gorm.ErrRecordNotFound) {
					status = http.StatusNotFound
				}
				c.JSON(status, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusOK, item)
		},
	)

	r.POST(
		"/api/admin/tracks", func(c *gin.Context) {
			var req struct {
				model.Track
				SkipNormalize bool `json:"skip_normalize"`
			}
			if err := c.ShouldBindJSON(&req); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数格式错误"})
				return
			}
			created, err := adminService.CreateTrack(c.Request.Context(), &req.Track, req.SkipNormalize)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusCreated, created)
		},
	)

	r.PUT(
		"/api/admin/tracks/:id", func(c *gin.Context) {
			id, ok := parseAdminIDParam(c, "id")
			if !ok {
				return
			}
			var fields map[string]any
			if err := c.ShouldBindJSON(&fields); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数格式错误"})
				return
			}
			skip := extractSkipNormalize(fields)
			updated, err := adminService.UpdateTrack(c.Request.Context(), id, fields, skip)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusOK, updated)
		},
	)

	r.POST(
		"/api/admin/tracks/batch-update", func(c *gin.Context) {
			var req adminBatchUpdateRequest
			if err := c.ShouldBindJSON(&req); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数格式错误"})
				return
			}
			affected, err := adminService.BatchUpdateTracks(c.Request.Context(), req.IDs, req.Fields, req.SkipNormalize)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusOK, gin.H{"status": "ok", "affected": affected})
		},
	)

	r.POST(
		"/api/admin/tracks/merge", func(c *gin.Context) {
			var req adminMergeRequest
			if err := c.ShouldBindJSON(&req); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数格式错误"})
				return
			}
			report, err := adminService.MergeTracks(c.Request.Context(), req.SourceID, req.TargetID, req.DryRun)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusOK, report)
		},
	)

	r.POST(
		"/api/admin/tracks/:id/favorite-sync", func(c *gin.Context) {
			id, ok := parseAdminIDParam(c, "id")
			if !ok {
				return
			}
			var req struct {
				Providers  []string `json:"providers"`
				IsFavorite bool     `json:"is_favorite"`
			}
			if err := c.ShouldBindJSON(&req); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数格式错误"})
				return
			}
			updatedTrack, results, err := adminService.SyncTrackFavorite(
				c.Request.Context(), id, req.Providers, req.IsFavorite,
			)
			if err != nil {
				status := http.StatusBadRequest
				if errors.Is(err, gorm.ErrRecordNotFound) {
					status = http.StatusNotFound
				}
				c.JSON(status, gin.H{"error": err.Error()})
				return
			}
			c.JSON(
				http.StatusOK, gin.H{
					"track":   updatedTrack,
					"results": results,
				},
			)
		},
	)

	// 3. track_album 关联表管理（Tier 2：允许增改解绑）
	r.GET(
		"/api/admin/track-albums", func(c *gin.Context) {
			limit, offset := parseAdminPagination(c)
			albumID, _ := strconv.ParseInt(c.Query("album_id"), 10, 64)
			trackID, _ := strconv.ParseInt(c.Query("track_id"), 10, 64)
			items, total, err := adminService.ListTrackAlbums(
				c.Request.Context(), albumID, trackID, c.Query("keyword"), limit, offset,
				c.Query("sort_by"), c.Query("sort_order"),
			)
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}
			respondAdminList(c, items, total, limit, offset)
		},
	)

	r.POST(
		"/api/admin/track-albums/order", func(c *gin.Context) {
			var req struct {
				AlbumID int64                        `json:"album_id"`
				Orders  []model.AdminTrackAlbumOrder `json:"orders"`
			}
			if err := c.ShouldBindJSON(&req); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数格式错误"})
				return
			}
			if err := adminService.SaveTrackAlbumOrder(c.Request.Context(), req.AlbumID, req.Orders); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusOK, gin.H{"status": "ok"})
		},
	)

	r.POST(
		"/api/admin/track-albums", func(c *gin.Context) {
			var item model.TrackAlbum
			if err := c.ShouldBindJSON(&item); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数格式错误"})
				return
			}
			created, err := adminService.CreateTrackAlbum(c.Request.Context(), &item)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusCreated, created)
		},
	)

	r.PUT(
		"/api/admin/track-albums/:id", func(c *gin.Context) {
			id, ok := parseAdminIDParam(c, "id")
			if !ok {
				return
			}
			var fields map[string]any
			if err := c.ShouldBindJSON(&fields); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数格式错误"})
				return
			}
			updated, err := adminService.UpdateTrackAlbum(c.Request.Context(), id, fields)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusOK, updated)
		},
	)

	r.DELETE(
		"/api/admin/track-albums/:id", func(c *gin.Context) {
			id, ok := parseAdminIDParam(c, "id")
			if !ok {
				return
			}
			if err := adminService.DeleteTrackAlbum(c.Request.Context(), id); err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusOK, gin.H{"status": "ok"})
		},
	)

	// 4. genre 安全合并（补充现有 /api/genres*）
	r.POST(
		"/api/admin/genres/merge", func(c *gin.Context) {
			var req adminMergeRequest
			if err := c.ShouldBindJSON(&req); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数格式错误"})
				return
			}
			report, err := adminService.MergeGenres(c.Request.Context(), req.SourceID, req.TargetID, req.DryRun)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusOK, report)
		},
	)

	// 5. artist_profile 全量 CRUD
	r.GET(
		"/api/admin/artist-profiles", func(c *gin.Context) {
			limit, offset := parseAdminPagination(c)
			items, total, err := adminService.ListArtistProfiles(c.Request.Context(), limit, offset, c.Query("keyword"))
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}
			respondAdminList(c, items, total, limit, offset)
		},
	)

	r.GET(
		"/api/admin/artist-profiles/by-name", func(c *gin.Context) {
			name := c.Query("name")
			profile, err := adminService.FindArtistProfileByName(c.Request.Context(), name)
			if err != nil {
				c.JSON(http.StatusNotFound, gin.H{"error": "未找到对应的艺术家档案"})
				return
			}
			c.JSON(http.StatusOK, profile)
		},
	)

	r.GET(
		"/api/admin/artist-profiles/:id/detail", func(c *gin.Context) {
			id, ok := parseAdminIDParam(c, "id")
			if !ok {
				return
			}
			detail, err := adminService.GetArtistProfileDetail(c.Request.Context(), id)
			if err != nil {
				c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusOK, detail)
		},
	)

	r.POST(
		"/api/admin/artist-profiles", func(c *gin.Context) {
			var item model.ArtistProfile
			if err := c.ShouldBindJSON(&item); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数格式错误"})
				return
			}
			created, err := adminService.CreateArtistProfile(c.Request.Context(), &item)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusCreated, created)
		},
	)

	r.PUT(
		"/api/admin/artist-profiles/:id", func(c *gin.Context) {
			id, ok := parseAdminIDParam(c, "id")
			if !ok {
				return
			}
			var fields map[string]any
			if err := c.ShouldBindJSON(&fields); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数格式错误"})
				return
			}
			updated, err := adminService.UpdateArtistProfile(c.Request.Context(), id, fields)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusOK, updated)
		},
	)

	r.DELETE(
		"/api/admin/artist-profiles/:id", func(c *gin.Context) {
			id, ok := parseAdminIDParam(c, "id")
			if !ok {
				return
			}
			if err := adminService.DeleteArtistProfile(c.Request.Context(), id); err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusOK, gin.H{"status": "ok"})
		},
	)

	// 6. artist_profile 的 MusicBrainz 搜索、多语言别名拉取与批量导入
	r.GET(
		"/api/admin/artist-profiles/mb-search", func(c *gin.Context) {
			candidates, err := adminService.SearchMusicBrainzArtists(c.Request.Context(), c.Query("keyword"))
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusOK, gin.H{"items": candidates})
		},
	)

	// 6.1 艺术家头像多源自动补齐（可插拔 Provider，按 config.artistAvatar.providers 顺序级联）
	r.POST(
		"/api/admin/artist-profiles/avatar/preview", func(c *gin.Context) {
			var req struct {
				ArtistName   string `json:"artist_name"`
				ForceRefresh bool   `json:"force_refresh"`
			}
			if err := c.ShouldBindJSON(&req); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数格式错误"})
				return
			}
			preview, err := adminService.ArtistProfileService().PreviewAvatarsWithOptions(
				c.Request.Context(), req.ArtistName, req.ForceRefresh,
			)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusOK, preview)
		},
	)

	r.POST(
		"/api/admin/artist-profiles/avatar/fetch", func(c *gin.Context) {
			var req artistprofile.AvatarFetchRequest
			if err := c.ShouldBindJSON(&req); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数格式错误"})
				return
			}
			result, err := adminService.ArtistProfileService().FetchAvatar(c.Request.Context(), req)
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}
			if result.Status == "failed" {
				c.JSON(http.StatusBadRequest, gin.H{"error": result.Reason, "result": result})
				return
			}
			adminService.InvalidateArtistAvatarCaches(c.Request.Context())
			c.JSON(http.StatusOK, result)
		},
	)

	r.POST(
		"/api/admin/artist-profiles/avatar/fetch-batch", func(c *gin.Context) {
			var req struct {
				ArtistNames          []string `json:"artist_names"`
				AllowDeezerExactAuto bool     `json:"allow_deezer_exact_auto"`
			}
			if err := c.ShouldBindJSON(&req); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数格式错误"})
				return
			}
			if len(req.ArtistNames) == 0 {
				c.JSON(http.StatusBadRequest, gin.H{"error": "artist_names 不能为空"})
				return
			}
			results, err := adminService.ArtistProfileService().BatchFetchAvatars(
				c.Request.Context(), req.ArtistNames, req.AllowDeezerExactAuto,
			)
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}
			adminService.InvalidateArtistAvatarCaches(c.Request.Context())
			c.JSON(http.StatusOK, gin.H{"results": results})
		},
	)

	// 6.2 艺术家简介拉取（MusicBrainz url-rels -> Wikidata -> Wikipedia zh/en，兜底 TheAudioDB）
	r.POST(
		"/api/admin/artist-profiles/:id/bio/fetch", func(c *gin.Context) {
			id, ok := parseAdminIDParam(c, "id")
			if !ok {
				return
			}
			var req artistprofile.BioFetchRequest
			if c.Request.ContentLength > 0 {
				if err := c.ShouldBindJSON(&req); err != nil {
					c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数格式错误"})
					return
				}
			}
			result, err := adminService.ArtistProfileService().FetchBio(c.Request.Context(), id, req)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			if result.Saved {
				adminService.InvalidateArtistAvatarCaches(c.Request.Context())
			}
			c.JSON(http.StatusOK, result)
		},
	)

	r.GET(
		"/api/admin/artist-profiles/:id/mb-aliases", func(c *gin.Context) {
			id, ok := parseAdminIDParam(c, "id")
			if !ok {
				return
			}
			forceRaw := c.Query("force_refresh")
			forceRefresh := forceRaw == "1" || forceRaw == "true"
			resp, err := adminService.FetchArtistMBAliasesWithOptions(
				c.Request.Context(), id, c.Query("mbid"), forceRefresh,
			)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusOK, resp)
		},
	)

	r.POST(
		"/api/admin/artist-profiles/:id/mb-aliases/import", func(c *gin.Context) {
			id, ok := parseAdminIDParam(c, "id")
			if !ok {
				return
			}
			var req struct {
				ArtistMBID    string                        `json:"artist_mbid"`
				CanonicalName string                        `json:"canonical_name"`
				Aliases       []admin.ImportArtistAliasItem `json:"aliases"`
			}
			if err := c.ShouldBindJSON(&req); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数格式错误"})
				return
			}
			imported, err := adminService.ImportArtistMBAliases(
				c.Request.Context(), id, req.ArtistMBID, req.CanonicalName, req.Aliases,
			)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusOK, gin.H{"status": "ok", "imported_count": imported})
		},
	)

	// 7. artist_alias 全量 CRUD 与待确认审批（写操作即时热刷新内存缓存）
	r.POST(
		"/api/admin/artist-aliases/backfill", func(c *gin.Context) {
			var req model.ArtistBackfillRequest
			if err := c.ShouldBindJSON(&req); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数格式错误"})
				return
			}
			report, err := adminService.BackfillArtistHistory(c.Request.Context(), req)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusOK, report)
		},
	)

	r.GET(
		"/api/admin/artist-aliases", func(c *gin.Context) {
			limit, offset := parseAdminPagination(c)
			res, err := adminService.ListArtistAliases(
				c.Request.Context(), c.Query("status"), c.Query("keyword"), limit, offset,
			)
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}
			c.JSON(
				http.StatusOK, gin.H{
					"items":         res.Items,
					"total":         res.Total,
					"pending_count": res.PendingCount,
					"limit":         limit,
					"offset":        offset,
				},
			)
		},
	)

	r.POST(
		"/api/admin/artist-aliases", func(c *gin.Context) {
			var item model.ArtistAlias
			if err := c.ShouldBindJSON(&item); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数格式错误"})
				return
			}
			saved, err := adminService.CreateArtistAlias(c.Request.Context(), &item)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusCreated, saved)
		},
	)

	r.PUT(
		"/api/admin/artist-aliases/:id", func(c *gin.Context) {
			id, ok := parseAdminIDParam(c, "id")
			if !ok {
				return
			}
			var fields map[string]any
			if err := c.ShouldBindJSON(&fields); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数格式错误"})
				return
			}
			updated, err := adminService.UpdateArtistAlias(c.Request.Context(), id, fields)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusOK, updated)
		},
	)

	r.DELETE(
		"/api/admin/artist-aliases/:id", func(c *gin.Context) {
			id, ok := parseAdminIDParam(c, "id")
			if !ok {
				return
			}
			if err := adminService.DeleteArtistAlias(c.Request.Context(), id); err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusOK, gin.H{"status": "ok"})
		},
	)

	// 8. album_alias 专辑别名管理（用于弹性消化 Apple Music 等本地化专辑译名；严禁物理 DELETE，仅支持软启停）
	r.GET(
		"/api/admin/albums/:id/aliases", func(c *gin.Context) {
			albumID, ok := parseAdminIDParam(c, "id")
			if !ok {
				return
			}
			items, err := model.ListAlbumAliasesByAlbumID(c.Request.Context(), albumID)
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusOK, gin.H{"items": items})
		},
	)

	r.POST(
		"/api/admin/albums/:id/aliases", func(c *gin.Context) {
			albumID, ok := parseAdminIDParam(c, "id")
			if !ok {
				return
			}
			var req struct {
				AliasTitle string `json:"alias_title"`
				Status     string `json:"status"`
			}
			if err := c.ShouldBindJSON(&req); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数格式错误"})
				return
			}
			album, err := model.GetAlbum(c.Request.Context(), albumID)
			if err != nil || album == nil || album.ID <= 0 {
				c.JSON(http.StatusNotFound, gin.H{"error": "专辑不存在"})
				return
			}
			alias := &model.AlbumAlias{
				AlbumID:        album.ID,
				AliasTitle:     req.AliasTitle,
				CanonicalTitle: album.Name,
				Source:         model.AlbumAliasSourceManual,
				Status:         req.Status,
			}
			if err := model.UpsertAlbumAlias(c.Request.Context(), alias, album.Artist); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			_ = cache.GetAlbumAliasCache().RefreshFromDB(c.Request.Context())
			if alias.Status == model.AlbumAliasStatusConfirmed {
				_, _ = model.ReplayUnappliedPlayRecordsForAlbum(c.Request.Context(), album.ID)
				_, _ = model.ApplyPendingFavoriteEventsForAlbum(c.Request.Context(), album.ID)
			}
			c.JSON(http.StatusCreated, alias)
		},
	)

	r.PUT(
		"/api/admin/album-aliases/:id/status", func(c *gin.Context) {
			id, ok := parseAdminIDParam(c, "id")
			if !ok {
				return
			}
			var req struct {
				Status string `json:"status"`
			}
			if err := c.ShouldBindJSON(&req); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数格式错误"})
				return
			}
			updated, err := model.SetAlbumAliasStatus(c.Request.Context(), id, req.Status)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			_ = cache.GetAlbumAliasCache().RefreshFromDB(c.Request.Context())
			if updated.Status == model.AlbumAliasStatusConfirmed {
				_, _ = model.ReplayUnappliedPlayRecordsForAlbum(c.Request.Context(), updated.AlbumID)
				_, _ = model.ApplyPendingFavoriteEventsForAlbum(c.Request.Context(), updated.AlbumID)
			}
			c.JSON(http.StatusOK, updated)
		},
	)

	r.DELETE(
		"/api/admin/album-aliases/:id", func(c *gin.Context) {
			id, ok := parseAdminIDParam(c, "id")
			if !ok {
				return
			}
			if err := model.DeleteAlbumAlias(c.Request.Context(), id); err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}
			_ = cache.GetAlbumAliasCache().RefreshFromDB(c.Request.Context())
			c.JSON(http.StatusOK, gin.H{"status": "ok"})
		},
	)
}
