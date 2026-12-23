/**
 * 全站 Admin 后台统一标准枚举中心
 * 所有更新表单（编辑抽屉、详情页内联表单、差异预审等）统一复用此处的枚举定义，
 * 并通过 withCurrentOption 保护历史非标值不因下拉匹配失败而静默丢失。
 */

export const RELEASE_TYPE_OPTIONS = [
    { value: '', label: '未指定' },
    { value: 'album', label: 'album · 专辑' },
    { value: 'lp', label: 'lp · LP' },
    { value: 'ep', label: 'ep · EP' },
    { value: 'single', label: 'single · 单曲' },
    { value: 'live', label: 'live · 现场' },
    { value: 'compilation', label: 'compilation · 精选' },
    { value: 'soundtrack', label: 'soundtrack · 原声' },
];

export const PLAYER_SOURCE_OPTIONS = [
    { value: 'Apple Music', label: 'Apple Music' },
    { value: 'Audirvana', label: 'Audirvana' },
    { value: 'Roon', label: 'Roon' },
    { value: 'Foobar2000', label: 'Foobar2000' },
    { value: 'NetEase Music', label: 'NetEase Music' },
    { value: 'Spotify', label: 'Spotify' },
    { value: 'Last.fm', label: 'Last.fm' },
    { value: 'ListenBrainz', label: 'ListenBrainz' },
    { value: 'Manual', label: 'Manual · 手工录入' },
];

export const FAVORITE_SOURCE_OPTIONS = [
    { value: 'Apple Music', label: 'Apple Music' },
    { value: 'Last.fm', label: 'Last.fm' },
    { value: 'ListenBrainz', label: 'ListenBrainz' },
];

export const RESOLUTION_STATUS_OPTIONS = [
    { value: 'pending', label: 'pending · 待归因' },
    { value: 'resolved', label: 'resolved · 已归因' },
    { value: 'unresolved', label: 'unresolved · 未匹配' },
    { value: 'ambiguous', label: 'ambiguous · 有歧义' },
];

export const RESOLUTION_CONFIDENCE_OPTIONS = [
    { value: '0', label: '0 · 未评估' },
    { value: '1', label: '1 · 低 (Low)' },
    { value: '2', label: '2 · 中 (Medium)' },
    { value: '3', label: '3 · 高 (High)' },
    { value: '4', label: '4 · 权威 (Authoritative)' },
];

export const ALBUM_SYNC_STATUS_OPTIONS = [
    { value: '0', label: '0 · 未同步' },
    { value: '1', label: '1 · 初选搜索' },
    { value: '2', label: '2 · 初选关联' },
    { value: '3', label: '3 · 精选维护' },
    { value: '4', label: '4 · 已锁定' },
];

export const PENDING_WORK_STATUS_OPTIONS = [
    { value: 'pending', label: 'pending · 待处理' },
    { value: 'working', label: 'working · 维护中' },
    { value: 'completed', label: 'completed · 已完成' },
    { value: 'failed', label: 'failed · 失败' },
];

export const ALBUM_MB_STATUS_OPTIONS = [
    { value: '', label: '未指定' },
    { value: 'Official', label: 'Official · 官方发行' },
    { value: 'Promotion', label: 'Promotion · 宣传版' },
    { value: 'Bootleg', label: 'Bootleg · 非官方/私录' },
    { value: 'Pseudo-Release', label: 'Pseudo-Release · 伪发行' },
    { value: 'Withdrawn', label: 'Withdrawn · 已撤回' },
    { value: 'Cancelled', label: 'Cancelled · 已取消' },
];

export const ALBUM_PACKAGING_OPTIONS = [
    { value: '', label: '未指定' },
    { value: 'None', label: 'None · 无实体/数字' },
    { value: 'Jewel Case', label: 'Jewel Case · 塑料盒' },
    { value: 'Digipak', label: 'Digipak · 纸盒' },
    { value: 'Cardboard/Paper Sleeve', label: 'Cardboard/Paper Sleeve · 纸套' },
    { value: 'Gatefold Cover', label: 'Gatefold Cover · 对折封套' },
    { value: 'Box', label: 'Box · 盒装' },
    { value: 'Keep Case', label: 'Keep Case' },
];

export const LYRICS_SOURCE_OPTIONS = [
    { value: 'admin_manual', label: 'admin_manual · 后台手工录入' },
    { value: 'LrcAPI', label: 'LrcAPI' },
    { value: 'LRCLIB', label: 'LRCLIB' },
    { value: 'NetEase', label: 'NetEase' },
    { value: 'QQMusic', label: 'QQMusic' },
    { value: 'AppleMusic', label: 'AppleMusic' },
    { value: 'Musixmatch', label: 'Musixmatch' },
];

export const LYRICS_LANG_OPTIONS = [
    { value: '', label: '未指定' },
    { value: 'zh', label: 'zh · 中文' },
    { value: 'en', label: 'en · 英文' },
    { value: 'ja', label: 'ja · 日文' },
    { value: 'ko', label: 'ko · 韩文' },
    { value: 'yue', label: 'yue · 粤语' },
    { value: 'fr', label: 'fr · 法文' },
    { value: 'de', label: 'de · 德文' },
    { value: 'es', label: 'es · 西班牙文' },
    { value: 'instrumental', label: 'instrumental · 纯音乐' },
];

export const CHANGE_ENTITY_TYPE_OPTIONS = [
    { value: 'album', label: 'album · 专辑' },
    { value: 'track', label: 'track · 曲目' },
];

export const CHANGE_OP_OPTIONS = [
    { value: 'upsert', label: 'upsert · 新增/更新' },
    { value: 'delete', label: 'delete · 删除' },
];

/**
 * 为标准枚举列表补充空项文案与当前历史值兜底项，防止编辑旧数据时静默丢失非标值。
 */
export function withCurrentOption(options = [], currentVal = '', { emptyLabel } = {}) {
    const list = options.map((o) => ({ value: String(o.value ?? ''), label: String(o.label ?? o.value ?? '') }));
    if (emptyLabel !== undefined) {
        const emptyIdx = list.findIndex((o) => o.value === '');
        if (emptyIdx >= 0) {
            list[emptyIdx] = { value: '', label: emptyLabel };
        } else {
            list.unshift({ value: '', label: emptyLabel });
        }
    }
    const hasCurrent = currentVal !== '' && currentVal !== null && currentVal !== undefined;
    if (hasCurrent) {
        const curStr = String(currentVal);
        if (!list.some((o) => o.value === curStr)) {
            list.push({ value: curStr, label: `${curStr}（当前值）` });
        }
    }
    return list;
}

function escOpt(val) {
    return String(val ?? '')
        .replace(/&/g, '&amp;')
        .replace(/</g, '&lt;')
        .replace(/>/g, '&gt;')
        .replace(/"/g, '&quot;')
        .replace(/'/g, '&#39;');
}

/**
 * 直接渲染 <option> HTML 字符串，供详情页内联表单复用。
 */
export function renderSelectOptionsHTML(options = [], currentVal = '', opts = {}) {
    const curStr = currentVal === null || currentVal === undefined ? '' : String(currentVal);
    const merged = opts.strict ? options : withCurrentOption(options, currentVal, { emptyLabel: opts.emptyLabel });
    return merged.map((o) => {
        const v = String(o.value ?? '');
        const selected = v === curStr ? 'selected' : '';
        return `<option value="${escOpt(v)}" ${selected}>${escOpt(o.label ?? v)}</option>`;
    }).join('');
}
