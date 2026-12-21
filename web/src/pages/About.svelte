<script lang="ts">
    import { i18n } from "../lib/stores/i18n.svelte";
    import { toast } from "../lib/stores/toast.svelte";
    import { app } from "../lib/stores/app.svelte";

    const GITHUB_REPO_URL = "https://github.com/scrmux/scrmux";
    const PLUGIN_REPO_URL = "https://github.com/scrmux/scrmux-plugins";
    const RELEASES_URL = `${GITHUB_REPO_URL}/releases`;
    const ISSUES_URL = `${GITHUB_REPO_URL}/issues`;
    const LICENSE_URL = `${GITHUB_REPO_URL}/blob/main/LICENSE`;
    const DISCORD_INVITE_URL = "https://discord.com/invite/PCxdGzk3V";

    // 直接复用原 Sidebar.svelte 里构建信息的读取来源（如 app  store 或既有 fetch）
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

            <button
                type="button"
                class="btn-secondary"
                onclick={handleCopyBuildInfo}
            >
                <span class="icon">content_copy</span>
                <span>{i18n.t("about.copy_info_btn")}</span>
            </button>
        </div>

        <div class="divider"></div>

        <div class="section-label">{i18n.t("about.build_title")}</div>
        {#if hasBuildInfo}
            <div class="kv-grid">
                <div class="kv">
                    <span class="k">{i18n.t("about.version")}</span>
                    <span class="v mono">{buildInfo.version || "-"}</span>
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
    .license-pill {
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

    .license-pill {
        background: var(--success-soft);
        color: var(--success);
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

    .btn-secondary {
        height: 36px;
        padding: 0 14px;
        border-radius: 9px;
        font-size: 13px;
        font-weight: 500;
        display: inline-flex;
        align-items: center;
        gap: 6px;
        background: var(--bg-canvas);
        border: 1px solid var(--border-strong);
        color: var(--text-primary);
        text-decoration: none;
        cursor: pointer;

        .icon {
            font-size: 16px;
        }

        &:hover {
            border-color: var(--accent);
        }
    }
</style>
