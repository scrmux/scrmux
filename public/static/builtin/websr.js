// /static/builtin/websr.js
import { definePlugin, PERMISSIONS } from '@scrmux/sdk';
import {
    AUTO_MODEL_ID,
    DEFAULT_SR_CONFIG,
    ENGINE_TYPES,
    getModelById,
    resolveModelMeta,
} from '../scrmux-sr/catalog.js';
import { createSrConfigModal } from '../scrmux-sr/config-modal.js';

const WEBSR_ICON_PATH =
    'm12 2 1.8 6.2L20 10l-6.2 1.8L12 18l-1.8-6.2L4 10l6.2-1.8L12 2zm7 13 .8 2.2L22 18l-2.2.8L19 21l-.8-2.2L16 18l2.2-.8L19 15z';

const WORKER_URL = new URL('../scrmux-sr/worker.js', import.meta.url);
const CONFIG_MODAL_STYLE_URL = new URL('../scrmux-sr/config-modal.css', import.meta.url).href;
const STORAGE_CONFIG_KEY = 'sr_config';
const VALID_MIRRORS = new Set(['auto', 'jsdelivr', 'huggingface', 'custom']);

// FSR 参数面板渲染器（挂载到 config-modal.js 预留的 paramsSlot）
function renderFsrParams(container, currentParams, onChange) {
    const scale = currentParams.scale ?? 'viewport';
    const sharpness = currentParams.sharpness ?? 0.8;
    const denoise = currentParams.denoise !== false;

    const wrap = document.createElement('div');
    wrap.className = 'scrmux-sr-fsr-params';

    // 1) 输出缩放模式
    const scaleField = document.createElement('label');
    scaleField.className = 'scrmux-sr-field';
    const scaleLabel = document.createElement('span');
    scaleLabel.className = 'scrmux-sr-section-label';
    scaleLabel.textContent = 'Output Scale';
    const scaleSelect = document.createElement('select');
    scaleSelect.className = 'scrmux-sr-select';
    [
        { value: 'viewport', label: 'Fit Viewport (Auto)' },
        { value: '1', label: '1.0x (Sharpen Only)' },
        { value: '1.25', label: '1.25x' },
        { value: '1.5', label: '1.5x' },
        { value: '2', label: '2.0x' },
    ].forEach((opt) => scaleSelect.add(new Option(opt.label, opt.value, false, String(scale) === opt.value)));
    scaleSelect.addEventListener('change', () => {
        onChange({ scale: scaleSelect.value === 'viewport' ? 'viewport' : Number(scaleSelect.value) });
    });
    scaleField.append(scaleLabel, scaleSelect);

    // 2) RCAS 锐度滑块
    const sharpField = document.createElement('label');
    sharpField.className = 'scrmux-sr-field';
    const sharpHead = document.createElement('div');
    sharpHead.className = 'scrmux-sr-section-head';
    const sharpLabel = document.createElement('span');
    sharpLabel.className = 'scrmux-sr-section-label';
    sharpLabel.textContent = 'Sharpness (RCAS)';
    const sharpVal = document.createElement('span');
    sharpVal.className = 'scrmux-sr-hint';
    sharpVal.textContent = Number(sharpness).toFixed(2);
    sharpHead.append(sharpLabel, sharpVal);

    const sharpInput = document.createElement('input');
    sharpInput.type = 'range';
    sharpInput.min = '0';
    sharpInput.max = '1';
    sharpInput.step = '0.05';
    sharpInput.value = String(sharpness);
    sharpInput.className = 'scrmux-sr-range';
    sharpInput.addEventListener('input', () => {
        const v = Number(sharpInput.value);
        sharpVal.textContent = v.toFixed(2);
        onChange({ sharpness: v });
    });
    sharpField.append(sharpHead, sharpInput);

    // 3) 降噪抑制
    const denoiseLabel = document.createElement('label');
    denoiseLabel.className = 'scrmux-sr-checkbox';
    const denoiseInput = document.createElement('input');
    denoiseInput.type = 'checkbox';
    denoiseInput.checked = denoise;
    denoiseInput.addEventListener('change', () => {
        onChange({ denoise: denoiseInput.checked });
    });
    const denoiseText = document.createElement('span');
    denoiseText.className = 'scrmux-sr-hint';
    denoiseText.textContent = 'Contrast-adaptive denoise (reduces compression artifacts)';
    denoiseLabel.append(denoiseInput, denoiseText);

    wrap.append(scaleField, sharpField, denoiseLabel);
    container.appendChild(wrap);
}

function renderSgsrParams(container, currentParams, onChange) {
    const scale = currentParams.scale ?? 'viewport';
    const edgeSharpness = currentParams.edgeSharpness ?? 2.0;
    const edgeThreshold = currentParams.edgeThreshold ?? 8;
    const useEdgeDirection = currentParams.useEdgeDirection !== false;

    const wrap = document.createElement('div');
    wrap.className = 'scrmux-sr-fsr-params';

    // 1) 输出缩放模式
    const scaleField = document.createElement('label');
    scaleField.className = 'scrmux-sr-field';
    const scaleLabel = document.createElement('span');
    scaleLabel.className = 'scrmux-sr-section-label';
    scaleLabel.textContent = 'Output Scale';
    const scaleSelect = document.createElement('select');
    scaleSelect.className = 'scrmux-sr-select';
    [
        { value: 'viewport', label: 'Fit Viewport (Auto)' },
        { value: '1', label: '1.0x (Sharpen Only)' },
        { value: '1.25', label: '1.25x' },
        { value: '1.5', label: '1.5x' },
        { value: '2', label: '2.0x' },
    ].forEach((opt) =>
        scaleSelect.add(new Option(opt.label, opt.value, false, String(scale) === opt.value))
    );
    scaleSelect.addEventListener('change', () => {
        onChange({ scale: scaleSelect.value === 'viewport' ? 'viewport' : Number(scaleSelect.value) });
    });
    scaleField.append(scaleLabel, scaleSelect);

    // 2) 边缘锐化强度（1.0 ~ 4.0）
    const sharpField = document.createElement('label');
    sharpField.className = 'scrmux-sr-field';
    const sharpHead = document.createElement('div');
    sharpHead.className = 'scrmux-sr-section-head';
    const sharpLabel = document.createElement('span');
    sharpLabel.className = 'scrmux-sr-section-label';
    sharpLabel.textContent = 'Edge Sharpness';
    const sharpVal = document.createElement('span');
    sharpVal.className = 'scrmux-sr-hint';
    sharpVal.textContent = Number(edgeSharpness).toFixed(1);
    sharpHead.append(sharpLabel, sharpVal);

    const sharpInput = document.createElement('input');
    sharpInput.type = 'range';
    sharpInput.min = '1';
    sharpInput.max = '4';
    sharpInput.step = '0.1';
    sharpInput.value = String(edgeSharpness);
    sharpInput.className = 'scrmux-sr-range';
    sharpInput.addEventListener('input', () => {
        const v = Number(sharpInput.value);
        sharpVal.textContent = v.toFixed(1);
        onChange({ edgeSharpness: v });
    });
    sharpField.append(sharpHead, sharpInput);

    // 3) 边缘检测阈值（0 ~ 32 / 255）
    const threshField = document.createElement('label');
    threshField.className = 'scrmux-sr-field';
    const threshHead = document.createElement('div');
    threshHead.className = 'scrmux-sr-section-head';
    const threshLabel = document.createElement('span');
    threshLabel.className = 'scrmux-sr-section-label';
    threshLabel.textContent = 'Edge Threshold';
    const threshVal = document.createElement('span');
    threshVal.className = 'scrmux-sr-hint';
    threshVal.textContent = `${Math.round(edgeThreshold)} / 255`;
    threshHead.append(threshLabel, threshVal);

    const threshInput = document.createElement('input');
    threshInput.type = 'range';
    threshInput.min = '0';
    threshInput.max = '32';
    threshInput.step = '1';
    threshInput.value = String(edgeThreshold);
    threshInput.className = 'scrmux-sr-range';
    threshInput.addEventListener('input', () => {
        const v = Number(threshInput.value);
        threshVal.textContent = `${v} / 255`;
        onChange({ edgeThreshold: v });
    });
    threshField.append(threshHead, threshInput);

    // 4) 边缘方向自适应开关
    const dirLabel = document.createElement('label');
    dirLabel.className = 'scrmux-sr-checkbox';
    const dirInput = document.createElement('input');
    dirInput.type = 'checkbox';
    dirInput.checked = useEdgeDirection;
    dirInput.addEventListener('change', () => {
        onChange({ useEdgeDirection: dirInput.checked });
    });
    const dirText = document.createElement('span');
    dirText.className = 'scrmux-sr-hint';
    dirText.textContent = 'Edge-directed upscaling (disable for simpler isotropic filter)';
    dirLabel.append(dirInput, dirText);

    wrap.append(scaleField, sharpField, threshField, dirLabel);
    container.appendChild(wrap);
}

const ENGINE_PARAM_RENDERERS = Object.freeze({
    [ENGINE_TYPES.FSR]: renderFsrParams,
    [ENGINE_TYPES.SGSR]: renderSgsrParams,
});
const VIEWPORT_SCALED_ENGINES = new Set([ENGINE_TYPES.FSR, ENGINE_TYPES.SGSR]);


export const WEBSR_TOOLBAR_BUTTONS = [
    {
        id: 'websrToggleButton',
        title: 'Super Resolution',
        titleKey: 'super_resolution',
        iconPath: WEBSR_ICON_PATH,
        toggle: true,
    },
];

function detectIsMobile() {
    if (typeof navigator === 'undefined') return false;
    return (
        /Mobi|Android|iPhone|iPad/i.test(navigator.userAgent) ||
        (navigator.maxTouchPoints > 1 && /Macintosh/i.test(navigator.userAgent))
    );
}

function normalizeConfig(raw) {
    const src = raw && typeof raw === 'object' ? raw : {};
    const rawModelId = typeof src.modelId === 'string' ? src.modelId : AUTO_MODEL_ID;
    const modelId =
        rawModelId === AUTO_MODEL_ID || getModelById(rawModelId)
            ? rawModelId
            : AUTO_MODEL_ID;
    const weightMirror = VALID_MIRRORS.has(src.weightMirror) ? src.weightMirror : 'auto';
    const customWeightBaseUrl =
        typeof src.customWeightBaseUrl === 'string' ? src.customWeightBaseUrl.trim() : '';
    const engineParams =
        src.engineParams && typeof src.engineParams === 'object' && !Array.isArray(src.engineParams)
            ? { ...src.engineParams }
            : {};

    return {
        modelId,
        weightMirror,
        customWeightBaseUrl,
        engineParams,
    };
}

function shallowEqual(a, b) {
    const objA = a && typeof a === 'object' ? a : {};
    const objB = b && typeof b === 'object' ? b : {};
    const keysA = Object.keys(objA);
    const keysB = Object.keys(objB);
    if (keysA.length !== keysB.length) return false;
    for (const key of keysA) {
        if (objA[key] !== objB[key]) return false;
    }
    return true;
}

export default definePlugin({
    id: 'scrmux.builtin.websr',
    name: 'WebSR Super Resolution',
    version: '1.1.0',
    description: 'Real-time WebGPU neural video upscaling with selectable models and local cache.',
    author: 'scrmux',
    scope: 'global',
    iconPath: WEBSR_ICON_PATH,
    permissions: [PERMISSIONS.UI, PERMISSIONS.SCREEN, PERMISSIONS.SYSTEM],
    toolbarButtons: WEBSR_TOOLBAR_BUTTONS,
    hasConfigurator: true,

    setup(ctx) {
        ctx.ui.injectStyleUrl(CONFIG_MODAL_STYLE_URL);

        let websrWorker = null;
        let boundStreamWorker = null;
        let activeModelMeta = null;
        let pendingModelId = null;

        let renderGeneration = 0;
        let isReady = false;
        let isEnabled = false;
        let isShowingOutput = false;
        let fadeTimer = null;
        let outputResolution = null;

        let statisticsEnabled = false;
        let statisticsGeneration = 0;
        let previousStatistics = null;
        let outputFps = null;

        function loadConfig() {
            const stored = ctx.storage.get(STORAGE_CONFIG_KEY, DEFAULT_SR_CONFIG);
            return normalizeConfig(stored);
        }

        function buildRuntimeParams(config, modelMeta) {
            const base = { ...(config.engineParams || {}) };
            if (VIEWPORT_SCALED_ENGINES.has(modelMeta?.engine)) {
                const container = ctx.screen.getContainer();
                const rect = container?.getBoundingClientRect();
                const dpr = Math.max(1, window.devicePixelRatio || 1);
                base.targetWidth = rect?.width ? Math.round(rect.width * dpr) : 0;
                base.targetHeight = rect?.height ? Math.round(rect.height * dpr) : 0;
            }
            return base;
        }

        function getActiveStreamWorker() {
            return ctx.session.getStreamWorker() || null;
        }

        function getCurrentResolution() {
            const res = ctx.screen.getVideoResolution();
            if (!res?.width || !res?.height) return null;
            return { width: Number(res.width), height: Number(res.height) };
        }

        function resolveTargetModel(config, resolution) {
            const w = resolution?.width || 1280;
            const h = resolution?.height || 720;
            return resolveModelMeta(config.modelId, w, h, { isMobile: detectIsMobile() });
        }

        function resetStatistics() {
            statisticsGeneration++;
            previousStatistics = null;
            outputFps = null;
        }

        // 初始化双 Canvas 层叠样式（canvas-sr 在上层纯展示，canvas-2d 在下层承接输入事件）
        function ensureCanvasLayers() {
            const container = ctx.screen.getContainer();
            const canvas2d = ctx.screen.getRemoteCanvas();
            const canvasSR = ctx.screen.getSrCanvas();
            if (!container || !canvas2d || !canvasSR) {
                throw new Error('缺少必要的视频容器或双 Canvas 节点');
            }

            if (getComputedStyle(container).position === 'static') {
                container.style.position = 'relative';
            }

            Object.assign(canvas2d.style, {
                position: 'relative',
                zIndex: '0',
                opacity: isShowingOutput ? '0' : '1',
            });

            Object.assign(canvasSR.style, {
                position: 'absolute',
                inset: '0',
                width: '100%',
                height: '100%',
                objectFit: 'contain',
                pointerEvents: 'none',
                zIndex: '1',
                opacity: isShowingOutput ? '1' : '0',
            });
        }

        // 仅在切换模型重建 Worker、崩溃或卸载时替换已锁定 OffscreenCanvas 上下文的 canvas-sr
        function replaceDeadSrCanvas() {
            const oldSr = ctx.screen.getSrCanvas();
            if (!oldSr) return null;
            const freshSr = oldSr.cloneNode(false);
            oldSr.replaceWith(freshSr);
            return freshSr;
        }

        function destroyWorkerInstance({ replaceCanvas = true } = {}) {
            if (!websrWorker) {
                isReady = false;
                boundStreamWorker = null;
                activeModelMeta = null;
                pendingModelId = null;
                return;
            }
            try {
                websrWorker.postMessage({ type: 'abort-load' });
            } catch {
                // ignore
            }
            websrWorker.terminate();
            websrWorker = null;
            isReady = false;
            boundStreamWorker = null;
            activeModelMeta = null;
            pendingModelId = null;

            if (replaceCanvas) {
                replaceDeadSrCanvas();
            }
        }

        function bindChannelToStreamWorker(
            streamWorker,
            isInitialInit = false,
            offscreenSR = null,
            initPayload = null
        ) {
            const channel = new MessageChannel();

            if (isInitialInit) {
                websrWorker.postMessage(
                    {
                        type: 'init',
                        canvas: offscreenSR,
                        port: channel.port2,
                        ...initPayload,
                    },
                    [offscreenSR, channel.port2]
                );
            } else {
                websrWorker.postMessage({ type: 'set-source-port', port: channel.port2 }, [
                    channel.port2,
                ]);
            }

            streamWorker.postMessage({ type: 'set-sr-port', port: channel.port1 }, [channel.port1]);
            boundStreamWorker = streamWorker;
        }

        function showSrLayer() {
            if (isShowingOutput) return;
            isShowingOutput = true;

            const canvas2d = ctx.screen.getRemoteCanvas();
            const canvasSR = ctx.screen.getSrCanvas();
            if (!canvas2d || !canvasSR) return;

            clearTimeout(fadeTimer);
            canvasSR.style.transition = 'opacity 180ms ease';
            canvasSR.style.opacity = '1';

            fadeTimer = setTimeout(() => {
                const current2d = ctx.screen.getRemoteCanvas();
                if (isShowingOutput && current2d) {
                    current2d.style.opacity = '0';
                }
            }, 190);
        }

        function show2dLayer() {
            isShowingOutput = false;
            outputResolution = null;
            resetStatistics();
            clearTimeout(fadeTimer);

            const canvas2d = ctx.screen.getRemoteCanvas();
            const canvasSR = ctx.screen.getSrCanvas();
            if (canvas2d) {
                canvas2d.style.transition = 'none';
                canvas2d.style.opacity = '1';
            }
            if (canvasSR) {
                canvasSR.style.transition = 'opacity 150ms ease';
                canvasSR.style.opacity = '0';
            }
        }

        const button = ctx.ui.addButton({
            id: 'websrToggleButton',
            onClick: () => {
                if (isEnabled) {
                    disableUpscaling();
                    return;
                }
                enableUpscaling().catch((error) => {
                    console.error('[websr] Failed to enable WebSR:', error);
                });
            },
        });
        button.setAttribute('aria-pressed', 'false');

        function setButtonState({ active = false, loading = false }) {
            button.classList.toggle('active', active);
            button.classList.toggle('is-loading', loading);
            button.setAttribute('aria-pressed', String(active));
            button.setAttribute('aria-busy', String(loading));
        }

        const configModal = createSrConfigModal({
            getConfig: loadConfig,
            getCurrentResolution,
            paramRenderers: ENGINE_PARAM_RENDERERS,
            onToast: (msg, duration) => ctx.ui.toast(msg, duration),
            onSave: (nextConfig) => handleConfigSave(nextConfig),
        });

        ctx.ui.onConfigure(() => {
            configModal.open();
        });

        function handleFatalError(error) {
            const msg = error?.message || String(error);
            const failedLabel = activeModelMeta?.label || pendingModelId || 'Model';
            console.error('[websr] Rendering failed:', error);

            renderGeneration++;
            isEnabled = false;
            getActiveStreamWorker()?.postMessage({ type: 'toggle-sr', enabled: false });
            destroyWorkerInstance({ replaceCanvas: true });
            show2dLayer();
            setButtonState({ active: false, loading: false });
            configModal.setStatus({
                phase: 'error',
                modelLabel: failedLabel,
                message: msg,
            });
            ctx.ui.toast(`超分辨率失败: ${msg}`, 3500);
        }

        async function enableUpscaling(configOverride = null, resolutionOverride = null) {
            const streamWorker = getActiveStreamWorker();
            if (!streamWorker) {
                throw new Error('视频流工作线程尚未就绪');
            }

            const resolution = resolutionOverride || getCurrentResolution();
            if (!resolution?.width || !resolution?.height) {
                throw new Error('请等待视频画面加载后再开启超分辨率');
            }

            if (!('transferControlToOffscreen' in HTMLCanvasElement.prototype)) {
                throw new Error('当前浏览器不支持 OffscreenCanvas');
            }

            const config = configOverride ? normalizeConfig(configOverride) : loadConfig();
            const targetModel = resolveTargetModel(config, resolution);
            if (!targetModel) {
                throw new Error('未找到可用的超分辨率模型');
            }

            ensureCanvasLayers();
            const generation = ++renderGeneration;
            isEnabled = true;
            isShowingOutput = false;

            // 保守重建策略：若已有 Worker 但目标模型不一致，先彻底销毁旧 Worker 并重建
            if (websrWorker && activeModelMeta?.id !== targetModel.id) {
                destroyWorkerInstance({ replaceCanvas: true });
            }

            let notifiedDownload = false;

            const attachWorkerHandlers = (targetWorker, onReadyResolve, onReadyReject) => {
                targetWorker.onmessage = (event) => {
                    const data = event.data || {};
                    const { type, message, width, height } = data;
                    if (generation !== renderGeneration || !isEnabled) return;

                    if (type === 'load-progress') {
                        configModal.setStatus(data);
                        if (data.phase === 'downloading' && !notifiedDownload) {
                            notifiedDownload = true;
                            ctx.ui.toast(`Downloading model: ${data.modelLabel || targetModel.label}`, 2200);
                        }
                    } else if (type === 'ready') {
                        isReady = true;
                        activeModelMeta = getModelById(data.modelId) || targetModel;
                        pendingModelId = null;
                        configModal.setStatus({
                            phase: 'ready',
                            modelId: activeModelMeta.id,
                            modelLabel: activeModelMeta.label,
                        });
                        if (activeModelMeta.weight?.source === 'remote') {
                            configModal.refreshCacheState();
                        }
                        onReadyResolve?.();
                    } else if (type === 'done') {
                        if (!width || !height) {
                            handleFatalError(new Error('WebSR 输出画布为空'));
                            return;
                        }
                        outputResolution = { width, height };
                        showSrLayer();
                        ctx.screen.syncInputSurfaceBounds();
                    } else if (
                        type === 'statistics' &&
                        statisticsEnabled &&
                        data.generation === statisticsGeneration &&
                        isShowingOutput
                    ) {
                        const { frames, timestamp } = data;
                        if (
                            previousStatistics &&
                            timestamp > previousStatistics.timestamp &&
                            frames >= previousStatistics.frames
                        ) {
                            outputFps =
                                ((frames - previousStatistics.frames) * 1000) /
                                (timestamp - previousStatistics.timestamp);
                        }
                        previousStatistics = { frames, timestamp };
                    } else if (type === 'error') {
                        const err = new Error(message || 'Unknown WebSR worker error');
                        if (!isReady) onReadyReject?.(err);
                        else handleFatalError(err);
                    }
                };

                targetWorker.onerror = (event) => {
                    const err = new Error(event.message || 'WebSR worker crashed');
                    if (!isReady) onReadyReject?.(err);
                    else handleFatalError(err);
                };
            };

            try {
                if (!websrWorker) {
                    isReady = false;
                    pendingModelId = targetModel.id;
                    setButtonState({ active: false, loading: true });

                    const srCanvas = ctx.screen.getSrCanvas();
                    const offscreenSR = srCanvas.transferControlToOffscreen();

                    websrWorker = new Worker(WORKER_URL, { type: 'module' });

                    await new Promise((resolve, reject) => {
                        attachWorkerHandlers(websrWorker, resolve, reject);
                        bindChannelToStreamWorker(streamWorker, true, offscreenSR, {
                            resolution_width: resolution.width,
                            resolution_height: resolution.height,
                            modelId: targetModel.id,
                            weightMirror: config.weightMirror,
                            customWeightBaseUrl: config.customWeightBaseUrl,
                            engineParams: buildRuntimeParams(config, targetModel),
                        });
                    });
                } else {
                    attachWorkerHandlers(websrWorker, null, null);
                    if (boundStreamWorker !== streamWorker) {
                        bindChannelToStreamWorker(streamWorker, false);
                    }
                    configModal.setStatus({
                        phase: 'ready',
                        modelId: activeModelMeta?.id || targetModel.id,
                        modelLabel: activeModelMeta?.label || targetModel.label,
                    });
                }

                if (generation !== renderGeneration || !isEnabled) return;

                streamWorker.postMessage({ type: 'toggle-sr', enabled: true });
                setButtonState({ active: true, loading: false });
            } catch (error) {
                if (generation === renderGeneration && isEnabled) {
                    handleFatalError(error);
                }
                throw error;
            }
        }

        function disableUpscaling() {
            renderGeneration++;
            isEnabled = false;

            getActiveStreamWorker()?.postMessage({ type: 'toggle-sr', enabled: false });

            if (isReady && websrWorker) {
                // 已就绪时保留 warm Worker，方便下次开关秒开
                websrWorker.postMessage({ type: 'reset' });
            } else {
                // 下载或初始化阶段取消时直接终止 Worker，中止请求并释放未完成画布
                destroyWorkerInstance({ replaceCanvas: true });
            }

            show2dLayer();
            setButtonState({ active: false, loading: false });
            configModal.setStatus({ phase: 'idle' });
        }

        async function rebuildForConfig(config, resolutionOverride = null) {
            getActiveStreamWorker()?.postMessage({ type: 'toggle-sr', enabled: false });
            show2dLayer();
            destroyWorkerInstance({ replaceCanvas: true });
            await enableUpscaling(config, resolutionOverride);
        }

        function handleConfigSave(nextConfig) {
            const prevConfig = loadConfig();
            const normalized = normalizeConfig(nextConfig);
            ctx.storage.set(STORAGE_CONFIG_KEY, normalized);

            if (!isEnabled) {
                configModal.setStatus({ phase: 'idle' });
                ctx.ui.toast('Saved', 1800);
                return;
            }

            const streamWorker = getActiveStreamWorker();
            const resolution = getCurrentResolution();
            if (!streamWorker || !resolution) {
                // 会话暂未就绪时先释放旧 Worker，等流恢复后按新配置挂载
                destroyWorkerInstance({ replaceCanvas: true });
                show2dLayer();
                configModal.setStatus({ phase: 'idle' });
                return;
            }

            const nextMeta = resolveTargetModel(normalized, resolution);
            const currentId = pendingModelId || activeModelMeta?.id || null;
            const mirrorChanged =
                prevConfig.weightMirror !== normalized.weightMirror ||
                prevConfig.customWeightBaseUrl !== normalized.customWeightBaseUrl;
            const modelChanged = Boolean(nextMeta && currentId !== nextMeta.id);

            if (modelChanged || (!isReady && mirrorChanged)) {
                ctx.ui.toast(`Switching to: ${nextMeta.label}`, 2000);
                rebuildForConfig(normalized, resolution).catch((err) => {
                    console.error('[websr] Failed to switch model:', err);
                });
                return;
            }

            if (isReady && websrWorker && !shallowEqual(prevConfig.engineParams, normalized.engineParams)) {
                websrWorker.postMessage({
                    type: 'update-params',
                    params: buildRuntimeParams(normalized, nextMeta),
                });
            }
        }

        // 1. 监听分辨率变化：仅在 Auto 模式下跨档位切换时保守重建 Worker
        if (typeof ctx.screen.onResolutionChange === 'function') {
            ctx.screen.onResolutionChange(
                ({ width, height }) => {
                    if (!isEnabled) return;
                    const config = loadConfig();
                    if (config.modelId !== AUTO_MODEL_ID) return;

                    const streamWorker = getActiveStreamWorker();
                    if (!streamWorker) return;

                    const nextMeta = resolveTargetModel(config, { width, height });
                    const currentId = pendingModelId || activeModelMeta?.id || null;
                    if (nextMeta && nextMeta.id !== currentId) {
                        rebuildForConfig(config, { width, height }).catch((err) => {
                            console.error('[websr] Auto model switch failed:', err);
                        });
                    }
                },
                { immediate: false }
            );
        }

        // 2. 监听会话状态流转，重连创建新 streamWorker 时自动重绑通道或按新分辨率重建
        ctx.session.onStateChange(
            ({ state }) => {
                if (state === 'idle' || state === 'no-signal') {
                    boundStreamWorker = null;
                    show2dLayer();
                    return;
                }

                if (state === 'streaming') {
                    const newStreamWorker = getActiveStreamWorker();
                    if (!newStreamWorker || !isEnabled) return;

                    const config = loadConfig();
                    const resolution = getCurrentResolution();
                    const nextMeta = resolution ? resolveTargetModel(config, resolution) : null;
                    const currentId = pendingModelId || activeModelMeta?.id || null;

                    if (!websrWorker || (config.modelId === AUTO_MODEL_ID && nextMeta && nextMeta.id !== currentId)) {
                        rebuildForConfig(config, resolution).catch((err) => {
                            console.error('[websr] Failed to restore super resolution:', err);
                        });
                        return;
                    }

                    if (!isReady) return;

                    if (boundStreamWorker !== newStreamWorker) {
                        bindChannelToStreamWorker(newStreamWorker, false);
                    }
                    ensureCanvasLayers();
                    isShowingOutput = false;
                    outputResolution = null;
                    resetStatistics();
                    websrWorker.postMessage({ type: 'reset' });
                    newStreamWorker.postMessage({ type: 'toggle-sr', enabled: true });
                }
            },
            { immediate: false }
        );

        // 3. 注册超分统计服务供 statistics 插件查询
        ctx.services.register('websr:getStats', () => ({
            fps: outputResolution ? outputFps : null,
            outputResolution,
            modelId: activeModelMeta?.id ?? null,
        }));

        ctx.services.register('websr:setStatsEnabled', (enabled) => {
            statisticsEnabled = Boolean(enabled);
            resetStatistics();
        });

        ctx.services.register('websr:requestStats', () => {
            if (statisticsEnabled && isEnabled && isShowingOutput && websrWorker) {
                websrWorker.postMessage({
                    type: 'get-statistics',
                    generation: statisticsGeneration,
                });
            }
        });


        let resizeTimer = null;
        let viewportObserver = null;
        const containerForResize = ctx.screen.getContainer();
        if (containerForResize && typeof ResizeObserver !== 'undefined') {
            viewportObserver = new ResizeObserver(() => {
                if (!isEnabled || !isReady || !websrWorker || VIEWPORT_SCALED_ENGINES.has(activeModelMeta?.engine)) return;
                const cfg = loadConfig();
                if ((cfg.engineParams?.scale ?? 'viewport') !== 'viewport') return;
                clearTimeout(resizeTimer);
                resizeTimer = setTimeout(() => {
                    if (isEnabled && isReady && websrWorker && VIEWPORT_SCALED_ENGINES.has(activeModelMeta?.engine)) {
                        websrWorker.postMessage({
                            type: 'update-params',
                            params: buildRuntimeParams(loadConfig(), activeModelMeta),
                        });
                    }
                }, 120);
            });
            viewportObserver.observe(containerForResize);
        }

        // 4. 插件禁用/卸载清理
        ctx.onCleanup(() => {
            renderGeneration++;
            isEnabled = false;
            clearTimeout(fadeTimer);
            clearTimeout(resizeTimer);
            viewportObserver?.disconnect();
            viewportObserver = null;

            getActiveStreamWorker()?.postMessage({ type: 'toggle-sr', enabled: false });
            destroyWorkerInstance({ replaceCanvas: true });
            configModal.destroy();
            show2dLayer();
        });
    },
});