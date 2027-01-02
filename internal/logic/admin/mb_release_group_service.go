package admin

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"go.uploadedlobster.com/mbtypes"
	"go.uploadedlobster.com/musicbrainzws2"

	"github.com/vincentchyu/sonic-lens/core/musicbrainz"
)

// MBReleaseGroupCandidate 描述 MusicBrainz Release Group（作品组）候选摘要。
type MBReleaseGroupCandidate struct {
	MBID             string   `json:"mbid"`
	Title            string   `json:"title"`
	PrimaryType      string   `json:"primary_type"`
	SecondaryTypes   []string `json:"secondary_types"`
	FirstReleaseDate string   `json:"first_release_date"`
	Artist           string   `json:"artist"`
	Disambiguation   string   `json:"disambiguation"`
	Score            int      `json:"score"`
}

// MBReleaseSummary 描述用于版本对比表的单条 MusicBrainz Release 结构化摘要。
type MBReleaseSummary struct {
	MBID             string   `json:"mbid"`
	Title            string   `json:"title"`
	Name             string   `json:"name"`
	Status           string   `json:"status"`
	Date             string   `json:"date"`
	Country          string   `json:"country"`
	FormatSummary    string   `json:"format_summary"`
	TracksSummary    string   `json:"tracks_summary"`
	DiscCount        int      `json:"disc_count"`
	TotalTracks      int      `json:"total_tracks"`
	Labels           []string `json:"labels"`
	Barcode          string   `json:"barcode"`
	ReleaseGroupMBID string   `json:"release_group_mbid"`
	JSONData         string   `json:"json_data"`
}

func formatArtistCredit(credits musicbrainzws2.ArtistCredit) string {
	if len(credits) == 0 {
		return ""
	}
	var b strings.Builder
	for _, c := range credits {
		name := cmp.Or(strings.TrimSpace(c.Name), strings.TrimSpace(c.Artist.Name))
		if name != "" {
			b.WriteString(name)
		}
		if c.JoinPhrase != "" {
			b.WriteString(c.JoinPhrase)
		}
	}
	return strings.TrimSpace(b.String())
}

// summarizeMBMedia 将 Media 列表汇总为接近 MusicBrainz 官网风格的格式摘要与轨数摘要（如 3×Digital Media、11 + 11 + 12）。
func summarizeMBMedia(media musicbrainzws2.MediaList) (
	formatSummary, tracksSummary string, discCount, totalTracks int,
) {
	if len(media) == 0 {
		return "", "", 0, 0
	}
	formatOrder := make([]string, 0, len(media))
	formatCounts := make(map[string]int, len(media))
	trackParts := make([]string, 0, len(media))

	for _, m := range media {
		discCount++
		f := cmp.Or(strings.TrimSpace(m.Format), "Unknown")
		if _, seen := formatCounts[f]; !seen {
			formatOrder = append(formatOrder, f)
		}
		formatCounts[f]++

		tc := m.TrackCount
		if tc == 0 && len(m.Tracks) > 0 {
			tc = len(m.Tracks)
		}
		totalTracks += tc
		trackParts = append(trackParts, strconv.Itoa(tc))
	}

	formatParts := make([]string, 0, len(formatOrder))
	for _, f := range formatOrder {
		cnt := formatCounts[f]
		if cnt > 1 {
			formatParts = append(formatParts, fmt.Sprintf("%d×%s", cnt, f))
		} else {
			formatParts = append(formatParts, f)
		}
	}
	return strings.Join(formatParts, " + "), strings.Join(trackParts, " + "), discCount, totalTracks
}

func extractMBLabels(labelInfo []musicbrainzws2.LabelInfo) []string {
	if len(labelInfo) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(labelInfo))
	out := make([]string, 0, len(labelInfo))
	for _, li := range labelInfo {
		name := strings.TrimSpace(li.Label.Name)
		if name == "" {
			continue
		}
		if _, dup := seen[name]; dup {
			continue
		}
		seen[name] = struct{}{}
		out = append(out, name)
	}
	return out
}

func buildMBReleaseSummary(r musicbrainzws2.Release, fallbackGroupMBID string) MBReleaseSummary {
	formatSummary, tracksSummary, discCount, totalTracks := summarizeMBMedia(r.Media)
	groupMBID := fallbackGroupMBID
	if r.ReleaseGroup != nil && strings.TrimSpace(string(r.ReleaseGroup.ID)) != "" {
		groupMBID = string(r.ReleaseGroup.ID)
	}
	raw, _ := json.Marshal(r)
	return MBReleaseSummary{
		MBID:             string(r.ID),
		Title:            r.Title,
		Name:             r.Title,
		Status:           r.Status,
		Date:             r.Date.String(),
		Country:          string(r.CountryCode),
		FormatSummary:    formatSummary,
		TracksSummary:    tracksSummary,
		DiscCount:        discCount,
		TotalTracks:      totalTracks,
		Labels:           extractMBLabels(r.LabelInfo),
		Barcode:          string(r.Barcode),
		ReleaseGroupMBID: groupMBID,
		JSONData:         string(raw),
	}
}

func escapeMBLucene(value string) string {
	return strings.ReplaceAll(strings.TrimSpace(value), `"`, `\"`)
}

// SearchMBReleaseGroups 按艺人+专辑（或自由关键词）搜索 MusicBrainz Release Group 候选列表。
func (s *Service) SearchMBReleaseGroups(ctx context.Context, artist, album, keyword string) (
	[]MBReleaseGroupCandidate, error,
) {
	kw := strings.TrimSpace(keyword)
	cleanAlbum := strings.TrimSpace(album)
	cleanArtist := strings.TrimSpace(artist)

	queries := make([]string, 0, 2)
	if kw != "" {
		esc := escapeMBLucene(kw)
		queries = append(queries, fmt.Sprintf(`releasegroup:"%s"`, esc))
	} else {
		if cleanAlbum == "" && cleanArtist == "" {
			return nil, errors.New("请提供专辑名、艺人名或搜索关键词")
		}
		if cleanAlbum != "" && cleanArtist != "" {
			queries = append(
				queries, fmt.Sprintf(
					`releasegroup:"%s" AND artist:"%s"`, escapeMBLucene(cleanAlbum), escapeMBLucene(cleanArtist),
				),
			)
		}
		if cleanAlbum != "" {
			queries = append(queries, fmt.Sprintf(`releasegroup:"%s"`, escapeMBLucene(cleanAlbum)))
		}
	}

	var result musicbrainzws2.SearchReleaseGroupsResult
	var lastErr error
	for _, q := range queries {
		res, err := musicbrainz.SearchReleaseGroups(
			ctx,
			musicbrainzws2.SearchFilter{Query: q},
			musicbrainzws2.Paginator{Limit: 8, Offset: 0},
		)
		if err != nil {
			lastErr = err
			continue
		}
		if len(res.ReleaseGroups) > 0 {
			result = res
			lastErr = nil
			break
		}
		result = res
	}
	if lastErr != nil && len(result.ReleaseGroups) == 0 {
		return nil, fmt.Errorf("搜索 MusicBrainz Release Group 失败: %w", lastErr)
	}

	candidates := make([]MBReleaseGroupCandidate, 0, len(result.ReleaseGroups))
	for _, rg := range result.ReleaseGroups {
		candidates = append(
			candidates, MBReleaseGroupCandidate{
				MBID:             string(rg.ID),
				Title:            rg.Title,
				PrimaryType:      rg.PrimaryType,
				SecondaryTypes:   rg.SecondaryTypes,
				FirstReleaseDate: rg.FirstReleaseDate.String(),
				Artist:           formatArtistCredit(rg.ArtistCredit),
				Disambiguation:   rg.Disambiguation,
				Score:            rg.Score,
			},
		)
	}
	return candidates, nil
}

// ListReleasesByReleaseGroup 按 Release Group MBID 优先读取 core/musicbrainz 统一 7 天缓存展开全部发行版。
func (s *Service) ListReleasesByReleaseGroup(ctx context.Context, releaseGroupMBID string) ([]MBReleaseSummary, error) {
	items, _, err := s.ListReleasesByReleaseGroupWithOptions(ctx, releaseGroupMBID, false)
	return items, err
}

// ListReleasesByReleaseGroupWithOptions 通过 core/musicbrainz 统一缓存网关展开作品组发行版；
// forceRefresh=true 时跳过缓存重新向 MusicBrainz 拉取并刷新 TTL。
func (s *Service) ListReleasesByReleaseGroupWithOptions(
	ctx context.Context, releaseGroupMBID string, forceRefresh bool,
) ([]MBReleaseSummary, bool, error) {
	rgMBID := strings.TrimSpace(releaseGroupMBID)
	if rgMBID == "" {
		return nil, false, errors.New("release_group mbid 不能为空")
	}
	var fromCache bool
	lookupCtx := musicbrainz.WithCacheObserver(ctx, &fromCache)
	if forceRefresh {
		lookupCtx = musicbrainz.WithForceRefresh(lookupCtx)
	}
	res, err := musicbrainz.BrowseReleasesByReleaseGroup(lookupCtx, mbtypes.MBID(rgMBID), 50)
	if err != nil {
		return nil, false, fmt.Errorf("展开 Release Group %s 发行版失败: %w", rgMBID, err)
	}
	items := make([]MBReleaseSummary, 0, len(res.Releases))
	for _, r := range res.Releases {
		items = append(items, buildMBReleaseSummary(r, rgMBID))
	}
	return items, fromCache, nil
}
