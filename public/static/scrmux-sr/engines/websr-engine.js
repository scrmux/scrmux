// /static/scrmux-sr/engines/websr-engine.js
import WebSR from 'https://esm.sh/@websr/websr';

function readMaxTextureDimension2D(gpu) {
    return (
        gpu?.limits?.maxTextureDimension2D ??
        gpu?.device?.limits?.maxTextureDimension2D ??
        0
    );
}

/**
 * 初始化 WebGPU 环境（供 Worker 在各引擎间复用）
 */
export async function initWebGPUContext() {
    const gpu = await WebSR.initWebGPU();
    if (!gpu) {
        throw new Error('This browser or device does not support WebGPU');
    }
    return gpu;
}

/**
 * 创建 WebSR 引擎适配器实例
 * 统一契约：init({ canvas, gpu, modelMeta, weights, resolution, params }) / render(frame) / updateParams(params) / dispose()
 */
export function createWebSREngine() {
    /** @type {any} */
    let instance = null;
    /** @type {OffscreenCanvas | HTMLCanvasElement | null} */
    let outputCanvas = null;

    return {
        name: 'websr',

        async init({ canvas, gpu, modelMeta, weights, resolution }) {
            if (!modelMeta?.networkName) {
                throw new Error(`Model "${modelMeta?.id}" is missing networkName for WebSR engine.`);
            }
            if (!weights) {
                throw new Error(`Weights are required to initialize WebSR model "${modelMeta.id}".`);
            }

            // 已知输出倍率时，提前拦截超 GPU 单张纹理上限的配置（如 1080p/1440p + 4x）
            const scale = modelMeta.scale;
            const maxTex = readMaxTextureDimension2D(gpu);
            if (typeof scale === 'number' && scale > 1 && maxTex > 0 && resolution) {
                const maxSide = Math.max(Number(resolution.width) || 0, Number(resolution.height) || 0);
                if (maxSide * scale > maxTex) {
                    throw new Error(
                        `Model "${modelMeta.label}" (${scale}x) exceeds GPU max texture size (${maxTex}px) for ${resolution.width}x${resolution.height} input.`
                    );
                }
            }

            const parsedWeights =
                modelMeta.weight?.format === 'bin'
                    ? WebSR.parseBinaryWeights(weights)
                    : weights;

            outputCanvas = canvas;
            instance = new WebSR({
                network_name: modelMeta.networkName,
                weights: parsedWeights,
                gpu,
                canvas: outputCanvas,
            });
        },

        async render(frame) {
            if (!instance || !outputCanvas) {
                throw new Error('WebSR engine is not initialized.');
            }
            await instance.render(frame);
            return {
                width: outputCanvas.width,
                height: outputCanvas.height,
            };
        },

        updateParams() {
            // WebSR 神经网络模型暂不支持无重建热调参
        },

        dispose() {
            if (instance) {
                try {
                    if (typeof instance.destroy === 'function') {
                        instance.destroy();
                    } else if (typeof instance.dispose === 'function') {
                        instance.dispose();
                    }
                } catch {
                    // Worker terminate 会兜底回收 GPU 资源
                }
                instance = null;
            }
            outputCanvas = null;
        },
    };
}

export { createWebSREngine as createEngine };