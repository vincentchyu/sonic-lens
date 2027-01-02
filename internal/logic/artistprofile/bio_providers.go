package artistprofile

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.uploadedlobster.com/mbtypes"

	"github.com/vincentchyu/sonic-lens/common"
	"github.com/vincentchyu/sonic-lens/core/musicbrainz"
	"github.com/vincentchyu/sonic-lens/core/theaudiodb"
	"github.com/vincentchyu/sonic-lens/core/wikipedia"
	"github.com/vincentchyu/sonic-lens/internal/model"
)

// BioCandidate 描述外部简介源返回的单条标准化候选简介。
type BioCandidate struct {
	Source    common.ArtistBioSource   `json:"source"`
	Lang      string                   `json:"lang"`
	Title     string                   `json:"title,omitempty"`
	Bio       string                   `json:"bio"`
	SourceURL string                   `json:"source_url,omitempty"`
	Infobox   *wikipedia.ArtistInfobox `json:"infobox,omitempty"`
}

// BioSourceError 记录某个简介源在多源级联中的失败或跳过原因。
type BioSourceError struct {
	Source string `json:"source"`
	Reason string `json:"reason"`
}

// BioFetchRequest 描述管理员发起的单次艺术家简介拉取/保存请求。
type BioFetchRequest struct {
	Save   bool   `json:"save"`
	Source string `json:"source,omitempty"` // 可选：强制指定使用 wikipedia_zh / wikipedia_en / theaudiodb
}

// BioFetchResult 描述艺术家简介拉取或保存的结果。
type BioFetchResult struct {
	ProfileID    int64            `json:"profile_id"`
	ArtistName   string           `json:"artist_name"`
	ArtistMBID   string           `json:"artist_mbid,omitempty"`
	Saved        bool             `json:"saved"`
	Selected     *BioCandidate    `json:"selected,omitempty"`
	Candidates   []BioCandidate   `json:"candidates"`
	SourceErrors []BioSourceError `json:"source_errors,omitempty"`
	BioUpdatedAt string           `json:"bio_updated_at,omitempty"`
	Status       string           `json:"status"` // ok / not_found
	Message      string           `json:"message,omitempty"`
}

// BioFetcher 定义依赖注入点，方便单测替身覆盖外部网络调用。
type BioFetcher struct {
	LookupURLRels     func(ctx context.Context, mbid string) ([]string, error)
	ResolveSitelinks  func(ctx context.Context, qid string) (map[string]string, error)
	FetchWikiSummary  func(ctx context.Context, lang, title string) (*wikipedia.SummaryResult, error)
	FetchWikiInfobox  func(ctx context.Context, lang, title string) (*wikipedia.ArtistInfobox, error)
	LookupAudioDBMBID func(ctx context.Context, mbid string) (*theaudiodb.Artist, error)
	SearchAudioDBName func(ctx context.Context, name string) (*theaudiodb.Artist, error)
}

var defaultBioFetcherFactory = newDefaultBioFetcher

func newDefaultBioFetcher() BioFetcher {
	wikiClient := wikipedia.NewClient()
	audioDBClient := theaudiodb.NewClient()
	return BioFetcher{
		LookupURLRels: func(ctx context.Context, mbid string) ([]string, error) {
			artist, err := musicbrainz.LookupArtistWithURLRels(ctx, mbtypes.MBID(mbid))
			if err != nil {
				return nil, err
			}
			urls := make([]string, 0, len(artist.Relations))
			for _, rel := range artist.Relations {
				if rel.URL != nil && strings.TrimSpace(rel.URL.Resource) != "" {
					urls = append(urls, strings.TrimSpace(rel.URL.Resource))
				}
			}
			return urls, nil
		},
		ResolveSitelinks:  wikiClient.ResolveWikidataSitelinks,
		FetchWikiSummary:  wikiClient.FetchSummary,
		FetchWikiInfobox:  wikiClient.FetchInfobox,
		LookupAudioDBMBID: audioDBClient.LookupArtistByMBID,
		SearchAudioDBName: audioDBClient.SearchArtistByName,
	}
}

// FetchBio 级联查询 MusicBrainz -> Wikidata -> Wikipedia（优先中文，回落英文），
// 并在无结果或无 MBID 时回落 TheAudioDB 免费源；当 save=true 时将选中候选写入 artist_profile。
func (s *service) FetchBio(ctx context.Context, profileID int64, req BioFetchRequest) (*BioFetchResult, error) {
	profile, err := model.GetArtistProfileByID(ctx, profileID)
	if err != nil {
		return nil, fmt.Errorf("未找到艺术家档案: %w", err)
	}

	mbid := strings.TrimSpace(profile.ArtistMBID)
	artistName := strings.TrimSpace(profile.ArtistName)
	fetcher := defaultBioFetcherFactory()

	res := &BioFetchResult{
		ProfileID:  profile.ID,
		ArtistName: artistName,
		ArtistMBID: mbid,
		Candidates: make([]BioCandidate, 0),
	}

	// 1. 有 MBID 时优先走 MusicBrainz url-rels -> Wikidata -> Wikipedia (zh / en)
	if mbid != "" {
		wikiCandidates, wikiErrs := fetchWikipediaCandidatesFromMBID(ctx, fetcher, mbid)
		res.Candidates = append(res.Candidates, wikiCandidates...)
		res.SourceErrors = append(res.SourceErrors, wikiErrs...)
	} else {
		res.SourceErrors = append(
			res.SourceErrors, BioSourceError{
				Source: "wikipedia",
				Reason: "档案未绑定 artist_mbid，跳过 MusicBrainz → Wikidata → Wikipedia 查询",
			},
		)
	}

	// 2. 兜底查询 TheAudioDB（优先 MBID，回落名称）
	tadbCand, tadbErr := fetchTheAudioDBCandidate(ctx, fetcher, mbid, artistName)
	if tadbErr != nil {
		res.SourceErrors = append(
			res.SourceErrors, BioSourceError{
				Source: string(common.ArtistBioSourceTheAudioDB),
				Reason: tadbErr.Error(),
			},
		)
	} else if tadbCand != nil {
		res.Candidates = append(res.Candidates, *tadbCand)
	}

	if len(res.Candidates) == 0 {
		res.Status = "not_found"
		res.Message = "未从 Wikipedia 或 TheAudioDB 找到可用简介"
		return res, nil
	}

	selected := pickPreferredBioCandidate(res.Candidates, common.ParseArtistBioSource(req.Source))
	res.Selected = &selected
	res.Status = "ok"

	if req.Save {
		bioMeta := ""
		if selected.Infobox != nil && !selected.Infobox.IsEmpty() {
			if encoded, marshalErr := json.Marshal(selected.Infobox); marshalErr == nil {
				bioMeta = string(encoded)
			}
		}
		updated, updateErr := model.UpdateArtistProfileBio(
			ctx, profile.ID, selected.Bio, string(selected.Source), selected.SourceURL, bioMeta,
		)
		if updateErr != nil {
			return nil, fmt.Errorf("保存艺术家简介失败: %w", updateErr)
		}
		res.Saved = true
		if updated.BioUpdatedAt != nil && !updated.BioUpdatedAt.IsZero() {
			res.BioUpdatedAt = updated.BioUpdatedAt.Format(time.DateTime)
		}
	}
	return res, nil
}

func fetchWikipediaCandidatesFromMBID(ctx context.Context, fetcher BioFetcher, mbid string) (
	[]BioCandidate, []BioSourceError,
) {
	var errs []BioSourceError
	urls, err := fetcher.LookupURLRels(ctx, mbid)
	if err != nil {
		return nil, []BioSourceError{{Source: "musicbrainz", Reason: err.Error()}}
	}

	// 收集候选词条标题：优先 Wikidata sitelinks，同时兼容直挂在 MusicBrainz 上的 Wikipedia URL。
	titlesByLang := make(map[string]string, 2)
	var wikidataQID string
	for _, rawURL := range urls {
		if qid, ok := wikipedia.ExtractWikidataQID(rawURL); ok && wikidataQID == "" {
			wikidataQID = qid
			continue
		}
		if lang, title, ok := wikipedia.ExtractWikipediaArticle(rawURL); ok {
			if (lang == "zh" || lang == "en") && titlesByLang[lang] == "" {
				titlesByLang[lang] = title
			}
		}
	}

	if wikidataQID != "" {
		sitelinks, sitelinkErr := fetcher.ResolveSitelinks(ctx, wikidataQID)
		if sitelinkErr != nil {
			errs = append(errs, BioSourceError{Source: "wikidata", Reason: sitelinkErr.Error()})
		} else {
			for _, lang := range []string{"zh", "en"} {
				if t := strings.TrimSpace(sitelinks[lang]); t != "" && titlesByLang[lang] == "" {
					titlesByLang[lang] = t
				}
			}
		}
	}

	if len(titlesByLang) == 0 {
		errs = append(
			errs, BioSourceError{Source: "wikipedia", Reason: "MusicBrainz 关联中未找到 Wikidata/Wikipedia 词条"},
		)
		return nil, errs
	}

	candidates := make([]BioCandidate, 0, len(titlesByLang))
	for _, lang := range []string{"zh", "en"} {
		title := titlesByLang[lang]
		if title == "" {
			continue
		}
		summary, sumErr := fetcher.FetchWikiSummary(ctx, lang, title)
		if sumErr != nil {
			if !errors.Is(sumErr, wikipedia.ErrNotFound) {
				errs = append(errs, BioSourceError{Source: "wikipedia_" + lang, Reason: sumErr.Error()})
			}
			continue
		}
		if summary == nil || strings.TrimSpace(summary.Extract) == "" {
			continue
		}
		src := common.ArtistBioSourceWikipediaEN
		if lang == "zh" {
			src = common.ArtistBioSourceWikipediaZH
		}
		var infobox *wikipedia.ArtistInfobox
		if fetcher.FetchWikiInfobox != nil {
			if box, boxErr := fetcher.FetchWikiInfobox(
				ctx, lang, title,
			); boxErr == nil && box != nil && !box.IsEmpty() {
				infobox = box
			}
		}
		candidates = append(
			candidates, BioCandidate{
				Source:    src,
				Lang:      lang,
				Title:     summary.Title,
				Bio:       strings.TrimSpace(summary.Extract),
				SourceURL: summary.PageURL,
				Infobox:   infobox,
			},
		)
	}
	return candidates, errs
}

func fetchTheAudioDBCandidate(ctx context.Context, fetcher BioFetcher, mbid, artistName string) (*BioCandidate, error) {
	var artist *theaudiodb.Artist
	var err error
	if mbid != "" {
		artist, err = fetcher.LookupAudioDBMBID(ctx, mbid)
	}
	if artist == nil && artistName != "" {
		artist, err = fetcher.SearchAudioDBName(ctx, artistName)
	}
	if err != nil {
		return nil, err
	}
	if artist == nil {
		return nil, theaudiodb.ErrNotFound
	}
	bio, lang := artist.BestBio()
	if bio == "" {
		return nil, theaudiodb.ErrNotFound
	}
	return &BioCandidate{
		Source:    common.ArtistBioSourceTheAudioDB,
		Lang:      cmp.Or(lang, "en"),
		Title:     strings.TrimSpace(artist.StrArtist),
		Bio:       bio,
		SourceURL: artist.PageURL(),
	}, nil
}

func pickPreferredBioCandidate(candidates []BioCandidate, preferred common.ArtistBioSource) BioCandidate {
	if preferred != "" {
		for _, c := range candidates {
			if c.Source == preferred {
				return c
			}
		}
	}
	priority := []common.ArtistBioSource{
		common.ArtistBioSourceWikipediaZH,
		common.ArtistBioSourceTheAudioDB,
		common.ArtistBioSourceWikipediaEN,
	}
	for _, src := range priority {
		for _, c := range candidates {
			if c.Source == src {
				// 若 TheAudioDB 仅返回英文而存在 Wikipedia 英文摘要，则更偏向 Wikipedia 英文。
				if src == common.ArtistBioSourceTheAudioDB && c.Lang != "zh" {
					continue
				}
				return c
			}
		}
	}
	return candidates[0]
}
