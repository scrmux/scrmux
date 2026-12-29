// /static/scrmux-sr/engines/fsr-engine.js

const DEFAULT_FSR_PARAMS = Object.freeze({
    scale: 'viewport', // 'viewport' | 1 | 1.25 | 1.5 | 2
    sharpness: 0.8,    // 0 = 关闭锐化, 0.8 = 推荐 (≈0.4 stops), 1.0 = 最大 (0 stops)
    denoise: true,     // 启用 FSR 1.0 对比度降噪衰减，减少压缩流振铃与块噪
    targetWidth: 0,
    targetHeight: 0,
});

const INTERMEDIATE_FORMAT = 'rgba8unorm';

// =========================================================================
// WGSL 着色器（EASU / Bilinear Blit / RCAS）
// =========================================================================

const EASU_WGSL = /* wgsl */ `
struct EasuUniforms {
    con0: vec4<f32>,   // (inW/outW, inH/outH, 0.5*inW/outW - 0.5, 0.5*inH/outH - 0.5)
    inSize: vec2<i32>,
    _pad: vec2<i32>,
};

@group(0) @binding(0) var srcTex: texture_2d<f32>;
@group(0) @binding(1) var<uniform> u: EasuUniforms;

@vertex
fn vs_main(@builtin(vertex_index) idx: u32) -> @builtin(position) vec4<f32> {
    let x = f32((idx << 1u) & 2u);
    let y = f32(idx & 2u);
    return vec4<f32>(x * 2.0 - 1.0, 1.0 - y * 2.0, 0.0, 1.0);
}

fn loadClamped(coord: vec2<i32>, maxCoord: vec2<i32>) -> vec3<f32> {
    return textureLoad(srcTex, clamp(coord, vec2<i32>(0), maxCoord), 0).rgb;
}

fn luma2(c: vec3<f32>) -> f32 {
    return c.b * 0.5 + (c.r * 0.5 + c.g);
}

fn easuSet(
    pp: vec2<f32>,
    isTop: bool,
    isLeft: bool,
    lA: f32, lB: f32, lC: f32, lD: f32, lE: f32,
) -> vec3<f32> {
    let wx = select(pp.x, 1.0 - pp.x, isLeft);
    let wy = select(pp.y, 1.0 - pp.y, isTop);
    let w = wx * wy;

    let dc = lD - lC;
    let cb = lC - lB;
    var lenX = max(abs(dc), abs(cb));
    lenX = select(0.0, 1.0 / lenX, lenX > 1e-6);
    let dirX = lD - lB;
    var lx = clamp(abs(dirX) * lenX, 0.0, 1.0);
    lx = lx * lx;

    let ec = lE - lC;
    let ca = lC - lA;
    var lenY = max(abs(ec), abs(ca));
    lenY = select(0.0, 1.0 / lenY, lenY > 1e-6);
    let dirY = lE - lA;
    var ly = clamp(abs(dirY) * lenY, 0.0, 1.0);
    ly = ly * ly;

    return vec3<f32>(dirX * w, dirY * w, (lx + ly) * w);
}

fn easuTap(
    off: vec2<f32>,
    dir: vec2<f32>,
    len2: vec2<f32>,
    lob: f32,
    clp: f32,
    c: vec3<f32>,
) -> vec4<f32> {
    var v: vec2<f32>;
    v.x = (off.x * dir.x) + (off.y * dir.y);
    v.y = (off.x * (-dir.y)) + (off.y * dir.x);
    v *= len2;

    let d2 = min(v.x * v.x + v.y * v.y, clp);
    var wB = (2.0 / 5.0) * d2 - 1.0;
    var wA = lob * d2 - 1.0;
    wB *= wB;
    wA *= wA;
    wB = (25.0 / 16.0) * wB - (25.0 / 16.0 - 1.0);
    let w = wB * wA;
    return vec4<f32>(c * w, w);
}

@fragment
fn fs_main(@builtin(position) pos: vec4<f32>) -> @location(0) vec4<f32> {
    let maxCoord = u.inSize - vec2<i32>(1);
    let ip = pos.xy - vec2<f32>(0.5);
    let ppRaw = ip * u.con0.xy + u.con0.zw;
    let fp = floor(ppRaw);
    let pp = ppRaw - fp;
    let base = vec2<i32>(fp);

    // 12-tap neighborhood centered on quad (f, g, j, k):
    //       b  c
    //    e  f  g  h
    //    i  j  k  l
    //       n  o
    let b = loadClamped(base + vec2<i32>( 0, -1), maxCoord);
    let c = loadClamped(base + vec2<i32>( 1, -1), maxCoord);
    let e = loadClamped(base + vec2<i32>(-1,  0), maxCoord);
    let f = loadClamped(base + vec2<i32>( 0,  0), maxCoord);
    let g = loadClamped(base + vec2<i32>( 1,  0), maxCoord);
    let h = loadClamped(base + vec2<i32>( 2,  0), maxCoord);
    let i = loadClamped(base + vec2<i32>(-1,  1), maxCoord);
    let j = loadClamped(base + vec2<i32>( 0,  1), maxCoord);
    let k = loadClamped(base + vec2<i32>( 1,  1), maxCoord);
    let l = loadClamped(base + vec2<i32>( 2,  1), maxCoord);
    let n = loadClamped(base + vec2<i32>( 0,  2), maxCoord);
    let o = loadClamped(base + vec2<i32>( 1,  2), maxCoord);

    let bL = luma2(b); let cL = luma2(c);
    let eL = luma2(e); let fL = luma2(f); let gL = luma2(g); let hL = luma2(h);
    let iL = luma2(i); let jL = luma2(j); let kL = luma2(k); let lL = luma2(l);
    let nL = luma2(n); let oL = luma2(o);

    var acc = vec3<f32>(0.0);
    acc += easuSet(pp, true,  true,  bL, eL, fL, gL, jL);
    acc += easuSet(pp, true,  false, cL, fL, gL, hL, kL);
    acc += easuSet(pp, false, true,  fL, iL, jL, kL, nL);
    acc += easuSet(pp, false, false, gL, jL, kL, lL, oL);

    var dir = acc.xy;
    var edgeLen = acc.z;

    let dir2 = dir.x * dir.x + dir.y * dir.y;
    let isZero = dir2 < (1.0 / 32768.0);
    let invDirLen = inverseSqrt(max(dir2, 1.0 / 32768.0));
    dir = select(dir * invDirLen, vec2<f32>(1.0, 0.0), isZero);

    edgeLen = edgeLen * 0.5;
    edgeLen = edgeLen * edgeLen;

    let stretch = (dir.x * dir.x + dir.y * dir.y) / max(abs(dir.x), abs(dir.y));
    let len2 = vec2<f32>(
        1.0 + (stretch - 1.0) * edgeLen,
        1.0 - 0.5 * edgeLen,
    );
    let lob = 0.5 + ((0.25 - 0.04) - 0.5) * edgeLen;
    let clp = 1.0 / lob;

    let min4 = min(min(f, g), min(j, k));
    let max4 = max(max(f, g), max(j, k));

    var sum = vec4<f32>(0.0);
    sum += easuTap(vec2<f32>( 0.0, -1.0) - pp, dir, len2, lob, clp, b);
    sum += easuTap(vec2<f32>( 1.0, -1.0) - pp, dir, len2, lob, clp, c);
    sum += easuTap(vec2<f32>(-1.0,  0.0) - pp, dir, len2, lob, clp, e);
    sum += easuTap(vec2<f32>( 0.0,  0.0) - pp, dir, len2, lob, clp, f);
    sum += easuTap(vec2<f32>( 1.0,  0.0) - pp, dir, len2, lob, clp, g);
    sum += easuTap(vec2<f32>( 2.0,  0.0) - pp, dir, len2, lob, clp, h);
    sum += easuTap(vec2<f32>(-1.0,  1.0) - pp, dir, len2, lob, clp, i);
    sum += easuTap(vec2<f32>( 0.0,  1.0) - pp, dir, len2, lob, clp, j);
    sum += easuTap(vec2<f32>( 1.0,  1.0) - pp, dir, len2, lob, clp, k);
    sum += easuTap(vec2<f32>( 2.0,  1.0) - pp, dir, len2, lob, clp, l);
    sum += easuTap(vec2<f32>( 0.0,  2.0) - pp, dir, len2, lob, clp, n);
    sum += easuTap(vec2<f32>( 1.0,  2.0) - pp, dir, len2, lob, clp, o);

    let pix = clamp(sum.rgb / max(sum.w, 1e-6), min4, max4);
    return vec4<f32>(clamp(pix, vec3<f32>(0.0), vec3<f32>(1.0)), 1.0);
}
`;

const BLIT_WGSL = /* wgsl */ `
struct VsOut {
    @builtin(position) pos: vec4<f32>,
    @location(0) uv: vec2<f32>,
};

@group(0) @binding(0) var srcTex: texture_2d<f32>;
@group(0) @binding(1) var linearSamp: sampler;

@vertex
fn vs_main(@builtin(vertex_index) idx: u32) -> VsOut {
    let x = f32((idx << 1u) & 2u);
    let y = f32(idx & 2u);
    var out: VsOut;
    out.pos = vec4<f32>(x * 2.0 - 1.0, 1.0 - y * 2.0, 0.0, 1.0);
    out.uv = vec2<f32>(x, y);
    return out;
}

@fragment
fn fs_main(in: VsOut) -> @location(0) vec4<f32> {
    let color = textureSampleLevel(srcTex, linearSamp, in.uv, 0.0).rgb;
    return vec4<f32>(color, 1.0);
}
`;

const RCAS_WGSL = /* wgsl */ `
struct RcasUniforms {
    sharpness: f32,
    denoise: f32,
    _pad0: f32,
    _pad1: f32,
};

@group(0) @binding(0) var srcTex: texture_2d<f32>;
@group(0) @binding(1) var<uniform> u: RcasUniforms;

@vertex
fn vs_main(@builtin(vertex_index) idx: u32) -> @builtin(position) vec4<f32> {
    let x = f32((idx << 1u) & 2u);
    let y = f32(idx & 2u);
    return vec4<f32>(x * 2.0 - 1.0, 1.0 - y * 2.0, 0.0, 1.0);
}

fn luma2(c: vec3<f32>) -> f32 {
    return c.b * 0.5 + (c.r * 0.5 + c.g);
}

@fragment
fn fs_main(@builtin(position) pos: vec4<f32>) -> @location(0) vec4<f32> {
    let sp = vec2<i32>(floor(pos.xy));
    let maxC = vec2<i32>(textureDimensions(srcTex)) - vec2<i32>(1);

    let e = textureLoad(srcTex, clamp(sp, vec2<i32>(0), maxC), 0).rgb;
    if (u.sharpness <= 0.0) {
        return vec4<f32>(e, 1.0);
    }

    let b = textureLoad(srcTex, clamp(sp + vec2<i32>( 0, -1), vec2<i32>(0), maxC), 0).rgb;
    let d = textureLoad(srcTex, clamp(sp + vec2<i32>(-1,  0), vec2<i32>(0), maxC), 0).rgb;
    let f = textureLoad(srcTex, clamp(sp + vec2<i32>( 1,  0), vec2<i32>(0), maxC), 0).rgb;
    let h = textureLoad(srcTex, clamp(sp + vec2<i32>( 0,  1), vec2<i32>(0), maxC), 0).rgb;

    let mn4R = min(min(b.r, d.r), min(f.r, h.r));
    let mn4G = min(min(b.g, d.g), min(f.g, h.g));
    let mn4B = min(min(b.b, d.b), min(f.b, h.b));
    let mx4R = max(max(b.r, d.r), max(f.r, h.r));
    let mx4G = max(max(b.g, d.g), max(f.g, h.g));
    let mx4B = max(max(b.b, d.b), max(f.b, h.b));

    // AMD FSR 1.0 RCAS: FSR_RCAS_LIMIT = 0.25 - 1/16 = 0.1875
    let hitMinR = min(mn4R, e.r) / max(4.0 * mx4R, 1e-6);
    let hitMinG = min(mn4G, e.g) / max(4.0 * mx4G, 1e-6);
    let hitMinB = min(mn4B, e.b) / max(4.0 * mx4B, 1e-6);
    let hitMaxR = (1.0 - max(mx4R, e.r)) / min(4.0 * mn4R - 4.0, -1e-6);
    let hitMaxG = (1.0 - max(mx4G, e.g)) / min(4.0 * mn4G - 4.0, -1e-6);
    let hitMaxB = (1.0 - max(mx4B, e.b)) / min(4.0 * mn4B - 4.0, -1e-6);

    let lobeR = max(-hitMinR, hitMaxR);
    let lobeG = max(-hitMinG, hitMaxG);
    let lobeB = max(-hitMinB, hitMaxB);

    var lobe = max(-0.1875, min(max(max(lobeR, lobeG), lobeB), 0.0)) * u.sharpness;

    if (u.denoise > 0.5) {
        let bL = luma2(b);
        let dL = luma2(d);
        let eL = luma2(e);
        let fL = luma2(f);
        let hL = luma2(h);
        var nz = 0.25 * (bL + dL + fL + hL) - eL;
        let maxL = max(max(max(bL, dL), max(fL, hL)), eL);
        let minL = min(min(min(bL, dL), min(fL, hL)), eL);
        nz = clamp(abs(nz) / max(maxL - minL, 1e-5), 0.0, 1.0);
        nz = -0.5 * nz + 1.0;
        lobe *= nz;
    }

    let rcpL = 1.0 / (4.0 * lobe + 1.0);
    let color = (lobe * (b + d + f + h) + e) * rcpL;
    return vec4<f32>(clamp(color, vec3<f32>(0.0), vec3<f32>(1.0)), 1.0);
}
`;

// =========================================================================
// 参数与尺寸计算辅助
// =========================================================================

function clampNum(value, min, max, fallback) {
    const n = Number(value);
    if (!Number.isFinite(n)) return fallback;
    return Math.min(max, Math.max(min, n));
}

function normalizeParams(raw) {
    const src = raw && typeof raw === 'object' ? raw : {};
    let scale = DEFAULT_FSR_PARAMS.scale;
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
        sharpness: clampNum(src.sharpness, 0, 1, DEFAULT_FSR_PARAMS.sharpness),
        denoise: src.denoise !== undefined ? Boolean(src.denoise) : DEFAULT_FSR_PARAMS.denoise,
        targetWidth: Math.max(0, Math.round(Number(src.targetWidth) || 0)),
        targetHeight: Math.max(0, Math.round(Number(src.targetHeight) || 0)),
    };
}

/**
 * 将 UI 锐度 [0, 1] 转换为 AMD FSR 1.0 RCAS 系数：
 * 0 -> 0.0 (关闭锐化)；(0, 1] -> exp2(-(1 - s) * 2.0)
 */
function toRcasLinearSharpness(uiSharpness) {
    const s = clampNum(uiSharpness, 0, 1, DEFAULT_FSR_PARAMS.sharpness);
    if (s <= 0) return 0;
    const stops = (1 - s) * 2;
    return Math.pow(2, -stops);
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

    // 不超过 GPU 单张 2D 纹理上限，同时保持宽高比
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
    const device = await adapter.requestDevice();
    return device;
}

/**
 * 创建 AMD FSR 1.0 (EASU + RCAS) 引擎实例
 * 统一契约：init({ canvas, gpu, modelMeta, weights, resolution, params }) / render(frame) / updateParams(params) / dispose()
 */
export function createFSREngine() {
    /** @type {GPUDevice | null} */
    let device = null;
    /** @type {OffscreenCanvas | HTMLCanvasElement | null} */
    let outputCanvas = null;
    /** @type {GPUCanvasContext | null} */
    let canvasContext = null;
    let maxTextureDim = 8192;

    /** @type {GPURenderPipeline | null} */
    let easuPipeline = null;
    /** @type {GPURenderPipeline | null} */
    let blitPipeline = null;
    /** @type {GPURenderPipeline | null} */
    let rcasPipeline = null;
    /** @type {GPUSampler | null} */
    let linearSampler = null;

    /** @type {GPUBuffer | null} */
    let easuUniformBuffer = null;
    /** @type {GPUBuffer | null} */
    let rcasUniformBuffer = null;

    /** @type {GPUTexture | null} */
    let inputTex = null;
    /** @type {GPUTexture | null} */
    let easuTex = null;
    /** @type {GPUBindGroup | null} */
    let easuBindGroup = null;
    /** @type {GPUBindGroup | null} */
    let blitBindGroup = null;
    /** @type {GPUBindGroup | null} */
    let rcasBindGroupFromInput = null;
    /** @type {GPUBindGroup | null} */
    let rcasBindGroupFromEasu = null;

    let curSrcW = 0;
    let curSrcH = 0;
    let curOutW = 0;
    let curOutH = 0;
    let currentParams = { ...DEFAULT_FSR_PARAMS };

    function writeRcasUniforms() {
        if (!device || !rcasUniformBuffer) return;
        const data = new Float32Array([
            toRcasLinearSharpness(currentParams.sharpness),
            currentParams.denoise ? 1.0 : 0.0,
            0.0,
            0.0,
        ]);
        device.queue.writeBuffer(rcasUniformBuffer, 0, data);
    }

    function writeEasuUniforms(srcW, srcH, outW, outH) {
        if (!device || !easuUniformBuffer) return;
        const buf = new ArrayBuffer(32);
        const f32 = new Float32Array(buf);
        const i32 = new Int32Array(buf);
        const sx = srcW / outW;
        const sy = srcH / outH;
        f32[0] = sx;
        f32[1] = sy;
        f32[2] = 0.5 * sx - 0.5;
        f32[3] = 0.5 * sy - 0.5;
        i32[4] = srcW;
        i32[5] = srcH;
        i32[6] = 0;
        i32[7] = 0;
        device.queue.writeBuffer(easuUniformBuffer, 0, buf);
    }

    function releaseTextures() {
        easuBindGroup = null;
        blitBindGroup = null;
        rcasBindGroupFromInput = null;
        rcasBindGroupFromEasu = null;

        if (inputTex) {
            inputTex.destroy();
            inputTex = null;
        }
        if (easuTex) {
            easuTex.destroy();
            easuTex = null;
        }
        curSrcW = 0;
        curSrcH = 0;
        curOutW = 0;
        curOutH = 0;
    }

    function ensureTextures(srcW, srcH, outW, outH) {
        const srcChanged = srcW !== curSrcW || srcH !== curSrcH;
        const outChanged = outW !== curOutW || outH !== curOutH;
        const needIntermediate = outW !== srcW || outH !== srcH;

        if (!srcChanged && !outChanged) return;

        if (srcChanged) {
            if (inputTex) inputTex.destroy();
            inputTex = device.createTexture({
                size: { width: srcW, height: srcH },
                format: INTERMEDIATE_FORMAT,
                // COPY_DST + RENDER_ATTACHMENT 是 copyExternalImageToTexture 的规范要求
                usage:
                    GPUTextureUsage.TEXTURE_BINDING |
                    GPUTextureUsage.COPY_DST |
                    GPUTextureUsage.RENDER_ATTACHMENT,
            });
            curSrcW = srcW;
            curSrcH = srcH;

            easuBindGroup = device.createBindGroup({
                layout: easuPipeline.getBindGroupLayout(0),
                entries: [
                    { binding: 0, resource: inputTex.createView() },
                    { binding: 1, resource: { buffer: easuUniformBuffer } },
                ],
            });
            blitBindGroup = device.createBindGroup({
                layout: blitPipeline.getBindGroupLayout(0),
                entries: [
                    { binding: 0, resource: inputTex.createView() },
                    { binding: 1, resource: linearSampler },
                ],
            });
            rcasBindGroupFromInput = device.createBindGroup({
                layout: rcasPipeline.getBindGroupLayout(0),
                entries: [
                    { binding: 0, resource: inputTex.createView() },
                    { binding: 1, resource: { buffer: rcasUniformBuffer } },
                ],
            });
        }

        if (outChanged) {
            outputCanvas.width = outW;
            outputCanvas.height = outH;
            curOutW = outW;
            curOutH = outH;
        }

        if (needIntermediate && (outChanged || !easuTex)) {
            if (easuTex) easuTex.destroy();
            easuTex = device.createTexture({
                size: { width: outW, height: outH },
                format: INTERMEDIATE_FORMAT,
                usage: GPUTextureUsage.TEXTURE_BINDING | GPUTextureUsage.RENDER_ATTACHMENT,
            });
            rcasBindGroupFromEasu = device.createBindGroup({
                layout: rcasPipeline.getBindGroupLayout(0),
                entries: [
                    { binding: 0, resource: easuTex.createView() },
                    { binding: 1, resource: { buffer: rcasUniformBuffer } },
                ],
            });
        } else if (!needIntermediate && easuTex) {
            easuTex.destroy();
            easuTex = null;
            rcasBindGroupFromEasu = null;
        }

        if (outW > srcW || outH > srcH) {
            writeEasuUniforms(srcW, srcH, outW, outH);
        }
    }

    return {
        name: 'fsr',

        async init({ canvas, gpu, params }) {
            device = resolveGPUDevice(gpu);
            if (!device) {
                throw new Error('FSR engine requires a valid WebGPU GPUDevice.');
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

            easuUniformBuffer = device.createBuffer({
                size: 32,
                usage: GPUBufferUsage.UNIFORM | GPUBufferUsage.COPY_DST,
            });
            rcasUniformBuffer = device.createBuffer({
                size: 16,
                usage: GPUBufferUsage.UNIFORM | GPUBufferUsage.COPY_DST,
            });
            writeRcasUniforms();

            const easuModule = device.createShaderModule({ code: EASU_WGSL });
            const blitModule = device.createShaderModule({ code: BLIT_WGSL });
            const rcasModule = device.createShaderModule({ code: RCAS_WGSL });

            easuPipeline = await device.createRenderPipelineAsync({
                layout: 'auto',
                vertex: { module: easuModule, entryPoint: 'vs_main' },
                fragment: {
                    module: easuModule,
                    entryPoint: 'fs_main',
                    targets: [{ format: INTERMEDIATE_FORMAT }],
                },
                primitive: { topology: 'triangle-list' },
            });

            blitPipeline = await device.createRenderPipelineAsync({
                layout: 'auto',
                vertex: { module: blitModule, entryPoint: 'vs_main' },
                fragment: {
                    module: blitModule,
                    entryPoint: 'fs_main',
                    targets: [{ format: INTERMEDIATE_FORMAT }],
                },
                primitive: { topology: 'triangle-list' },
            });

            rcasPipeline = await device.createRenderPipelineAsync({
                layout: 'auto',
                vertex: { module: rcasModule, entryPoint: 'vs_main' },
                fragment: {
                    module: rcasModule,
                    entryPoint: 'fs_main',
                    targets: [{ format: presentationFormat }],
                },
                primitive: { topology: 'triangle-list' },
            });
        },

        async render(frame) {
            if (!device || !canvasContext || !outputCanvas) {
                throw new Error('FSR engine is not initialized.');
            }

            const srcW = Math.max(1, Number(frame.displayWidth || frame.codedWidth) || 0);
            const srcH = Math.max(1, Number(frame.displayHeight || frame.codedHeight) || 0);
            const { width: outW, height: outH } = computeOutputSize(
                srcW,
                srcH,
                currentParams,
                maxTextureDim
            );

            ensureTextures(srcW, srcH, outW, outH);

            device.queue.copyExternalImageToTexture(
                { source: frame, flipY: false },
                { texture: inputTex, premultipliedAlpha: false },
                { width: srcW, height: srcH }
            );

            const encoder = device.createCommandEncoder();
            const isUpscale = outW > srcW || outH > srcH;
            const isOneToOne = outW === srcW && outH === srcH;

            if (!isOneToOne) {
                const pass1 = encoder.beginRenderPass({
                    colorAttachments: [
                        {
                            view: easuTex.createView(),
                            loadOp: 'clear',
                            storeOp: 'store',
                            clearValue: { r: 0, g: 0, b: 0, a: 1 },
                        },
                    ],
                });
                if (isUpscale) {
                    pass1.setPipeline(easuPipeline);
                    pass1.setBindGroup(0, easuBindGroup);
                } else {
                    pass1.setPipeline(blitPipeline);
                    pass1.setBindGroup(0, blitBindGroup);
                }
                pass1.draw(3);
                pass1.end();
            }

            const swapView = canvasContext.getCurrentTexture().createView();
            const pass2 = encoder.beginRenderPass({
                colorAttachments: [
                    {
                        view: swapView,
                        loadOp: 'clear',
                        storeOp: 'store',
                        clearValue: { r: 0, g: 0, b: 0, a: 1 },
                    },
                ],
            });
            pass2.setPipeline(rcasPipeline);
            pass2.setBindGroup(0, isOneToOne ? rcasBindGroupFromInput : rcasBindGroupFromEasu);
            pass2.draw(3);
            pass2.end();

            device.queue.submit([encoder.finish()]);
            return { width: outW, height: outH };
        },

        updateParams(nextParams) {
            currentParams = normalizeParams({ ...currentParams, ...(nextParams || {}) });
            writeRcasUniforms();
        },

        dispose() {
            releaseTextures();
            easuUniformBuffer?.destroy();
            rcasUniformBuffer?.destroy();
            easuUniformBuffer = null;
            rcasUniformBuffer = null;
            easuPipeline = null;
            blitPipeline = null;
            rcasPipeline = null;
            linearSampler = null;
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

export { createFSREngine as createEngine };