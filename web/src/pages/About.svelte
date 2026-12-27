<script lang="ts">
    import UpdateBanner from "../lib/components/UpdateBanner.svelte";
    import { i18n } from "../lib/stores/i18n.svelte";
    import { toast } from "../lib/stores/toast.svelte";
    import { app } from "../lib/stores/app.svelte";
    import {
        REPO_URL,
        RELEASES_URL,
        compareSemver,
        fetchLatestRelease,
        isReleaseVersion,
        type ReleaseInfo,
    } from "../lib/utils/release";
    import { buildIssueUrl } from "../lib/utils/feedback";
    import { onMount } from "svelte";

    const PLUGIN_REPO_URL = "https://github.com/scrmux/scrmux-plugins";

    const LICENSE_URL = `${REPO_URL}/blob/main/LICENSE`;
    const DISCORD_INVITE_URL = "https://discord.com/invite/PCxdGzk3V";

    type UpdateStatus = "idle" | "available" | "up-to-date" | "latest-info";
    type CheckStatus = "ok" | "warn" | "error" | "info";

    let checkingUpdate = $state(false);
    let updateStatus = $state<UpdateStatus>("idle");
    let latestRelease = $state<ReleaseInfo | null>(null);
    let autoChecked = false;

    const buildInfo = $derived({
        version: app.bootstrap.version,
        commit: app.bootstrap.commit,
        buildTime: app.bootstrap.build_time,
    });

    interface SystemCheckItem {
        id: string;
        name: string;
        status: CheckStatus;
        value: string;
        summary: string;
        hint?: string;
        fix_cmd?: string;
    }

    interface SystemCheckGroup {
        id: string;
        title: string;
        checks: SystemCheckItem[];
    }

    interface SystemInfoResp {
        disabled?: boolean;
        os: string;
        arch: string;
        kernel?: string;
        is_root: boolean;
        is_docker: boolean;
        groups: SystemCheckGroup[];
    }

    let systemInfo = $state<SystemInfoResp | null>(null);
    let loadingSystemInfo = $state(false);
    let systemInfoError = $state("");

    async function loadSystemInfo() {
        if (loadingSystemInfo) return;
        loadingSystemInfo = true;
        systemInfoError = "";
        try {
            const res = await fetch("/api/system/info", {
                credentials: "same-origin",
            });
            if (!res.ok) {
                throw new Error(`HTTP ${res.status}`);
            }
            systemInfo = (await res.json()) as SystemInfoResp;
        } catch (err) {
            systemInfoError =
                err instanceof Error ? err.message : "Failed to load";
        } finally {
            loadingSystemInfo = false;
        }
    }

    onMount(() => {
        void loadSystemInfo();
    });

    function statusIcon(status: CheckStatus): string {
        switch (status) {
            case "ok":
                return "check_circle";
            case "warn":
                return "warning";
            case "error":
                return "error";
            default:
                return "info";
        }
    }

    async function copyText(text: string) {
        try {
            await navigator.clipboard.writeText(text);
            toast.show(i18n.t("about.copied"), "success");
        } catch {
            toast.show(i18n.t("about.copy_failed"), "error");
        }
    }

    const issuesUrl = $derived(
        buildIssueUrl({
            version: buildInfo.version,
            commit: buildInfo.commit,
            buildTime: buildInfo.buildTime,
        }),
    );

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
            ? `${REPO_URL}/commit/${encodeURIComponent(cleanCommit)}`
            : "",
    );

    const communityLinks = $derived(
        [
            {
                icon: "code",
                title: i18n.t("about.link_github_title"),
                desc: i18n.t("about.link_github_desc"),
                href: REPO_URL,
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
                href: issuesUrl,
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

    async function checkForUpdates(manual: boolean) {
        if (checkingUpdate) return;
        const currentVer = (buildInfo.version || "").trim();
        if (!manual && (!currentVer || !isReleaseVersion(currentVer))) {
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

    $effect(() => {
        const currentVer = (buildInfo.version || "").trim();
        if (autoChecked || !currentVer || !isReleaseVersion(currentVer)) {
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
                    <span class={["icon", { spin: checkingUpdate }]}>sync</span>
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
            <UpdateBanner
                status={updateStatus}
                release={latestRelease}
                currentVersion={buildInfo.version || ""}
            />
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

    <!-- 1.5 运行环境与硬件诊断 -->
    {#if !systemInfo?.disabled}
        <div class="card">
            <div class="row">
                <div>
                    <div class="title-line">
                        <h2>System Environment and Hardware Check</h2>
                        {#if systemInfo}
                            <span class="ver-pill mono">
                                {systemInfo.os}/{systemInfo.arch}
                                {#if systemInfo.kernel}
                                    · {systemInfo.kernel}
                                {/if}
                            </span>
                            {#if systemInfo.is_docker}
                                <span class="dev-pill">Docker</span>
                            {/if}
                        {/if}
                    </div>
                    <p class="row-desc">
                        This section checks the status and permissions of
                        audio/video transcoding, hardware encoders, and USB
                        Gadget dependencies.
                    </p>
                </div>
                <button
                    type="button"
                    class="btn-secondary"
                    disabled={loadingSystemInfo}
                    onclick={loadSystemInfo}
                >
                    <span class={["icon", { spin: loadingSystemInfo }]}>
                        refresh
                    </span>
                    <span>
                        {loadingSystemInfo ? "Detecting..." : "Refresh"}
                    </span>
                </button>
            </div>

            {#if systemInfoError}
                <p class="muted">
                    Failed to get system info: {systemInfoError}
                </p>
            {:else if systemInfo && systemInfo.groups.length > 0}
                {#each systemInfo.groups as group, idx (group.id)}
                    {#if idx > 0}
                        <div class="divider"></div>
                    {/if}
                    <div class="section-label">{group.title}</div>
                    <div class="diag-list">
                        {#each group.checks as item (item.id)}
                            <div class="diag-item">
                                <div class="diag-main">
                                    <span
                                        class={[
                                            "icon",
                                            "diag-icon",
                                            `st-${item.status}`,
                                        ]}
                                    >
                                        {statusIcon(item.status)}
                                    </span>
                                    <div class="diag-body">
                                        <div class="diag-head">
                                            <span class="diag-name">
                                                {item.name}
                                            </span>
                                            <span
                                                class={[
                                                    "status-pill",
                                                    "mono",
                                                    `st-${item.status}`,
                                                ]}
                                            >
                                                {item.value}
                                            </span>
                                        </div>
                                        <p class="diag-summary">
                                            {item.summary}
                                        </p>
                                        {#if item.hint}
                                            <p class="diag-hint">{item.hint}</p>
                                        {/if}
                                        {#if item.fix_cmd}
                                            <div class="fix-cmd-row">
                                                <code class="mono">
                                                    {item.fix_cmd}
                                                </code>
                                                <button
                                                    type="button"
                                                    class="icon-btn"
                                                    title="Copy"
                                                    onclick={() =>
                                                        copyText(item.fix_cmd!)}
                                                >
                                                    <span class="icon tiny">
                                                        content_copy
                                                    </span>
                                                </button>
                                            </div>
                                        {/if}
                                    </div>
                                </div>
                            </div>
                        {/each}
                    </div>
                {/each}
            {:else if loadingSystemInfo}
                <p class="muted">正在检测运行环境...</p>
            {/if}
        </div>
    {/if}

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
    .ok-pill {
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

        &:hover:not(:disabled) {
            border-color: var(--accent);
        }

        &:disabled {
            opacity: 0.55;
            cursor: not-allowed;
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
        .spin {
            animation: none;
        }
    }

    /* 让长描述的卡片头部（如系统环境检测）在宽屏下也能把右侧按钮留在同一行 */
    .row > :first-child {
        flex: 1;
        min-width: 240px;
    }

    .diag-list {
        display: flex;
        flex-direction: column;
        gap: 8px;
    }

    .diag-item {
        padding: 12px 14px;
        border: 1px solid var(--border);
        border-radius: 11px;
        background: var(--bg-canvas);
    }

    .diag-main {
        display: flex;
        align-items: flex-start;
        gap: 10px;
    }

    .diag-icon {
        font-size: 18px;
        margin-top: 1px;
        flex-shrink: 0;
    }

    .diag-body {
        flex: 1;
        min-width: 0;
    }

    .diag-head {
        display: flex;
        align-items: center;
        justify-content: space-between;
        gap: 10px;
        flex-wrap: wrap;
    }

    .diag-name {
        font-weight: 600;
        font-size: 13px;
        color: var(--text-primary);
    }

    .diag-summary {
        margin: 4px 0 0;
        font-size: 12px;
        line-height: 1.45;
        color: var(--text-secondary);
    }

    .diag-hint {
        margin: 4px 0 0;
        font-size: 12px;
        line-height: 1.45;
        color: var(--warning);
    }

    .status-pill {
        font-size: 11px;
        font-weight: 500;
        line-height: 1.4;
        padding: 2px 8px;
        border-radius: 999px;
        max-width: 100%;
        overflow: hidden;
        text-overflow: ellipsis;
        white-space: nowrap;
    }

    .st-ok.diag-icon {
        color: var(--success);
    }
    .st-ok.status-pill {
        background: var(--success-soft);
        color: var(--success);
    }

    .st-warn.diag-icon {
        color: var(--warning);
    }
    .st-warn.status-pill {
        background: var(--warning-soft);
        color: var(--warning);
    }

    .st-error.diag-icon {
        color: var(--danger, #ef4444);
    }
    .st-error.status-pill {
        background: var(
            --danger-soft,
            color-mix(in srgb, #ef4444 14%, transparent)
        );
        color: var(--danger, #ef4444);
    }

    .st-info.diag-icon {
        color: var(--accent);
    }
    .st-info.status-pill {
        background: var(--accent-soft);
        color: var(--accent);
    }

    .fix-cmd-row {
        margin-top: 8px;
        display: flex;
        align-items: center;
        justify-content: space-between;
        gap: 8px;
        padding: 6px 10px;
        border-radius: 8px;
        background: var(--bg-surface);
        border: 1px solid var(--border);
    }

    .fix-cmd-row code {
        font-size: 12px;
        color: var(--text-primary);
        overflow-x: auto;
        white-space: nowrap;
    }

    .icon-btn {
        border: none;
        background: transparent;
        cursor: pointer;
        padding: 2px;
        color: var(--text-muted);
        display: inline-flex;
        align-items: center;
        flex-shrink: 0;
    }

    .icon-btn:hover {
        color: var(--text-primary);
    }
</style>
