export async function createCheckedShaderModule(device, label, code) {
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