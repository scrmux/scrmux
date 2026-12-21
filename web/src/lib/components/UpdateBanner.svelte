<script lang="ts">
    import { slide } from "svelte/transition";
    import { cubicOut } from "svelte/easing";
    import { i18n } from "../stores/i18n.svelte";
    import {
        RELEASES_URL,
        formatReleaseDate,
        parseReleaseBody,
        type InlineToken,
        type ReleaseInfo,
    } from "../utils/release";

    let {
        status,
        release,
        currentVersion = "",
    }: {
        status: "available" | "latest-info";
        release: ReleaseInfo;
        currentVersion?: string;
    } = $props();

    const reducedMotion =
        typeof window !== "undefined" &&
        window.matchMedia("(prefers-reduced-motion: reduce)").matches;

    let notesOpen = $state(false);
    let lastTag = "";

    $effect(() => {
        const tag = release.tag_name;
        if (lastTag && lastTag !== tag) {
            notesOpen = false;
        }
        lastTag = tag;
    });

    const isAvailable = $derived(status === "available");
    const versionLabel = $derived(release.tag_name || release.name || "");
    const releaseUrl = $derived(release.html_url || RELEASES_URL);
    const publishedDate = $derived(formatReleaseDate(release.published_at));
    const blocks = $derived(parseReleaseBody(release.body));
</script>

{#snippet renderInline(tokens: InlineToken[])}
    {#each tokens as token, idx (idx)}
        {#if token.type === "code"}
            <code>{token.text}</code>
        {:else if token.type === "bold"}
            <strong>{token.text}</strong>
        {:else if token.type === "link"}
            <a href={token.href} target="_blank" rel="noopener noreferrer">
                {token.text}
            </a>
        {:else}
            {token.text}
        {/if}
    {/each}
{/snippet}

<div
    class={["update-banner", { info: !isAvailable }]}
    role="status"
    transition:slide={{
        duration: reducedMotion ? 0 : 200,
        easing: cubicOut,
    }}
>
    <div class="update-top">
        <div class="update-meta">
            <div class="title-line">
                <span class="update-badge">
                    {isAvailable
                        ? i18n.t("about.update_available_badge")
                        : i18n.t("about.latest_release_label")}
                </span>
                <span class="update-title">
                    {isAvailable
                        ? i18n.t("about.update_available_title")
                        : i18n.t("about.latest_release_label")}
                </span>
                <span class="ver-pill mono">{versionLabel}</span>
            </div>
            <p class="update-sub mono">
                {#if isAvailable && currentVersion}
                    {currentVersion} → {versionLabel}
                {/if}
                {#if isAvailable && currentVersion && publishedDate}
                    {" · "}
                {/if}
                {#if publishedDate}
                    {i18n.t("about.published_label")}: {publishedDate}
                {/if}
            </p>
        </div>

        <div class="update-actions">
            <button
                type="button"
                class="btn-secondary"
                onclick={() => (notesOpen = !notesOpen)}
            >
                <span>
                    {notesOpen
                        ? i18n.t("about.release_notes_hide")
                        : i18n.t("about.release_notes_show")}
                </span>
                <span class={["icon", "chevron", { rotated: notesOpen }]}>
                    expand_more
                </span>
            </button>

            <a
                class="btn-primary"
                href={releaseUrl}
                target="_blank"
                rel="noopener noreferrer"
            >
                <span>{i18n.t("about.view_release_btn")}</span>
                <span class="icon">open_in_new</span>
            </a>
        </div>
    </div>

    {#if notesOpen}
        <div
            class="release-notes"
            transition:slide={{
                duration: reducedMotion ? 0 : 180,
                easing: cubicOut,
            }}
        >
            {#if blocks.length === 0}
                <p class="notes-empty">
                    {i18n.t("about.release_notes_empty")}
                </p>
            {:else}
                {#each blocks as block, bi (bi)}
                    {#if block.type === "heading"}
                        {#if block.level === 3}
                            <h3>{@render renderInline(block.tokens)}</h3>
                        {:else}
                            <h4>{@render renderInline(block.tokens)}</h4>
                        {/if}
                    {:else if block.type === "list"}
                        <ul>
                            {#each block.items as item, ii (ii)}
                                <li>{@render renderInline(item)}</li>
                            {/each}
                        </ul>
                    {:else}
                        <p>{@render renderInline(block.tokens)}</p>
                    {/if}
                {/each}
            {/if}
        </div>
    {/if}
</div>

<style>
    .update-banner {
        display: flex;
        flex-direction: column;
        gap: 12px;
        padding: 13px 15px;
        border-radius: 11px;
        background: var(--accent-soft);
        border: 1px solid color-mix(in srgb, var(--accent) 30%, transparent);

        &.info {
            background: var(--bg-canvas);
            border-color: var(--border-strong);

            .update-badge {
                background: var(--bg-hover);
                color: var(--text-secondary);
            }
        }
    }

    .update-top {
        display: flex;
        justify-content: space-between;
        align-items: center;
        gap: 12px;
        flex-wrap: wrap;
    }

    .update-meta {
        min-width: 0;
        display: flex;
        flex-direction: column;
        gap: 4px;
    }

    .title-line {
        display: flex;
        align-items: center;
        gap: 8px;
        flex-wrap: wrap;
    }

    .update-badge {
        font-size: 11px;
        font-weight: 600;
        padding: 2px 8px;
        border-radius: 999px;
        line-height: 1.4;
        background: var(--accent);
        color: var(--accent-fg);
    }

    .update-title {
        font-size: 13px;
        font-weight: 600;
        color: var(--text-primary);
    }

    .ver-pill {
        font-size: 11px;
        font-weight: 500;
        padding: 2px 8px;
        border-radius: 999px;
        line-height: 1.4;
        background: var(--bg-canvas);
        border: 1px solid var(--border);
        color: var(--text-secondary);
    }

    .update-sub {
        margin: 0;
        font-size: 12px;
        color: var(--text-secondary);
    }

    .mono {
        font-family: ui-monospace, SFMono-Regular, monospace;
    }

    .update-actions {
        display: flex;
        align-items: center;
        gap: 8px;
        flex-wrap: wrap;
    }

    .btn-primary,
    .btn-secondary {
        height: 36px;
        padding: 0 14px;
        border-radius: 9px;
        font-size: 13px;
        font-weight: 500;
        display: inline-flex;
        align-items: center;
        gap: 6px;
        text-decoration: none;
        cursor: pointer;

        .icon {
            font-size: 16px;
        }
    }

    .btn-primary {
        background: var(--accent);
        color: var(--accent-fg);
    }

    .btn-secondary {
        background: var(--bg-canvas);
        border: 1px solid var(--border-strong);
        color: var(--text-primary);

        &:hover {
            border-color: var(--accent);
        }
    }

    .chevron {
        transition: transform 0.2s cubic-bezier(0.22, 1, 0.36, 1);

        &.rotated {
            transform: rotate(180deg);
        }
    }

    .release-notes {
        max-height: 260px;
        overflow-y: auto;
        padding: 12px 14px;
        border-radius: 9px;
        background: var(--bg-canvas);
        border: 1px solid var(--border);
        font-size: 13px;
        line-height: 1.6;
        color: var(--text-secondary);

        h3 {
            margin: 12px 0 6px;
            font-size: 14px;
            font-weight: 600;
            color: var(--text-primary);

            &:first-child {
                margin-top: 0;
            }
        }

        h4 {
            margin: 10px 0 4px;
            font-size: 13px;
            font-weight: 600;
            color: var(--text-primary);
        }

        p {
            margin: 6px 0;

            &:first-child {
                margin-top: 0;
            }

            &:last-child {
                margin-bottom: 0;
            }
        }

        ul {
            margin: 6px 0;
            padding-left: 18px;
        }

        li {
            margin: 3px 0;
        }

        code {
            font-family: ui-monospace, SFMono-Regular, monospace;
            font-size: 12px;
            padding: 1px 5px;
            border-radius: 5px;
            background: var(--bg-hover);
            color: var(--text-primary);
        }

        a {
            color: var(--accent);
            text-decoration: none;
            word-break: break-all;

            &:hover {
                text-decoration: underline;
            }
        }
    }

    .notes-empty {
        color: var(--text-muted);
        font-style: italic;
    }

    @media (prefers-reduced-motion: reduce) {
        .chevron {
            transition-duration: 0.01ms !important;
        }
    }
</style>