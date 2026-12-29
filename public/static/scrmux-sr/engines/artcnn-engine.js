// /static/scrmux-sr/engines/artcnn-engine.js

const ACNN_MAGIC = 0x4e4e4341; // ASCII "ACNN" (little-endian)
const ACNN_HEADER_BYTES = 24;
const ACNN_LAYER_DESC_BYTES = 16;

const INPUT_FORMAT = 'rgba8unorm';
const FEATURE_FORMAT = 'rgba16float';

// =========================================================================
// WGSL 着色器生成器（自动适配 shader-f16 与 f32 回退）
// =========================================================================

function buildConvInWGSL(useF16) {
    return /* wgsl */ `
${useF16 ? 'enable f16;\nalias F = f16;' : 'alias F = f32;'}

struct ConvUniforms {
    width: u32,
    height: u32,
    inGroups: u32,
    outGroups: u32,
    hasRelu: u32,
    hasSkip: u32,
    _pad0: u32,
    _pad1: u32,
};

@group(0) @binding(0) var srcRgbTex: texture_2d<f32>;
@group(0) @binding(1) var dstTex: texture_storage_2d_array<rgba16float, write>;
@group(0) @binding(2) var<storage, read> weights: array<vec4<F>>;
@group(0) @binding(3) var<storage, read> biases: array<vec4<F>>;
@group(0) @binding(4) var<uniform> u: ConvUniforms;

var<workgroup> tileY: array<F, 100>;

fn rgbToLuma(c: vec3<f32>) -> F {
    return F(dot(c, vec3<f32>(0.2126, 0.7152, 0.0722)));
}

@compute @workgroup_size(8, 8, 1)
fn cs_main(
    @builtin(workgroup_id) wgId: vec3<u32>,
    @builtin(local_invocation_id) localId: vec3<u32>,
    @builtin(local_invocation_index) tid: u32,
) {
    let originX = i32(wgId.x * 8u) - 1;
    let originY = i32(wgId.y * 8u) - 1;
    let maxX = i32(u.width) - 1;
    let maxY = i32(u.height) - 1;

    // 64 个线程协作加载 10x10 亮度块到共享内存
    let idx0 = tid;
    let ty0 = i32(idx0 / 10u);
    let tx0 = i32(idx0 % 10u);
    let c0 = vec2<i32>(clamp(originX + tx0, 0, maxX), clamp(originY + ty0, 0, maxY));
    tileY[idx0] = rgbToLuma(textureLoad(srcRgbTex, c0, 0).rgb);

    let idx1 = tid + 64u;
    if (idx1 < 100u) {
        let ty1 = i32(idx1 / 10u);
        let tx1 = i32(idx1 % 10u);
        let c1 = vec2<i32>(clamp(originX + tx1, 0, maxX), clamp(originY + ty1, 0, maxY));
        tileY[idx1] = rgbToLuma(textureLoad(srcRgbTex, c1, 0).rgb);
    }

    workgroupBarrier();

    let gx = wgId.x * 8u + localId.x;
    let gy = wgId.y * 8u + localId.y;
    if (gx >= u.width || gy >= u.height) {
        return;
    }

    let ocgBase = wgId.z * 4u;
    let og0 = ocgBase;
    let og1 = min(ocgBase + 1u, u.outGroups - 1u);
    let og2 = min(ocgBase + 2u, u.outGroups - 1u);
    let og3 = min(ocgBase + 3u, u.outGroups - 1u);
    let en1 = (ocgBase + 1u) < u.outGroups;
    let en2 = (ocgBase + 2u) < u.outGroups;
    let en3 = (ocgBase + 3u) < u.outGroups;

    var acc0 = biases[og0];
    var acc1 = select(vec4<F>(0.0), biases[og1], en1);
    var acc2 = select(vec4<F>(0.0), biases[og2], en2);
    var acc3 = select(vec4<F>(0.0), biases[og3], en3);

    let stride0 = og0 * 9u;
    let stride1 = og1 * 9u;
    let stride2 = og2 * 9u;
    let stride3 = og3 * 9u;

    for (var ky: u32 = 0u; ky < 3u; ky = ky + 1u) {
        let rowBase = (localId.y + ky) * 10u + localId.x;
        for (var kx: u32 = 0u; kx < 3u; kx = kx + 1u) {
            let yVal = tileY[rowBase + kx];
            let k = ky * 3u + kx;
            acc0 += weights[stride0 + k] * yVal;
            if (en1) { acc1 += weights[stride1 + k] * yVal; }
            if (en2) { acc2 += weights[stride2 + k] * yVal; }
            if (en3) { acc3 += weights[stride3 + k] * yVal; }
        }
    }

    if (u.hasRelu != 0u) {
        let z = vec4<F>(0.0);
        acc0 = max(acc0, z);
        if (en1) { acc1 = max(acc1, z); }
        if (en2) { acc2 = max(acc2, z); }
        if (en3) { acc3 = max(acc3, z); }
    }

    let outCoord = vec2<i32>(i32(gx), i32(gy));
    textureStore(dstTex, outCoord, i32(og0), vec4<f32>(acc0));
    if (en1) { textureStore(dstTex, outCoord, i32(og1), vec4<f32>(acc1)); }
    if (en2) { textureStore(dstTex, outCoord, i32(og2), vec4<f32>(acc2)); }
    if (en3) { textureStore(dstTex, outCoord, i32(og3), vec4<f32>(acc3)); }
}
`;
}

function buildConvHiddenWGSL(useF16) {
    return /* wgsl */ `
${useF16 ? 'enable f16;\nalias F = f16;' : 'alias F = f32;'}

struct ConvUniforms {
    width: u32,
    height: u32,
    inGroups: u32,
    outGroups: u32,
    hasRelu: u32,
    hasSkip: u32,
    _pad0: u32,
    _pad1: u32,
};

@group(0) @binding(0) var srcTex: texture_2d_array<f32>;
@group(0) @binding(1) var dstTex: texture_storage_2d_array<rgba16float, write>;
@group(0) @binding(2) var skipTex: texture_2d_array<f32>;
@group(0) @binding(3) var<storage, read> weights: array<vec4<F>>;
@group(0) @binding(4) var<storage, read> biases: array<vec4<F>>;
@group(0) @binding(5) var<uniform> u: ConvUniforms;

var<workgroup> tile: array<vec4<F>, 100>;

@compute @workgroup_size(8, 8, 1)
fn cs_main(
    @builtin(workgroup_id) wgId: vec3<u32>,
    @builtin(local_invocation_id) localId: vec3<u32>,
    @builtin(local_invocation_index) tid: u32,
) {
    let ocgBase = wgId.z * 4u;
    let og0 = ocgBase;
    let og1 = min(ocgBase + 1u, u.outGroups - 1u);
    let og2 = min(ocgBase + 2u, u.outGroups - 1u);
    let og3 = min(ocgBase + 3u, u.outGroups - 1u);
    let en1 = (ocgBase + 1u) < u.outGroups;
    let en2 = (ocgBase + 2u) < u.outGroups;
    let en3 = (ocgBase + 3u) < u.outGroups;

    var acc0 = biases[og0];
    var acc1 = select(vec4<F>(0.0), biases[og1], en1);
    var acc2 = select(vec4<F>(0.0), biases[og2], en2);
    var acc3 = select(vec4<F>(0.0), biases[og3], en3);

    let originX = i32(wgId.x * 8u) - 1;
    let originY = i32(wgId.y * 8u) - 1;
    let maxX = i32(u.width) - 1;
    let maxY = i32(u.height) - 1;
    let lx = localId.x;
    let ly = localId.y;

    for (var icg: u32 = 0u; icg < u.inGroups; icg = icg + 1u) {
        let idx0 = tid;
        let ty0 = i32(idx0 / 10u);
        let tx0 = i32(idx0 % 10u);
        let c0 = vec2<i32>(clamp(originX + tx0, 0, maxX), clamp(originY + ty0, 0, maxY));
        tile[idx0] = vec4<F>(textureLoad(srcTex, c0, i32(icg), 0));

        let idx1 = tid + 64u;
        if (idx1 < 100u) {
            let ty1 = i32(idx1 / 10u);
            let tx1 = i32(idx1 % 10u);
            let c1 = vec2<i32>(clamp(originX + tx1, 0, maxX), clamp(originY + ty1, 0, maxY));
            tile[idx1] = vec4<F>(textureLoad(srcTex, c1, i32(icg), 0));
        }

        workgroupBarrier();

        let stride0 = (og0 * u.inGroups + icg) * 36u;
        let stride1 = (og1 * u.inGroups + icg) * 36u;
        let stride2 = (og2 * u.inGroups + icg) * 36u;
        let stride3 = (og3 * u.inGroups + icg) * 36u;

        for (var ky: u32 = 0u; ky < 3u; ky = ky + 1u) {
            let rowBase = (ly + ky) * 10u + lx;
            for (var kx: u32 = 0u; kx < 3u; kx = kx + 1u) {
                let v = tile[rowBase + kx];
                let kOff = (ky * 3u + kx) * 4u;

                let b0 = stride0 + kOff;
                acc0 += vec4<F>(
                    dot(v, weights[b0]),
                    dot(v, weights[b0 + 1u]),
                    dot(v, weights[b0 + 2u]),
                    dot(v, weights[b0 + 3u]),
                );
                if (en1) {
                    let b1 = stride1 + kOff;
                    acc1 += vec4<F>(
                        dot(v, weights[b1]),
                        dot(v, weights[b1 + 1u]),
                        dot(v, weights[b1 + 2u]),
                        dot(v, weights[b1 + 3u]),
                    );
                }
                if (en2) {
                    let b2 = stride2 + kOff;
                    acc2 += vec4<F>(
                        dot(v, weights[b2]),
                        dot(v, weights[b2 + 1u]),
                        dot(v, weights[b2 + 2u]),
                        dot(v, weights[b2 + 3u]),
                    );
                }
                if (en3) {
                    let b3 = stride3 + kOff;
                    acc3 += vec4<F>(
                        dot(v, weights[b3]),
                        dot(v, weights[b3 + 1u]),
                        dot(v, weights[b3 + 2u]),
                        dot(v, weights[b3 + 3u]),
                    );
                }
            }
        }

        workgroupBarrier();
    }

    let gx = wgId.x * 8u + lx;
    let gy = wgId.y * 8u + ly;
    if (gx >= u.width || gy >= u.height) {
        return;
    }

    let outCoord = vec2<i32>(i32(gx), i32(gy));
    if (u.hasSkip != 0u) {
        acc0 += vec4<F>(textureLoad(skipTex, outCoord, i32(og0), 0));
        if (en1) { acc1 += vec4<F>(textureLoad(skipTex, outCoord, i32(og1), 0)); }
        if (en2) { acc2 += vec4<F>(textureLoad(skipTex, outCoord, i32(og2), 0)); }
        if (en3) { acc3 += vec4<F>(textureLoad(skipTex, outCoord, i32(og3), 0)); }
    }
    if (u.hasRelu != 0u) {
        let z = vec4<F>(0.0);
        acc0 = max(acc0, z);
        if (en1) { acc1 = max(acc1, z); }
        if (en2) { acc2 = max(acc2, z); }
        if (en3) { acc3 = max(acc3, z); }
    }

    textureStore(dstTex, outCoord, i32(og0), vec4<f32>(acc0));
    if (en1) { textureStore(dstTex, outCoord, i32(og1), vec4<f32>(acc1)); }
    if (en2) { textureStore(dstTex, outCoord, i32(og2), vec4<f32>(acc2)); }
    if (en3) { textureStore(dstTex, outCoord, i32(og3), vec4<f32>(acc3)); }
}
`;
}

const COMPOSITE_WGSL = /* wgsl */ `
struct VsOut {
    @builtin(position) pos: vec4<f32>,
    @location(0) uv: vec2<f32>,
};

@group(0) @binding(0) var outYTex: texture_2d_array<f32>;
@group(0) @binding(1) var srcRgbTex: texture_2d<f32>;
@group(0) @binding(2) var linearSamp: sampler;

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
fn fs_main(frag: VsOut) -> @location(0) vec4<f32> {
    let srcDims = vec2<i32>(textureDimensions(outYTex));
    let maxSrc = srcDims - vec2<i32>(1);

    let ox = i32(floor(frag.pos.x));
    let oy = i32(floor(frag.pos.y));
    let srcCoord = clamp(vec2<i32>(ox >> 1, oy >> 1), vec2<i32>(0), maxSrc);

    // 2x DepthToSpace: r=(0,0), g=(1,0), b=(0,1), a=(1,1)
    let y4 = textureLoad(outYTex, srcCoord, 0, 0);
    let yRow = select(y4.xy, y4.zw, (oy & 1) != 0);
    let ySr = clamp(select(yRow.x, yRow.y, (ox & 1) != 0), 0.0, 1.0);

    // 硬件双线性采样原图，仅取色度分量 (BT.709) 与超分后的 Y 合成
    let baseRgb = textureSampleLevel(srcRgbTex, linearSamp, frag.uv, 0.0).rgb;
    let baseY = dot(baseRgb, vec3<f32>(0.2126, 0.7152, 0.0722));
    let cb = (baseRgb.b - baseY) / 1.8556;
    let cr = (baseRgb.r - baseY) / 1.5748;

    let r = ySr + 1.5748 * cr;
    let g = ySr - 0.18732427 * cb - 0.46812427 * cr;
    let b = ySr + 1.8556 * cb;

    return vec4<f32>(clamp(vec3<f32>(r, g, b), vec3<f32>(0.0), vec3<f32>(1.0)), 1.0);
}
`;

// =========================================================================
// 二进制权重解析（ACNN v1, FP16）与编译检查工具
// =========================================================================

function halfToFloat32(h) {
    const sign = (h & 0x8000) << 16;
    const exp = (h >> 10) & 0x1f;
    const mant = h & 0x03ff;

    if (exp === 0) {
        if (mant === 0) return sign ? -0.0 : 0.0;
        let m = mant;
        let e = -14;
        while ((m & 0x0400) === 0) {
            m <<= 1;
            e--;
        }
        m &= 0x03ff;
        const bits = sign | ((e + 127) << 23) | (m << 13);
        const buf = new ArrayBuffer(4);
        new Uint32Array(buf)[0] = bits;
        return new Float32Array(buf)[0];
    }

    if (exp === 31) {
        const bits = sign | 0x7f800000 | (mant << 13);
        const buf = new ArrayBuffer(4);
        new Uint32Array(buf)[0] = bits;
        return new Float32Array(buf)[0];
    }

    const bits = sign | ((exp + 112) << 23) | (mant << 13);
    const buf = new ArrayBuffer(4);
    new Uint32Array(buf)[0] = bits;
    return new Float32Array(buf)[0];
}

function decodeHalfSliceToFloat32(uint16View) {
    const out = new Float32Array(uint16View.length);
    for (let i = 0; i < uint16View.length; i++) {
        out[i] = halfToFloat32(uint16View[i]);
    }
    return out;
}

function parseArtCNNWeights(arrayBuffer) {
    if (!(arrayBuffer instanceof ArrayBuffer) || arrayBuffer.byteLength < ACNN_HEADER_BYTES) {
        throw new Error('Invalid ArtCNN weight file: buffer too small.');
    }

    const view = new DataView(arrayBuffer);
    const magic = view.getUint32(0, true);
    if (magic !== ACNN_MAGIC) {
        throw new Error('Invalid ArtCNN weight file: magic header mismatch (expected "ACNN").');
    }

    const version = view.getUint16(4, true);
    if (version !== 1) {
        throw new Error(`Unsupported ArtCNN weight version: ${version}`);
    }

    const numLayers = view.getUint16(8, true);
    const scale = view.getUint16(10, true);
    const inChannels = view.getUint16(12, true);
    const outChannels = view.getUint16(14, true);
    const skipFromLayer = view.getInt16(16, true);
    const skipToLayer = view.getInt16(18, true);

    if (numLayers < 2 || scale !== 2 || inChannels !== 1 || outChannels !== 4) {
        throw new Error(
            `Unsupported ArtCNN topology (layers=${numLayers}, scale=${scale}, in=${inChannels}, out=${outChannels}).`
        );
    }

    const tableEnd = ACNN_HEADER_BYTES + numLayers * ACNN_LAYER_DESC_BYTES;
    if (arrayBuffer.byteLength < tableEnd) {
        throw new Error('Truncated ArtCNN layer table.');
    }

    const layers = [];
    for (let i = 0; i < numLayers; i++) {
        const base = ACNN_HEADER_BYTES + i * ACNN_LAYER_DESC_BYTES;
        const inCh = view.getUint16(base, true);
        const outCh = view.getUint16(base + 2, true);
        const kernelSize = view.getUint16(base + 4, true);
        const activation = view.getUint16(base + 6, true);
        const weightOffset = view.getUint32(base + 8, true);
        const biasOffset = view.getUint32(base + 12, true);

        if (kernelSize !== 3 || outCh % 4 !== 0 || (i > 0 && inCh % 4 !== 0)) {
            throw new Error(`Unsupported ArtCNN layer ${i}: in=${inCh}, out=${outCh}, k=${kernelSize}`);
        }

        const outGroups = outCh / 4;
        const inGroups = i === 0 ? 1 : inCh / 4;
        const weightCount = i === 0 ? outGroups * 9 * 4 : outGroups * inGroups * 9 * 16;
        const biasCount = outGroups * 4;

        if (
            weightOffset + weightCount * 2 > arrayBuffer.byteLength ||
            biasOffset + biasCount * 2 > arrayBuffer.byteLength
        ) {
            throw new Error(`Truncated ArtCNN payload at layer ${i}.`);
        }

        layers.push({
            index: i,
            inCh,
            outCh,
            inGroups,
            outGroups,
            hasRelu: activation === 1,
            hasSkip: i === skipToLayer && skipFromLayer >= 0,
            weightOffset,
            weightCount,
            biasOffset,
            biasCount,
        });
    }

    return { scale, skipFromLayer, skipToLayer, layers };
}

function uploadPackedWeights(device, arrayBuffer, byteOffset, count, useF16) {
    const halfView = new Uint16Array(arrayBuffer, byteOffset, count);
    const data = useF16 ? halfView : decodeHalfSliceToFloat32(halfView);
    const buffer = device.createBuffer({
        size: data.byteLength,
        usage: GPUBufferUsage.STORAGE | GPUBufferUsage.COPY_DST,
    });
    device.queue.writeBuffer(buffer, 0, data);
    return buffer;
}

async function createCheckedShaderModule(device, label, code) {
    const mod = device.createShaderModule({ label, code });
    if (typeof mod.getCompilationInfo === 'function') {
        const info = await mod.getCompilationInfo();
        const errors = info.messages.filter((m) => m.type === 'error');
        if (errors.length > 0) {
            const detail = errors
                .map((m) => `${label}:${m.lineNum}:${m.linePos} ${m.message}`)
                .join('\n');
            throw new Error(`WGSL compile error:\n${detail}`);
        }
    }
    return mod;
}

function resolveGPUDevice(gpu) {
    if (gpu && typeof gpu.createShaderModule === 'function') return gpu;
    if (gpu?.device && typeof gpu.device.createShaderModule === 'function') return gpu.device;
    return null;
}

/**
 * 原生 WebGPU 初始化：若硬件支持则自动开启 shader-f16
 */
export async function initWebGPUContext() {
    if (typeof navigator === 'undefined' || !navigator.gpu) {
        throw new Error('This browser or device does not support WebGPU.');
    }
    const adapter = await navigator.gpu.requestAdapter({ powerPreference: 'high-performance' });
    if (!adapter) {
        throw new Error('Failed to acquire a WebGPU adapter.');
    }
    const requiredFeatures = [];
    if (adapter.features.has('shader-f16')) {
        requiredFeatures.push('shader-f16');
    }
    return await adapter.requestDevice({ requiredFeatures });
}

/**
 * 创建 ArtCNN (2x Luma CNN + YCbCr 合成) 引擎实例
 * 统一契约：init({ canvas, gpu, modelMeta, weights, resolution, params }) / render(frame) / updateParams(params) / dispose()
 */
export function createArtCNNEngine() {
    /** @type {GPUDevice | null} */
    let device = null;
    /** @type {OffscreenCanvas | HTMLCanvasElement | null} */
    let outputCanvas = null;
    /** @type {GPUCanvasContext | null} */
    let canvasContext = null;
    let maxTextureDim = 8192;

    /** @type {GPUComputePipeline | null} */
    let convInPipeline = null;
    /** @type {GPUComputePipeline | null} */
    let convHiddenPipeline = null;
    /** @type {GPURenderPipeline | null} */
    let compositePipeline = null;
    /** @type {GPUSampler | null} */
    let linearSampler = null;

    let parsedModel = null;
    /** @type {Array<{ meta: any, weightBuffer: GPUBuffer, biasBuffer: GPUBuffer, uniformBuffer: GPUBuffer, bindGroup: GPUBindGroup | null }>} */
    let gpuLayers = [];

    /** @type {GPUTexture | null} */
    let inputTex = null;
    /** @type {GPUTexture | null} */
    let skipTex = null;
    /** @type {GPUTexture | null} */
    let pingTex = null;
    /** @type {GPUTexture | null} */
    let pongTex = null;
    /** @type {GPUTexture | null} */
    let outYTex = null;
    /** @type {GPUBindGroup | null} */
    let compositeBindGroup = null;

    let curSrcW = 0;
    let curSrcH = 0;

    function releaseTextures() {
        for (const layer of gpuLayers) {
            layer.bindGroup = null;
        }
        compositeBindGroup = null;

        inputTex?.destroy();
        skipTex?.destroy();
        pingTex?.destroy();
        pongTex?.destroy();
        outYTex?.destroy();
        inputTex = null;
        skipTex = null;
        pingTex = null;
        pongTex = null;
        outYTex = null;
        curSrcW = 0;
        curSrcH = 0;
    }

    function createArrayFeatureTexture(w, h, layersCount) {
        return device.createTexture({
            size: { width: w, height: h, depthOrArrayLayers: layersCount },
            format: FEATURE_FORMAT,
            usage: GPUTextureUsage.TEXTURE_BINDING | GPUTextureUsage.STORAGE_BINDING,
        });
    }

    function ensureTextures(srcW, srcH) {
        if (srcW === curSrcW && srcH === curSrcH) return;

        const outW = srcW * 2;
        const outH = srcH * 2;
        if (Math.max(outW, outH) > maxTextureDim) {
            throw new Error(
                `ArtCNN 2x output (${outW}x${outH}) exceeds GPU max texture size (${maxTextureDim}px).`
            );
        }

        releaseTextures();

        inputTex = device.createTexture({
            size: { width: srcW, height: srcH },
            format: INPUT_FORMAT,
            usage:
                GPUTextureUsage.TEXTURE_BINDING |
                GPUTextureUsage.COPY_DST |
                GPUTextureUsage.RENDER_ATTACHMENT,
        });

        const maxHiddenGroups = Math.max(
            1,
            ...parsedModel.layers.slice(0, -1).map((l) => l.outGroups)
        );
        const hasGlobalSkip = parsedModel.skipFromLayer >= 0 && parsedModel.skipToLayer > parsedModel.skipFromLayer;
        const skipGroups = hasGlobalSkip
            ? parsedModel.layers[parsedModel.skipFromLayer].outGroups
            : 1;

        if (hasGlobalSkip) {
            skipTex = createArrayFeatureTexture(srcW, srcH, skipGroups);
        }
        pingTex = createArrayFeatureTexture(srcW, srcH, maxHiddenGroups);
        pongTex = createArrayFeatureTexture(srcW, srcH, maxHiddenGroups);
        outYTex = createArrayFeatureTexture(srcW, srcH, 1);

        const inputView = inputTex.createView();
        const skipView = skipTex
            ? skipTex.createView({ dimension: '2d-array', baseArrayLayer: 0, arrayLayerCount: skipGroups })
            : null;
        const pingView = pingTex.createView({
            dimension: '2d-array',
            baseArrayLayer: 0,
            arrayLayerCount: maxHiddenGroups,
        });
        const pongView = pongTex.createView({
            dimension: '2d-array',
            baseArrayLayer: 0,
            arrayLayerCount: maxHiddenGroups,
        });
        const outYView = outYTex.createView({
            dimension: '2d-array',
            baseArrayLayer: 0,
            arrayLayerCount: 1,
        });

        let currentTex = null;
        let currentView = null;

        for (let i = 0; i < gpuLayers.length; i++) {
            const gpuLayer = gpuLayers[i];
            const m = gpuLayer.meta;
            const isLast = i === gpuLayers.length - 1;

            const uniformData = new Uint32Array([
                srcW,
                srcH,
                m.inGroups,
                m.outGroups,
                m.hasRelu ? 1 : 0,
                m.hasSkip ? 1 : 0,
                0,
                0,
            ]);
            device.queue.writeBuffer(gpuLayer.uniformBuffer, 0, uniformData);

            let dstTex;
            let dstView;
            if (isLast) {
                dstTex = outYTex;
                dstView = outYView;
            } else if (hasGlobalSkip && i === parsedModel.skipFromLayer) {
                dstTex = skipTex;
                dstView = skipView;
            } else if (currentTex === pingTex) {
                dstTex = pongTex;
                dstView = pongView;
            } else {
                dstTex = pingTex;
                dstView = pingView;
            }

            if (i === 0) {
                gpuLayer.bindGroup = device.createBindGroup({
                    layout: convInPipeline.getBindGroupLayout(0),
                    entries: [
                        { binding: 0, resource: inputView },
                        { binding: 1, resource: dstView },
                        { binding: 2, resource: { buffer: gpuLayer.weightBuffer } },
                        { binding: 3, resource: { buffer: gpuLayer.biasBuffer } },
                        { binding: 4, resource: { buffer: gpuLayer.uniformBuffer } },
                    ],
                });
            } else {
                const extraSkipView = m.hasSkip && skipView ? skipView : currentView;
                gpuLayer.bindGroup = device.createBindGroup({
                    layout: convHiddenPipeline.getBindGroupLayout(0),
                    entries: [
                        { binding: 0, resource: currentView },
                        { binding: 1, resource: dstView },
                        { binding: 2, resource: extraSkipView },
                        { binding: 3, resource: { buffer: gpuLayer.weightBuffer } },
                        { binding: 4, resource: { buffer: gpuLayer.biasBuffer } },
                        { binding: 5, resource: { buffer: gpuLayer.uniformBuffer } },
                    ],
                });
            }

            currentTex = dstTex;
            currentView = dstView;
        }

        compositeBindGroup = device.createBindGroup({
            layout: compositePipeline.getBindGroupLayout(0),
            entries: [
                { binding: 0, resource: outYView },
                { binding: 1, resource: inputView },
                { binding: 2, resource: linearSampler },
            ],
        });

        outputCanvas.width = outW;
        outputCanvas.height = outH;
        curSrcW = srcW;
        curSrcH = srcH;
    }

    return {
        name: 'artcnn',

        async init({ canvas, gpu, modelMeta, weights, resolution }) {
            device = resolveGPUDevice(gpu);
            if (!device) {
                throw new Error('ArtCNN engine requires a valid WebGPU GPUDevice.');
            }
            if (!(weights instanceof ArrayBuffer)) {
                throw new Error(`ArtCNN model "${modelMeta?.id}" requires binary (.bin) weights.`);
            }

            parsedModel = parseArtCNNWeights(weights);
            outputCanvas = canvas;
            maxTextureDim = device.limits?.maxTextureDimension2D || 8192;

            if (resolution?.width && resolution?.height) {
                const maxSide = Math.max(Number(resolution.width), Number(resolution.height));
                if (maxSide * 2 > maxTextureDim) {
                    throw new Error(
                        `Model "${modelMeta?.label || 'ArtCNN'}" (2x) exceeds GPU max texture size (${maxTextureDim}px) for ${resolution.width}x${resolution.height} input.`
                    );
                }
            }

            const useF16 = device.features.has('shader-f16');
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

            const convInMod = await createCheckedShaderModule(
                device,
                'artcnn-conv-in',
                buildConvInWGSL(useF16)
            );
            const convHiddenMod = await createCheckedShaderModule(
                device,
                'artcnn-conv-hidden',
                buildConvHiddenWGSL(useF16)
            );
            const compMod = await createCheckedShaderModule(
                device,
                'artcnn-composite',
                COMPOSITE_WGSL
            );

            [convInPipeline, convHiddenPipeline, compositePipeline] = await Promise.all([
                device.createComputePipelineAsync({
                    layout: 'auto',
                    compute: { module: convInMod, entryPoint: 'cs_main' },
                }),
                device.createComputePipelineAsync({
                    layout: 'auto',
                    compute: { module: convHiddenMod, entryPoint: 'cs_main' },
                }),
                device.createRenderPipelineAsync({
                    layout: 'auto',
                    vertex: { module: compMod, entryPoint: 'vs_main' },
                    fragment: {
                        module: compMod,
                        entryPoint: 'fs_main',
                        targets: [{ format: presentationFormat }],
                    },
                    primitive: { topology: 'triangle-list' },
                }),
            ]);

            gpuLayers = parsedModel.layers.map((layerMeta) => ({
                meta: layerMeta,
                weightBuffer: uploadPackedWeights(
                    device,
                    weights,
                    layerMeta.weightOffset,
                    layerMeta.weightCount,
                    useF16
                ),
                biasBuffer: uploadPackedWeights(
                    device,
                    weights,
                    layerMeta.biasOffset,
                    layerMeta.biasCount,
                    useF16
                ),
                uniformBuffer: device.createBuffer({
                    size: 32,
                    usage: GPUBufferUsage.UNIFORM | GPUBufferUsage.COPY_DST,
                }),
                bindGroup: null,
            }));
        },

        async render(frame) {
            if (!device || !canvasContext || !outputCanvas || !parsedModel) {
                throw new Error('ArtCNN engine is not initialized.');
            }

            const srcW = Math.max(1, Number(frame.displayWidth || frame.codedWidth) || 0);
            const srcH = Math.max(1, Number(frame.displayHeight || frame.codedHeight) || 0);
            ensureTextures(srcW, srcH);

            device.queue.copyExternalImageToTexture(
                { source: frame, flipY: false },
                { texture: inputTex, premultipliedAlpha: false },
                { width: srcW, height: srcH }
            );

            const wgX = Math.ceil(srcW / 8);
            const wgY = Math.ceil(srcH / 8);
            const encoder = device.createCommandEncoder();

            const cpass = encoder.beginComputePass();
            for (let i = 0; i < gpuLayers.length; i++) {
                const layer = gpuLayers[i];
                cpass.setPipeline(i === 0 ? convInPipeline : convHiddenPipeline);
                cpass.setBindGroup(0, layer.bindGroup);
                cpass.dispatchWorkgroups(wgX, wgY, Math.ceil(layer.meta.outGroups / 4));
            }
            cpass.end();

            const swapView = canvasContext.getCurrentTexture().createView();
            const rpass = encoder.beginRenderPass({
                colorAttachments: [
                    {
                        view: swapView,
                        loadOp: 'clear',
                        storeOp: 'store',
                        clearValue: { r: 0, g: 0, b: 0, a: 1 },
                    },
                ],
            });
            rpass.setPipeline(compositePipeline);
            rpass.setBindGroup(0, compositeBindGroup);
            rpass.draw(3);
            rpass.end();

            device.queue.submit([encoder.finish()]);
            return { width: srcW * 2, height: srcH * 2 };
        },

        updateParams() {
            // ArtCNN 为固定 2x 神经超分模型，暂无热更新参数
        },

        dispose() {
            releaseTextures();
            for (const layer of gpuLayers) {
                layer.weightBuffer.destroy();
                layer.biasBuffer.destroy();
                layer.uniformBuffer.destroy();
            }
            gpuLayers = [];
            parsedModel = null;
            convInPipeline = null;
            convHiddenPipeline = null;
            compositePipeline = null;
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

export { createArtCNNEngine as createEngine };