<script lang="ts">
    import Modal from "../../lib/components/Modal.svelte";
    import {
        fetchServerConfigApi,
        rotateMcpSecretApi,
        updateServerConfigApi,
        type ServerConfig,
    } from "../../lib/api/config";
    import { app } from "../../lib/stores/app.svelte";
    import { i18n } from "../../lib/stores/i18n.svelte";
    import { toast } from "../../lib/stores/toast.svelte";

    let loading = $state(true);
    let loadError = $state("");
    let config = $state<ServerConfig | null>(null);

    // PIN 与受信任 IP
    let pinInput = $state("");
    let savingPin = $state(false);
    let trustedIpsText = $state("");
    let savingTrustedIps = $state(false);

    // MCP
    let mcpSecretInput = $state("");
    let showMcpSecret = $state(false);
    let savingMcpToggle = $state(false);
    let savingMcpSecret = $state(false);
    let rotateModalOpen = $state(false);
    let rotatingSecret = $state(false);
    // mcp.json
    type McpConfigFormat = "mcpServers" | "vscode";
    let mcpFormat = $state<McpConfigFormat>("mcpServers");
    let mcpEndpoint = $state(`${window.location.origin}/mcp`);
    let useSecretPlaceholder = $state(false);
    const hasUnsavedMcpSecret = $derived(
        Boolean(config && mcpSecretInput.trim() !== config.mcp_secret),
    );

    function buildMcpJson(maskSecret: boolean): string {
        const url = mcpEndpoint.trim() || `${window.location.origin}/mcp`;
        const rawSecret = config?.mcp_secret || "";
        const token =
            useSecretPlaceholder || !rawSecret
                ? "<YOUR_MCP_SECRET>"
                : maskSecret
                  ? "••••••••"
                  : rawSecret;

        const entry =
            mcpFormat === "vscode"
                ? {
                      type: "http",
                      url,
                      headers: { Authorization: `Bearer ${token}` },
                  }
                : {
                      url,
                      headers: { Authorization: `Bearer ${token}` },
                  };

        const payload =
            mcpFormat === "vscode"
                ? { servers: { scrmux: entry } }
                : { mcpServers: { scrmux: entry } };

        return JSON.stringify(payload, null, 2);
    }

    const mcpJsonPreview = $derived(buildMcpJson(!showMcpSecret));
    const mcpJsonText = $derived(buildMcpJson(false));

    async function handleCopyMcpJson() {
        try {
            await navigator.clipboard.writeText(mcpJsonText);
            toast.show(i18n.t("server.copied"), "success");
        } catch {
            toast.show(i18n.t("server.copy_failed"), "error");
        }
    }

    function handleDownloadMcpJson() {
        const blob = new Blob([`${mcpJsonText}\n`], {
            type: "application/json;charset=utf-8",
        });
        const url = URL.createObjectURL(blob);
        const a = document.createElement("a");
        a.href = url;
        a.download = "mcp.json";
        document.body.appendChild(a);
        a.click();
        a.remove();
        URL.revokeObjectURL(url);
    }

    // WebRTC & 网络
    let mtuInput = $state("1200");
    let udpStartInput = $state("51200");
    let udpEndInput = $state("51210");
    let iceServersText = $state("");
    let savingWebrtc = $state(false);

    function parseLines(text: string): string[] {
        const seen = new Set<string>();
        const out: string[] = [];
        for (const raw of text.split(/\r?\n/)) {
            const line = raw.trim();
            if (!line || seen.has(line)) continue;
            seen.add(line);
            out.push(line);
        }
        return out;
    }

    function hydrateAll(next: ServerConfig) {
        config = next;
        trustedIpsText = next.trusted_ips.join("\n");
        mcpSecretInput = next.mcp_secret;
        mtuInput = String(next.mtu);
        udpStartInput = String(next.udp_range_start);
        udpEndInput = String(next.udp_range_end);
        iceServersText = next.ice_servers.join("\n");
    }

    async function loadConfig() {
        if (!app.canManageAccount) {
            loading = false;
            return;
        }
        loading = true;
        loadError = "";
        try {
            const data = await fetchServerConfigApi();
            hydrateAll(data);
        } catch (err) {
            loadError =
                err instanceof Error
                    ? err.message
                    : i18n.t("server.load_failed");
        } finally {
            loading = false;
        }
    }

    $effect(() => {
        loadConfig();
    });

    async function handleSavePin(e: SubmitEvent) {
        e.preventDefault();
        if (savingPin) return;
        const trimmed = pinInput.trim();
        if (!/^\d{6}$/.test(trimmed)) {
            toast.show(i18n.t("server.pin_invalid"), "error");
            return;
        }
        savingPin = true;
        try {
            config = await updateServerConfigApi({ pin: trimmed });
            pinInput = "";
            toast.show(i18n.t("server.pin_updated"), "success");
        } catch (err) {
            toast.show(
                err instanceof Error
                    ? err.message
                    : i18n.t("server.save_failed"),
                "error",
            );
        } finally {
            savingPin = false;
        }
    }

    async function handleDisablePin() {
        if (savingPin) return;
        savingPin = true;
        try {
            config = await updateServerConfigApi({ pin: "" });
            pinInput = "";
            toast.show(i18n.t("server.pin_disabled"), "success");
        } catch (err) {
            toast.show(
                err instanceof Error
                    ? err.message
                    : i18n.t("server.save_failed"),
                "error",
            );
        } finally {
            savingPin = false;
        }
    }

    async function handleSaveTrustedIps(e: SubmitEvent) {
        e.preventDefault();
        if (savingTrustedIps) return;
        savingTrustedIps = true;
        try {
            const updated = await updateServerConfigApi({
                trusted_ips: parseLines(trustedIpsText),
            });
            config = updated;
            trustedIpsText = updated.trusted_ips.join("\n");
            toast.show(i18n.t("server.trusted_ips_saved"), "success");
        } catch (err) {
            toast.show(
                err instanceof Error
                    ? err.message
                    : i18n.t("server.save_failed"),
                "error",
            );
        } finally {
            savingTrustedIps = false;
        }
    }

    async function handleToggleMcpDisabled(disableMcp: boolean) {
        if (!config || savingMcpToggle) return;
        savingMcpToggle = true;
        try {
            config = await updateServerConfigApi({ disable_mcp: disableMcp });
            toast.show(
                disableMcp
                    ? i18n.t("server.mcp_disabled_toast")
                    : i18n.t("server.mcp_enabled_toast"),
                "success",
            );
        } catch (err) {
            toast.show(
                err instanceof Error
                    ? err.message
                    : i18n.t("server.save_failed"),
                "error",
            );
        } finally {
            savingMcpToggle = false;
        }
    }

    async function handleSaveMcpSecret(e: SubmitEvent) {
        e.preventDefault();
        if (savingMcpSecret) return;
        const trimmed = mcpSecretInput.trim();
        if (!config?.disable_mcp && !trimmed) {
            toast.show(i18n.t("server.mcp_secret_empty"), "error");
            return;
        }
        savingMcpSecret = true;
        try {
            const updated = await updateServerConfigApi({
                mcp_secret: trimmed,
            });
            config = updated;
            mcpSecretInput = updated.mcp_secret;
            toast.show(i18n.t("server.mcp_secret_saved"), "success");
        } catch (err) {
            toast.show(
                err instanceof Error
                    ? err.message
                    : i18n.t("server.save_failed"),
                "error",
            );
        } finally {
            savingMcpSecret = false;
        }
    }

    async function handleConfirmRotateSecret() {
        if (rotatingSecret) return;
        rotatingSecret = true;
        try {
            const updated = await rotateMcpSecretApi();
            config = updated;
            mcpSecretInput = updated.mcp_secret;
            rotateModalOpen = false;
            toast.show(i18n.t("server.mcp_secret_rotated"), "success");
        } catch (err) {
            toast.show(
                err instanceof Error
                    ? err.message
                    : i18n.t("server.save_failed"),
                "error",
            );
        } finally {
            rotatingSecret = false;
        }
    }

    async function handleCopySecret() {
        if (!mcpSecretInput) return;
        try {
            await navigator.clipboard.writeText(mcpSecretInput);
            toast.show(i18n.t("server.copied"), "success");
        } catch {
            toast.show(i18n.t("server.copy_failed"), "error");
        }
    }

    async function handleSaveWebrtc(e: SubmitEvent) {
        e.preventDefault();
        if (savingWebrtc) return;

        const mtu = Number(mtuInput);
        const start = Number(udpStartInput);
        const end = Number(udpEndInput);

        if (!Number.isInteger(mtu) || mtu < 576 || mtu > 1500) {
            toast.show(i18n.t("server.mtu_invalid"), "error");
            return;
        }
        const isAutoRange = start === 0 && end === 0;
        const isValidRange =
            Number.isInteger(start) &&
            Number.isInteger(end) &&
            start >= 1024 &&
            end <= 65535 &&
            start <= end;
        if (!isAutoRange && !isValidRange) {
            toast.show(i18n.t("server.udp_invalid"), "error");
            return;
        }

        savingWebrtc = true;
        try {
            const updated = await updateServerConfigApi({
                mtu,
                udp_range_start: start,
                udp_range_end: end,
                ice_servers: parseLines(iceServersText),
            });
            config = updated;
            mtuInput = String(updated.mtu);
            udpStartInput = String(updated.udp_range_start);
            udpEndInput = String(updated.udp_range_end);
            iceServersText = updated.ice_servers.join("\n");
            toast.show(i18n.t("server.webrtc_saved"), "success");
        } catch (err) {
            toast.show(
                err instanceof Error
                    ? err.message
                    : i18n.t("server.save_failed"),
                "error",
            );
        } finally {
            savingWebrtc = false;
        }
    }
</script>

<section class="page">
    <header class="page-header">
        <h1>{i18n.t("server.title")}</h1>
        <p class="subtitle">{i18n.t("server.subtitle")}</p>
    </header>

    {#if !app.canManageAccount}
        <div class="card">
            <p class="muted">{i18n.t("server.unavailable")}</p>
        </div>
    {:else if loading && !config}
        <div class="card">
            <p class="muted">{i18n.t("server.loading")}</p>
        </div>
    {:else if loadError}
        <div class="card">
            <p class="err-text">{loadError}</p>
            <div class="actions-left">
                <button
                    type="button"
                    class="btn-secondary"
                    onclick={loadConfig}
                >
                    {i18n.t("common.retry")}
                </button>
            </div>
        </div>
    {:else if config}
        <!-- 1. 启动参数（只读） -->
        <div class="card">
            <div>
                <h2>{i18n.t("server.bootstrap_title")}</h2>
                <p class="row-desc">{i18n.t("server.bootstrap_desc")}</p>
            </div>
            <div class="kv-grid">
                <div class="kv">
                    <span class="k">{i18n.t("server.listen")}</span>
                    <span class="v mono">{config.bootstrap.listen || "-"}</span>
                </div>
                <div class="kv">
                    <span class="k">{i18n.t("server.tls")}</span>
                    <span class="v">
                        {config.bootstrap.tls
                            ? i18n.t("common.enabled")
                            : i18n.t("common.disabled")}
                    </span>
                </div>
                <div class="kv">
                    <span class="k">{i18n.t("server.domain")}</span>
                    <span class="v mono">{config.bootstrap.domain || "-"}</span>
                </div>
                <div class="kv">
                    <span class="k">{i18n.t("server.trusted_proxies")}</span>
                    <span class="v mono">
                        {config.bootstrap.trusted_proxies.length > 0
                            ? config.bootstrap.trusted_proxies.join(", ")
                            : i18n.t("server.none")}
                    </span>
                </div>
            </div>
        </div>

        <!-- 2. 局域网 PIN 与受信任 IP -->
        <div class="card">
            <div class="row">
                <div>
                    <h2>{i18n.t("server.pin_title")}</h2>
                    <p class="row-desc">{i18n.t("server.pin_desc")}</p>
                </div>
                <span class={["badge", { on: config.has_pin }]}>
                    {config.has_pin
                        ? i18n.t("server.pin_status_on")
                        : i18n.t("server.pin_status_off")}
                </span>
            </div>

            <form class="inline-form" onsubmit={handleSavePin}>
                <label class="field flex-1">
                    <span>{i18n.t("server.pin_new_label")}</span>
                    <input
                        type="password"
                        inputmode="numeric"
                        maxlength={6}
                        autocomplete="new-password"
                        bind:value={pinInput}
                        placeholder={i18n.t("server.pin_placeholder")}
                        disabled={savingPin}
                    />
                </label>
                <div class="inline-btns">
                    <button
                        type="submit"
                        class="btn-primary"
                        disabled={savingPin}
                    >
                        {savingPin
                            ? i18n.t("common.saving")
                            : i18n.t("server.pin_save_btn")}
                    </button>
                    {#if config.has_pin}
                        <button
                            type="button"
                            class="btn-danger-outline"
                            disabled={savingPin}
                            onclick={handleDisablePin}
                        >
                            {i18n.t("server.pin_disable_btn")}
                        </button>
                    {/if}
                </div>
            </form>

            <div class="divider"></div>

            <form class="stack-form" onsubmit={handleSaveTrustedIps}>
                <label class="field">
                    <span>{i18n.t("server.trusted_ips_label")}</span>
                    <textarea
                        rows={4}
                        class="mono"
                        bind:value={trustedIpsText}
                        placeholder="127.0.0.1&#10;::1&#10;192.168.0.0/24"
                        disabled={savingTrustedIps}></textarea>
                    <span class="hint">
                        {i18n.t("server.trusted_ips_hint")}
                    </span>
                </label>
                <div class="actions">
                    <button
                        type="submit"
                        class="btn-secondary"
                        disabled={savingTrustedIps}
                    >
                        {savingTrustedIps
                            ? i18n.t("common.saving")
                            : i18n.t("server.trusted_ips_save_btn")}
                    </button>
                </div>
            </form>
        </div>

        <!-- 3. MCP 接入配置 -->
        <div class="card">
            <div>
                <h2>{i18n.t("server.mcp_title")}</h2>
                <p class="row-desc">{i18n.t("server.mcp_desc")}</p>
            </div>

            <div class="row">
                <div>
                    <div class="row-title">
                        {i18n.t("server.mcp_disable_toggle")}
                    </div>
                    <div class="row-desc">
                        {i18n.t("server.mcp_disable_desc")}
                    </div>
                </div>
                <input
                    type="checkbox"
                    class="switch"
                    checked={config.disable_mcp}
                    disabled={savingMcpToggle}
                    onchange={(e) =>
                        handleToggleMcpDisabled(
                            (e.currentTarget as HTMLInputElement).checked,
                        )}
                />
            </div>

            <div class="divider"></div>

            <form class="stack-form" onsubmit={handleSaveMcpSecret}>
                <div class="field">
                    <label for="mcp-secret-input">
                        {i18n.t("server.mcp_secret_label")}
                    </label>
                    <div class="secret-row">
                        <input
                            id="mcp-secret-input"
                            class="mono flex-1"
                            type={showMcpSecret ? "text" : "password"}
                            autocomplete="off"
                            bind:value={mcpSecretInput}
                            disabled={savingMcpSecret}
                        />
                        <button
                            type="button"
                            class="btn-icon"
                            title={showMcpSecret
                                ? i18n.t("server.hide_secret")
                                : i18n.t("server.show_secret")}
                            onclick={() => (showMcpSecret = !showMcpSecret)}
                        >
                            <span class="icon">
                                {showMcpSecret
                                    ? "visibility_off"
                                    : "visibility"}
                            </span>
                        </button>
                        <button
                            type="button"
                            class="btn-icon"
                            title={i18n.t("server.copy_secret")}
                            disabled={!mcpSecretInput}
                            onclick={handleCopySecret}
                        >
                            <span class="icon">content_copy</span>
                        </button>
                    </div>
                </div>

                <div class="actions">
                    <button
                        type="button"
                        class="btn-danger-outline"
                        disabled={rotatingSecret || savingMcpSecret}
                        onclick={() => (rotateModalOpen = true)}
                    >
                        <span class="icon">autorenew</span>
                        <span>{i18n.t("server.mcp_secret_rotate_btn")}</span>
                    </button>
                    <button
                        type="submit"
                        class="btn-primary"
                        disabled={savingMcpSecret}
                    >
                        {savingMcpSecret
                            ? i18n.t("common.saving")
                            : i18n.t("server.mcp_secret_save_btn")}
                    </button>
                </div>
            </form>
            <div class="divider"></div>

            <div class="mcp-gen">
                <div>
                    <div class="row-title">
                        {i18n.t("server.mcp_cfg_title")}
                    </div>
                    <div class="row-desc">{i18n.t("server.mcp_cfg_desc")}</div>
                </div>

                {#if config.disable_mcp}
                    <p class="warn-hint">
                        {i18n.t("server.mcp_cfg_disabled_hint")}
                    </p>
                {/if}
                {#if hasUnsavedMcpSecret}
                    <p class="warn-hint">
                        {i18n.t("server.mcp_cfg_unsaved_hint")}
                    </p>
                {/if}
                {#if !config.mcp_secret && !useSecretPlaceholder}
                    <p class="warn-hint">
                        {i18n.t("server.mcp_cfg_secret_missing")}
                    </p>
                {/if}

                <div class="gen-controls">
                    <label class="field flex-1">
                        <span>{i18n.t("server.mcp_cfg_endpoint_label")}</span>
                        <input
                            type="url"
                            class="mono"
                            bind:value={mcpEndpoint}
                            placeholder={`${window.location.origin}/mcp`}
                        />
                    </label>
                    <label class="field format-field">
                        <span>{i18n.t("server.mcp_cfg_format_label")}</span>
                        <select bind:value={mcpFormat}>
                            <option value="mcpServers">
                                {i18n.t("server.mcp_cfg_format_generic")}
                            </option>
                            <option value="vscode">
                                {i18n.t("server.mcp_cfg_format_vscode")}
                            </option>
                        </select>
                    </label>
                </div>

                <label class="check-row">
                    <input
                        type="checkbox"
                        bind:checked={useSecretPlaceholder}
                    />
                    <span>{i18n.t("server.mcp_cfg_placeholder_toggle")}</span>
                </label>

                <pre class="json-preview mono"><code>{mcpJsonPreview}</code
                    ></pre>

                <div class="gen-footer">
                    <span class="hint">
                        {i18n.t("server.mcp_cfg_git_warn")}
                    </span>
                    <div class="inline-btns">
                        <button
                            type="button"
                            class="btn-secondary"
                            onclick={handleCopyMcpJson}
                        >
                            <span class="icon">content_copy</span>
                            <span>{i18n.t("server.mcp_cfg_copy_btn")}</span>
                        </button>
                        <button
                            type="button"
                            class="btn-primary"
                            onclick={handleDownloadMcpJson}
                        >
                            <span class="icon">download</span>
                            <span>{i18n.t("server.mcp_cfg_download_btn")}</span>
                        </button>
                    </div>
                </div>
            </div>
        </div>

        <!-- 4. WebRTC 与网络 -->
        <form class="card" onsubmit={handleSaveWebrtc}>
            <div>
                <h2>{i18n.t("server.webrtc_title")}</h2>
                <p class="row-desc">{i18n.t("server.webrtc_desc")}</p>
            </div>

            <div class="three-col">
                <label class="field">
                    <span>{i18n.t("server.mtu_label")}</span>
                    <input
                        type="number"
                        min={576}
                        max={1500}
                        step={1}
                        bind:value={mtuInput}
                        disabled={savingWebrtc}
                    />
                </label>
                <label class="field">
                    <span>{i18n.t("server.udp_start_label")}</span>
                    <input
                        type="number"
                        min={0}
                        max={65535}
                        step={1}
                        bind:value={udpStartInput}
                        disabled={savingWebrtc}
                    />
                </label>
                <label class="field">
                    <span>{i18n.t("server.udp_end_label")}</span>
                    <input
                        type="number"
                        min={0}
                        max={65535}
                        step={1}
                        bind:value={udpEndInput}
                        disabled={savingWebrtc}
                    />
                </label>
            </div>
            <p class="hint">{i18n.t("server.udp_hint")}</p>

            <label class="field">
                <span>{i18n.t("server.ice_label")}</span>
                <textarea
                    rows={4}
                    class="mono"
                    bind:value={iceServersText}
                    placeholder="stun:stun.l.google.com:19302"
                    disabled={savingWebrtc}></textarea>
                <span class="hint">{i18n.t("server.ice_hint")}</span>
            </label>

            <div class="actions">
                <button
                    type="submit"
                    class="btn-primary"
                    disabled={savingWebrtc}
                >
                    {savingWebrtc
                        ? i18n.t("common.saving")
                        : i18n.t("server.webrtc_save_btn")}
                </button>
            </div>
        </form>
    {/if}
</section>

<Modal
    open={rotateModalOpen}
    title={i18n.t("server.mcp_secret_rotate_title")}
    onClose={() => (rotateModalOpen = false)}
>
    <p class="muted">{i18n.t("server.mcp_secret_rotate_confirm")}</p>

    {#snippet footer()}
        <button
            type="button"
            class="btn-secondary"
            onclick={() => (rotateModalOpen = false)}
        >
            {i18n.t("common.cancel")}
        </button>
        <button
            type="button"
            class="btn-danger"
            disabled={rotatingSecret}
            onclick={handleConfirmRotateSecret}
        >
            {rotatingSecret
                ? i18n.t("common.saving")
                : i18n.t("server.mcp_secret_rotate_btn")}
        </button>
    {/snippet}
</Modal>

<style>
    .page {
        display: flex;
        flex-direction: column;
        gap: 20px;
        max-width: 760px;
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

    .row {
        display: flex;
        justify-content: space-between;
        align-items: center;
        gap: 16px;
        flex-wrap: wrap;
    }

    .row-title {
        font-size: 14px;
        font-weight: 500;
    }
    .row-desc {
        font-size: 12px;
        color: var(--text-secondary);
        margin: 3px 0 0;
        line-height: 1.45;
    }
    .hint {
        font-size: 11px;
        color: var(--text-muted);
        margin: 0;
        line-height: 1.45;
    }
    .muted {
        margin: 0;
        font-size: 13px;
        color: var(--text-secondary);
        line-height: 1.5;
    }
    .err-text {
        margin: 0;
        font-size: 13px;
        color: var(--danger);
    }
    .mono {
        font-family: ui-monospace, SFMono-Regular, monospace;
    }

    .badge {
        font-size: 11px;
        font-weight: 500;
        padding: 3px 9px;
        border-radius: 999px;
        background: var(--bg-canvas);
        border: 1px solid var(--border);
        color: var(--text-secondary);

        &.on {
            background: var(--success-soft);
            border-color: transparent;
            color: var(--success);
        }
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

    .stack-form {
        display: flex;
        flex-direction: column;
        gap: 12px;
    }
    .inline-form {
        display: flex;
        align-items: flex-end;
        gap: 10px;
        flex-wrap: wrap;
    }
    .inline-btns {
        display: flex;
        gap: 8px;
    }
    .flex-1 {
        flex: 1;
        min-width: 180px;
    }

    .three-col {
        display: grid;
        grid-template-columns: repeat(3, 1fr);
        gap: 10px;
    }

    .secret-row {
        display: flex;
        gap: 8px;
        align-items: center;
    }

    .field {
        display: flex;
        flex-direction: column;
        gap: 5px;
        font-size: 12px;
        color: var(--text-secondary);

        input,
        textarea {
            padding: 8px 12px;
            border-radius: 9px;
            border: 1px solid var(--border-strong);
            background: var(--bg-canvas);
            color: var(--text-primary);
            font-size: 13px;
            outline: none;
            &:focus {
                border-color: var(--accent);
            }
            &:disabled {
                opacity: 0.6;
            }
        }

        input {
            height: 38px;
            padding: 0 12px;
        }
        textarea {
            resize: vertical;
            line-height: 1.5;
        }
    }

    .actions {
        display: flex;
        justify-content: flex-end;
        gap: 8px;
        flex-wrap: wrap;
    }
    .actions-left {
        display: flex;
        justify-content: flex-start;
    }

    .btn-primary,
    .btn-secondary,
    .btn-danger,
    .btn-danger-outline {
        height: 36px;
        padding: 0 14px;
        border-radius: 9px;
        font-size: 13px;
        font-weight: 500;
        display: inline-flex;
        align-items: center;
        gap: 6px;
        .icon {
            font-size: 16px;
        }
    }
    .btn-primary {
        background: var(--accent);
        color: var(--accent-fg);
        &:disabled {
            opacity: 0.45;
            cursor: not-allowed;
        }
    }
    .btn-secondary {
        background: var(--bg-canvas);
        border: 1px solid var(--border-strong);
        color: var(--text-primary);
        &:disabled {
            opacity: 0.5;
        }
    }
    .btn-danger {
        background: var(--danger);
        color: #fff;
        &:disabled {
            opacity: 0.5;
        }
    }
    .btn-danger-outline {
        color: var(--danger);
        border: 1px solid rgba(242, 139, 130, 0.45);
        background: var(--danger-soft);
        &:hover:not(:disabled) {
            background: var(--danger);
            color: #fff;
        }
        &:disabled {
            opacity: 0.45;
            cursor: not-allowed;
        }
    }

    .btn-icon {
        width: 38px;
        height: 38px;
        border-radius: 9px;
        border: 1px solid var(--border-strong);
        background: var(--bg-canvas);
        color: var(--text-secondary);
        display: inline-flex;
        align-items: center;
        justify-content: center;
        flex-shrink: 0;
        &:hover:not(:disabled) {
            color: var(--text-primary);
            border-color: var(--accent);
        }
        &:disabled {
            opacity: 0.45;
            cursor: not-allowed;
        }
        .icon {
            font-size: 18px;
        }
    }

    .switch {
        appearance: none;
        width: 38px;
        height: 22px;
        border-radius: 999px;
        background: var(--border-strong);
        position: relative;
        cursor: pointer;
        flex-shrink: 0;
        transition: background-color 0.15s;

        &::after {
            content: "";
            position: absolute;
            top: 3px;
            left: 3px;
            width: 16px;
            height: 16px;
            border-radius: 50%;
            background: #fff;
            transition: transform 0.15s;
        }

        &:checked {
            background: var(--accent);
            &::after {
                transform: translateX(16px);
            }
        }
        &:disabled {
            opacity: 0.45;
            cursor: not-allowed;
        }
    }

    .mcp-gen {
        display: flex;
        flex-direction: column;
        gap: 12px;
    }
    .gen-controls {
        display: flex;
        gap: 10px;
        align-items: flex-end;
        flex-wrap: wrap;
    }
    .format-field {
        min-width: 190px;
    }

    .field select {
        height: 38px;
        padding: 0 10px;
        border-radius: 9px;
        border: 1px solid var(--border-strong);
        background: var(--bg-canvas);
        color: var(--text-primary);
        font-size: 13px;
        outline: none;
        &:focus {
            border-color: var(--accent);
        }
    }

    .check-row {
        display: inline-flex;
        align-items: center;
        gap: 8px;
        font-size: 12px;
        color: var(--text-secondary);
        cursor: pointer;
    }

    .warn-hint {
        margin: 0;
        padding: 8px 10px;
        border-radius: 8px;
        background: var(--warning-soft);
        color: var(--warning);
        font-size: 12px;
    }

    .json-preview {
        margin: 0;
        padding: 12px 14px;
        border-radius: 10px;
        border: 1px solid var(--border);
        background: var(--bg-canvas);
        color: var(--text-primary);
        font-size: 12px;
        line-height: 1.55;
        overflow-x: auto;
        user-select: all;
    }

    .gen-footer {
        display: flex;
        justify-content: space-between;
        align-items: center;
        gap: 12px;
        flex-wrap: wrap;
    }

    @media (max-width: 640px) {
        .three-col {
            grid-template-columns: 1fr;
        }
        .inline-form {
            flex-direction: column;
            align-items: stretch;
        }
    }
</style>
