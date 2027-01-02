package wikipedia

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

// ArtistInfobox 保存从 Wikipedia 导语区右侧信息框提取的结构化艺术家档案。
type ArtistInfobox struct {
	Type           string   `json:"type,omitempty"`
	Aliases        []string `json:"aliases,omitempty"`
	Nationality    string   `json:"nationality,omitempty"`
	Origin         string   `json:"origin,omitempty"`
	Genres         []string `json:"genres,omitempty"`
	Instruments    []string `json:"instruments,omitempty"`
	YearsActive    string   `json:"years_active,omitempty"`
	Labels         []string `json:"labels,omitempty"`
	CurrentMembers []string `json:"current_members,omitempty"`
	PastMembers    []string `json:"past_members,omitempty"`
}

// IsEmpty 判断结构化信息框是否未提取到任何有效字段。
func (b *ArtistInfobox) IsEmpty() bool {
	if b == nil {
		return true
	}
	return b.Type == "" &&
		len(b.Aliases) == 0 &&
		b.Nationality == "" &&
		b.Origin == "" &&
		len(b.Genres) == 0 &&
		len(b.Instruments) == 0 &&
		b.YearsActive == "" &&
		len(b.Labels) == 0 &&
		len(b.CurrentMembers) == 0 &&
		len(b.PastMembers) == 0
}

var (
	reHTMLComment = regexp.MustCompile(`(?s)<!--.*?-->`)
	reRefTag      = regexp.MustCompile(`(?is)<ref[^>]*>.*?</ref>|<ref[^/>]*/>`)
	reBRTag       = regexp.MustCompile(`(?i)<br\s*/?>`)
	reHTMLTag     = regexp.MustCompile(`(?s)<[^>]+>`)
	reWikiLink    = regexp.MustCompile(`\[\[([^\]|]+)(?:\|([^\]]+))?\]\]`)
	reBoldItalic  = regexp.MustCompile(`'{2,}`)
	reMultiSpace  = regexp.MustCompile(`[ \t\r\f\v]+`)
)

// FetchInfobox 调用 MediaWiki Action API (action=parse, section=0) 拉取并解析词条的艺术家 Infobox。
// 当 lang 为 zh 时会自动传入 variant=zh-cn，优先返回简体中文文本。
func (c *Client) FetchInfobox(ctx context.Context, lang, title string) (*ArtistInfobox, error) {
	lang = strings.ToLower(strings.TrimSpace(lang))
	title = strings.TrimSpace(title)
	if lang == "" || title == "" {
		return nil, fmt.Errorf("wikipedia infobox 需要非空语言与词条标题")
	}
	baseHost := c.wikiHostPattern
	if strings.Contains(baseHost, "%s") {
		baseHost = fmt.Sprintf(baseHost, lang)
	}

	q := url.Values{}
	q.Set("action", "parse")
	q.Set("page", title)
	q.Set("prop", "wikitext")
	q.Set("section", "0")
	q.Set("redirects", "1")
	q.Set("format", "json")
	if lang == "zh" {
		q.Set("variant", "zh-cn")
	}

	endpoint := fmt.Sprintf("%s/w/api.php?%s", strings.TrimRight(baseHost, "/"), q.Encode())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("构造 Wikipedia parse 请求失败: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", defaultUserAgent)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("请求 Wikipedia(%s) parse 失败: %w", lang, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil, ErrNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Wikipedia(%s) parse 返回 HTTP %d", lang, resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return nil, fmt.Errorf("读取 Wikipedia(%s) parse 响应失败: %w", lang, err)
	}

	var payload struct {
		Parse struct {
			Wikitext struct {
				Content string `json:"*"`
			} `json:"wikitext"`
		} `json:"parse"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("解析 Wikipedia(%s) parse 响应失败: %w", lang, err)
	}

	wikitext := strings.TrimSpace(payload.Parse.Wikitext.Content)
	if wikitext == "" {
		return nil, ErrNotFound
	}
	box := ParseArtistInfobox(wikitext)
	if box == nil || box.IsEmpty() {
		return nil, ErrNotFound
	}
	return box, nil
}

// ParseArtistInfobox 从 MediaWiki section=0 Wikitext 中提取艺术家/乐队 Infobox 关键字段。
// 支持递归合并 {{Infobox person}} / {{艺人}} 中通过 module/module2/module3 嵌入的音乐子模板（如「音乐生涯」）。
func ParseArtistInfobox(wikitext string) *ArtistInfobox {
	block := extractInfoboxBlock(wikitext)
	if block == "" {
		return nil
	}
	fields := parseTemplateFields(block)
	if len(fields) == 0 {
		return nil
	}
	mergeEmbeddedModules(fields, 0)

	box := &ArtistInfobox{}
	box.Type = normalizeArtistType(
		firstField(
			fields, "background", "type", "类型", "類型", "背景", "职业", "職業", "occupation",
		),
	)
	box.Aliases = splitCleanedList(
		firstField(
			fields, "alias", "other_names", "other_name", "nickname", "别名", "別名", "昵称", "暱稱",
		),
	)
	box.Nationality = cleanInlineText(firstField(fields, "nationality", "国籍", "國籍", "country"))
	box.Origin = cleanInlineText(
		firstField(
			fields, "origin", "出道地点", "出道地點", "origin_place", "birth_place", "born_place", "出生地点",
			"出生地點", "籍贯", "籍貫",
		),
	)
	box.Genres = splitCleanedList(
		firstField(
			fields, "genre", "genres", "music_genre", "music_type", "音乐类型", "音樂類型", "类型", "流派",
		),
	)
	box.Instruments = splitCleanedList(
		firstField(
			fields, "instrument", "instruments", "演奏乐器", "演奏樂器", "乐器", "樂器",
		),
	)
	box.YearsActive = cleanInlineText(
		firstField(
			fields, "years_active", "yearsactive", "active", "活跃年代", "活躍年代", "出道时间", "出道時間",
		),
	)
	box.Labels = splitCleanedList(
		firstField(
			fields, "label", "labels", "record_label", "record label", "唱片公司", "厂牌", "廠牌",
		),
	)
	box.CurrentMembers = splitCleanedList(
		firstField(
			fields, "current_members", "members", "现任成员", "現任成員", "成员", "成員",
		),
	)
	box.PastMembers = splitCleanedList(
		firstField(
			fields, "past_members", "former_members", "已离开成员", "已離開成員", "过往成员", "前成员",
		),
	)

	if box.IsEmpty() {
		return nil
	}
	return box
}

func firstField(fields map[string]string, keys ...string) string {
	for _, k := range keys {
		if v := strings.TrimSpace(fields[k]); v != "" {
			return v
		}
	}
	return ""
}

// mergeEmbeddedModules 递归解析并合并 module / module2 / module3 / subtemplate 等嵌入子模板中的音乐档案字段。
// 内置深度上限、总展开次数上限与子模板去重三重退出守卫，避免异常 Wikitext 引发递归放大。
func mergeEmbeddedModules(fields map[string]string, depth int) {
	seen := make(map[string]struct{})
	remaining := 8
	mergeEmbeddedModulesBounded(fields, depth, seen, &remaining)
}

func mergeEmbeddedModulesBounded(fields map[string]string, depth int, seen map[string]struct{}, remaining *int) {
	if depth >= 3 || *remaining <= 0 || len(fields) == 0 {
		return
	}
	moduleKeys := []string{"module", "module1", "module2", "module3", "module4", "subtemplate", "embed"}
	isModuleKey := func(k string) bool {
		for _, mk := range moduleKeys {
			if k == mk {
				return true
			}
		}
		return false
	}
	for _, mk := range moduleKeys {
		raw, ok := fields[mk]
		if !ok || !strings.Contains(raw, "{{") {
			continue
		}
		pos := 0
		for pos < len(raw) && *remaining > 0 {
			start := strings.Index(raw[pos:], "{{")
			if start < 0 {
				break
			}
			absStart := pos + start
			end := findMatchingTemplateEnd(raw, absStart)
			if end < 0 {
				break
			}
			subInner := strings.TrimSpace(raw[absStart+2 : end])
			pos = end + 2
			if subInner == "" {
				continue
			}
			subNamePart, _, _ := strings.Cut(subInner, "|")
			subName := strings.ToLower(strings.TrimSpace(subNamePart))
			// 仅展开艺术家/音乐信息框子模板，忽略 {{Listen|type=speech}} 等非档案模块。
			if !isArtistInfoboxName(subName) {
				continue
			}
			if _, dup := seen[subInner]; dup {
				continue
			}
			seen[subInner] = struct{}{}
			*remaining--

			subFields := parseTemplateFields(subInner)
			if len(subFields) == 0 {
				continue
			}
			mergeEmbeddedModulesBounded(subFields, depth+1, seen, remaining)
			for k, v := range subFields {
				if isModuleKey(k) {
					continue
				}
				if _, exists := fields[k]; !exists && strings.TrimSpace(v) != "" {
					fields[k] = v
				}
			}
		}
	}
}

func normalizeArtistType(raw string) string {
	cleaned := cleanInlineText(raw)
	switch strings.ToLower(cleaned) {
	case "group_or_band", "band", "group":
		return "乐队"
	case "solo_singer", "singer", "vocalist":
		return "歌手"
	case "non_vocal_instrumentalist", "instrumentalist":
		return "器乐演奏者"
	case "non_performing_personnel":
		return "幕后音乐人"
	case "classical_ensemble":
		return "古典乐团"
	default:
		return cleaned
	}
}

func extractInfoboxBlock(wikitext string) string {
	wikitext = reHTMLComment.ReplaceAllString(wikitext, "")
	pos := 0
	for pos < len(wikitext) {
		start := strings.Index(wikitext[pos:], "{{")
		if start < 0 {
			return ""
		}
		absStart := pos + start
		end := findMatchingTemplateEnd(wikitext, absStart)
		if end < 0 {
			return ""
		}
		inner := wikitext[absStart+2 : end]
		namePart, _, _ := strings.Cut(inner, "|")
		name := strings.ToLower(strings.TrimSpace(namePart))
		if isArtistInfoboxName(name) {
			return inner
		}
		pos = absStart + 2
	}
	return ""
}

func isArtistInfoboxName(name string) bool {
	// 精确匹配中文维基极常用的简短模板名（如 {{艺人|...}} / {{藝人|...}}）。
	switch name {
	case "艺人", "藝人", "歌手", "乐队", "樂隊", "音乐家", "音樂家", "演员", "演員":
		return true
	}
	keywords := []string{
		"infobox musical artist",
		"infobox musician",
		"infobox singer",
		"infobox band",
		"infobox entertainer",
		"infobox chinese-language singer",
		"infobox person",
		"艺人信息框",
		"藝人資訊框",
		"樂隊",
		"乐队",
		"音乐家",
		"音樂家",
		"infobox",
	}
	for _, kw := range keywords {
		if strings.Contains(name, kw) {
			if kw == "infobox" &&
				!strings.Contains(name, "artist") &&
				!strings.Contains(name, "music") &&
				!strings.Contains(name, "band") &&
				!strings.Contains(name, "singer") &&
				!strings.Contains(name, "entertainer") &&
				!strings.Contains(name, "person") {
				continue
			}
			return true
		}
	}
	return false
}

func findMatchingTemplateEnd(s string, start int) int {
	depth := 0
	for i := start; i < len(s)-1; i++ {
		if s[i] == '{' && s[i+1] == '{' {
			depth++
			i++
		} else if s[i] == '}' && s[i+1] == '}' {
			depth--
			if depth == 0 {
				return i
			}
			i++
		}
	}
	return -1
}

func parseTemplateFields(inner string) map[string]string {
	parts := splitTopLevelPipes(inner)
	if len(parts) <= 1 {
		return nil
	}
	fields := make(map[string]string, len(parts)-1)
	for _, part := range parts[1:] {
		k, v, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(k))
		if key == "" {
			continue
		}
		val := strings.TrimSpace(v)
		if val != "" {
			fields[key] = val
		}
	}
	return fields
}

func splitTopLevelPipes(s string) []string {
	var parts []string
	var braceDepth, bracketDepth int
	last := 0
	for i := 0; i < len(s); i++ {
		if i+1 < len(s) {
			pair := s[i : i+2]
			switch pair {
			case "{{":
				braceDepth++
				i++
				continue
			case "}}":
				if braceDepth > 0 {
					braceDepth--
				}
				i++
				continue
			case "[[":
				bracketDepth++
				i++
				continue
			case "]]":
				if bracketDepth > 0 {
					bracketDepth--
				}
				i++
				continue
			}
		}
		if s[i] == '|' && braceDepth == 0 && bracketDepth == 0 {
			parts = append(parts, s[last:i])
			last = i + 1
		}
	}
	parts = append(parts, s[last:])
	return parts
}

func unwrapCommonTemplates(s string) string {
	for range 4 {
		var out strings.Builder
		changed := false
		pos := 0
		for pos < len(s) {
			idx := strings.Index(s[pos:], "{{")
			if idx < 0 {
				out.WriteString(s[pos:])
				break
			}
			absStart := pos + idx
			out.WriteString(s[pos:absStart])
			end := findMatchingTemplateEnd(s, absStart)
			if end < 0 {
				out.WriteString(s[absStart:])
				break
			}
			inner := s[absStart+2 : end]
			parts := splitTopLevelPipes(inner)
			tName := strings.ToLower(strings.TrimSpace(parts[0]))
			switch tName {
			case "hlist", "flatlist", "ubl", "ublist", "unbulleted list", "plainlist", "plain list":
				var items []string
				for _, p := range parts[1:] {
					p = strings.TrimSpace(p)
					if p == "" || strings.HasPrefix(
						strings.ToLower(p), "class=",
					) || strings.HasPrefix(strings.ToLower(p), "style=") {
						continue
					}
					items = append(items, p)
				}
				out.WriteString(strings.Join(items, "\n"))
				changed = true
			case "lang", "langx":
				if len(parts) >= 3 {
					out.WriteString(strings.TrimSpace(parts[2]))
				}
				changed = true
			case "nowrap", "small", "big", "nobold", "lj", "tsl":
				if len(parts) >= 2 {
					// tsl 模板通常是 {{tsl|en|Target|Display}}，优先取最后一项。
					val := strings.TrimSpace(parts[1])
					if tName == "tsl" && len(parts) >= 4 {
						val = strings.TrimSpace(parts[3])
					} else if tName == "tsl" && len(parts) >= 3 {
						val = strings.TrimSpace(parts[2])
					}
					out.WriteString(val)
				}
				changed = true
			case "flag", "flagicon", "flagcountry", "chn", "prc", "usa", "uk", "jpn", "kor", "twn", "hkg":
				if len(parts) >= 2 {
					out.WriteString(strings.TrimSpace(parts[1]))
				} else {
					out.WriteString(countryCodeLabel(tName))
				}
				changed = true
			default:
				if strings.HasPrefix(tName, "lang-") && len(parts) >= 2 {
					out.WriteString(strings.TrimSpace(parts[1]))
					changed = true
				} else {
					// 其他未知模板（如装饰性标记）丢弃，避免污染展示文本。
					changed = true
				}
			}
			pos = end + 2
		}
		s = out.String()
		if !changed {
			break
		}
	}
	return s
}

func countryCodeLabel(code string) string {
	switch code {
	case "chn", "prc":
		return "中华人民共和国"
	case "usa":
		return "美国"
	case "uk":
		return "英国"
	case "jpn":
		return "日本"
	case "kor":
		return "韩国"
	case "twn":
		return "中国台湾"
	case "hkg":
		return "中国香港"
	default:
		return ""
	}
}

func cleanRawWikitext(raw string) string {
	s := reHTMLComment.ReplaceAllString(raw, "")
	s = reRefTag.ReplaceAllString(s, "")
	s = reBRTag.ReplaceAllString(s, "\n")
	s = unwrapCommonTemplates(s)
	s = reWikiLink.ReplaceAllStringFunc(
		s, func(m string) string {
			sub := reWikiLink.FindStringSubmatch(m)
			if len(sub) < 2 {
				return m
			}
			target := strings.TrimSpace(sub[1])
			display := ""
			if len(sub) >= 3 {
				display = strings.TrimSpace(sub[2])
			}
			return cmp.Or(display, target)
		},
	)
	s = reHTMLTag.ReplaceAllString(s, "")
	s = reBoldItalic.ReplaceAllString(s, "")
	s = strings.ReplaceAll(s, "&nbsp;", " ")
	s = strings.ReplaceAll(s, "&middot;", "·")
	return strings.TrimSpace(s)
}

func cleanInlineText(raw string) string {
	s := cleanRawWikitext(raw)
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.TrimLeft(s, "*•· ")
	s = reMultiSpace.ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}

func splitCleanedList(raw string) []string {
	cleaned := cleanRawWikitext(raw)
	if cleaned == "" {
		return nil
	}
	lines := strings.Split(cleaned, "\n")
	result := make([]string, 0, len(lines))
	seen := make(map[string]struct{}, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(strings.TrimLeft(line, "*• "))
		if line == "" {
			continue
		}
		// 若单行内仍包含多个由顿号/中点分隔的流派/别名，保持原样避免误拆括号备注。
		subParts := []string{line}
		if strings.Contains(line, "、") && !strings.Contains(line, "（") && !strings.Contains(line, "(") {
			subParts = strings.Split(line, "、")
		}
		for _, p := range subParts {
			item := reMultiSpace.ReplaceAllString(strings.TrimSpace(p), " ")
			if item == "" {
				continue
			}
			if _, exists := seen[item]; exists {
				continue
			}
			seen[item] = struct{}{}
			result = append(result, item)
		}
	}
	if len(result) == 0 {
		return nil
	}
	return result
}
