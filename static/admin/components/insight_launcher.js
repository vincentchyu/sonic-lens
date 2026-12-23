import { api } from '../core/api.js';
import { navigate } from '../core/router.js';
import { esc } from '../core/format.js';
import { showToast } from './toast.js';

export async function openInsightLauncher({
    targetType = 'track',
    albumId = 0,
    artist = '',
    album = '',
    track = '',
    trackNumber = 0,
    discNumber = 1,
    onCreated,
}) {
    const isAlbum = targetType === 'album';
    const root = document.getElementById('modalRoot');
    const backdrop = document.createElement('div');
    backdrop.className = 'modal-backdrop';

    const titleText = isAlbum ? `发起专辑音眸分析 · ${album}` : `发起曲目音眸分析 · ${track}`;
    backdrop.innerHTML = `
        <div class="modal-box" style="width:min(640px, 94vw);">
            <div class="modal-header">
                <h3 class="drawer-title">${esc(titleText)}</h3>
                <button class="icon-btn" data-act="close">×</button>
            </div>
            <div class="modal-body">
                <div class="form-hint" style="margin-bottom:12px;">
                    ${esc(artist)}${album ? ` · ${esc(album)}` : ''}${(!isAlbum && track) ? ` · ${esc(track)}` : ''}
                </div>
                <div class="form-grid" style="margin-bottom:14px;">
                    <div class="form-field">
                        <label>AI 平台 (provider)</label>
                        <select class="select" id="ilProvider"><option value="">正在加载平台...</option></select>
                    </div>
                    <div class="form-field">
                        <label>模型 (model)</label>
                        <select class="select" id="ilModel"><option value="">请先选择平台</option></select>
                    </div>
                </div>

                ${isAlbum && albumId > 0 ? `
                    <div class="panel" style="margin-bottom:0;background:var(--bg-surface-2);">
                        <div class="panel-header" style="margin-bottom:8px;">
                            <h4 class="panel-title">NeoDB 社区上下文注入策略</h4>
                        </div>
                        <div style="display:flex;gap:14px;flex-wrap:wrap;margin-bottom:10px;">
                            <label class="checkbox-inline"><input type="radio" name="ilCtxMode" value="auto" checked /> 自动匹配注入 (推荐)</label>
                            <label class="checkbox-inline"><input type="radio" name="ilCtxMode" value="custom" /> 人工勾选内容</label>
                            <label class="checkbox-inline"><input type="radio" name="ilCtxMode" value="disabled" /> 不使用外部资料</label>
                        </div>
                        <div id="ilCustomCtxArea" style="display:none;">
                            <div class="loading-state" style="padding:12px;">正在拉取 NeoDB 社区上下文预览...</div>
                        </div>
                    </div>
                ` : ''}
            </div>
            <div class="modal-footer">
                <button class="btn" data-act="close">取消</button>
                <button class="btn btn-primary" id="ilSubmitBtn" data-act="submit" disabled>开始分析</button>
            </div>
        </div>
    `;
    root.appendChild(backdrop);

    const providerSel = backdrop.querySelector('#ilProvider');
    const modelSel = backdrop.querySelector('#ilModel');
    const submitBtn = backdrop.querySelector('#ilSubmitBtn');
    const customArea = backdrop.querySelector('#ilCustomCtxArea');
    let customLoaded = false;
    let ctxPreview = null;

    const close = () => backdrop.remove();

    const loadModels = async (platformId, preferredModel = '') => {
        modelSel.innerHTML = '<option value="">加载模型中...</option>';
        submitBtn.disabled = true;
        try {
            const res = await api.get(`/api/ai-models/${encodeURIComponent(platformId)}/models`);
            const models = res.models || [];
            if (!models.length) {
                modelSel.innerHTML = '<option value="">无可用模型</option>';
                return;
            }
            modelSel.innerHTML = models.map((m) => {
                const selected = (preferredModel && m.id === preferredModel) || (!preferredModel && m.is_default) ? 'selected' : '';
                return `<option value="${esc(m.id)}" ${selected}>${esc(m.display_name || m.id)}${m.is_default ? ' (默认)' : ''}</option>`;
            }).join('');
            submitBtn.disabled = false;
        } catch {
            modelSel.innerHTML = '<option value="">加载失败</option>';
        }
    };

    try {
        const res = await api.get('/api/ai-models');
        const platforms = res.platforms || [];
        if (!platforms.length) {
            providerSel.innerHTML = '<option value="">暂无可用 AI 平台</option>';
        } else {
            providerSel.innerHTML = platforms.map((p) => `<option value="${esc(p.id)}" data-default-model="${esc(p.default_model || '')}">${esc(p.display_name || p.id)}</option>`).join('');
            const first = platforms[0];
            await loadModels(first.id, first.default_model || '');
        }
    } catch {
        providerSel.innerHTML = '<option value="">加载平台失败</option>';
    }

    providerSel.onchange = () => {
        const opt = providerSel.selectedOptions[0];
        if (!providerSel.value) return;
        loadModels(providerSel.value, opt?.dataset.defaultModel || '');
    };

    const loadCustomNeoDB = async () => {
        if (!customArea || customLoaded) return;
        customLoaded = true;
        try {
            const preview = await api.get(`/api/albums/${albumId}/neodb/context-preview`, { auto_match: '1', comment_limit: 8, review_limit: 5 });
            ctxPreview = preview;
            if (!preview.bound && !preview.album) {
                customArea.innerHTML = '<div class="form-hint">当前专辑未绑定 NeoDB 且未命中高置信匹配，将仅基于曲目音眸生成。</div>';
                return;
            }
            const comments = preview.comments || [];
            const reviews = preview.reviews || [];
            customArea.innerHTML = `
                <div style="display:flex;gap:14px;margin-bottom:8px;">
                    <label class="checkbox-inline"><input type="checkbox" id="ilIncDesc" checked /> 注入中文简介</label>
                    <label class="checkbox-inline"><input type="checkbox" id="ilIncMeta" checked /> 注入厂牌/评分等元信息</label>
                </div>
                ${comments.length ? `
                    <div class="form-hint" style="margin:6px 0 4px;">短评 (${comments.length})：</div>
                    <div style="max-height:110px;overflow-y:auto;display:flex;flex-direction:column;gap:4px;">
                        ${comments.map((c) => `<label class="checkbox-inline" style="align-items:flex-start;"><input type="checkbox" data-comment-id="${esc(c.id || c.post_id || '')}" checked /> <span style="font-size:11.5px;">${esc((c.content || c.comment_text || c.text || '').slice(0, 90))}</span></label>`).join('')}
                    </div>
                ` : ''}
                ${reviews.length ? `
                    <div class="form-hint" style="margin:8px 0 4px;">长评 (${reviews.length})：</div>
                    <div style="max-height:110px;overflow-y:auto;display:flex;flex-direction:column;gap:4px;">
                        ${reviews.map((r) => `<label class="checkbox-inline" style="align-items:flex-start;"><input type="checkbox" data-review-id="${esc(r.id || r.post_id || '')}" checked /> <span style="font-size:11.5px;"><strong>${esc(r.title || '')}</strong> ${esc((r.summary || r.content || '').slice(0, 70))}</span></label>`).join('')}
                    </div>
                ` : ''}
            `;
        } catch {
            customArea.innerHTML = '<div class="form-hint">拉取 NeoDB 预览失败，仍可直接以自动模式发起任务。</div>';
        }
    };

    backdrop.querySelectorAll('input[name="ilCtxMode"]').forEach((radio) => {
        radio.onchange = () => {
            if (!customArea) return;
            customArea.style.display = radio.value === 'custom' ? 'block' : 'none';
            if (radio.value === 'custom') loadCustomNeoDB();
        };
    });

    backdrop.addEventListener('click', async (e) => {
        if (e.target === backdrop) { close(); return; }
        const act = e.target.closest('[data-act]')?.dataset.act;
        if (act === 'close') { close(); return; }
        if (act !== 'submit') return;

        const provider = providerSel.value;
        const model = modelSel.value;
        if (!provider || !model) {
            showToast('请选择 AI 平台与模型', 'warn');
            return;
        }

        const payload = isAlbum
            ? { target_type: 'album', album_id: albumId, provider, model, client_platform: 'web_admin' }
            : {
                target_type: 'track', artist, album, track,
                track_number: Number(trackNumber || 0), disc_number: Number(discNumber || 1),
                provider, model, client_platform: 'web_admin',
            };

        if (isAlbum && albumId > 0) {
            const mode = backdrop.querySelector('input[name="ilCtxMode"]:checked')?.value || 'auto';
            if (mode === 'disabled') {
                payload.external_context_options = { mode: 'disabled' };
            } else if (mode === 'custom' && ctxPreview) {
                const selectedCommentIDs = Array.from(backdrop.querySelectorAll('[data-comment-id]:checked')).map((el) => el.dataset.commentId).filter(Boolean);
                const selectedReviewIDs = Array.from(backdrop.querySelectorAll('[data-review-id]:checked')).map((el) => el.dataset.reviewId).filter(Boolean);
                payload.external_context_options = {
                    mode: 'custom',
                    include_description: Boolean(backdrop.querySelector('#ilIncDesc')?.checked),
                    include_meta: Boolean(backdrop.querySelector('#ilIncMeta')?.checked),
                    selected_comment_ids: selectedCommentIDs,
                    selected_review_ids: selectedReviewIDs,
                };
            } else {
                payload.external_context_options = { mode: 'auto' };
            }
        }

        submitBtn.disabled = true;
        try {
            const jobRes = await api.post('/api/insight-jobs', payload);
            const job = jobRes.job || jobRes;
            showToast(jobRes.existing ? '已命中进行中/现有任务' : `已创建音眸任务 (${provider} / ${model})`, 'ok');
            close();
            if (onCreated) onCreated(job);
            else if (job?.id) navigate(`/insight-jobs/${encodeURIComponent(job.id)}`);
        } catch {
            submitBtn.disabled = false;
        }
    });
}
