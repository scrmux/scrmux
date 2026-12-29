// /static/scrmux-sr/engines/sgsr-engine.js
import { createCheckedShaderModule } from './utils.js';
const DEFAULT_SGSR_PARAMS = Object.freeze({
    scale: 'viewport',     // 'viewport' | 1 | 1.25 | 1.5 | 2
    edgeSharpness: 2.0,    // 1.0 ~ 4.0（1.0 = 纯边缘自适应放大，2.0 = 高通默认推荐）
    edgeThreshold: 8,      // 0 ~ 32（内部除以 255，越低对细节越敏感，越高跳过更多平坦区）
    useEdgeDirection: true,
    targetWidth: 0,
    targetHeight: 0,
});

const INPUT_FORMAT = 'rgba8unorm';

// =========================================================================
// WGSL 着色器：单 Pass SGSR 1.0（12-tap 边缘方向自适应 Lanczos2 + 防振铃）
// =========================================================================

const SGSR_WGSL = /* wgsl */ `
struct SgsrUniforms {
    inSize: vec2<f32>,
    edgeSharpness: f32,
    edgeThreshold: f32,
    useEdgeDirection: f32,
    enableFilter: f32,
    _pad0: f32,
    _pad1: f32,
};

struct VsOut {
    @builtin(position) pos: vec4<f32>,
    @location(0) uv: vec2<f32>,
};

@group(0) @binding(0) var srcTex: texture_2d<f32>;
@group(0) @binding(1) var linearSamp: sampler;
@group(0) @binding(2) var<uniform> u: SgsrUniforms;

@vertex
fn vs_main(@builtin(vertex_index) idx: u32) -> VsOut {
    let x = f32((idx << 1u) & 2u);
    let y = f32(idx & 2u);
    var out: VsOut;
    out.pos = vec4<f32>(x * 2.0 - 1.0, 1.0 - y * 2.0, 0.0, 1.0);
    out.uv = vec2<f32>(x, y);
    return out;
}

fn luma(c: vec3<f32>) -> f32 {
    return dot(c, vec3<f32>(0.2126, 0.7152, 0.0722));
}

fn loadLuma(coord: vec2<i32>, maxCoord: vec2<i32>) -> f32 {
    let rgb = textureLoad(srcTex, clamp(coord, vec2<i32>(0), maxCoord), 0).rgb;
    return luma(rgb);
}

fn fastLanczos2(x: f32) -> f32 {
    let xc = clamp(x, 0.0, 4.0);
    var wA = xc - 4.0;
    let wB = xc * wA - wA;
    wA *= wA;
    return wB * wA;
}

fn edgeDirection(left: vec4<f32>, right: vec4<f32>) -> vec2<f32> {
    // 中心 2x2 像素布局：left.z=(0,0), right.w=(1,0), left.y=(0,1), right.x=(1,1)
    let rxLz = right.x - left.z;
    let rwLy = right.w - left.y;
    let delta = vec2<f32>(rxLz + rwLy, rxLz - rwLy);
    return delta * inverseSqrt(dot(delta, delta) + 3.075740e-05);
}

fn weightY(
    dx: f32,
    dy: f32,
    c: f32,
    edgeStd: f32,
    dir: vec2<f32>,
    useDir: bool,
) -> vec2<f32> {
    var x = dx * dx + dy * dy;
    if (useDir) {
        // WebGPU Y-down 坐标系：梯度 dir=(gx, gy)，沿边缘切线投影为 dx*gy - dy*gx
        let edgeDis = dx * dir.y - dy * dir.x;
        x = x + (edgeDis * edgeDis) * (clamp(c * c * edgeStd, 0.0, 1.0) * 0.7 - 1.0);
    }
    let w = fastLanczos2(x);
    return vec2<f32>(w, w * c);
}

@fragment
fn fs_main(in: VsOut) -> @location(0) vec4<f32> {
    let baseColor = textureSampleLevel(srcTex, linearSamp, in.uv, 0.0).rgb;
    if (u.enableFilter < 0.5) {
        return vec4<f32>(baseColor, 1.0);
    }

    let maxCoord = vec2<i32>(u.inSize) - vec2<i32>(1);
    let imgCoord = in.uv * u.inSize - vec2<f32>(0.5);
    let fp = floor(imgCoord);
    let base = vec2<i32>(fp);
    let pl = imgCoord - fp;

    let baseY = luma(baseColor);

    // 先采样局部关键邻点执行边缘快速剔除（平坦区域直接走硬件双线性）
    let lz = loadLuma(base + vec2<i32>(0, 0), maxCoord);
    let ly = loadLuma(base + vec2<i32>(0, 1), maxCoord);
    let rw = loadLuma(base + vec2<i32>(1, 0), maxCoord);

    let voteV = abs(lz - ly) + abs(baseY - ly) + abs(baseY - lz);
    let voteH = abs(lz - rw) + abs(baseY - rw) + abs(baseY - lz);
    let edgeVote = max(voteV, voteH);

    if (edgeVote <= u.edgeThreshold) {
        return vec4<f32>(baseColor, 1.0);
    }

    // 补全 12-tap 十字窗口采样：
    //          ud.x(0,-1)  ud.y(1,-1)
    // l.w(-1,0)  l.z(0,0)  r.w(1,0)  r.z(2,0)
    // l.x(-1,1)  l.y(0,1)  r.x(1,1)  r.y(2,1)
    //          ud.w(0,2)   ud.z(1,2)
    let leftRaw = vec4<f32>(
        loadLuma(base + vec2<i32>(-1, 1), maxCoord),
        ly,
        lz,
        loadLuma(base + vec2<i32>(-1, 0), maxCoord),
    );
    let rightRaw = vec4<f32>(
        loadLuma(base + vec2<i32>(1, 1), maxCoord),
        loadLuma(base + vec2<i32>(2, 1), maxCoord),
        loadLuma(base + vec2<i32>(2, 0), maxCoord),
        rw,
    );
    let upDownRaw = vec4<f32>(
        loadLuma(base + vec2<i32>(0, -1), maxCoord),
        loadLuma(base + vec2<i32>(1, -1), maxCoord),
        loadLuma(base + vec2<i32>(1,  2), maxCoord),
        loadLuma(base + vec2<i32>(0,  2), maxCoord),
    );

    let mean = (leftRaw.y + leftRaw.z + rightRaw.x + rightRaw.w) * 0.25;
    let left = leftRaw - vec4<f32>(mean);
    let right = rightRaw - vec4<f32>(mean);
    let upDown = upDownRaw - vec4<f32>(mean);
    let centerY = baseY - mean;

    let useDir = u.useEdgeDirection > 0.5;
    var edgeStd = 0.0;
    var dir = vec2<f32>(1.0, 0.0);

    if (useDir) {
        let sum = abs(left.x) + abs(left.y) + abs(left.z) + abs(left.w)
                + abs(right.x) + abs(right.y) + abs(right.z) + abs(right.w)
                + abs(upDown.x) + abs(upDown.y) + abs(upDown.z) + abs(upDown.w);
        let sumMean = 10.14185 / max(sum, 1e-5);
        edgeStd = sumMean * sumMean;
        dir = edgeDirection(left, right);
    }

    var aWY = weightY(pl.x,       pl.y + 1.0, upDown.x, edgeStd, dir, useDir);
    aWY    += weightY(pl.x - 1.0, pl.y + 1.0, upDown.y, edgeStd, dir, useDir);
    aWY    += weightY(pl.x - 1.0, pl.y - 2.0, upDown.z, edgeStd, dir, useDir);
    aWY    += weightY(pl.x,       pl.y - 2.0, upDown.w, edgeStd, dir, useDir);
    aWY    += weightY(pl.x + 1.0, pl.y - 1.0, left.x,   edgeStd, dir, useDir);
    aWY    += weightY(pl.x,       pl.y - 1.0, left.y,   edgeStd, dir, useDir);
    aWY    += weightY(pl.x,       pl.y,       left.z,   edgeStd, dir, useDir);
    aWY    += weightY(pl.x + 1.0, pl.y,       left.w,   edgeStd, dir, useDir);
    aWY    += weightY(pl.x - 1.0, pl.y - 1.0, right.x,  edgeStd, dir, useDir);
    aWY    += weightY(pl.x - 2.0, pl.y - 1.0, right.y,  edgeStd, dir, useDir);
    aWY    += weightY(pl.x - 2.0, pl.y,       right.z,  edgeStd, dir, useDir);
    aWY    += weightY(pl.x - 1.0, pl.y,       right.w,  edgeStd, dir, useDir);

    let finalY = select(0.0, aWY.y / aWY.x, abs(aWY.x) > 1e-5);
    let maxY = max(max(left.y, left.z), max(right.x, right.w));
    let minY = min(min(left.y, left.z), min(right.x, right.w));

    var deltaY = clamp(u.edgeSharpness * finalY, minY, maxY) - centerY;
    // 高对比度边缘限幅（SGSR 1.0 规范 ±23/255），抑制过冲白边
    deltaY = clamp(deltaY, -23.0 / 255.0, 23.0 / 255.0);

    let outColor = clamp(baseColor + vec3<f32>(deltaY), vec3<f32>(0.0), vec3<f32>(1.0));
    return vec4<f32>(outColor, 1.0);
}
`;

// =========================================================================
// 参数归一化与输出尺寸计算
// =========================================================================

function clampNum(value, min, max, fallback) {
    const n = Number(value);
    if (!Number.isFinite(n)) return fallback;
    return Math.min(max, Math.max(min, n));
}

function normalizeParams(raw) {
    const src = raw && typeof raw === 'object' ? raw : {};
    let scale = DEFAULT_SGSR_PARAMS.scale;
    if (src.scale === 'viewport') {
        scale = 'viewport';
    } else if (src.scale !== undefined && src.scale !== null && src.scale !== '') {
        const parsed = Number(src.scale);
        if (Number.isFinite(parsed) && parsed > 0) {
            scale = clampNum(parsed, 1, 4, 1.5);
        }
    }

    return {
        scale,
        edgeSharpness: clampNum(src.edgeSharpness, 1.0, 4.0, DEFAULT_SGSR_PARAMS.edgeSharpness),
        edgeThreshold: clampNum(src.edgeThreshold, 0, 32, DEFAULT_SGSR_PARAMS.edgeThreshold),
        useEdgeDirection:
            src.useEdgeDirection !== undefined
                ? Boolean(src.useEdgeDirection)
                : DEFAULT_SGSR_PARAMS.useEdgeDirection,
        targetWidth: Math.max(0, Math.round(Number(src.targetWidth) || 0)),
        targetHeight: Math.max(0, Math.round(Number(src.targetHeight) || 0)),
    };
}

function computeOutputSize(srcW, srcH, params, maxTex) {
    let outW = srcW;
    let outH = srcH;

    if (params.scale === 'viewport') {
        if (params.targetWidth > 0 && params.targetHeight > 0) {
            const srcAspect = srcW / srcH;
            const dstAspect = params.targetWidth / params.targetHeight;
            if (dstAspect > srcAspect) {
                outH = params.targetHeight;
                outW = Math.round(params.targetHeight * srcAspect);
            } else {
                outW = params.targetWidth;
                outH = Math.round(params.targetWidth / srcAspect);
            }
        }
    } else if (typeof params.scale === 'number') {
        outW = Math.round(srcW * params.scale);
        outH = Math.round(srcH * params.scale);
    }

    outW = Math.max(1, outW);
    outH = Math.max(1, outH);

    const maxSide = Math.max(outW, outH);
    if (maxTex > 0 && maxSide > maxTex) {
        const ratio = maxTex / maxSide;
        outW = Math.max(1, Math.floor(outW * ratio));
        outH = Math.max(1, Math.floor(outH * ratio));
    }

    return { width: outW, height: outH };
}

function resolveGPUDevice(gpu) {
    if (gpu && typeof gpu.createShaderModule === 'function') return gpu;
    if (gpu?.device && typeof gpu.device.createShaderModule === 'function') return gpu.device;
    return null;
}

/**
 * 原生 WebGPU 初始化（零外部依赖，离线可用）
 */
export async function initWebGPUContext() {
    if (typeof navigator === 'undefined' || !navigator.gpu) {
        throw new Error('This browser or device does not support WebGPU.');
    }
    const adapter = await navigator.gpu.requestAdapter({ powerPreference: 'high-performance' });
    if (!adapter) {
        throw new Error('Failed to acquire a WebGPU adapter.');
    }
    return await adapter.requestDevice();
}

/**
 * 创建 Snapdragon GSR 1.0 单 Pass 引擎实例
 * 统一契约：init({ canvas, gpu, modelMeta, weights, resolution, params }) / render(frame) / updateParams(params) / dispose()
 */
export function createSGSREngine() {
    /** @type {GPUDevice | null} */
    let device = null;
    /** @type {OffscreenCanvas | HTMLCanvasElement | null} */
    let outputCanvas = null;
    /** @type {GPUCanvasContext | null} */
    let canvasContext = null;
    let maxTextureDim = 8192;

    /** @type {GPURenderPipeline | null} */
    let pipeline = null;
    /** @type {GPUSampler | null} */
    let linearSampler = null;
    /** @type {GPUBuffer | null} */
    let uniformBuffer = null;

    /** @type {GPUTexture | null} */
    let inputTex = null;
    /** @type {GPUBindGroup | null} */
    let bindGroup = null;

    let curSrcW = 0;
    let curSrcH = 0;
    let curOutW = 0;
    let curOutH = 0;
    let lastEnableFilter = true;
    let currentParams = { ...DEFAULT_SGSR_PARAMS };

    function writeUniforms(srcW, srcH, enableFilter) {
        if (!device || !uniformBuffer) return;
        lastEnableFilter = enableFilter;
        const data = new Float32Array([
            srcW,
            srcH,
            currentParams.edgeSharpness,
            currentParams.edgeThreshold / 255.0,
            currentParams.useEdgeDirection ? 1.0 : 0.0,
            enableFilter ? 1.0 : 0.0,
            0.0,
            0.0,
        ]);
        device.queue.writeBuffer(uniformBuffer, 0, data);
    }

    function ensureResources(srcW, srcH, outW, outH) {
        const srcChanged = srcW !== curSrcW || srcH !== curSrcH;
        const outChanged = outW !== curOutW || outH !== curOutH;
        // 仅在放大或 1:1 锐化时启用 SGSR 滤波；双向降采样走双线性直通防混叠
        const enableFilter = outW >= srcW || outH >= srcH;

        if (srcChanged) {
            bindGroup = null;
            if (inputTex) inputTex.destroy();
            inputTex = device.createTexture({
                size: { width: srcW, height: srcH },
                format: INPUT_FORMAT,
                usage:
                    GPUTextureUsage.TEXTURE_BINDING |
                    GPUTextureUsage.COPY_DST |
                    GPUTextureUsage.RENDER_ATTACHMENT,
            });
            curSrcW = srcW;
            curSrcH = srcH;

            bindGroup = device.createBindGroup({
                layout: pipeline.getBindGroupLayout(0),
                entries: [
                    { binding: 0, resource: inputTex.createView() },
                    { binding: 1, resource: linearSampler },
                    { binding: 2, resource: { buffer: uniformBuffer } },
                ],
            });
        }

        if (outChanged) {
            outputCanvas.width = outW;
            outputCanvas.height = outH;
            curOutW = outW;
            curOutH = outH;
        }

        if (srcChanged || outChanged || enableFilter !== lastEnableFilter) {
            writeUniforms(srcW, srcH, enableFilter);
        }
    }

    return {
        name: 'sgsr',

        async init({ canvas, gpu, params }) {
            device = resolveGPUDevice(gpu);
            if (!device) {
                throw new Error('SGSR engine requires a valid WebGPU GPUDevice.');
            }

            outputCanvas = canvas;
            maxTextureDim = device.limits?.maxTextureDimension2D || 8192;
            currentParams = normalizeParams(params);

            const presentationFormat = navigator.gpu.getPreferredCanvasFormat();
            canvasContext = outputCanvas.getContext('webgpu');
            if (!canvasContext) {
                throw new Error('Failed to acquire WebGPU context on output canvas.');
            }
            canvasContext.configure({
                device,
                format: presentationFormat,
                alphaMode: 'opaque',
            });

            linearSampler = device.createSampler({
                magFilter: 'linear',
                minFilter: 'linear',
                addressModeU: 'clamp-to-edge',
                addressModeV: 'clamp-to-edge',
            });

            uniformBuffer = device.createBuffer({
                size: 32,
                usage: GPUBufferUsage.UNIFORM | GPUBufferUsage.COPY_DST,
            });

            const shaderModule = await createCheckedShaderModule(device, 'sgsr-v1', SGSR_WGSL);
            pipeline = await device.createRenderPipelineAsync({
                layout: 'auto',
                vertex: { module: shaderModule, entryPoint: 'vs_main' },
                fragment: {
                    module: shaderModule,
                    entryPoint: 'fs_main',
                    targets: [{ format: presentationFormat }],
                },
                primitive: { topology: 'triangle-list' },
            });
        },

        async render(frame) {
            if (!device || !canvasContext || !outputCanvas) {
                throw new Error('SGSR engine is not initialized.');
            }

            const srcW = Math.max(1, Number(frame.displayWidth || frame.codedWidth) || 0);
            const srcH = Math.max(1, Number(frame.displayHeight || frame.codedHeight) || 0);
            const { width: outW, height: outH } = computeOutputSize(
                srcW,
                srcH,
                currentParams,
                maxTextureDim
            );

            ensureResources(srcW, srcH, outW, outH);

            device.queue.copyExternalImageToTexture(
                { source: frame, flipY: false },
                { texture: inputTex, premultipliedAlpha: false },
                { width: srcW, height: srcH }
            );

            const encoder = device.createCommandEncoder();
            const pass = encoder.beginRenderPass({
                colorAttachments: [
                    {
                        view: canvasContext.getCurrentTexture().createView(),
                        loadOp: 'clear',
                        storeOp: 'store',
                        clearValue: { r: 0, g: 0, b: 0, a: 1 },
                    },
                ],
            });
            pass.setPipeline(pipeline);
            pass.setBindGroup(0, bindGroup);
            pass.draw(3);
            pass.end();

            device.queue.submit([encoder.finish()]);
            return { width: outW, height: outH };
        },

        updateParams(nextParams) {
            currentParams = normalizeParams({ ...currentParams, ...(nextParams || {}) });
            if (curSrcW > 0 && curSrcH > 0) {
                writeUniforms(curSrcW, curSrcH, lastEnableFilter);
            }
        },

        dispose() {
            bindGroup = null;
            if (inputTex) {
                inputTex.destroy();
                inputTex = null;
            }
            uniformBuffer?.destroy();
            uniformBuffer = null;
            pipeline = null;
            linearSampler = null;
            curSrcW = 0;
            curSrcH = 0;
            curOutW = 0;
            curOutH = 0;
            try {
                canvasContext?.unconfigure();
            } catch {
                // ignore
            }
            canvasContext = null;
            outputCanvas = null;
            device = null;
        },
    };
}

export { createSGSREngine as createEngine };