package insight

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"go.uber.org/zap"
	"gorm.io/gorm"

	"github.com/vincentchyu/sonic-lens/common"
	"github.com/vincentchyu/sonic-lens/core/ai"
	"github.com/vincentchyu/sonic-lens/core/log"
	"github.com/vincentchyu/sonic-lens/internal/model"
)

const (
	factCheckTimeout               = 180 * time.Second
	factCheckAlbumLyricsBudget     = 3600
	factCheckAlbumTrackLyricsLimit = 350
	factCheckTrackLyricsLimit      = 4000
	factCheckDescriptionLimit      = 1000
)

var lrcTimestampRegexp = regexp.MustCompile(`\[\d{1,3}:\d{1,2}(?:[.:]\d{1,3})?\]`)

// cleanLyricsForFactCheck 移除 LRC 时间轴标签与空行；超长时采用头尾保留策略，
// 在不增加 token 预算的前提下同时锁死最易被引用和串台的开场句与结尾句。
func cleanLyricsForFactCheck(raw string, maxRunes int) string {
	if strings.TrimSpace(raw) == "" || maxRunes <= 0 {
		return ""
	}
	var lines []string
	for line := range strings.SplitSeq(raw, "\n") {
		cleaned := strings.TrimSpace(lrcTimestampRegexp.ReplaceAllString(line, ""))
		if cleaned == "" {
			continue
		}
		lines = append(lines, cleaned)
	}
	if len(lines) == 0 {
		return ""
	}
	joined := strings.Join(lines, "\n")
	runes := []rune(joined)
	if len(runes) <= maxRunes {
		return joined
	}

	const separator = "\n...\n"
	sepRunes := utf8.RuneCountInString(separator)
	if maxRunes <= sepRunes+4 {
		return truncateFeedbackTextAtBoundary(joined, maxRunes)
	}

	headBudget := (maxRunes - sepRunes) / 2
	tailBudget := maxRunes - sepRunes - headBudget
	head := strings.TrimSpace(string(runes[:headBudget]))
	tail := strings.TrimSpace(string(runes[len(runes)-tailBudget:]))
	return head + separator + tail
}

func resolveFactCheckProviderSelection(provider, modelName string) (ai.ResolvedProviderSelection, error) {
	trimmedProvider := strings.TrimSpace(provider)
	if trimmedProvider == "" {
		platforms := ai.GetConfiguredPlatforms()
		preferred := []common.AIModelPlatform{
			common.AIModelPlatformGemini,
			common.AIModelPlatformDoubao,
		}
		for _, candidate := range preferred {
			for _, p := range platforms {
				if p.ID == candidate {
					trimmedProvider = string(candidate)
					break
				}
			}
			if trimmedProvider != "" {
				break
			}
		}
		if trimmedProvider == "" {
			return ai.ResolvedProviderSelection{}, errors.New("未检测到可用的云端事实核查模型，请先配置 Gemini 或豆包")
		}
	}
	return ai.ResolveProviderSelection(
		ai.ProviderSelectionInput{
			Provider: trimmedProvider,
			Model:    modelName,
		},
	)
}

func buildInsightSectionsMap(
	summary string,
	backgroundInfo string,
	eraContext string,
	bySection map[string]string,
) map[string]string {
	sections := make(map[string]string, len(bySection)+3)
	if s := strings.TrimSpace(summary); s != "" {
		sections["analysis_summary"] = s
	}
	for k, v := range maps.All(bySection) {
		if trimmedKey := strings.TrimSpace(k); trimmedKey != "" {
			if trimmedVal := strings.TrimSpace(v); trimmedVal != "" {
				sections[trimmedKey] = trimmedVal
			}
		}
	}
	if s := strings.TrimSpace(backgroundInfo); s != "" {
		sections["background_info"] = s
	}
	if s := strings.TrimSpace(eraContext); s != "" {
		sections["era_context"] = s
	}
	return sections
}

func loadAlbumGroundTruth(ctx context.Context, albumID int64) ai.FactCheckGroundTruth {
	var gt ai.FactCheckGroundTruth
	if albumID <= 0 {
		return gt
	}
	if detail, err := model.GetAlbumWithTracks(ctx, albumID); err == nil && detail != nil {
		gt.ReleaseDate = strings.TrimSpace(detail.ReleaseDate)
		gt.Genre = strings.TrimSpace(detail.Genre)
		gt.Tracklist = make([]ai.FactCheckTrackItem, 0, len(detail.Tracks))
		usedRunes := 0
		for _, t := range detail.Tracks {
			if t == nil {
				continue
			}
			gt.Tracklist = append(
				gt.Tracklist, ai.FactCheckTrackItem{
					DiscNumber:  t.DiscNumber,
					TrackNumber: t.TrackNumber,
					Title:       strings.TrimSpace(t.Track),
					Duration:    t.Duration,
				},
			)
			if usedRunes >= factCheckAlbumLyricsBudget {
				continue
			}
			lyricsRec, lErr := model.GetTrackLyricsByLookup(
				ctx,
				model.TrackLyricsLookup{
					TrackID: t.ID,
					Artist:  detail.Artist,
					Album:   detail.Name,
					Track:   t.Track,
				},
			)
			if lErr != nil || lyricsRec == nil {
				continue
			}
			remaining := min(factCheckAlbumTrackLyricsLimit, factCheckAlbumLyricsBudget-usedRunes)
			cleaned := cleanLyricsForFactCheck(lyricsRec.LyricsOriginal, remaining)
			if cleaned == "" {
				continue
			}
			gt.Lyrics = append(
				gt.Lyrics, ai.FactCheckTrackLyrics{
					TrackNumber: t.TrackNumber,
					Title:       strings.TrimSpace(t.Track),
					Lyrics:      cleaned,
				},
			)
			usedRunes += utf8.RuneCountInString(cleaned)
		}
	}
	if neodbRec, err := model.GetAlbumNeoDBByAlbumID(ctx, albumID); err == nil && neodbRec != nil {
		if gt.ReleaseDate == "" {
			gt.ReleaseDate = strings.TrimSpace(neodbRec.ReleaseDate)
		}
		gt.Company = strings.TrimSpace(neodbRec.Company)
		gt.AlbumDescription = truncateFeedbackTextAtBoundary(neodbRec.Description, factCheckDescriptionLimit)
	}
	return gt
}

func loadTrackGroundTruth(ctx context.Context, insight *model.TrackInsight) ai.FactCheckGroundTruth {
	var gt ai.FactCheckGroundTruth
	if insight == nil {
		return gt
	}
	lyricsRec, err := model.GetTrackLyricsByLookup(
		ctx,
		model.TrackLyricsLookup{
			TrackID: insight.TrackID,
			Artist:  insight.Artist,
			Album:   insight.Album,
			Track:   insight.Track,
		},
	)
	if err == nil && lyricsRec != nil {
		if cleaned := cleanLyricsForFactCheck(lyricsRec.LyricsOriginal, factCheckTrackLyricsLimit); cleaned != "" {
			gt.Lyrics = []ai.FactCheckTrackLyrics{
				{
					Title:  strings.TrimSpace(insight.Track),
					Lyrics: cleaned,
				},
			}
		}
	}
	albumID := insight.AlbumID
	if albumID <= 0 && insight.TrackID > 0 {
		if ta, taErr := model.GetTrackAlbumByTrackID(
			ctx, insight.TrackID,
		); taErr == nil && ta != nil && ta.AlbumID > 0 {
			albumID = ta.AlbumID
		}
	}
	if albumID > 0 {
		if detail, aErr := model.GetAlbumWithTracks(ctx, albumID); aErr == nil && detail != nil {
			gt.ReleaseDate = strings.TrimSpace(detail.ReleaseDate)
			gt.Genre = strings.TrimSpace(detail.Genre)
		}
		if neodbRec, nErr := model.GetAlbumNeoDBByAlbumID(ctx, albumID); nErr == nil && neodbRec != nil {
			if gt.ReleaseDate == "" {
				gt.ReleaseDate = strings.TrimSpace(neodbRec.ReleaseDate)
			}
			gt.Company = strings.TrimSpace(neodbRec.Company)
			gt.AlbumDescription = truncateFeedbackTextAtBoundary(neodbRec.Description, factCheckDescriptionLimit)
		}
	}
	return gt
}

// FactCheckInsight 对指定曲目或专辑音眸执行只读事实核查：
// 确定性聚合本地曲序/歌词/元数据作为 Ground Truth，并交由云端模型输出局部 Diff 建议。
func (s *serviceImpl) FactCheckInsight(
	ctx context.Context,
	targetType common.AnalysisTargetType,
	insightID int64,
	provider string,
	modelName string,
) (*ai.FactCheckResult, error) {
	if insightID <= 0 {
		return nil, errors.New("无效的音眸 ID")
	}
	if targetType != common.AnalysisTargetTypeAlbum && targetType != common.AnalysisTargetTypeTrack {
		return nil, fmt.Errorf("不支持的核查对象类型: %s", targetType)
	}

	selection, err := resolveFactCheckProviderSelection(provider, modelName)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(modelName) != "" {
		if err := ai.ValidateModelAvailability(ctx, selection.Platform, selection.Model); err != nil {
			return nil, err
		}
	}
	llm, err := s.getLLMProvider(selection)
	if err != nil {
		return nil, err
	}
	checker, ok := llm.(ai.FactChecker)
	if !ok || checker == nil {
		return nil, fmt.Errorf("当前模型平台 %s 暂不支持事实核查，请选择 Gemini 或豆包等云端模型", selection.Platform)
	}

	req := ai.FactCheckRequest{
		TargetType:        targetType,
		InsightID:         insightID,
		RequestedProvider: provider,
		RequestedModel:    modelName,
	}

	switch targetType {
	case common.AnalysisTargetTypeAlbum:
		insight, gErr := model.GetAlbumInsightByID(ctx, insightID)
		if gErr != nil {
			if errors.Is(gErr, gorm.ErrRecordNotFound) {
				return nil, fmt.Errorf("未找到专辑音眸 #%d", insightID)
			}
			return nil, gErr
		}
		req.TargetKey = strconv.FormatInt(insight.AlbumID, 10)
		req.TargetTitle = strings.TrimSpace(insight.Artist + " - " + insight.Album)
		req.Artist = insight.Artist
		req.Album = insight.Album
		req.InsightLLMProvider = insight.LLMProvider
		req.Sections = buildInsightSectionsMap(
			insight.AnalysisSummary,
			insight.BackgroundInfo,
			insight.EraContext,
			insight.AnalysisBySection,
		)
		req.GroundTruth = loadAlbumGroundTruth(ctx, insight.AlbumID)

	case common.AnalysisTargetTypeTrack:
		insight, gErr := model.GetTrackInsightByID(ctx, insightID)
		if gErr != nil {
			if errors.Is(gErr, gorm.ErrRecordNotFound) {
				return nil, fmt.Errorf("未找到曲目音眸 #%d", insightID)
			}
			return nil, gErr
		}
		req.TargetKey = fmt.Sprintf("%s - %s - %s", insight.Artist, insight.Album, insight.Track)
		req.TargetTitle = strings.TrimSpace(insight.Artist + " - " + insight.Track)
		req.Artist = insight.Artist
		req.Album = insight.Album
		req.Track = insight.Track
		req.InsightLLMProvider = insight.LLMProvider
		req.Sections = buildInsightSectionsMap(
			insight.AnalysisSummary,
			insight.BackgroundInfo,
			insight.EraContext,
			insight.AnalysisBySection,
		)
		req.GroundTruth = loadTrackGroundTruth(ctx, insight)
	}

	if len(req.Sections) == 0 {
		return &ai.FactCheckResult{
			Verdict:         "pass",
			Summary:         "当前音眸暂无可核查的正文内容。",
			Issues:          []ai.FactCheckIssue{},
			CheckerProvider: string(selection.Platform) + ":" + selection.Model,
		}, nil
	}

	checkCtx, cancel := context.WithTimeout(ctx, factCheckTimeout)
	defer cancel()

	res, err := checker.FactCheck(checkCtx, req)
	if err != nil {
		return nil, err
	}
	if err := res.Validate(); err != nil {
		return nil, err
	}

	log.Info(
		ctx,
		"完成音眸事实核查",
		zap.String("target_type", string(targetType)),
		zap.Int64("insight_id", insightID),
		zap.String("checker", res.CheckerProvider),
		zap.String("verdict", res.Verdict),
		zap.Int("issue_count", len(res.Issues)),
	)
	return res, nil
}
