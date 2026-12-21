<script lang="ts">
    import { slide } from "svelte/transition";
    import { cubicOut } from "svelte/easing";
    import { i18n } from "../lib/stores/i18n.svelte";
    import { toast } from "../lib/stores/toast.svelte";
    import { app } from "../lib/stores/app.svelte";

    const GITHUB_REPO_URL = "https://github.com/scrmux/scrmux";
    const PLUGIN_REPO_URL = "https://github.com/scrmux/scrmux-plugins";
    const RELEASES_URL = `${GITHUB_REPO_URL}/releases`;
    const ISSUES_URL = `${GITHUB_REPO_URL}/issues`;
    const LICENSE_URL = `${GITHUB_REPO_URL}/blob/main/LICENSE`;
    const DISCORD_INVITE_URL = "https://discord.com/invite/PCxdGzk3V";

    const KEY_CACHE = "scrmux_release_latest_cache";
    const DEFAULT_CACHE_TTL = 30 * 60 * 1000;
    const IS_RELEASE_VERSION = /^v?\d+\.\d+\.\d+$/i;

    const reducedMotion =
        typeof window !== "undefined" &&
        window.matchMedia("(prefers-reduced-motion: reduce)").matches;

    interface ReleaseInfo {
        tag_name: string;
        name: string;
        body: string;
        html_url: string;
        published_at: string;
    }

    type UpdateStatus = "idle" | "available" | "up-to-date" | "latest-info";

    type InlineToken =
        | { type: "text" | "code" | "bold"; text: string }
        | { type: "link"; text: string; href: string };

    type ReleaseBlock =
        | { type: "heading"; level: 3 | 4; tokens: InlineToken[] }
        | { type: "paragraph"; tokens: InlineToken[] }
        | { type: "list"; items: InlineToken[][] };

    // 更新检查状态
    let checkingUpdate = $state(false);
    let updateStatus = $state<UpdateStatus>("idle");
    let latestRelease = $state<ReleaseInfo | null>(null);
    let notesOpen = $state(false);
    let autoChecked = false;

    // 直接复用 app.bootstrap 构建信息
    const buildInfo = $derived({
        version: app.bootstrap.version,
        commit: app.bootstrap.commit,
        buildTime: app.bootstrap.build_time,
    });

    const hasBuildInfo = $derived(
        Boolean(buildInfo.version || buildInfo.commit || buildInfo.buildTime),
    );
    const isDevBuild = $derived(
        Boolean(
            buildInfo.version &&
                (buildInfo.version === "dev" ||
                    buildInfo.version.includes("dirty")),
        ),
    );
    const cleanCommit = $derived(
        (buildInfo.commit || "").replace(/-dirty$/, "").trim(),
    );
    const isLinkableCommit = $derived(
        Boolean(
            cleanCommit && cleanCommit !== "none" && cleanCommit !== "unknown",
        ),
    );
    const shortCommit = $derived(
        isLinkableCommit ? cleanCommit.slice(0, 7) : "-",
    );
    const commitUrl = $derived(
        isLinkableCommit
            ? `${GITHUB_REPO_URL}/commit/${encodeURIComponent(cleanCommit)}`
            : "",
    );

    const latestVersionLabel = $derived(
        latestRelease?.tag_name || latestRelease?.name || "",
    );
    const latestReleaseUrl = $derived(
        latestRelease?.html_url || RELEASES_URL,
    );
    const latestPublishedDate = $derived(
        formatReleaseDate(latestRelease?.published_at || ""),
    );
    const releaseBlocks = $derived(
        parseReleaseBody(latestRelease?.body || ""),
    );

    interface LinkCard {
        icon: string;
        title: string;
        desc: string;
        href: string;
        label: string;
    }

    const communityLinks = $derived<LinkCard[]>(
        [
            {
                icon: "code",
                title: i18n.t("about.link_github_title"),
                desc: i18n.t("about.link_github_desc"),
                href: GITHUB_REPO_URL,
                label: "scrmux/scrmux",
            },
            {
                icon: "extension",
                title: i18n.t("about.link_plugins_title"),
                desc: i18n.t("about.link_plugins_desc"),
                href: PLUGIN_REPO_URL,
                label: "scrmux/scrmux-plugins",
            },
            {
                icon: "forum",
                title: i18n.t("about.link_discord_title"),
                desc: i18n.t("about.link_discord_desc"),
                href: DISCORD_INVITE_URL.trim(),
                label: "Discord",
            },
            {
                icon: "new_releases",
                title: i18n.t("about.link_releases_title"),
                desc: i18n.t("about.link_releases_desc"),
                href: RELEASES_URL,
                label: "Releases",
            },
            {
                icon: "bug_report",
                title: i18n.t("about.link_issues_title"),
                desc: i18n.t("about.link_issues_desc"),
                href: ISSUES_URL,
                label: "Issues",
            },
        ].filter((item) => Boolean(item.href)),
    );

    const techStack = [
        "Go",
        "Gin",
        "Pion WebRTC",
        "Svelte 5",
        "Vite",
        "MCP",
        "Scrcpy",
        "WebSR",
        "PaddleOCR",
    ];

    function parseRepo(repoUrl: string): { owner: string; repo: string } | null {
        const match = String(repoUrl || "").match(
            /github\.com\/([^/]+)\/([^/#?]+)/i,
        );
        if (!match) return null;
        return { owner: match[1], repo: match[2].replace(/\.git$/i, "") };
    }

    function parseCoreVersion(v: string) {
        const match = String(v || "")
            .trim()
            .match(/^v?(\d+)\.(\d+)\.(\d+)/i);
        if (!match) return null;
        return {
            major: Number(match[1]),
            minor: Number(match[2]),
            patch: Number(match[3]),
        };
    }

    function compareSemver(a: string, b: string): -1 | 0 | 1 | null {
        const pa = parseCoreVersion(a);
        const pb = parseCoreVersion(b);
        if (!pa || !pb) return null;
        for (const key of ["major", "minor", "patch"] as const) {
            if (pa[key] !== pb[key]) return pa[key] > pb[key] ? 1 : -1;
        }
        return 0;
    }

    function pickReleaseFields(
        data: Record<string, unknown> | null,
    ): ReleaseInfo | null {
        if (!data || typeof data.tag_name !== "string" || !data.tag_name) {
            return null;
        }
        return {
            tag_name: data.tag_name,
            name:
                typeof data.name === "string" && data.name
                    ? data.name
                    : data.tag_name,
            body: typeof data.body === "string" ? data.body : "",
            html_url: typeof data.html_url === "string" ? data.html_url : "",
            published_at:
                typeof data.published_at === "string" ? data.published_at : "",
        };
    }

    function formatReleaseDate(iso: string): string {
        if (!iso) return "";
        const d = new Date(iso);
        if (Number.isNaN(d.getTime())) return "";
        return d.toISOString().slice(0, 10);
    }

    const INLINE_PATTERN =
        /`([^`]+)`|\*\*([^*]+)\*\*|\[([^\]]+)\]\((https?:\/\/[^\s)]+)\)|(https?:\/\/[^\s<>)]+)/g;

    function parseInlineTokens(line: string): InlineToken[] {
        const tokens: InlineToken[] = [];
        const re = new RegExp(INLINE_PATTERN.source, "g");
        let lastIndex = 0;

        for (const match of line.matchAll(re)) {
            const index = match.index ?? 0;
            if (index > lastIndex) {
                tokens.push({
                    type: "text",
                    text: line.slice(lastIndex, index),
                });
            }

            if (match[1] !== undefined) {
                tokens.push({ type: "code", text: match[1] });
            } else if (match[2] !== undefined) {
                tokens.push({ type: "bold", text: match[2] });
            } else if (match[3] !== undefined && match[4] !== undefined) {
                tokens.push({
                    type: "link",
                    text: match[3],
                    href: match[4],
                });
            } else if (match[5] !== undefined) {
                const rawUrl = match[5];
                const trimmedUrl = rawUrl.replace(/[.,;:!?]+$/, "");
                const trailing = rawUrl.slice(trimmedUrl.length);
                tokens.push({
                    type: "link",
                    text: trimmedUrl,
                    href: trimmedUrl,
                });
                if (trailing) {
                    tokens.push({ type: "text", text: trailing });
                }
            }

            lastIndex = index + match[0].length;
        }

        if (lastIndex < line.length) {
            tokens.push({ type: "text", text: line.slice(lastIndex) });
        }
        return tokens;
    }

    function parseReleaseBody(body: string): ReleaseBlock[] {
        const text = String(body || "").trim();
        if (!text) return [];

        const lines = text.replace(/\r\n/g, "\n").split("\n");
        const blocks: ReleaseBlock[] = [];
        let currentList: InlineToken[][] | null = null;

        const flushList = () => {
            if (currentList && currentList.length > 0) {
                blocks.push({ type: "list", items: currentList });
            }
            currentList = null;
        };

        for (const rawLine of lines) {
            const line = rawLine.trim();
            if (!line) {
                flushList();
                continue;
            }

            const headingMatch = line.match(/^(#{1,4})\s+(.+)$/);
            if (headingMatch) {
                flushList();
                const level: 3 | 4 = headingMatch[1].length <= 2 ? 3 : 4;
                blocks.push({
                    type: "heading",
                    level,
                    tokens: parseInlineTokens(headingMatch[2]),
                });
                continue;
            }

            const listMatch = line.match(/^[-*+]\s+(.+)$/);
            if (listMatch) {
                if (!currentList) currentList = [];
                currentList.push(parseInlineTokens(listMatch[1]));
                continue;
            }

            flushList();
            blocks.push({
                type: "paragraph",
                tokens: parseInlineTokens(line),
            });
        }

        flushList();
        return blocks;
    }

    async function fetchLatestRelease(
        bypassCache: boolean,
    ): Promise<
        | { status: "ok"; data: ReleaseInfo }
        | { status: "rate_limited" | "error"; data: null }
    > {
        const repoInfo = parseRepo(GITHUB_REPO_URL);
        if (!repoInfo) return { status: "error", data: null };

        if (!bypassCache) {
            try {
                const raw = localStorage.getItem(KEY_CACHE);
                if (raw) {
                    const cached = JSON.parse(raw) as {
                        fetchedAt?: number;
                        data?: ReleaseInfo;
                    };
                    if (
                        cached?.data?.tag_name &&
                        typeof cached.fetchedAt === "number"
                    ) {
                        const age = Date.now() - cached.fetchedAt;
                        if (age >= 0 && age < DEFAULT_CACHE_TTL) {
                            return { status: "ok", data: cached.data };
                        }
                    }
                }
            } catch {
                // 忽略损坏缓存或受限存储
            }
        }

        const res = await fetch(
            `https://api.github.com/repos/${repoInfo.owner}/${repoInfo.repo}/releases/latest`,
            { headers: { Accept: "application/vnd.github+json" } },
        );
        if (res.status === 403 || res.status === 429) {
            return { status: "rate_limited", data: null };
        }
        if (!res.ok) {
            return { status: "error", data: null };
        }

        const release = pickReleaseFields(
            (await res.json()) as Record<string, unknown>,
        );
        if (!release) {
            return { status: "error", data: null };
        }

        try {
            localStorage.setItem(
                KEY_CACHE,
                JSON.stringify({ fetchedAt: Date.now(), data: release }),
            );
        } catch {
            // 忽略存储空间不足
        }
        return { status: "ok", data: release };
    }

    async function checkForUpdates(manual: boolean) {
        if (checkingUpdate) return;
        const currentVer = (buildInfo.version || "").trim();
        if (!manual && (!currentVer || !IS_RELEASE_VERSION.test(currentVer))) {
            return;
        }

        checkingUpdate = true;
        try {
            const result = await fetchLatestRelease(manual);
            if (result.status !== "ok") {
                if (manual) {
                    toast.show(
                        result.status === "rate_limited"
                            ? i18n.t("about.update_rate_limited")
                            : i18n.t("about.update_check_failed"),
                        "error",
                    );
                }
                return;
            }

            if (latestRelease?.tag_name !== result.data.tag_name) {
                notesOpen = false;
            }
            latestRelease = result.data;

            const cmp = compareSemver(result.data.tag_name, currentVer);
            if (cmp !== null && cmp > 0) {
                updateStatus = "available";
            } else if (cmp !== null) {
                updateStatus = "up-to-date";
                if (manual) {
                    toast.show(i18n.t("about.up_to_date"), "success");
                }
            } else {
                updateStatus = "latest-info";
            }
        } catch {
            if (manual) {
                toast.show(i18n.t("about.update_check_failed"), "error");
            }
        } finally {
            checkingUpdate = false;
        }
    }

    // 进入 About 页后对正式版本自动检查一次（使用 30 分钟缓存）
    $effect(() => {
        const currentVer = (buildInfo.version || "").trim();
        if (
            autoChecked ||
            !currentVer ||
            !IS_RELEASE_VERSION.test(currentVer)
        ) {
            return;
        }
        autoChecked = true;
        void checkForUpdates(false);
    });

    async function handleCopyBuildInfo() {
        const text = [
            `Scrmux ${buildInfo.version || "dev"}`,
            `Commit: ${buildInfo.commit || "unknown"}`,
            `Built at: ${buildInfo.buildTime || "unknown"}`,
            `User-Agent: ${navigator.userAgent}`,
        ].join("\n");

        try {
            await navigator.clipboard.writeText(text);
            toast.show(i18n.t("about.copied"), "success");
        } catch {
            toast.show(i18n.t("about.copy_failed"), "error");
        }
    }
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

<section class="page">
    <header class="page-header">
        <h1>{i18n.t("about.title")}</h1>
        <p class="subtitle">{i18n.t("about.subtitle")}</p>
    </header>

    <!-- 1. 品牌与构建信息 -->
    <div class="card">
        <div class="hero-row">
            <div class="hero-left">
                <div class="brand-mark">
                    <img
                        src="/static/favicon/logo.svg"
                        alt="Scrmux"
                        draggable="false"
                    />
                </div>
                <div>
                    <div class="title-line">
                        <h2>Scrmux</h2>
                        {#if buildInfo.version}
                            <span class="ver-pill mono">
                                {buildInfo.version}
                            </span>
                        {/if}
                        {#if isDevBuild}
                            <span class="dev-pill">
                                {i18n.t("about.dev_build_badge")}
                            </span>
                        {/if}
                    </div>
                    <p class="row-desc">{i18n.t("about.project_desc")}</p>
                </div>
            </div>

            <div class="hero-actions">
                <button
                    type="button"
                    class="btn-secondary"
                    disabled={checkingUpdate}
                    onclick={() => checkForUpdates(true)}
                >
                    <span class={["icon", { spin: checkingUpdate }]}>
                        sync
                    </span>
                    <span>
                        {checkingUpdate
                            ? i18n.t("about.checking_update")
                            : i18n.t("about.check_update_btn")}
                    </span>
                </button>

                <button
                    type="button"
                    class="btn-secondary"
                    onclick={handleCopyBuildInfo}
                >
                    <span class="icon">content_copy</span>
                    <span>{i18n.t("about.copy_info_btn")}</span>
                </button>
            </div>
        </div>

        {#if (updateStatus === "available" || updateStatus === "latest-info") && latestRelease}
            <div
                class={[
                    "update-banner",
                    { info: updateStatus === "latest-info" },
                ]}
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
                                {updateStatus === "available"
                                    ? i18n.t("about.update_available_badge")
                                    : i18n.t("about.latest_release_label")}
                            </span>
                            <span class="update-title">
                                {updateStatus === "available"
                                    ? i18n.t("about.update_available_title")
                                    : i18n.t("about.latest_release_label")}
                            </span>
                            <span class="ver-pill mono">
                                {latestVersionLabel}
                            </span>
                        </div>
                        <p class="update-sub mono">
                            {#if updateStatus === "available" && buildInfo.version}
                                {buildInfo.version} → {latestVersionLabel}
                            {/if}
                            {#if updateStatus === "available" && buildInfo.version && latestPublishedDate}
                                {" · "}
                            {/if}
                            {#if latestPublishedDate}
                                {i18n.t("about.published_label")}: {latestPublishedDate}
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
                            <span
                                class={[
                                    "icon",
                                    "chevron",
                                    { rotated: notesOpen },
                                ]}
                            >
                                expand_more
                            </span>
                        </button>

                        <a
                            class="btn-primary"
                            href={latestReleaseUrl}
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
                        {#if releaseBlocks.length === 0}
                            <p class="notes-empty">
                                {i18n.t("about.release_notes_empty")}
                            </p>
                        {:else}
                            {#each releaseBlocks as block, bi (bi)}
                                {#if block.type === "heading"}
                                    {#if block.level === 3}
                                        <h3>
                                            {@render renderInline(block.tokens)}
                                        </h3>
                                    {:else}
                                        <h4>
                                            {@render renderInline(block.tokens)}
                                        </h4>
                                    {/if}
                                {:else if block.type === "list"}
                                    <ul>
                                        {#each block.items as item, ii (ii)}
                                            <li>
                                                {@render renderInline(item)}
                                            </li>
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
        {/if}

        <div class="divider"></div>

        <div class="section-label">{i18n.t("about.build_title")}</div>
        {#if hasBuildInfo}
            <div class="kv-grid">
                <div class="kv">
                    <span class="k">{i18n.t("about.version")}</span>
                    <span class="v mono v-inline">
                        {#if updateStatus === "up-to-date"}
                            <span class="ok-pill">
                                {i18n.t("about.up_to_date")}
                            </span>
                        {/if}
                        <span>{buildInfo.version || "-"}</span>
                    </span>
                </div>
                <div class="kv">
                    <span class="k">{i18n.t("about.commit")}</span>
                    <span class="v mono">
                        {#if commitUrl}
                            <a
                                class="inline-link"
                                href={commitUrl}
                                target="_blank"
                                rel="noopener noreferrer"
                                title={i18n.t("about.commit_link_title")}
                            >
                                <span>{shortCommit}</span>
                                <span class="icon tiny">open_in_new</span>
                            </a>
                        {:else}
                            {shortCommit}
                        {/if}
                    </span>
                </div>
                <div class="kv">
                    <span class="k">{i18n.t("about.build_time")}</span>
                    <span class="v mono">{buildInfo.buildTime || "-"}</span>
                </div>
            </div>
        {:else}
            <p class="muted">{i18n.t("about.no_build_info")}</p>
        {/if}
    </div>

    <!-- 2. 社区与仓库 -->
    <div class="card">
        <h2>{i18n.t("about.links_title")}</h2>
        <div class="links-grid">
            {#each communityLinks as item (item.href)}
                <a
                    class="link-card"
                    href={item.href}
                    target="_blank"
                    rel="noopener noreferrer"
                >
                    <div class="link-icon">
                        <span class="icon">{item.icon}</span>
                    </div>
                    <div class="link-body">
                        <div class="link-head">
                            <span class="link-title">{item.title}</span>
                            <span class="icon ext">open_in_new</span>
                        </div>
                        <p class="link-desc">{item.desc}</p>
                        <span class="link-meta mono">{item.label}</span>
                    </div>
                </a>
            {/each}
        </div>
    </div>

    <!-- 3. 开源协议 -->
    <div class="card">
        <div class="row">
            <div>
                <div class="title-line">
                    <h2>{i18n.t("about.license_title")}</h2>
                    <span class="license-pill">AGPL-3.0</span>
                </div>
                <p class="row-desc">{i18n.t("about.license_name")}</p>
            </div>
            <a
                class="btn-secondary"
                href={LICENSE_URL}
                target="_blank"
                rel="noopener noreferrer"
            >
                <span class="icon">gavel</span>
                <span>{i18n.t("about.license_view_btn")}</span>
            </a>
        </div>
        <p class="muted">{i18n.t("about.license_desc")}</p>

        <div class="divider"></div>

        <div class="stack-row">
            <div>
                <div class="section-label">{i18n.t("about.stack_title")}</div>
                <p class="row-desc">{i18n.t("about.stack_desc")}</p>
            </div>
            <div class="chips">
                {#each techStack as name (name)}
                    <span class="chip">{name}</span>
                {/each}
            </div>
        </div>
    </div>
</section>

<style>
    .page {
        display: flex;
        flex-direction: column;
        gap: 20px;
        max-width: 820px;
    }

    .page-header h1 {
        margin: 0;
        font-size: 22px;
        font-weight: 600;
    }

    .subtitle {
        margin: 4px 0 0;
        font-size: 13px;
        color: var(--text-secondary);
    }

    .card {
        background: var(--bg-surface);
        border: 1px solid var(--border);
        border-radius: 14px;
        padding: 18px 20px;
        display: flex;
        flex-direction: column;
        gap: 14px;

        h2 {
            margin: 0;
            font-size: 15px;
            font-weight: 600;
        }
    }

    .divider {
        height: 1px;
        background: var(--border);
    }

    .hero-row,
    .row {
        display: flex;
        justify-content: space-between;
        align-items: center;
        gap: 16px;
        flex-wrap: wrap;
    }

    .hero-left {
        display: flex;
        align-items: center;
        gap: 14px;
        min-width: 0;
    }

    .hero-actions {
        display: flex;
        align-items: center;
        gap: 8px;
        flex-wrap: wrap;
    }

    .brand-mark {
        width: 46px;
        height: 46px;
        border-radius: 12px;
        background: var(--bg-canvas);
        border: 1px solid var(--border);
        padding: 7px;
        display: flex;
        align-items: center;
        justify-content: center;
        flex-shrink: 0;

        img {
            width: 100%;
            height: 100%;
            object-fit: contain;
            display: block;
        }
    }

    .title-line {
        display: flex;
        align-items: center;
        gap: 8px;
        flex-wrap: wrap;
    }

    .section-label {
        font-size: 12px;
        font-weight: 600;
        color: var(--text-secondary);
    }

    .row-desc {
        font-size: 12px;
        color: var(--text-secondary);
        margin: 3px 0 0;
        line-height: 1.5;
    }

    .muted {
        margin: 0;
        font-size: 13px;
        color: var(--text-secondary);
        line-height: 1.6;
    }

    .mono {
        font-family: ui-monospace, SFMono-Regular, monospace;
    }

    .ver-pill,
    .dev-pill,
    .license-pill,
    .ok-pill,
    .update-badge {
        font-size: 11px;
        font-weight: 500;
        padding: 2px 8px;
        border-radius: 999px;
        line-height: 1.4;
    }

    .ver-pill {
        background: var(--bg-canvas);
        border: 1px solid var(--border);
        color: var(--text-secondary);
    }

    .dev-pill {
        background: var(--warning-soft);
        color: var(--warning);
    }

    .license-pill,
    .ok-pill {
        background: var(--success-soft);
        color: var(--success);
    }

    .update-badge {
        background: var(--accent);
        color: var(--accent-fg);
        font-weight: 600;
    }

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

    .update-title {
        font-size: 13px;
        font-weight: 600;
        color: var(--text-primary);
    }

    .update-sub {
        margin: 0;
        font-size: 12px;
        color: var(--text-secondary);
    }

    .update-actions {
        display: flex;
        align-items: center;
        gap: 8px;
        flex-wrap: wrap;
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

    .kv-grid {
        display: flex;
        flex-direction: column;
        gap: 8px;
    }

    .kv {
        display: flex;
        justify-content: space-between;
        align-items: center;
        gap: 12px;
        padding: 9px 12px;
        border-radius: 9px;
        background: var(--bg-canvas);
        border: 1px solid var(--border);
        font-size: 13px;
    }

    .k {
        color: var(--text-secondary);
        flex-shrink: 0;
    }

    .v {
        color: var(--text-primary);
        text-align: right;
        word-break: break-all;
    }

    .v-inline {
        display: inline-flex;
        align-items: center;
        justify-content: flex-end;
        gap: 8px;
        flex-wrap: wrap;
    }

    .inline-link {
        display: inline-flex;
        align-items: center;
        gap: 4px;
        color: var(--accent);
        text-decoration: none;

        &:hover {
            text-decoration: underline;
        }

        .tiny {
            font-size: 14px;
        }
    }

    .links-grid {
        display: grid;
        grid-template-columns: repeat(auto-fill, minmax(240px, 1fr));
        gap: 12px;
    }

    .link-card {
        display: flex;
        align-items: flex-start;
        gap: 12px;
        padding: 12px 14px;
        border-radius: 11px;
        border: 1px solid var(--border);
        background: var(--bg-canvas);
        text-decoration: none;
        color: inherit;
        transition: border-color 0.15s;

        &:hover {
            border-color: var(--accent);
        }
    }

    .link-icon {
        width: 34px;
        height: 34px;
        border-radius: 9px;
        background: var(--accent-soft);
        color: var(--accent);
        display: flex;
        align-items: center;
        justify-content: center;
        flex-shrink: 0;

        .icon {
            font-size: 18px;
        }
    }

    .link-body {
        flex: 1;
        min-width: 0;
        display: flex;
        flex-direction: column;
        gap: 4px;
    }

    .link-head {
        display: flex;
        justify-content: space-between;
        align-items: center;
        gap: 8px;

        .ext {
            font-size: 14px;
            color: var(--text-muted);
            flex-shrink: 0;
        }
    }

    .link-title {
        font-size: 13px;
        font-weight: 600;
        color: var(--text-primary);
    }

    .link-desc {
        margin: 0;
        font-size: 12px;
        color: var(--text-secondary);
        line-height: 1.45;
    }

    .link-meta {
        font-size: 11px;
        color: var(--text-muted);
    }

    .stack-row {
        display: flex;
        flex-direction: column;
        gap: 10px;
    }

    .chips {
        display: flex;
        flex-wrap: wrap;
        gap: 8px;
    }

    .chip {
        font-size: 12px;
        padding: 4px 10px;
        border-radius: 999px;
        background: var(--bg-canvas);
        border: 1px solid var(--border);
        color: var(--text-secondary);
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

        &:disabled {
            opacity: 0.55;
            cursor: not-allowed;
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

        &:hover:not(:disabled) {
            border-color: var(--accent);
        }
    }

    .chevron {
        transition: transform 0.2s cubic-bezier(0.22, 1, 0.36, 1);

        &.rotated {
            transform: rotate(180deg);
        }
    }

    .spin {
        animation: spin 1s linear infinite;
    }

    @keyframes spin {
        to {
            transform: rotate(360deg);
        }
    }

    @media (prefers-reduced-motion: reduce) {
        .chevron {
            transition-duration: 0.01ms !important;
        }

        .spin {
            animation: none;
        }
    }
</style>