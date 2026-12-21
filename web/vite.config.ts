import fs from 'node:fs';
import path from 'node:path';
import { defineConfig, loadEnv } from 'vite';
import { svelte } from '@sveltejs/vite-plugin-svelte';

function resolveBackendFromConfig(): string | undefined {
    for (const rel of ['../data/config.yml', '../config.yml']) {
        const file = path.resolve(import.meta.dirname, rel);
        if (!fs.existsSync(file)) continue;

        const text = fs.readFileSync(file, 'utf-8');
        const listenMatch = text.match(/^\s*listen:\s*["']?([^"'\s#]+)["']?/m);
        if (!listenMatch) continue;

        const raw = listenMatch[1]; // 如 ":8081"、"0.0.0.0:8081"、"127.0.0.1:8081"
        const portMatch = raw.match(/:(\d+)$/);
        if (!portMatch) continue;

        const tlsEnabled = /^\s*tls:\s*true\b/m.test(text);
        const protocol = tlsEnabled ? 'https' : 'http';
        return `${protocol}://127.0.0.1:${portMatch[1]}`;
    }
    return undefined;
}

export default defineConfig(({ mode }) => {
    const env = loadEnv(mode, process.cwd(), '');
    const backendTarget =
        env.SCRMUX_BACKEND || resolveBackendFromConfig() || 'http://127.0.0.1:8080';

    console.log(`[vite] Proxy backend -> ${backendTarget}`);

    return {
        base: '/',
        plugins: [svelte()],
        build: {
            outDir: '../public/console',
            emptyOutDir: true,
        },
        server: {
            port: 5173,
            proxy: {
                '^/(api|screen|shared|static|version|is-demo|ping|mcp|site\\.webmanifest|favicon\\.ico)': {
                    target: backendTarget,
                    ws: true,
                    changeOrigin: false,
                    secure: false,
                },
            },
        },
    };
});