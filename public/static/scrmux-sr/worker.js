// /static/scrmux-sr/worker.js
import { ENGINE_TYPES, resolveModelMeta } from './catalog.js';
import { loadModelWeight } from './weight-loader.js';

/** 引擎工厂注册表（后续接入 FSR 只需引入 createFSREngine 并取消注释） */
const ENGINE_LOADERS = Object.freeze({
    [ENGINE_TYPES.WEBSR]: () => import('./engines/websr-engine.js'),
    [ENGINE_TYPES.FSR]: () => import('./engines/fsr-engine.js'),
    [ENGINE_TYPES.SGSR]: () => import('./engines/sgsr-engine.js'),
    [ENGINE_TYPES.ARTCNN]: () => import('./engines/artcnn-engine.js'),
});

let gpuContextPromise = null;
let activeEngine = null;
let activeModelMeta = null;
let outputCanvas = null;
let sourcePort = null;

// 加载与初始化并发控制
let loadAbortController = null;
let initGeneration = 0;

// 渲染调度状态
let isProcessing = false;
let pendingFrame = null;
let lastOutWidth = 0;
let lastOutHeight = 0;
let forceNotifyDone = true;
let renderedFrames = 0;
let resetGeneration = 0;

function detectIsMobile() {
    return (
        /Mobi|Android|iPhone|iPad/i.test(navigator.userAgent) ||
        (navigator.maxTouchPoints > 1 && /Macintosh/i.test(navigator.userAgent))
    );
}

function ensureGpuContext(initFn) {
    if (!gpuContextPromise) {
        gpuContextPromise = initFn().catch((err) => {
            gpuContextPromise = null;
            throw err;
        });
    }
    return gpuContextPromise;
}

function bindSourcePort(port) {
    if (sourcePort) {
        sourcePort.onmessage = null;
        sourcePort.close();
    }
    clearPendingFrame();

    sourcePort = port;
    if (!sourcePort) return;

    sourcePort.onmessage = (event) => {
        if (event.data?.type === 'frame') {
            handleIncomingFrame(event.data.frame);
        }
    };
}

function clearPendingFrame() {
    if (pendingFrame) {
        pendingFrame.close();
        pendingFrame = null;
    }
}

function disposeActiveEngine() {
    if (activeEngine) {
        activeEngine.dispose();
        activeEngine = null;
    }
    activeModelMeta = null;
}

function handleIncomingFrame(frame) {
    if (!activeEngine) {
        frame.close();
        return;
    }
    // 上一帧仍在 GPU 渲染中时，丢弃排队旧帧，仅保留最新帧
    if (isProcessing) {
        clearPendingFrame();
        pendingFrame = frame;
        return;
    }
    renderLoop(frame);
}

async function renderLoop(initialFrame) {
    let currentFrame = initialFrame;
    isProcessing = true;

    try {
        while (currentFrame) {
            if (!activeEngine) {
                currentFrame.close();
                break;
            }

            const frameGeneration = resetGeneration;
            try {
                const { width, height } = await activeEngine.render(currentFrame);
                const valid = frameGeneration === resetGeneration && Boolean(activeEngine);
                if (valid) {
                    renderedFrames++;
                    if (forceNotifyDone || width !== lastOutWidth || height !== lastOutHeight) {
                        forceNotifyDone = false;
                        lastOutWidth = width;
                        lastOutHeight = height;
                        self.postMessage({
                            type: 'done',
                            width: lastOutWidth,
                            height: lastOutHeight,
                            modelId: activeModelMeta?.id ?? null,
                        });
                    }
                }
            } catch (error) {
                if (frameGeneration === resetGeneration) {
                    self.postMessage({
                        type: 'error',
                        message: error?.message || String(error),
                    });
                }
            } finally {
                currentFrame.close();
            }

            currentFrame = pendingFrame;
            pendingFrame = null;
        }
    } finally {
        isProcessing = false;
    }
}

function abortCurrentLoad() {
    if (loadAbortController) {
        loadAbortController.abort();
        loadAbortController = null;
    }
}

async function handleInit(payload) {
    const myInitGen = ++initGeneration;
    abortCurrentLoad();
    resetGeneration++;
    clearPendingFrame();
    disposeActiveEngine();

    if (payload.canvas) {
        outputCanvas = payload.canvas;
    }
    if (payload.port) {
        bindSourcePort(payload.port);
    }

    lastOutWidth = 0;
    lastOutHeight = 0;
    forceNotifyDone = true;
    renderedFrames = 0;

    if (!outputCanvas) {
        self.postMessage({ type: 'error', message: 'Missing output canvas for super resolution.' });
        return;
    }

    const resWidth = Number(payload.resolution_width) || 1280;
    const resHeight = Number(payload.resolution_height) || 720;
    const modelMeta = resolveModelMeta(payload.modelId, resWidth, resHeight, {
        isMobile: detectIsMobile(),
    });

    const engineLoader = ENGINE_LOADERS[modelMeta?.engine];
    if (!engineLoader) {
        self.postMessage({
            type: 'error',
            message: `Super resolution engine "${modelMeta?.engine}" is not registered yet.`,
        });
        return;
    }

    const controller = new AbortController();
    loadAbortController = controller;

    try {
        const weights = await loadModelWeight(modelMeta, {
            weightMirror: payload.weightMirror || 'auto',
            customWeightBaseUrl: payload.customWeightBaseUrl || '',
            signal: controller.signal,
            onProgress(info) {
                if (myInitGen !== initGeneration) return;
                self.postMessage({
                    type: 'load-progress',
                    modelId: modelMeta.id,
                    modelLabel: modelMeta.label,
                    ...info,
                });
            },
        });

        if (myInitGen !== initGeneration || controller.signal.aborted) return;

        self.postMessage({
            type: 'load-progress',
            modelId: modelMeta.id,
            modelLabel: modelMeta.label,
            phase: 'initializing',
            source: modelMeta.weight?.source === 'builtin' ? 'local' : 'gpu',
            loaded: 1,
            total: 1,
        });

        const engineMod = await engineLoader();
        if (myInitGen !== initGeneration || controller.signal.aborted) return;

        const gpu = await ensureGpuContext(engineMod.initWebGPUContext);
        if (myInitGen !== initGeneration || controller.signal.aborted) return;

        const engine = engineMod.createEngine();
        await engine.init({
            canvas: outputCanvas,
            gpu,
            modelMeta,
            weights,
            resolution: { width: resWidth, height: resHeight },
            params: payload.engineParams || {},
        });

        if (myInitGen !== initGeneration || controller.signal.aborted) {
            engine.dispose();
            return;
        }

        activeEngine = engine;
        activeModelMeta = modelMeta;
        if (loadAbortController === controller) {
            loadAbortController = null;
        }

        self.postMessage({
            type: 'ready',
            modelId: modelMeta.id,
            modelLabel: modelMeta.label,
            engine: modelMeta.engine,
            scale: modelMeta.scale,
        });
    } catch (error) {
        if (error?.name === 'AbortError' || myInitGen !== initGeneration) {
            return;
        }
        self.postMessage({
            type: 'error',
            message: error?.message || String(error),
        });
    }
}

self.onmessage = async (event) => {
    const data = event.data || {};
    const { type } = data;

    if (type === 'set-source-port') {
        bindSourcePort(data.port);
        return;
    }

    if (type === 'reset') {
        resetGeneration++;
        clearPendingFrame();
        forceNotifyDone = true;
        return;
    }

    if (type === 'abort-load') {
        initGeneration++;
        abortCurrentLoad();
        return;
    }

    if (type === 'update-params') {
        activeEngine?.updateParams?.(data.params || {});
        return;
    }

    if (type === 'get-statistics') {
        self.postMessage({
            type: 'statistics',
            generation: data.generation,
            frames: renderedFrames,
            timestamp: performance.now(),
        });
        return;
    }

    if (type === 'init') {
        await handleInit(data);
        return;
    }

    if (type === 'frame') {
        console.warn('[sr-worker] Received frame directly. Use MessageChannel port instead.');
    }
};