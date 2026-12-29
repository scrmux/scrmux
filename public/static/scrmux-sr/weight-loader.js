// /static/scrmux-sr/weight-loader.js
import { MIRROR_PRESETS } from './catalog.js';

export const WEIGHT_CACHE_NAME = 'scrmux-sr-weights-v1';

const CACHE_KEY_PREFIX = '/__scrmux_sr_weights__/';
const DEFAULT_ATTEMPT_TIMEOUT_MS = 15000;
const SHA256_HEX_RE = /^[0-9a-f]{64}$/i;

function getCacheKeyUrl(weightPath) {
    const cleanPath = String(weightPath || '').replace(/^\/+/, '');
    const origin =
        globalThis.location && globalThis.location.origin && globalThis.location.origin !== 'null'
            ? globalThis.location.origin
            : 'https://scrmux.local';
    return new URL(`${CACHE_KEY_PREFIX}${cleanPath}`, origin).href;
}

function normalizeBaseUrl(rawUrl) {
    const trimmed = String(rawUrl || '').trim();
    if (!trimmed) return '';
    if (!/^https?:\/\//i.test(trimmed)) return '';
    return trimmed.endsWith('/') ? trimmed : `${trimmed}/`;
}

/**
 * 构造权重候选 URL 列表
 * @param {{ source: 'builtin' | 'remote', path: string }} weight
 * @param {{ weightMirror?: string, customWeightBaseUrl?: string }} [options]
 * @returns {Array<{ label: string, url: string }>}
 */
export function buildCandidateUrls(weight, options = {}) {
    if (!weight?.path) return [];

    if (weight.source === 'builtin') {
        return [{ label: 'local', url: new URL(weight.path, import.meta.url).href }];
    }

    const mirror = options.weightMirror || 'auto';
    const relPath = weight.path.replace(/^\/+/, '');

    if (mirror === 'jsdelivr') {
        return [{ label: 'jsdelivr', url: new URL(relPath, MIRROR_PRESETS.jsdelivr).href }];
    }
    if (mirror === 'huggingface') {
        return [{ label: 'huggingface', url: new URL(relPath, MIRROR_PRESETS.huggingface).href }];
    }
    if (mirror === 'custom') {
        const base = normalizeBaseUrl(options.customWeightBaseUrl);
        if (!base) {
            throw new Error('Custom weight mirror URL must start with http:// or https://');
        }
        return [{ label: 'custom', url: new URL(relPath, base).href }];
    }

    // auto: jsDelivr 优先，失败自动回退 HuggingFace
    return [
        { label: 'jsdelivr', url: new URL(relPath, MIRROR_PRESETS.jsdelivr).href },
        { label: 'huggingface', url: new URL(relPath, MIRROR_PRESETS.huggingface).href },
    ];
}

async function openWeightCache() {
    if (typeof caches === 'undefined') return null;
    try {
        return await caches.open(WEIGHT_CACHE_NAME);
    } catch {
        return null;
    }
}

async function computeSha256Hex(buffer) {
    const digest = await globalThis.crypto.subtle.digest('SHA-256', buffer);
    const bytes = new Uint8Array(digest);
    let hex = '';
    for (let i = 0; i < bytes.length; i++) {
        hex += bytes[i].toString(16).padStart(2, '0');
    }
    return hex;
}

async function verifySha256IfAvailable(buffer, expectedHash) {
    if (!expectedHash || !SHA256_HEX_RE.test(expectedHash)) return;
    if (!globalThis.crypto?.subtle) return;
    const actual = await computeSha256Hex(buffer);
    if (actual.toLowerCase() !== expectedHash.toLowerCase()) {
        throw new Error(`SHA-256 mismatch (expected ${expectedHash.slice(0, 12)}…, got ${actual.slice(0, 12)}…)`);
    }
}

async function readResponseWithProgress(response, { onProgress, estimatedBytes, source }) {
    const headerTotal = Number(response.headers.get('content-length')) || 0;
    const total = headerTotal || Number(estimatedBytes) || 0;

    if (!response.body || typeof response.body.getReader !== 'function') {
        const buffer = await response.arrayBuffer();
        onProgress?.({ phase: 'downloading', source, loaded: buffer.byteLength, total: total || buffer.byteLength });
        return buffer;
    }

    const reader = response.body.getReader();
    const chunks = [];
    let loaded = 0;
    let lastEmitAt = 0;

    while (true) {
        const { done, value } = await reader.read();
        if (done) break;
        chunks.push(value);
        loaded += value.byteLength;

        const now = performance.now();
        if (now - lastEmitAt >= 60) {
            lastEmitAt = now;
            onProgress?.({ phase: 'downloading', source, loaded, total: Math.max(total, loaded) });
        }
    }

    onProgress?.({ phase: 'downloading', source, loaded, total: total || loaded });

    const merged = new Uint8Array(loaded);
    let offset = 0;
    for (const chunk of chunks) {
        merged.set(chunk, offset);
        offset += chunk.byteLength;
    }
    return merged.buffer;
}

function createLinkedController(outerSignal, timeoutMs) {
    const controller = new AbortController();
    let timedOut = false;

    const onOuterAbort = () => controller.abort(outerSignal?.reason);
    if (outerSignal) {
        if (outerSignal.aborted) {
            controller.abort(outerSignal.reason);
        } else {
            outerSignal.addEventListener('abort', onOuterAbort, { once: true });
        }
    }

    const timer = timeoutMs > 0
        ? setTimeout(() => {
            timedOut = true;
            controller.abort(new DOMException('Mirror request timed out', 'TimeoutError'));
        }, timeoutMs)
        : null;

    return {
        signal: controller.signal,
        didTimeout: () => timedOut,
        cleanup() {
            if (timer !== null) clearTimeout(timer);
            outerSignal?.removeEventListener('abort', onOuterAbort);
        },
    };
}

/**
 * 加载模型权重（builtin 直读本地；remote 优先读 Cache API，未命中则按镜像顺序拉取并写入缓存）
 * @param {object} modelMeta
 * @param {{
 *   weightMirror?: string,
 *   customWeightBaseUrl?: string,
 *   signal?: AbortSignal,
 *   timeoutMs?: number,
 *   onProgress?: (info: { phase: string, source: string, loaded: number, total: number }) => void,
 * }} [options]
 * @returns {Promise<ArrayBuffer | object | null>}
 */
export async function loadModelWeight(modelMeta, options = {}) {
    const weight = modelMeta?.weight;
    if (!weight) return null; // 例如未来的 FSR 无权重着色器

    const { signal, onProgress, timeoutMs = DEFAULT_ATTEMPT_TIMEOUT_MS } = options;

    // 1. 内置权重：直接走本站静态资源
    if (weight.source === 'builtin') {
        const [{ url, label }] = buildCandidateUrls(weight, options);
        const res = await fetch(url, { signal });
        if (!res.ok) {
            throw new Error(`Failed to load builtin weights (${res.status}): ${url}`);
        }
        return weight.format === 'json' ? await res.json() : await res.arrayBuffer();
    }

    // 2. 在线权重：优先命中 Cache API
    const cache = await openWeightCache();
    const cacheKey = getCacheKeyUrl(weight.path);

    if (cache) {
        const cached = await cache.match(cacheKey);
        if (cached) {
            try {
                onProgress?.({ phase: 'cache', source: 'cache', loaded: 1, total: 1 });
                return weight.format === 'json' ? await cached.json() : await cached.arrayBuffer();
            } catch {
                await cache.delete(cacheKey).catch(() => { });
            }
        }
    }

    // 3. 按候选镜像顺序下载
    const candidates = buildCandidateUrls(weight, options);
    const errors = [];

    for (let i = 0; i < candidates.length; i++) {
        if (signal?.aborted) {
            throw new DOMException('Weight download aborted', 'AbortError');
        }

        const { label, url } = candidates[i];
        const hasFallback = i < candidates.length - 1;
        const linked = createLinkedController(signal, hasFallback ? timeoutMs : 0);

        try {
            const res = await fetch(url, { signal: linked.signal });
            if (!res.ok) {
                throw new Error(`HTTP ${res.status} ${res.statusText}`);
            }

            const buffer = await readResponseWithProgress(res, {
                onProgress,
                estimatedBytes: weight.sizeBytes,
                source: label,
            });

            if (weight.sha256) {
                onProgress?.({ phase: 'verifying', source: label, loaded: buffer.byteLength, total: buffer.byteLength });
                await verifySha256IfAvailable(buffer, weight.sha256);
            }

            // JSON 先验证解析成功，避免错误 HTML 写入缓存
            const parsed =
                weight.format === 'json'
                    ? JSON.parse(new TextDecoder().decode(buffer))
                    : buffer;

            if (cache) {
                try {
                    await cache.put(
                        cacheKey,
                        new Response(buffer, {
                            headers: {
                                'Content-Type':
                                    weight.format === 'json' ? 'application/json' : 'application/octet-stream',
                            },
                        })
                    );
                } catch {
                    // 缓存配额不足等情况不阻塞本次运行
                }
            }

            return parsed;
        } catch (err) {
            if (signal?.aborted && !linked.didTimeout()) {
                throw new DOMException('Weight download aborted', 'AbortError');
            }
            errors.push(`${label}: ${err?.message || String(err)}`);
        } finally {
            linked.cleanup();
        }
    }

    throw new Error(`Failed to download weights for "${modelMeta.id}" (${errors.join('; ')})`);
}

/**
 * 查询目录中哪些在线模型已写入 Cache API，返回 modelId Set
 * @param {Array<{ id: string, weight?: { source: string, path: string } | null }>} models
 * @returns {Promise<Set<string>>}
 */
export async function getCachedModelIds(models) {
    const result = new Set();
    const cache = await openWeightCache();
    if (!cache) return result;

    try {
        const keys = await cache.keys();
        const keySet = new Set(keys.map((req) => req.url));
        for (const model of models) {
            if (model?.weight?.source === 'remote' && keySet.has(getCacheKeyUrl(model.weight.path))) {
                result.add(model.id);
            }
        }
    } catch {
        // ignore
    }
    return result;
}

/**
 * 删除单个在线模型的缓存权重
 * @param {{ weight?: { source: string, path: string } | null }} modelMeta
 * @returns {Promise<boolean>}
 */
export async function deleteCachedModelWeight(modelMeta) {
    if (modelMeta?.weight?.source !== 'remote') return false;
    const cache = await openWeightCache();
    if (!cache) return false;
    try {
        return await cache.delete(getCacheKeyUrl(modelMeta.weight.path));
    } catch {
        return false;
    }
}

/**
 * 清空所有已缓存的超分权重
 * @returns {Promise<boolean>}
 */
export async function clearAllWeightCaches() {
    if (typeof caches === 'undefined') return false;
    try {
        return await caches.delete(WEIGHT_CACHE_NAME);
    } catch {
        return false;
    }
}