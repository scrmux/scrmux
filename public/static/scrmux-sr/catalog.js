// /static/scrmux-sr/catalog.js

export const ENGINE_TYPES = Object.freeze({
    WEBSR: 'websr',
    FSR: 'fsr',       // WebGPU WGSL FSR 1.0 (EASU + RCAS)
    SGSR: 'sgsr',     // WebGPU WGSL Snapdragon GSR 1.0 (Single-Pass)
    ARTCNN: 'artcnn', // WebGPU WGSL ArtCNN (2x Luma CNN, FP16)
});

export const AUTO_MODEL_ID = 'auto';
export const FALLBACK_MODEL_ID = 'sgsr/v1';

export const MIRROR_PRESETS = Object.freeze({
    jsdelivr: 'https://cdn.jsdelivr.net/gh/sb2702/websr@v0.1.0/',
    huggingface: 'https://huggingface.co/katana-video/websr/resolve/main/',
});

export const DEFAULT_SR_CONFIG = Object.freeze({
    modelId: AUTO_MODEL_ID,
    weightMirror: 'auto', // 'auto' | 'jsdelivr' | 'huggingface' | 'custom'
    customWeightBaseUrl: '',
    /** 引擎私有参数（如 FSR 的 sharpness/denoise、SGSR 的 edgeSharpness） */
    engineParams: Object.freeze({}),
});

/**
 * 判断模型是否为内置离线可用（零权重着色器或本地打包权重）
 * @param {{ isAuto?: boolean, weight?: { source?: string } | null } | null | undefined} model
 * @returns {boolean}
 */
export function isBuiltinModel(model) {
    if (!model || model.isAuto) return false;
    return !model.weight || model.weight.source === 'builtin';
}

function defineModel(spec) {
    const weight = spec.weight ? Object.freeze({ ...spec.weight }) : null;
    const isBuiltin = !weight || weight.source === 'builtin';
    return Object.freeze({
        ...spec,
        weight,
        isBuiltin,
    });
}

/** Auto 占位条目（仅用于 UI 展示；实际只路由到内置引擎，零 CDN 依赖） */
export const AUTO_MODEL_ENTRY = Object.freeze({
    id: AUTO_MODEL_ID,
    label: 'Auto',
    engine: null,
    networkName: null,
    scale: null,
    scaleLabel: 'Auto',
    formatLabel: 'Built-in',
    sizeLabel: 'Offline',
    weight: null,
    isAuto: true,
    isBuiltin: true,
    description: 'Mobile -> SGSR 1.0; Desktop <= 1080p -> ArtCNN C4F16 DS, > 1080p -> FSR 1.0.',
});

const ANIME4K_VARIANTS = [
    { suffix: 'an', label: 'Anime' },
    { suffix: 'rl', label: 'Real Life' },
    { suffix: '3d', label: '3D' },
];

const ANIME4K_ARCHS = [
    { networkName: 'anime4k/cnn-2x-s', short: 'CNN-2x-S', scale: 2, scaleLabel: '2x' },
    { networkName: 'anime4k/cnn-2x-m', short: 'CNN-2x-M', scale: 2, scaleLabel: '2x' },
    { networkName: 'anime4k/cnn-2x-l', short: 'CNN-2x-L', scale: 2, scaleLabel: '2x' },
    { networkName: 'anime4k/cnn-restore-s', short: 'Restore-S', scale: 1, scaleLabel: '1x' },
    { networkName: 'anime4k/cnn-restore-m', short: 'Restore-M', scale: 1, scaleLabel: '1x' },
    { networkName: 'anime4k/cnn-restore-l', short: 'Restore-L', scale: 1, scaleLabel: '1x' },
];

function buildAnime4kEntries() {
    const entries = [];
    for (const arch of ANIME4K_ARCHS) {
        const baseFile = arch.networkName.replace('anime4k/', '');
        for (const variant of ANIME4K_VARIANTS) {
            entries.push(
                defineModel({
                    id: `${arch.networkName}-${variant.suffix}`,
                    label: `Anime4K ${arch.short} (${variant.label})`,
                    engine: ENGINE_TYPES.WEBSR,
                    networkName: arch.networkName,
                    scale: arch.scale,
                    scaleLabel: arch.scaleLabel,
                    formatLabel: 'JSON',
                    sizeLabel: '~13–115 KB',
                    description: `Anime4K ${variant.label.toLowerCase()} retrain weights.`,
                    weight: {
                        source: 'remote',
                        path: `weights/anime4k/${baseFile}-${variant.suffix}.json`,
                        format: 'json',
                        sizeBytes: null,
                        sha256: null,
                    },
                })
            );
        }
    }
    return entries;
}

/** 扁平可运行模型目录（内置优先，随后按引擎顺序排列） */
export const MODEL_CATALOG = Object.freeze([
    // --- 内置空间着色器（0 KB，离线可用） ---
    defineModel({
        id: 'fsr/easu-rcas',
        label: 'AMD FSR 1.0 (EASU + RCAS)',
        engine: ENGINE_TYPES.FSR,
        networkName: null,
        scale: null,
        scaleLabel: 'Spatial',
        formatLabel: 'WGSL',
        sizeLabel: '0 KB',
        weight: null,
        description: 'Zero-weight spatial upscaling shader with sharpness and denoise controls.',
    }),
    defineModel({
        id: 'sgsr/v1',
        label: 'Snapdragon GSR 1.0 (Single-Pass)',
        engine: ENGINE_TYPES.SGSR,
        networkName: null,
        scale: null,
        scaleLabel: 'Spatial',
        formatLabel: 'WGSL',
        sizeLabel: '0 KB',
        weight: null,
        description: 'Single-pass edge-directed Lanczos2 upscaling and sharpening; ideal for mobile and iGPUs.',
    }),

    // --- 内置 ArtCNN（本地 FP16 权重，离线可用） ---
    defineModel({
        id: 'artcnn/c4f16',
        label: 'ArtCNN C4F16 (Luma 2x)',
        engine: ENGINE_TYPES.ARTCNN,
        networkName: null,
        scale: 2,
        scaleLabel: '2x',
        formatLabel: 'ACNN',
        sizeLabel: '24 KB',
        description: 'Fast 4-layer luma CNN (FP16 WebGPU); cleaner edges than FSR/SGSR.',
        weight: {
            source: 'builtin',
            path: './artcnn/ArtCNN_C4F16.bin',
            format: 'bin',
            sizeBytes: 24800,
            sha256: null,
        },
    }),
    defineModel({
        id: 'artcnn/c4f16-ds',
        label: 'ArtCNN C4F16 DS (Denoise + Sharpen)',
        engine: ENGINE_TYPES.ARTCNN,
        networkName: null,
        scale: 2,
        scaleLabel: '2x',
        formatLabel: 'ACNN',
        sizeLabel: '24 KB',
        description: '4-layer luma CNN trained to denoise and sharpen compressed video streams.',
        weight: {
            source: 'builtin',
            path: './artcnn/ArtCNN_C4F16_DS.bin',
            format: 'bin',
            sizeBytes: 24800,
            sha256: null,
        },
    }),
    defineModel({
        id: 'artcnn/c4f32-ds',
        label: 'ArtCNN C4F32 DS (High Quality 2x)',
        engine: ENGINE_TYPES.ARTCNN,
        networkName: null,
        scale: 2,
        scaleLabel: '2x',
        formatLabel: 'ACNN',
        sizeLabel: '96 KB',
        description: 'Higher-capacity 32-filter luma CNN with denoise + sharpen for discrete GPUs.',
        weight: {
            source: 'builtin',
            path: './artcnn/ArtCNN_C4F32_DS.bin',
            format: 'bin',
            sizeBytes: 96000,
            sha256: null,
        },
    }),

    // --- 在线 WebSR CNN (A4K, 2x) ---
    defineModel({
        id: 'websr/cnn-xs',
        label: 'WebSR CNN-XS',
        engine: ENGINE_TYPES.WEBSR,
        networkName: 'websr/cnn-xs',
        scale: 2,
        scaleLabel: '2x',
        formatLabel: 'A4K',
        sizeLabel: '5.8 KB',
        description: 'Ultra-lightweight 2x upscaler for low-power GPUs.',
        weight: {
            source: 'remote',
            path: 'weights/websr/cnn-xs.bin',
            format: 'bin',
            sizeBytes: 5939,
            sha256: '90eaa49bf7b4f41376f9830775d7ba5846e03d9ae21f7d2c5ac180a84de12ff0',
        },
    }),
    defineModel({
        id: 'websr/cnn-s',
        label: 'WebSR CNN-S',
        engine: ENGINE_TYPES.WEBSR,
        networkName: 'websr/cnn-s',
        scale: 2,
        scaleLabel: '2x',
        formatLabel: 'A4K',
        sizeLabel: '35 KB',
        description: 'Fast 2x upscaler trained by WebSR (same architecture as Anime4K CNN-2x-L).',
        weight: {
            source: 'remote',
            path: 'weights/websr/cnn-s.bin',
            format: 'bin',
            sizeBytes: 35840,
            sha256: '3292fbd7ab62c862bd44e59b3aa3e69bed51f6d90441f5d8c904c400c7842b00',
        },
    }),
    defineModel({
        id: 'websr/cnn-m',
        label: 'WebSR CNN-M',
        engine: ENGINE_TYPES.WEBSR,
        networkName: 'websr/cnn-m',
        scale: 2,
        scaleLabel: '2x',
        formatLabel: 'A4K',
        sizeLabel: '125 KB',
        description: 'Balanced 2x upscaler with sharper detail than CNN-S.',
        weight: {
            source: 'remote',
            path: 'weights/websr/cnn-m.bin',
            format: 'bin',
            sizeBytes: 128000,
            sha256: 'f5d1c334dd486640c562fc6390cb89a6258f1c057d58fd8d56c36d18ac1c3cf1',
        },
    }),
    defineModel({
        id: 'websr/cnn-l',
        label: 'WebSR CNN-L',
        engine: ENGINE_TYPES.WEBSR,
        networkName: 'websr/cnn-l',
        scale: 2,
        scaleLabel: '2x',
        formatLabel: 'A4K',
        sizeLabel: '364 KB',
        description: 'Largest WebSR CNN 2x upscaler for higher visual fidelity.',
        weight: {
            source: 'remote',
            path: 'weights/websr/cnn-l.bin',
            format: 'bin',
            sizeBytes: 372736,
            sha256: 'a809e0b639a7a3ede91c288d9fbf608b73c979802eae7b144ae9305551b5cd07',
        },
    }),

    // --- 在线 WebSR GAN (UNT) ---
    defineModel({
        id: 'websr/gan-s',
        label: 'WebSR GAN-S',
        engine: ENGINE_TYPES.WEBSR,
        networkName: 'websr/gan-s',
        scale: null,
        scaleLabel: 'GAN',
        formatLabel: 'UNT',
        sizeLabel: '17.2 MB',
        description: 'Distilled UNet GAN model; heavy download and GPU usage.',
        weight: {
            source: 'remote',
            path: 'weights/websr/gan-s.bin',
            format: 'bin',
            sizeBytes: 18035507,
            sha256: '94982de53a6e958fa85922ff68e63c47e57a40d9ebf383abaeb1740d4a7090f1',
        },
    }),
    defineModel({
        id: 'websr/gan-m',
        label: 'WebSR GAN-M',
        engine: ENGINE_TYPES.WEBSR,
        networkName: 'websr/gan-m',
        scale: null,
        scaleLabel: 'GAN',
        formatLabel: 'UNT',
        sizeLabel: '16.4 MB',
        description: 'Distilled UNet GAN medium model; heavy download and GPU usage.',
        weight: {
            source: 'remote',
            path: 'weights/websr/gan-m.bin',
            format: 'bin',
            sizeBytes: 17196646,
            sha256: '5cf3548391bac234df20a5fe130d27295c48c982c5b910a12eba2a0d42ffb865',
        },
    }),

    // --- 在线 Real-ESRGAN (X4V, 4x) ---
    defineModel({
        id: 'realesrgan/x4v3',
        label: 'Real-ESRGAN x4v3',
        engine: ENGINE_TYPES.WEBSR,
        networkName: 'realesrgan/x4v3',
        scale: 4,
        scaleLabel: '4x',
        formatLabel: 'X4V',
        sizeLabel: '4.9 MB',
        description: '4x general upscaler (high-res inputs may exceed GPU max texture size).',
        weight: {
            source: 'remote',
            path: 'weights/realesrgan/x4v3.bin',
            format: 'bin',
            sizeBytes: 5138022,
            sha256: 'adf05e65b2988f92d16fe988a05b450fab098261dae62e9f50fb3da6e35969cf',
        },
    }),

    // --- 在线 Anime4K JSON 变体 ---
    ...buildAnime4kEntries(),
]);

const MODEL_MAP = new Map(MODEL_CATALOG.map((m) => [m.id, m]));

/**
 * 返回供 UI 平铺渲染的完整模型列表（含 Auto 在首位）
 */
export function listSelectableModels() {
    return [AUTO_MODEL_ENTRY, ...MODEL_CATALOG];
}

/**
 * 根据 id 获取可运行模型元数据；未找到返回 null
 * @param {string} id
 */
export function getModelById(id) {
    return MODEL_MAP.get(id) || null;
}

/**
 * 按设备与分辨率解析 Auto 模式对应的具体内置模型 id
 * - 移动端：统一 SGSR 1.0（单 Pass、最低带宽与发热）
 * - 桌面端 <= 1080p/1200p：ArtCNN C4F16 DS（2x Luma CNN，兼顾 60fps 与压缩流修复）
 * - 桌面端 > 1080p/1200p：FSR 1.0（自适应视口缩放 + RCAS，避免 5K/8K 2x CNN 爆开销）
 * @param {number} width
 * @param {number} height
 * @param {{ isMobile?: boolean }} [options]
 * @returns {string}
 */
export function resolveAutoModelId(width, height, { isMobile = false } = {}) {
    if (isMobile) return 'sgsr/v1';

    const w = Math.max(1, Number(width) || 1280);
    const h = Math.max(1, Number(height) || 720);
    const pixels = w * h;

    if (pixels <= 1920 * 1200) {
        return 'artcnn/c4f16-ds';
    }
    return 'fsr/easu-rcas';
}

/**
 * 将用户配置中的 modelId 解析为最终可运行的模型元数据对象
 * @param {string} requestedId
 * @param {number} width
 * @param {number} height
 * @param {{ isMobile?: boolean }} [options]
 */
export function resolveModelMeta(requestedId, width, height, options = {}) {
    if (!requestedId || requestedId === AUTO_MODEL_ID) {
        const autoId = resolveAutoModelId(width, height, options);
        return getModelById(autoId) || getModelById(FALLBACK_MODEL_ID);
    }
    return getModelById(requestedId) || getModelById(FALLBACK_MODEL_ID);
}