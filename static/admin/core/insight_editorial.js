import {esc, fmtTime} from './format.js';

const TRACK_SECTION_KEYS = [
    'literary_analysis',
    'musical_analysis',
    'cultural_context',
    'translation_notes',
    'appreciate_analysis',
];

const TRACK_SECTION_TITLES = {
    literary_analysis: '文学解读',
    musical_analysis: '乐评分析',
    cultural_context: '文化背景',
    translation_notes: '翻译说明',
    appreciate_analysis: '分句赏析',
};

const ALBUM_SECTION_KEYS = [
    'album_positioning',
    'theme_and_narrative',
    'literary_analysis',
    'musical_analysis',
    'author_motivation',
    'philosophical_reflection',
    'key_tracks',
    'listening_guide',
];

const ALBUM_SECTION_TITLES = {
    album_positioning: '专辑定位',
    theme_and_narrative: '主题与叙事',
    literary_analysis: '文学解读',
    musical_analysis: '音乐分析',
    author_motivation: '创作动机',
    philosophical_reflection: '哲学反思',
    key_tracks: '关键曲目',
    listening_guide: '聆听指南',
};

const BRAND_TEXT = '音眸轨迹';
const SLOGAN_TEXT = '声之透镜 · 深度解析 · 聆听之印记';
const AUTHOR_NAME = 'vincentchyu';
const REPO_NAME = 'SonicLens';
const REPO_URL = 'https://github.com/vincentchyu/sonic-lens';

const TAGGED_REGEX = /<(original|translation|explain)>([\s\S]*?)<(?:\/)?\1>/gi;

function trimmedOrNull(val) {
    if (val === undefined || val === null) return null;
    const s = String(val).trim();
    return s.length > 0 ? s : null;
}

function normalizeNewlines(text) {
    return String(text || '').replace(/\\n/g, '\n');
}

/**
 * 解析 analysis_by_section 为与客户端 SoniclensCore 完全一致的有序小节数组。
 */
export function parseInsightSections(raw, targetType = 'track') {
    const isAlbum = targetType === 'album';
    const orderedKeys = isAlbum ? ALBUM_SECTION_KEYS : TRACK_SECTION_KEYS;
    const titleMap = isAlbum ? ALBUM_SECTION_TITLES : TRACK_SECTION_TITLES;

    let values = {};
    if (raw && typeof raw === 'object' && !Array.isArray(raw)) {
        values = raw;
    } else if (typeof raw === 'string') {
        const trimmed = raw.trim();
        if (!trimmed) return [];
        try {
            const parsed = JSON.parse(trimmed);
            if (parsed && typeof parsed === 'object' && !Array.isArray(parsed)) {
                values = parsed;
            } else {
                values = {appreciate_analysis: trimmed};
            }
        } catch {
            values = {appreciate_analysis: trimmed};
        }
    } else {
        return [];
    }

    const blocks = [];
    for (const key of orderedKeys) {
        const content = trimmedOrNull(values[key]);
        if (content) {
            blocks.push({id: key, title: titleMap[key] || key, content});
        }
    }

    const unknownKeys = Object.keys(values)
        .filter((k) => !orderedKeys.includes(k))
        .sort();
    for (const key of unknownKeys) {
        const val = values[key];
        const str = typeof val === 'object' && val !== null ? JSON.stringify(val, null, 2) : val;
        const content = trimmedOrNull(str);
        if (content) {
            blocks.push({id: key, title: titleMap[key] || key, content});
        }
    }

    return blocks;
}

/**
 * 解析 <original> / <translation> / <explain> 语义标签，与客户端 InsightTaggedContentParser 1:1 对齐。
 * 若文本不包含任何标签，返回 null。
 */
export function parseInsightTaggedContent(text) {
    if (!text) return null;
    const cleaned = normalizeNewlines(text);
    const regex = new RegExp(TAGGED_REGEX.source, 'gi');
    const matches = Array.from(cleaned.matchAll(regex));
    if (matches.length === 0) return null;

    const segments = [];
    let rows = [];
    let lastIndex = 0;

    const flushRows = () => {
        if (rows.length === 0) return;
        segments.push({type: 'rows', rows});
        rows = [];
    };

    for (const match of matches) {
        const matchStart = match.index ?? 0;
        const matchEnd = matchStart + match[0].length;

        if (matchStart > lastIndex) {
            const before = cleaned.slice(lastIndex, matchStart).trim();
            if (before) {
                flushRows();
                segments.push({type: 'text', text: before});
            }
        }

        const tag = String(match[1] || '').toLowerCase();
        const content = String(match[2] || '').trim();

        if (tag === 'original') {
            rows.push({original: content, translation: ''});
        } else if (tag === 'translation') {
            if (rows.length === 0 || rows[rows.length - 1].translation) {
                rows.push({original: '', translation: content});
            } else {
                rows[rows.length - 1].translation = content;
            }
        } else if (tag === 'explain') {
            flushRows();
            if (content) {
                segments.push({type: 'explain', text: content});
            }
        }

        lastIndex = matchEnd;
    }

    if (lastIndex < cleaned.length) {
        const tail = cleaned.slice(lastIndex).trim();
        if (tail) {
            flushRows();
            segments.push({type: 'text', text: tail});
        } else {
            flushRows();
        }
    } else {
        flushRows();
    }

    return segments.length > 0 ? segments : null;
}

/**
 * 构建与客户端 displayBlocks / orderedSections 一致的结构化展示块。
 */
export function buildInsightDisplayBlocks(data, targetType = 'track') {
    if (!data) return [];
    const isAlbum = targetType === 'album';
    const blocks = [];

    const summary = trimmedOrNull(data.analysis_summary);
    if (summary) {
        blocks.push({
            kind: 'text',
            id: 'summary',
            title: isAlbum ? '专辑总评' : '曲目解读',
            text: summary,
        });
    }

    if (!isAlbum) {
        const translation = trimmedOrNull(data.lyrics_translation);
        if (translation) {
            blocks.push({
                kind: 'text',
                id: 'lyrics_translation',
                title: '歌词对照',
                text: translation,
            });
        }
    }

    const sections = parseInsightSections(data.analysis_by_section, targetType);
    if (sections.length > 0) {
        blocks.push({
            kind: 'sections',
            id: 'analysis_by_section',
            title: isAlbum ? '专辑分析' : '分段解析',
            sections,
        });
    }

    const background = trimmedOrNull(data.background_info);
    if (background) {
        blocks.push({
            kind: 'text',
            id: 'background_info',
            title: '背景信息',
            text: background,
        });
    }

    const era = trimmedOrNull(data.era_context);
    if (era) {
        blocks.push({
            kind: 'text',
            id: 'era_context',
            title: '时代语境',
            text: era,
        });
    }

    return blocks;
}

function titleizeSlug(slug) {
    return slug
        .split(/[-_]+/)
        .filter(Boolean)
        .map((part) => (part.length <= 3 && /^\d+$/.test(part)) ? part : part.charAt(0).toUpperCase() + part.slice(1))
        .join(' ');
}

/**
 * 将内部模型标识（如 gemini:models/gemini-4-helium）清洗为读者友好的名称。
 */
export function formatReadableModelName(raw) {
    const val = trimmedOrNull(raw);
    if (!val) return '';

    const colonIdx = val.indexOf(':');
    if (colonIdx === -1) return val;

    const provider = val.slice(0, colonIdx).trim();
    const rest = val.slice(colonIdx + 1).trim().replace(/^models\//i, '');
    if (!rest) return provider;

    if (rest.toLowerCase().startsWith(provider.toLowerCase())) {
        return titleizeSlug(rest);
    }

    const providerLabel = provider.length <= 4 ? provider.toUpperCase() : titleizeSlug(provider);
    return `${providerLabel} · ${rest}`;
}

function formatProviderLine(data) {
    const provider = trimmedOrNull(data?.llm_provider);
    const createdAt = trimmedOrNull(data?.created_at);
    const formattedTime = createdAt ? fmtTime(createdAt) : '';
    const displayTime = formattedTime && formattedTime !== '-' ? formattedTime : createdAt;
    if (provider && displayTime) return `${provider} · ${displayTime}`;
    return provider || displayTime || '';
}

function renderTaggedContentHTML(text) {
    const segments = parseInsightTaggedContent(text);
    if (!segments) {
        return `<div class="insight-editorial-body">${esc(normalizeNewlines(text))}</div>`;
    }

    return segments.map((seg) => {
        if (seg.type === 'text') {
            return `<div class="insight-editorial-body">${esc(seg.text)}</div>`;
        }
        if (seg.type === 'explain') {
            return `<div class="insight-editorial-explain">${esc(seg.text)}</div>`;
        }
        if (seg.type === 'rows') {
            const rowsHTML = seg.rows.map((row) => `
                <div class="insight-editorial-row">
                    <div class="insight-editorial-original">${esc(row.original || ' ')}</div>
                    ${row.translation ? `<div class="insight-editorial-translation">${esc(row.translation)}</div>` : ''}
                </div>
            `).join('');
            return `<div class="insight-editorial-rows">${rowsHTML}</div>`;
        }
        return '';
    }).join('');
}

/**
 * 使用与客户端编辑部风格 1:1 对齐的 HTML 渲染音眸正文。
 */
export function renderInsightEditorialHTML(data, targetType = 'track') {
    const blocks = buildInsightDisplayBlocks(data, targetType);
    if (blocks.length === 0) {
        return '<div class="empty-state">当前音眸暂无可展示内容</div>';
    }

    const providerLine = formatProviderLine(data);
    const providerHTML = providerLine
        ? `<div class="insight-editorial-provider"><span class="insight-editorial-sparkle">✦</span>${esc(providerLine)}</div>`
        : '';

    const blocksHTML = blocks.map((block, index) => {
        const isLead = index === 0;
        let innerHTML = '';

        if (block.kind === 'text') {
            const bodyHTML = renderTaggedContentHTML(block.text);
            innerHTML = isLead
                ? `<div class="insight-editorial-lead">${bodyHTML}</div>`
                : bodyHTML;
        } else if (block.kind === 'sections') {
            innerHTML = `
                <div class="insight-editorial-sections">
                    ${block.sections.map((section) => `
                        <section class="insight-editorial-section">
                            <h5 class="insight-editorial-section-title">
                                <span class="insight-editorial-dot"></span>
                                ${esc(section.title)}
                            </h5>
                            ${renderTaggedContentHTML(section.content)}
                        </section>
                    `).join('')}
                </div>
            `;
        }

        return `
            <article class="insight-editorial-block${isLead ? ' is-lead' : ''}">
                <h4 class="insight-editorial-block-title">${esc(block.title)}</h4>
                ${innerHTML}
            </article>
        `;
    }).join('');

    return `<div class="insight-editorial">${providerHTML}${blocksHTML}</div>`;
}

function taggedContentToMarkdown(text) {
    const segments = parseInsightTaggedContent(text);
    if (!segments) {
        return normalizeNewlines(text).trim();
    }

    const parts = [];
    for (const seg of segments) {
        if (seg.type === 'text') {
            parts.push(seg.text.trim());
        } else if (seg.type === 'explain') {
            const quoted = seg.text
                .trim()
                .split('\n')
                .map((line) => (line.trim() ? `> ${line}` : '>'))
                .join('\n');
            parts.push(quoted);
        } else if (seg.type === 'rows') {
            const hasAnyTranslation = seg.rows.some((row) => Boolean(row.translation));
            if (hasAnyTranslation) {
                const rowLines = seg.rows.map((row) => {
                    if (row.original && row.translation) {
                        return `**${row.original}**\n${row.translation}`;
                    }
                    if (row.original) return `**${row.original}**`;
                    return row.translation;
                });
                parts.push(rowLines.join('\n\n'));
            } else {
                parts.push(seg.rows.map((row) => row.original).filter(Boolean).join('\n'));
            }
        }
    }

    return parts.filter(Boolean).join('\n\n');
}

/**
 * 将音眸记录按客户端结构化渲染逻辑导出为 Markdown 文本。
 * @param {object} data 音眸详情对象
 * @param {'track'|'album'} targetType 目标类型
 * @param {{ includeTitleHeading?: boolean }} [options] 可选项：发布 NeoDB 长评时可设 includeTitleHeading=false 避免标题重复
 */
export function insightToMarkdown(data, targetType = 'track', options = {}) {
    const {includeTitleHeading = true} = options;
    const isAlbum = targetType === 'album';
    const title = (isAlbum ? data?.album : data?.track) || (isAlbum ? '专辑音眸' : '曲目音眸');
    const artist = trimmedOrNull(data?.artist);
    const album = trimmedOrNull(data?.album);
    const provider = trimmedOrNull(data?.llm_provider);
    const createdAt = trimmedOrNull(data?.created_at);
    const displayTime = createdAt ? (fmtTime(createdAt) !== '-' ? fmtTime(createdAt) : createdAt) : '';

    const lines = includeTitleHeading ? [`# ${title}`, ''] : [];
    const meta = [];
    if (artist) meta.push(`> **艺人**：${artist}`);
    if (!isAlbum && album) meta.push(`> **专辑**：${album}`);
    meta.push(`> **作者**：${AUTHOR_NAME}`);
    const readableModel = formatReadableModelName(provider);
    meta.push(`> **说明**：AI 辅助解析${readableModel ? `（${readableModel}）` : ''} · 仅供参考`);
    if (displayTime) meta.push(`> **时间**：${displayTime}`);
    if (meta.length > 0) {
        lines.push(...meta, '');
    }

    const blocks = buildInsightDisplayBlocks(data, targetType);
    for (const block of blocks) {
        lines.push(`## ${block.title}`, '');
        if (block.kind === 'text') {
            lines.push(taggedContentToMarkdown(block.text), '');
        } else if (block.kind === 'sections') {
            for (const section of block.sections) {
                lines.push(`### ${section.title}`, '');
                lines.push(taggedContentToMarkdown(section.content), '');
            }
        }
    }

    lines.push(
        '---',
        '',
        `*${BRAND_TEXT} · ${SLOGAN_TEXT}*`,
        '',
        `*本文由 [${REPO_NAME}](${REPO_URL}) 生成，你也可以用它记录并解析自己喜欢的音乐。*`,
        ''
    );

    return lines.join('\n').replace(/\n{3,}/g, '\n\n').trim() + '\n';
}

/**
 * 安全渲染轻量 Markdown 为与客户端编辑部风格一致的 HTML 预览（先 esc 转义防 XSS）。
 * 支持标题（# / ## / ###）、引用块（>）、分隔线（---）、粗体、斜体、链接与段落换行。
 */
export function renderMarkdownPreviewHTML(markdown) {
    const raw = normalizeNewlines(markdown || '').trim();
    if (!raw) {
        return '<div class="empty-state">暂无可预览的正文</div>';
    }

    const formatInline = (text) => {
        let out = esc(text);
        // 安全链接：仅放行 http/https
        out = out.replace(/\[([^\]]+)\]\((https?:\/\/[^)\s]+)\)/g, '<a href="$2" target="_blank" rel="noopener">$1</a>');
        out = out.replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>');
        out = out.replace(/(?<!\*)\*([^*\n]+)\*(?!\*)/g, '<em>$1</em>');
        return out;
    };

    const blocks = raw.split(/\n{2,}/);
    const html = blocks.map((block) => {
        const trimmed = block.trim();
        if (!trimmed) return '';
        if (/^---+$/.test(trimmed)) {
            return '<hr class="insight-md-hr" />';
        }
        const headingMatch = trimmed.match(/^(#{1,3})\s+(.+)$/);
        if (headingMatch && !trimmed.includes('\n')) {
            const level = headingMatch[1].length;
            if (level === 1) return `<h3 class="insight-editorial-block-title" style="font-size:22px;">${formatInline(headingMatch[2])}</h3>`;
            if (level === 2) return `<h4 class="insight-editorial-block-title insight-md-h2">${formatInline(headingMatch[2])}</h4>`;
            return `<h5 class="insight-editorial-section-title"><span class="insight-editorial-dot"></span>${formatInline(headingMatch[2])}</h5>`;
        }
        const lines = trimmed.split('\n');
        if (lines.every((line) => line.trim().startsWith('>'))) {
            const quoteText = lines.map((line) => line.replace(/^\s*>\s?/, '')).join('\n');
            return `<div class="insight-editorial-explain">${formatInline(quoteText)}</div>`;
        }
        return `<div class="insight-editorial-body">${formatInline(trimmed)}</div>`;
    }).filter(Boolean).join('');

    return `<div class="insight-editorial insight-md-preview">${html}</div>`;
}

function sanitizeFilename(name) {
    return String(name || 'insight')
        .replace(/[\\/:*?"<>|]+/g, '-')
        .replace(/\s+/g, ' ')
        .trim()
        .slice(0, 120) || 'insight';
}

/**
 * 触发浏览器下载音眸 Markdown 文件，并返回文件名。
 */
export function downloadInsightMarkdown(data, targetType = 'track') {
    const isAlbum = targetType === 'album';
    const markdown = insightToMarkdown(data, targetType);
    const artist = trimmedOrNull(data?.artist) || '';
    const title = (isAlbum ? data?.album : data?.track) || (isAlbum ? 'album' : 'track');
    const idPart = data?.id ? `-insight-${data.id}` : '-insight';
    const filename = `${sanitizeFilename([artist, title].filter(Boolean).join(' - ') + idPart)}.md`;

    const blob = new Blob(['\uFEFF' + markdown], {type: 'text/markdown;charset=utf-8'});
    const url = URL.createObjectURL(blob);
    const link = document.createElement('a');
    link.href = url;
    link.download = filename;
    document.body.appendChild(link);
    link.click();
    link.remove();
    setTimeout(() => URL.revokeObjectURL(url), 1000);

    return filename;
}
