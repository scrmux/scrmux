#!/usr/bin/env python3
"""
将 Artoriuz/ArtCNN 官方 Luma ONNX 模型（C4F16 / C4F16_DS / C4F32 / C4F32_DS 等）
转换为 scrmux artcnn-engine.js 专用的紧凑 FP16 .bin 格式 ("ACNN" v1)。

依赖: pip install onnx numpy
用法:
  python scripts/convert_artcnn_onnx.py ArtCNN_C4F16.onnx static/websr/artcnn/c4f16.bin
"""

import hashlib
import struct
import sys
from pathlib import Path

import numpy as np
import onnx
from onnx import numpy_helper

ACNN_MAGIC = b"ACNN"
HEADER_BYTES = 24
LAYER_DESC_BYTES = 16


def align8(n: int) -> int:
    return (n + 7) & ~7


def pack_layer_weights(w: np.ndarray, is_first: bool) -> np.ndarray:
    """
    输入 ONNX Conv 权重形状: (out_c, in_c, 3, 3)
    输出重排后的 FP16 一维数组:
      - Layer 0 (in_c == 1):  [outGroups, 3, 3, 4]
      - Hidden/Exit:          [outGroups, inGroups, 3, 3, 4(oc), 4(ic)]
    """
    out_c, in_c, kh, kw = w.shape
    assert kh == 3 and kw == 3, f"Expected 3x3 kernel, got {kh}x{kw}"
    assert out_c % 4 == 0, f"out_c ({out_c}) must be a multiple of 4"

    if is_first:
        assert in_c == 1, f"Layer 0 expected 1 input channel (Luma), got {in_c}"
        og = out_c // 4
        # (og, 4, 1, 3, 3) -> (og, 3, 3, 4)
        packed = w.reshape(og, 4, 3, 3).transpose(0, 2, 3, 1)
    else:
        assert in_c % 4 == 0, f"Hidden layer in_c ({in_c}) must be a multiple of 4"
        og = out_c // 4
        ig = in_c // 4
        # (og, 4, ig, 4, 3, 3) -> (og, ig, 3, 3, 4(oc), 4(ic))
        packed = w.reshape(og, 4, ig, 4, 3, 3).transpose(0, 2, 4, 5, 1, 3)

    return np.ascontiguousarray(packed, dtype=np.float16).ravel()


def convert(onnx_path: Path, out_path: Path) -> None:
    model = onnx.load(str(onnx_path))
    graph = model.graph
    inits = {init.name: numpy_helper.to_array(init).astype(np.float32) for init in graph.initializer}

    conv_layers = []
    tensor_to_conv = {}
    skip_from = -1
    skip_to = -1
    seen_depth_to_space = False

    for node in graph.node:
        op = node.op_type

        if op == "Conv":
            w = inits[node.input[1]]
            b = inits[node.input[2]] if len(node.input) >= 3 and node.input[2] in inits else np.zeros(w.shape[0], dtype=np.float32)
            idx = len(conv_layers)
            conv_layers.append({
                "w": w,
                "b": b.reshape(-1),
                "activation": 0,
            })
            tensor_to_conv[node.output[0]] = idx

        elif op == "Relu":
            src_idx = tensor_to_conv.get(node.input[0])
            if src_idx is not None and not seen_depth_to_space:
                conv_layers[src_idx]["activation"] = 1
                tensor_to_conv[node.output[0]] = src_idx

        elif op == "Add":
            a_name, b_name = node.input[0], node.input[1]
            # 兼容独立常量 bias Add
            if b_name in inits and a_name in tensor_to_conv:
                conv_layers[tensor_to_conv[a_name]]["b"] = conv_layers[tensor_to_conv[a_name]]["b"] + inits[b_name].reshape(-1)
                tensor_to_conv[node.output[0]] = tensor_to_conv[a_name]
            elif a_name in inits and b_name in tensor_to_conv:
                conv_layers[tensor_to_conv[b_name]]["b"] = conv_layers[tensor_to_conv[b_name]]["b"] + inits[a_name].reshape(-1)
                tensor_to_conv[node.output[0]] = tensor_to_conv[b_name]
            else:
                ia = tensor_to_conv.get(a_name)
                ib = tensor_to_conv.get(b_name)
                if ia is not None and ib is not None and ia != ib:
                    skip_from = min(ia, ib)
                    skip_to = max(ia, ib)
                    tensor_to_conv[node.output[0]] = skip_to

        elif op == "DepthToSpace":
            seen_depth_to_space = True
            if node.input[0] in tensor_to_conv:
                tensor_to_conv[node.output[0]] = tensor_to_conv[node.input[0]]

        elif op in ("Identity", "Cast", "Clip", "Transpose"):
            if node.input and node.input[0] in tensor_to_conv:
                tensor_to_conv[node.output[0]] = tensor_to_conv[node.input[0]]

    if len(conv_layers) < 2:
        raise RuntimeError(f"Expected >= 2 Conv layers, found {len(conv_layers)}")

    num_layers = len(conv_layers)
    in_ch_first = int(conv_layers[0]["w"].shape[1])
    out_ch_last = int(conv_layers[-1]["w"].shape[0])
    if in_ch_first != 1 or out_ch_last != 4:
        raise RuntimeError(
            f"Only 2x Luma models (in=1, out=4) are supported; got in={in_ch_first}, out={out_ch_last}"
        )

    payload_start = align8(HEADER_BYTES + num_layers * LAYER_DESC_BYTES)
    payload_chunks = bytearray()
    layer_descs = []

    for i, layer in enumerate(conv_layers):
        w_packed = pack_layer_weights(layer["w"], is_first=(i == 0)).tobytes()
        b_packed = np.ascontiguousarray(layer["b"], dtype=np.float16).tobytes()

        # 8 字节对齐
        pad = align8(len(payload_chunks)) - len(payload_chunks)
        if pad:
            payload_chunks.extend(b"\x00" * pad)
        w_offset = payload_start + len(payload_chunks)
        payload_chunks.extend(w_packed)

        pad = align8(len(payload_chunks)) - len(payload_chunks)
        if pad:
            payload_chunks.extend(b"\x00" * pad)
        b_offset = payload_start + len(payload_chunks)
        payload_chunks.extend(b_packed)

        out_c, in_c, kh, _ = layer["w"].shape
        layer_descs.append(
            struct.pack("<HHHHII", in_c, out_c, kh, layer["activation"], w_offset, b_offset)
        )

    flags = 0x01 | (0x02 if skip_from >= 0 else 0)
    header = struct.pack(
        "<4sHHHHHHhhI",
        ACNN_MAGIC,
        1,              # version
        flags,
        num_layers,
        2,              # scale
        in_ch_first,
        out_ch_last,
        skip_from,
        skip_to,
        0,              # reserved
    )

    out_bytes = bytearray()
    out_bytes.extend(header)
    for desc in layer_descs:
        out_bytes.extend(desc)
    if len(out_bytes) < payload_start:
        out_bytes.extend(b"\x00" * (payload_start - len(out_bytes)))
    out_bytes.extend(payload_chunks)

    out_path.parent.mkdir(parents=True, exist_ok=True)
    out_path.write_bytes(out_bytes)

    digest = hashlib.sha256(out_bytes).hexdigest()
    print(f"Converted: {onnx_path.name} -> {out_path}")
    print(f"  Layers: {num_layers}, Skip: {skip_from} -> {skip_to}, Size: {len(out_bytes)} bytes")
    print(f"  SHA-256: {digest}")
    for i, layer in enumerate(conv_layers):
        oc, ic, kh, kw = layer["w"].shape
        act = "ReLU" if layer["activation"] == 1 else "Linear"
        skip_tag = " +Skip" if i == skip_to else ""
        print(f"    [{i}] Conv {ic}->{oc} {kh}x{kw} ({act}{skip_tag})")


if __name__ == "__main__":
    if len(sys.argv) != 3:
        print(f"Usage: {sys.argv[0]} <input.onnx> <output.bin>")
        sys.exit(1)
    convert(Path(sys.argv[1]), Path(sys.argv[2]))