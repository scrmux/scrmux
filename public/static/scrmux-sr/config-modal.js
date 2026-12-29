// /static/scrmux-sr/config-modal.js
import {
    AUTO_MODEL_ID,
    DEFAULT_SR_CONFIG,
    MODEL_CATALOG,
    getModelById,
    listSelectableModels,
    resolveAutoModelId,
} from './catalog.js';
import {
    clearAllWeightCaches,
    deleteCachedModelWeight,
    getCachedModelIds,
} from './weight-loader.js';

function formatBytes(bytes) {
    const n = Number(bytes) || 0;
    if (n <= 0) return '0 B';
    if (n < 1024) return `${n} B`;
    if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`;
    return `${(n / (1024 * 1024)).toFixed(1)} MB`;
}

function validateCustomMirrorUrl(rawUrl) {
    const trimmed = String(rawUrl || '').trim();
    if (!trimmed) {
        return { valid: false, message: 'Custom mirror URL is required.' };
    }
    if (!/^https?:\/\//i.test(trimmed)) {
        return { valid: false, message: 'Mirror URL must start with http:// or https://.' };
    }
    try {
        new URL(trimmed);
        return { valid: true, normalized: trimmed.endsWith('/') ? trimmed : `${trimmed}/` };
    } catch {
        return { valid: false, message: 'Invalid mirror URL format.' };
    }
}

function detectIsMobile() {
    if (typeof navigator === 'undefined') return false;
    return (
        /Mobi|Android|iPhone|iPad/i.test(navigator.userAgent) ||
        (navigator.maxTouchPoints > 1 && /Macintosh/i.test(navigator.userAgent))
    );
}

function createBadge(text, variant = '') {
    const span = document.createElement('span');
    span.className = variant ? `scrmux-sr-badge scrmux-sr-badge--${variant}` : 'scrmux-sr-badge';
    span.textContent = text;
    return span;
}

/**
 * 创建超分辨率自定义配置弹窗实例（可插拔依赖，支持卸载清理）
 * @param {{
 *   getConfig: () => typeof DEFAULT_SR_CONFIG,
 *   onSave: (nextConfig: object) => void,
 *   getCurrentResolution?: () => { width: number, height: number } | null,
 *   paramRenderers?: Record<string, (container: HTMLElement, params: object, onChange: (patch: object) => void) => void>,
 *   onToast?: (msg: string, duration?: number) => void,
 * }} deps
 */
export function createSrConfigModal(deps) {
    const {
        getConfig,
        onSave,
        getCurrentResolution = () => null,
        paramRenderers = {},
        onToast = null,
    } = deps;

    const allModels = listSelectableModels();
    const lifecycleAbort = new AbortController();
    const { signal } = lifecycleAbort;

    let destroyed = false;
    let draft = { ...DEFAULT_SR_CONFIG, engineParams: {} };
    let cachedIds = new Set();
    let filterText = '';
    let lastStatus = null;

    /** @type {HTMLDialogElement | null} */
    let dialog = null;
    let els = {};

    function ensureDOM() {
        if (dialog) return dialog;

        dialog = document.createElement('dialog');
        dialog.className = 'scrmux-sr-dialog';
        dialog.setAttribute('aria-label', 'Super Resolution Settings');

        // 防止弹窗内的按键、滚轮或点击事件穿透到远端控制画布
        for (const evtName of ['keydown', 'keyup', 'keypress', 'pointerdown', 'wheel', 'touchstart']) {
            dialog.addEventListener(evtName, (e) => e.stopPropagation(), { signal });
        }
        dialog.addEventListener(
            'click',
            (e) => {
                if (e.target === dialog) close();
            },
            { signal }
        );

        const form = document.createElement('form');
        form.className = 'scrmux-sr-form';
        form.noValidate = true;

        // --- Header ---
        const header = document.createElement('div');
        header.className = 'scrmux-sr-header';

        const titleWrap = document.createElement('div');
        const title = document.createElement('h3');
        title.className = 'scrmux-sr-title';
        title.textContent = 'Super Resolution Settings';
        const subtitle = document.createElement('div');
        subtitle.className = 'scrmux-sr-subtitle';
        subtitle.textContent = 'Select upscaling model, weight mirror, and manage local cache.';
        titleWrap.append(title, subtitle);

        const closeBtn = document.createElement('button');
        closeBtn.type = 'button';
        closeBtn.className = 'scrmux-sr-icon-btn';
        closeBtn.setAttribute('aria-label', 'Close');
        closeBtn.textContent = '×';
        closeBtn.addEventListener('click', () => close(), { signal });
        header.append(titleWrap, closeBtn);

        // --- Status / Progress Bar ---
        const statusBox = document.createElement('div');
        statusBox.className = 'scrmux-sr-status';
        statusBox.hidden = true;
        const statusText = document.createElement('div');
        statusText.className = 'scrmux-sr-status-text';
        const progressTrack = document.createElement('div');
        progressTrack.className = 'scrmux-sr-progress-track';
        const progressFill = document.createElement('div');
        progressFill.className = 'scrmux-sr-progress-fill';
        progressTrack.appendChild(progressFill);
        statusBox.append(statusText, progressTrack);

        // --- Body ---
        const body = document.createElement('div');
        body.className = 'scrmux-sr-body';

        // Model list header + filter
        const modelSectionHead = document.createElement('div');
        modelSectionHead.className = 'scrmux-sr-section-head';
        const modelLabel = document.createElement('span');
        modelLabel.className = 'scrmux-sr-section-label';
        modelLabel.textContent = 'Model';
        const filterInput = document.createElement('input');
        filterInput.type = 'search';
        filterInput.className = 'scrmux-sr-input scrmux-sr-filter';
        filterInput.placeholder = 'Filter models...';
        filterInput.addEventListener(
            'input',
            () => {
                filterText = filterInput.value;
                renderModelList();
            },
            { signal }
        );
        modelSectionHead.append(modelLabel, filterInput);

        const modelList = document.createElement('div');
        modelList.className = 'scrmux-sr-model-list';
        modelList.setAttribute('role', 'radiogroup');
        modelList.setAttribute('aria-label', 'Upscaling Model');

        // Engine-specific dynamic params slot (reserved for future FSR sharpness slider, etc.)
        const paramsSlot = document.createElement('div');
        paramsSlot.className = 'scrmux-sr-params-slot';
        paramsSlot.dataset.engineParamsSlot = '';
        paramsSlot.hidden = true;

        // Weight Mirror settings
        const mirrorSection = document.createElement('div');
        mirrorSection.className = 'scrmux-sr-mirror-section';

        const mirrorField = document.createElement('label');
        mirrorField.className = 'scrmux-sr-field';
        const mirrorLabel = document.createElement('span');
        mirrorLabel.className = 'scrmux-sr-section-label';
        mirrorLabel.textContent = 'Weight Mirror';
        const mirrorSelect = document.createElement('select');
        mirrorSelect.className = 'scrmux-sr-select';
        const mirrorOptions = [
            { value: 'auto', label: 'Auto (jsDelivr -> HuggingFace fallback)' },
            { value: 'jsdelivr', label: 'jsDelivr CDN' },
            { value: 'huggingface', label: 'HuggingFace Mirror' },
            { value: 'custom', label: 'Custom Base URL' },
        ];
        for (const opt of mirrorOptions) {
            mirrorSelect.add(new Option(opt.label, opt.value));
        }
        mirrorSelect.addEventListener(
            'change',
            () => {
                draft.weightMirror = mirrorSelect.value;
                syncMirrorVisibility();
                clearValidationError();
            },
            { signal }
        );
        mirrorField.append(mirrorLabel, mirrorSelect);

        const customUrlWrap = document.createElement('label');
        customUrlWrap.className = 'scrmux-sr-field';
        customUrlWrap.hidden = true;
        const customUrlLabel = document.createElement('span');
        customUrlLabel.className = 'scrmux-sr-hint';
        customUrlLabel.textContent = 'Base URL (must serve weights/... paths)';
        const customUrlInput = document.createElement('input');
        customUrlInput.type = 'url';
        customUrlInput.className = 'scrmux-sr-input';
        customUrlInput.placeholder = 'https://mirror.example.com/websr/';
        customUrlInput.addEventListener(
            'input',
            () => {
                draft.customWeightBaseUrl = customUrlInput.value;
                clearValidationError();
            },
            { signal }
        );
        customUrlWrap.append(customUrlLabel, customUrlInput);

        const validationError = document.createElement('div');
        validationError.className = 'scrmux-sr-error';
        validationError.hidden = true;

        mirrorSection.append(mirrorField, customUrlWrap, validationError);
        body.append(modelSectionHead, modelList, paramsSlot, mirrorSection);

        // --- Footer ---
        const footer = document.createElement('div');
        footer.className = 'scrmux-sr-footer';

        const cacheGroup = document.createElement('div');
        cacheGroup.className = 'scrmux-sr-cache-group';
        const cacheCount = document.createElement('span');
        cacheCount.className = 'scrmux-sr-hint';
        cacheCount.textContent = 'Cached: 0';
        const clearCacheBtn = document.createElement('button');
        clearCacheBtn.type = 'button';
        clearCacheBtn.className = 'scrmux-sr-btn scrmux-sr-btn--danger';
        clearCacheBtn.textContent = 'Clear Cache';
        clearCacheBtn.addEventListener(
            'click',
            async () => {
                clearCacheBtn.disabled = true;
                await clearAllWeightCaches();
                await refreshCacheState();
                onToast?.('Cleared cached super-resolution weights', 2000);
            },
            { signal }
        );
        cacheGroup.append(cacheCount, clearCacheBtn);

        const actionGroup = document.createElement('div');
        actionGroup.className = 'scrmux-sr-actions';
        const resetBtn = document.createElement('button');
        resetBtn.type = 'button';
        resetBtn.className = 'scrmux-sr-btn';
        resetBtn.textContent = 'Reset';
        resetBtn.addEventListener(
            'click',
            () => {
                draft = { ...DEFAULT_SR_CONFIG, engineParams: {} };
                syncFormControls();
                renderModelList();
                renderEngineParams();
                clearValidationError();
            },
            { signal }
        );
        const cancelBtn = document.createElement('button');
        cancelBtn.type = 'button';
        cancelBtn.className = 'scrmux-sr-btn';
        cancelBtn.textContent = 'Cancel';
        cancelBtn.addEventListener('click', () => close(), { signal });
        const saveBtn = document.createElement('button');
        saveBtn.type = 'submit';
        saveBtn.className = 'scrmux-sr-btn scrmux-sr-btn--primary';
        saveBtn.textContent = 'Save & Apply';
        actionGroup.append(resetBtn, cancelBtn, saveBtn);

        footer.append(cacheGroup, actionGroup);

        form.addEventListener(
            'submit',
            (e) => {
                e.preventDefault();
                let normalizedCustomUrl = String(draft.customWeightBaseUrl || '').trim();
                if (draft.weightMirror === 'custom') {
                    const check = validateCustomMirrorUrl(normalizedCustomUrl);
                    if (!check.valid) {
                        validationError.textContent = check.message;
                        validationError.hidden = false;
                        customUrlInput.focus();
                        return;
                    }
                    normalizedCustomUrl = check.normalized;
                }

                onSave({
                    modelId: draft.modelId || AUTO_MODEL_ID,
                    weightMirror: draft.weightMirror || 'auto',
                    customWeightBaseUrl: normalizedCustomUrl,
                    engineParams: { ...(draft.engineParams || {}) },
                });
                close();
            },
            { signal }
        );

        form.append(header, statusBox, body, footer);
        dialog.appendChild(form);
        document.body.appendChild(dialog);

        els = {
            statusBox,
            statusText,
            progressTrack,
            progressFill,
            filterInput,
            modelList,
            paramsSlot,
            mirrorSelect,
            customUrlWrap,
            customUrlInput,
            validationError,
            cacheCount,
            clearCacheBtn,
            mirrorSection,
        };

        if (lastStatus) {
            setStatus(lastStatus);
        }

        return dialog;
    }

    function clearValidationError() {
        if (els.validationError) {
            els.validationError.hidden = true;
            els.validationError.textContent = '';
        }
    }

    function syncMirrorVisibility() {
        if (!els.customUrlWrap) return;
        els.customUrlWrap.hidden = draft.weightMirror !== 'custom';
    }

    function syncFormControls() {
        if (!els.mirrorSelect) return;
        els.mirrorSelect.value = draft.weightMirror || 'auto';
        els.customUrlInput.value = draft.customWeightBaseUrl || '';
        syncMirrorVisibility();
    }

    function getAutoResolvedHint() {
        const res = getCurrentResolution();
        if (!res?.width || !res?.height) return '';
        const targetId = resolveAutoModelId(res.width, res.height, { isMobile: detectIsMobile() });
        const target = getModelById(targetId);
        return target ? `Current (${res.width}x${res.height}) -> ${target.label}` : '';
    }

    function renderEngineParams() {
        const selected = allModels.find((m) => m.id === draft.modelId);
        const needsMirror = Boolean(selected?.isAuto || selected?.weight?.source === 'remote');
        els.mirrorSection.hidden = !needsMirror;
        if (!els.paramsSlot) return;
        const renderer = selected?.engine ? paramRenderers[selected.engine] : null;
        if (typeof renderer !== 'function') {
            els.paramsSlot.hidden = true;
            els.paramsSlot.replaceChildren();
            return;
        }
        els.paramsSlot.replaceChildren();
        renderer(els.paramsSlot, draft.engineParams || {}, (patch) => {
            draft.engineParams = { ...(draft.engineParams || {}), ...patch };
        });
        els.paramsSlot.hidden = els.paramsSlot.childElementCount === 0;
        
    }

    function renderModelList() {
        if (!els.modelList) return;
        const q = filterText.trim().toLowerCase();
        const filtered = q
            ? allModels.filter((m) =>
                [m.id, m.label, m.description, m.formatLabel, m.scaleLabel]
                    .filter(Boolean)
                    .join(' ')
                    .toLowerCase()
                    .includes(q)
            )
            : allModels;

        if (filtered.length === 0) {
            const empty = document.createElement('div');
            empty.className = 'scrmux-sr-empty';
            empty.textContent = 'No models match your filter.';
            els.modelList.replaceChildren(empty);
            return;
        }

        const autoHint = getAutoResolvedHint();
        const frag = document.createDocumentFragment();

        for (const model of filtered) {
            const isSelected = draft.modelId === model.id;
            const isCached = cachedIds.has(model.id);

            const item = document.createElement('div');
            item.className = isSelected ? 'scrmux-sr-model-item is-selected' : 'scrmux-sr-model-item';
            item.setAttribute('role', 'radio');
            item.setAttribute('aria-checked', String(isSelected));
            item.tabIndex = 0;

            const selectThis = () => {
                draft.modelId = model.id;
                renderModelList();
                renderEngineParams();
            };
            item.addEventListener('click', selectThis);
            item.addEventListener('keydown', (e) => {
                if (e.key === 'Enter' || e.key === ' ') {
                    e.preventDefault();
                    selectThis();
                }
            });

            const main = document.createElement('div');
            main.className = 'scrmux-sr-model-main';

            const topRow = document.createElement('div');
            topRow.className = 'scrmux-sr-model-top';

            const name = document.createElement('span');
            name.className = 'scrmux-sr-model-name';
            name.textContent = model.label;
            topRow.appendChild(name);

            if (model.scaleLabel) {
                topRow.appendChild(createBadge(model.scaleLabel, model.scale === 4 ? 'warn' : ''));
            }
            if (model.formatLabel && !model.isAuto) {
                topRow.appendChild(createBadge(model.formatLabel));
            }
            if (model.isBuiltin) {
                topRow.appendChild(createBadge('Built-in', 'ok'));
            } else if (isCached) {
                topRow.appendChild(createBadge('Cached', 'ok'));
            }
            if (model.sizeLabel && !model.isBuiltin) {
                topRow.appendChild(createBadge(model.sizeLabel));
            }

            const desc = document.createElement('div');
            desc.className = 'scrmux-sr-model-desc';
            desc.textContent =
                model.isAuto && autoHint
                    ? `${model.description} ${autoHint}`
                    : model.description || model.id;

            main.append(topRow, desc);
            item.appendChild(main);

            if (isCached && model.weight?.source === 'remote') {
                const delBtn = document.createElement('button');
                delBtn.type = 'button';
                delBtn.className = 'scrmux-sr-icon-btn scrmux-sr-del-cache';
                delBtn.title = `Remove cached weight for ${model.label}`;
                delBtn.setAttribute('aria-label', delBtn.title);
                delBtn.textContent = '×';
                delBtn.addEventListener('click', async (e) => {
                    e.stopPropagation();
                    delBtn.disabled = true;
                    await deleteCachedModelWeight(model);
                    await refreshCacheState();
                });
                item.appendChild(delBtn);
            }

            frag.appendChild(item);
        }

        els.modelList.replaceChildren(frag);
    }

    async function refreshCacheState() {
        const nextCached = await getCachedModelIds(MODEL_CATALOG);
        if (destroyed) return;
        cachedIds = nextCached;

        if (els.cacheCount) {
            els.cacheCount.textContent = `Cached: ${cachedIds.size}`;
        }
        if (els.clearCacheBtn) {
            els.clearCacheBtn.disabled = cachedIds.size === 0;
        }
        if (dialog?.open) {
            renderModelList();
        }
    }

    function setStatus(status) {
        lastStatus = status;
        if (!els.statusBox) return;

        if (!status || status.phase === 'idle') {
            els.statusBox.hidden = true;
            return;
        }

        els.statusBox.hidden = false;
        els.statusBox.dataset.phase = status.phase;

        const label = status.modelLabel || status.modelId || 'Model';
        if (status.phase === 'downloading') {
            const total = Number(status.total) || 0;
            const loaded = Number(status.loaded) || 0;
            const pct = total > 0 ? Math.min(100, Math.round((loaded / total) * 100)) : 0;
            els.statusText.textContent =
                total > 0
                    ? `Downloading ${label} (${status.source || 'cdn'}): ${formatBytes(loaded)} / ${formatBytes(total)} (${pct}%)`
                    : `Downloading ${label} (${status.source || 'cdn'}): ${formatBytes(loaded)}`;
            els.progressTrack.hidden = false;
            els.progressFill.classList.toggle('is-indeterminate', total <= 0);
            els.progressFill.style.width = total > 0 ? `${pct}%` : '40%';
        } else if (status.phase === 'verifying') {
            els.statusText.textContent = `Verifying ${label}...`;
            els.progressTrack.hidden = false;
            els.progressFill.classList.add('is-indeterminate');
            els.progressFill.style.width = '100%';
        } else if (status.phase === 'cache') {
            els.statusText.textContent = `Loading ${label} from local cache...`;
            els.progressTrack.hidden = false;
            els.progressFill.classList.add('is-indeterminate');
            els.progressFill.style.width = '100%';
        } else if (status.phase === 'initializing') {
            els.statusText.textContent = `Initializing ${label} on WebGPU...`;
            els.progressTrack.hidden = false;
            els.progressFill.classList.add('is-indeterminate');
            els.progressFill.style.width = '100%';
        } else if (status.phase === 'ready') {
            els.statusText.textContent = `Active: ${label}`;
            els.progressTrack.hidden = true;
        } else if (status.phase === 'error') {
            els.statusText.textContent = `Error: ${status.message || 'Initialization failed'}`;
            els.progressTrack.hidden = true;
        }
    }

    function open() {
        if (destroyed) return;
        const modal = ensureDOM();
        const current = getConfig() || DEFAULT_SR_CONFIG;
        draft = {
            ...DEFAULT_SR_CONFIG,
            ...current,
            engineParams: { ...(current.engineParams || {}) },
        };
        filterText = '';
        els.filterInput.value = '';
        clearValidationError();
        syncFormControls();
        renderModelList();
        renderEngineParams();

        if (!modal.open) {
            modal.showModal();
        }
        refreshCacheState();
    }

    function close() {
        if (dialog?.open) {
            dialog.close();
        }
    }

    function isOpen() {
        return Boolean(dialog?.open);
    }

    function destroy() {
        if (destroyed) return;
        destroyed = true;
        lifecycleAbort.abort();
        close();
        dialog?.remove();
        dialog = null;
        els = {};
        cachedIds.clear();
    }

    return Object.freeze({
        open,
        close,
        isOpen,
        destroy,
        setStatus,
        refreshCacheState,
    });
}