import {api} from '../core/api.js';
import {esc} from '../core/format.js';

export const FACT_CHECK_VERDICT_META = {
    pass: {text: '未发现明显事实错误', cls: 'ok'},
    minor_issues: {text: '发现轻微偏差/待核实', cls: 'warn'},
    has_issues: {text: '发现严重事实错误', cls: 'danger'},
};

const CATEGORY_TEXT = {
    lyric_misquote: '歌词/引用串台',
    track_order: '轨序错误',
    cover_art: '封面描述',
    trivia_reference: '典故/出处',
    sampling_audio: '采样/编曲臆造',
    credit_name: '人名/元数据',
    other: '其他事实',
};

const EVIDENCE_TEXT = {
    local_lyrics: '本地歌词',
    local_tracklist: '本地曲序',
    local_metadata: '本地元数据',
    model_knowledge: '云端常识',
};

const SUPPORTED_CHECKER_PLATFORMS = ['gemini', 'doubao'];

export async function fetchFactCheckPlatforms() {
    const res = await api.get('/api/ai-models').catch(() => ({platforms: []}));
    const platforms = (res.platforms || []).filter((p) => SUPPORTED_CHECKER_PLATFORMS.includes(String(p.id || '').toLowerCase()));
    platforms.sort((a, b) => SUPPORTED_CHECKER_PLATFORMS.indexOf(String(a.id).toLowerCase()) - SUPPORTED_CHECKER_PLATFORMS.indexOf(String(b.id).toLowerCase()));
    return platforms;
}

export async function fetchFactCheckModels(platformId) {
    if (!platformId) return [];
    const res = await api.get(`/api/ai-models/${encodeURIComponent(platformId)}/models`).catch(() => ({models: []}));
    return res.models || [];
}

/**
 * 弹出统一的「选择核查厂商与模型 + 二次确认」弹窗，返回 { provider, model } 或 null（取消）。
 */
export function openFactCheckConfirmModal({targetType = 'track', insightId = 0, subjectTitle = ''} = {}) {
    return new Promise(async (resolve) => {
        const root = document.getElementById('modalRoot') || document.body;
        const backdrop = document.createElement('div');
        backdrop.className = 'modal-backdrop';
        const targetLabel = targetType === 'album' ? '专辑音眸' : '曲目音眸';
        backdrop.innerHTML = `
            <div class="modal-box" style="max-width:480px;">
                <div class="modal-header">
                    <h3 class="drawer-title">确认开始事实核查</h3>
                    <button type="button" class="icon-btn" data-act="cancel">×</button>
                </div>
                <div class="modal-body" style="display:flex;flex-direction:column;gap:12px;">
                    <div class="form-hint" style="line-height:1.6;">
                        目标：<strong>${esc(targetLabel)} #${esc(insightId)}</strong>${subjectTitle ? ` · ${esc(subjectTitle)}` : ''}<br />
                        本次核查将以<strong>只读方式</strong>调用所选云端模型，自动附带本地精确曲序、去时间戳原歌词与元数据作为依据，仅检查客观事实，不会修改原音眸。
                    </div>
                    <div>
                        <label class="form-label" for="fcModalProvider">核查厂商</label>
                        <select class="select" id="fcModalProvider" style="width:100%;">
                            <option value="">加载平台中...</option>
                        </select>
                    </div>
                    <div>
                        <label class="form-label" for="fcModalModel">核查模型</label>
                        <select class="select" id="fcModalModel" style="width:100%;">
                            <option value="">等待选择厂商...</option>
                        </select>
                    </div>
                </div>
                <div class="modal-footer">
                    <button type="button" class="btn" data-act="cancel">取消</button>
                    <button type="button" class="btn btn-primary" data-act="ok" id="fcModalConfirmBtn" disabled>确认开始核查</button>
                </div>
            </div>
        `;
        root.appendChild(backdrop);

        const providerSel = backdrop.querySelector('#fcModalProvider');
        const modelSel = backdrop.querySelector('#fcModalModel');
        const confirmBtn = backdrop.querySelector('#fcModalConfirmBtn');

        const close = (result) => {
            backdrop.remove();
            resolve(result);
        };

        const loadModels = async (platformId, preferredModel = '') => {
            modelSel.innerHTML = '<option value="">加载模型中...</option>';
            confirmBtn.disabled = true;
            const models = await fetchFactCheckModels(platformId);
            if (!models.length) {
                modelSel.innerHTML = '<option value="">无可用模型</option>';
                return;
            }
            modelSel.innerHTML = models.map((m) => {
                const selected = (preferredModel && m.id === preferredModel) || (!preferredModel && m.is_default) ? 'selected' : '';
                return `<option value="${esc(m.id)}" ${selected}>${esc(m.display_name || m.id)}${m.is_default ? ' (默认)' : ''}</option>`;
            }).join('');
            confirmBtn.disabled = false;
        };

        backdrop.addEventListener('click', (e) => {
            const act = e.target.closest('[data-act]')?.dataset.act;
            if (act === 'ok') {
                if (!providerSel.value) return;
                close({provider: providerSel.value, model: modelSel.value || ''});
            } else if (act === 'cancel' || e.target === backdrop) {
                close(null);
            }
        });

        providerSel.onchange = () => {
            const opt = providerSel.selectedOptions[0];
            if (!providerSel.value) return;
            loadModels(providerSel.value, opt?.dataset.defaultModel || '');
        };

        const platforms = await fetchFactCheckPlatforms();
        if (!platforms.length) {
            providerSel.innerHTML = '<option value="">未配置可用云端核查平台（Gemini/豆包）</option>';
            modelSel.innerHTML = '<option value="">-</option>';
            confirmBtn.disabled = true;
            return;
        }
        providerSel.innerHTML = platforms.map((p) =>
            `<option value="${esc(p.id)}" data-default-model="${esc(p.default_model || '')}">${esc(p.display_name || p.id)}</option>`
        ).join('');
        await loadModels(platforms[0].id, platforms[0].default_model || '');
    });
}

export function renderFactCheckResultHTML(result, {checkboxName = 'fcIssue', compact = false} = {}) {
    if (!result) return '';
    const vm = FACT_CHECK_VERDICT_META[result.verdict] || FACT_CHECK_VERDICT_META.minor_issues;
    const issues = result.issues || [];
    const headerHTML = `
        <div style="display:flex;align-items:center;justify-content:space-between;gap:8px;flex-wrap:wrap;margin-bottom:8px;">
            <div style="display:flex;align-items:center;gap:8px;flex-wrap:wrap;">
                <span class="chip ${vm.cls}">${esc(vm.text)}</span>
                ${result.checker_provider ? `<span class="form-hint">${esc(result.checker_provider)}</span>` : ''}
            </div>
            <span class="form-hint">共 ${issues.length} 条</span>
        </div>
        ${result.summary ? `<div style="font-size:12.5px;color:var(--text-main);margin-bottom:${issues.length > 0 ? '10px' : '0'};line-height:1.55;">${esc(result.summary)}</div>` : ''}
    `;

    if (issues.length === 0) {
        return `<div class="panel" style="background:var(--bg-surface-2);margin-bottom:${compact ? '12px' : '10px'};">${headerHTML}</div>`;
    }

    const listHTML = issues.map((item, idx) => `
        <label style="display:flex;gap:10px;align-items:flex-start;padding:10px;border:1px solid var(--border-subtle);border-radius:8px;background:var(--bg-surface);cursor:pointer;">
            <input type="checkbox" name="${esc(checkboxName)}" value="${idx}" ${item.severity === 'critical' ? 'checked' : ''} style="margin-top:3px;" />
            <div style="flex:1;min-width:0;display:flex;flex-direction:column;gap:5px;">
                <div style="display:flex;gap:6px;flex-wrap:wrap;align-items:center;">
                    <span class="chip ${item.severity === 'critical' ? 'danger' : 'warn'}">${item.severity === 'critical' ? '严重' : '提醒'}</span>
                    <span class="chip">${esc(CATEGORY_TEXT[item.category] || item.category)}</span>
                    <span class="chip info">${esc(item.section_key)}</span>
                    <span class="form-hint">依据：${esc(EVIDENCE_TEXT[item.evidence_source] || item.evidence_source)}</span>
                </div>
                <div style="font-size:12.5px;line-height:1.5;color:var(--text-main);">${esc(item.reason)}</div>
                <div style="font-size:12px;color:var(--danger);background:var(--danger-soft);padding:4px 8px;border-radius:6px;word-break:break-word;">
                    <strong>原文：</strong>${esc(item.quoted_text)}
                </div>
                <div style="font-size:12px;color:var(--ok);background:var(--ok-soft);padding:4px 8px;border-radius:6px;word-break:break-word;">
                    <strong>建议：</strong>${item.suggested_fix ? esc(item.suggested_fix) : '<em>删除该片段</em>'}
                </div>
            </div>
        </label>
    `).join('');

    return `
        <div class="panel" style="background:var(--bg-surface-2);margin-bottom:${compact ? '12px' : '10px'};">
            ${headerHTML}
            <div style="display:flex;flex-direction:column;gap:8px;${compact ? 'max-height:28vh;overflow:auto;' : ''}">${listHTML}</div>
        </div>
    `;
}

/**
 * 在指定容器内渲染带实时秒表与阶段文案的核查等待画面，返回 stop() 用于清理定时器。
 */
export function mountFactCheckLoading(hostEl, {provider = '', model = '', compact = false} = {}) {
    if (!hostEl) return () => {
    };
    const startedAt = Date.now();
    const modelLabel = [provider, model].filter(Boolean).join(' / ') || '云端核查模型';
    const stageText = (sec) => {
        if (sec < 3) return '正在聚合本地精确曲序、去时间戳原歌词与元数据...';
        if (sec < 20) return '正在调用云端模型逐项比对歌词引用、轨序、封面与典故...';
        return '模型仍在核对全文细节中，请稍候（大专辑通常需 15–60 秒）...';
    };

    hostEl.innerHTML = `
        <div class="panel" style="background:var(--bg-surface-2);border-color:var(--accent, rgba(217,119,6,0.35));margin-bottom:${compact ? '12px' : '10px'};">
            <div style="display:flex;align-items:center;justify-content:space-between;gap:12px;flex-wrap:wrap;margin-bottom:6px;">
                <div style="display:flex;align-items:center;gap:8px;">
                    <span class="btn-spinner" aria-hidden="true"></span>
                    <strong style="font-size:13px;">正在执行事实核查...</strong>
                    <span class="chip info">${esc(modelLabel)}</span>
                </div>
                <span class="form-hint cell-mono" data-fc-elapsed>已用时 0s</span>
            </div>
            <div class="form-hint" data-fc-stage style="line-height:1.5;">${esc(stageText(0))}</div>
        </div>
    `;

    const elapsedEl = hostEl.querySelector('[data-fc-elapsed]');
    const stageEl = hostEl.querySelector('[data-fc-stage]');
    const timer = setInterval(() => {
        if (!hostEl.isConnected) {
            clearInterval(timer);
            return;
        }
        const sec = Math.floor((Date.now() - startedAt) / 1000);
        if (elapsedEl) elapsedEl.textContent = `已用时 ${sec}s`;
        if (stageEl) stageEl.textContent = stageText(sec);
    }, 1000);

    return () => clearInterval(timer);
}

export function buildFactCheckFeedbackText(selectedIssues, checkerProvider) {
    const lines = [`【事实核查${checkerProvider ? ` · ${checkerProvider}` : ''}】发现以下客观事实问题：`];
    selectedIssues.forEach((item, idx) => {
        lines.push(`${idx + 1}. [${item.section_key}] ${item.reason}（原句：“${item.quoted_text}”）`);
    });
    return lines.join('\n');
}
