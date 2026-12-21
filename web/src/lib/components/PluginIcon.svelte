<script lang="ts">
    import { pluginsStore } from "../stores/plugins.svelte";

    let {
        icon,
        name,
        size = 42,
    }: {
        icon?: string;
        name: string;
        size?: number;
    } = $props();

    let imgFailed = $state(false);

    const trimmed = $derived((icon || "").trim());

    const iconMode = $derived.by(() => {
        if (!trimmed || imgFailed)
            return { kind: "initials" as const, value: "" };
        if (trimmed.startsWith("<svg")) {
            const svg = trimmed.includes("xmlns=")
                ? trimmed
                : trimmed.replace(
                      "<svg",
                      '<svg xmlns="http://www.w3.org/2000/svg"',
                  );
            return {
                kind: "img" as const,
                value: `data:image/svg+xml;charset=utf-8,${encodeURIComponent(svg)}`,
            };
        }
        if (
            /^(https?:|data:|\/|\.\.?\/)/i.test(trimmed) ||
            /\.(png|jpe?g|webp|svg|gif|ico)(\?.*)?$/i.test(trimmed)
        ) {
            return {
                kind: "img" as const,
                value: pluginsStore.resolveAssetUrl(trimmed),
            };
        }
        if (/^[a-z][a-z0-9_]*$/.test(trimmed)) {
            return { kind: "symbol" as const, value: trimmed };
        }
        return { kind: "text" as const, value: trimmed.slice(0, 2) };
    });

    const initials = $derived(
        (name || "P")
            .replace(/[^a-zA-Z0-9\u4e00-\u9fa5]/g, "")
            .slice(0, 2)
            .toUpperCase() || "PL",
    );
</script>

<div class="plugin-icon" style:width={`${size}px`} style:height={`${size}px`}>
    {#if iconMode.kind === "img"}
        <img src={iconMode.value} alt="" onerror={() => (imgFailed = true)} />
    {:else if iconMode.kind === "symbol"}
        <span class="icon">{iconMode.value}</span>
    {:else if iconMode.kind === "text"}
        <span class="initials">{iconMode.value}</span>
    {:else}
        <span class="initials">{initials}</span>
    {/if}
</div>

<style>
    .plugin-icon {
        border-radius: 10px;
        background: var(--accent-soft);
        color: var(--accent);
        display: flex;
        align-items: center;
        justify-content: center;
        overflow: hidden;
        flex-shrink: 0;
        border: 1px solid var(--border);

        img {
            width: 100%;
            height: 100%;
            object-fit: cover;
        }

        .icon {
            font-size: 22px;
        }
    }

    .initials {
        font-size: 13px;
        font-weight: 700;
        letter-spacing: 0.04em;
    }
</style>
