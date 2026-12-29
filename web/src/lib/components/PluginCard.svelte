<script lang="ts">
  import { fly } from "svelte/transition";
  import { cubicOut } from "svelte/easing";
  import PluginIcon from "./PluginIcon.svelte";
  import { pluginsStore } from "../stores/plugins.svelte";
  import { toast } from "../stores/toast.svelte";
  import { i18n } from "../stores/i18n.svelte";
  import type {
    PersistedExternalPlugin,
    PluginManifest,
  } from "../types/plugin";

  let {
    mode,
    manifest,
    record,
    index = 0,
    onDetail,
    onConfigure,
    onInstall,
    onUninstall,
    onGoInstalled,
  }: {
    mode: "discover" | "external" | "builtin";
    manifest: PluginManifest;
    record?: PersistedExternalPlugin;
    index?: number;
    onDetail: (manifest: PluginManifest) => void;
    onConfigure?: (record: PersistedExternalPlugin) => void;
    onInstall?: (manifest: PluginManifest) => void;
    onUninstall?: (record: PersistedExternalPlugin) => void;
    onGoInstalled?: () => void;
  } = $props();

  const reducedMotion =
    typeof window !== "undefined" &&
    window.matchMedia("(prefers-reduced-motion: reduce)").matches;

  const pluginId = $derived(record?.id ?? manifest.id);
  const displayName = $derived(manifest.name || pluginId);
  const versionText = $derived(
    mode === "discover" ? manifest.version : manifest.version || "1.0.0",
  );
  const enabled = $derived(
    mode === "discover" ? true : !pluginsStore.disabledIds.has(pluginId),
  );
  const installedRec = $derived(
    mode === "discover" ? pluginsStore.getInstalledRecord(pluginId) : record,
  );
  const updateTarget = $derived(
    mode === "builtin" ? undefined : pluginsStore.getAvailableUpdate(pluginId),
  );
  const compat = $derived(
    mode === "builtin" ? null : pluginsStore.checkCompatibility(manifest),
  );
  const perms = $derived(
    mode === "discover"
      ? pluginsStore.getPermissions(manifest.permissions)
      : [],
  );
  const hasHighRisk = $derived(perms.some((p) => p.level === "high"));
  const dlCount = $derived(
    mode === "discover" ? pluginsStore.stats?.[pluginId] : undefined,
  );
  const platforms = $derived(
    mode === "discover" ? manifest.match?.platforms || [] : [],
  );
  const hasSettingsSchema = $derived(Boolean(manifest?.settings?.length));
  const hasCustomConfigurator = $derived(Boolean(manifest?.hasConfigurator));
  const hasSettings = $derived(hasSettingsSchema || hasCustomConfigurator);

  function handleConfigure() {
    if (!record) return;
    if (hasSettingsSchema) {
      onConfigure?.(record);
      return;
    }
    if (!enabled) {
      toast.show("Enable this plugin first, then configure it on /screen.");
      return;
    }
    toast.show("Please configure this plugin on the streaming session (/screen).");
  }
  const description = $derived.by(() => {
    if (manifest.description) return manifest.description;
    if (mode === "external")
      return record?.url || i18n.t("store.no_description");
    if (mode === "builtin") return i18n.t("store.builtin_desc");
    return i18n.t("store.no_description");
  });

  // 交错入场延迟（最多叠加 10 个，避免长列表末尾等待过久）
  const staggerDelay = $derived(reducedMotion ? 0 : Math.min(index, 10) * 24);
  const enterDuration = reducedMotion ? 0 : 240;
</script>

<article
  class={[
    "plugin-card",
    {
      disabled: mode !== "discover" && !enabled,
      "has-update": Boolean(updateTarget),
    },
  ]}
  in:fly={{
    y: 10,
    duration: enterDuration,
    delay: staggerDelay,
    easing: cubicOut,
  }}
>
  <div class="card-head">
    <div class="icon-wrap">
      <PluginIcon
        icon={manifest.icon}
        iconPath={manifest.iconPath}
        name={displayName}
      />
    </div>

    <div class="head-meta">
      <div class="title-line">
        <h3 title={displayName}>{displayName}</h3>
        <span class="ver-pill">v{versionText}</span>
        {#if mode === "external" && record?.isDev}
          <span class="dev-pill">DEV</span>
        {/if}
        {#each platforms as p (p)}
          <span class="plat-pill">{p}</span>
        {/each}
      </div>
      <p class="subline">
        <span>{pluginId}</span>
        {#if mode === "discover" && manifest.author}
          <span> · by {manifest.author}</span>
        {/if}
      </p>
    </div>

    {#if mode !== "discover"}
      <input
        type="checkbox"
        class="switch"
        checked={enabled}
        title={enabled
          ? i18n.t("store.disable_tooltip")
          : i18n.t("store.enable_tooltip")}
        onchange={(e) =>
          pluginsStore.toggleEnabled(
            pluginId,
            (e.currentTarget as HTMLInputElement).checked,
          )}
      />
    {/if}
  </div>

  <p class="desc">{description}</p>

  {#if mode === "discover"}
    <div class="badges">
      {#if typeof dlCount === "number"}
        <span class="pill dl">↓ {dlCount}</span>
      {/if}
      <span class={["pill", { high: hasHighRisk }]}>
        {perms.length}
        {i18n.t("store.permissions")}
      </span>
      {#if compat?.mismatch}
        <span
          class={["pill", compat.level]}
          title={`Plugin SDK v${compat.pluginVersion} / Host v${compat.hostVersion}`}
        >
          SDK v{compat.pluginVersion}
        </span>
      {/if}
      {#each (manifest.tags || []).slice(0, 4) as tag (tag)}
        <span class="pill">#{tag}</span>
      {/each}
    </div>
  {:else if mode === "external" && compat?.mismatch}
    <div class="badges">
      <span class={["pill", compat.level]}>
        SDK mismatch (v{compat.pluginVersion} / Host v{compat.hostVersion})
      </span>
    </div>
  {/if}

  <div class="card-actions">
    <div class="left-btns">
      <button
        type="button"
        class="btn-secondary"
        onclick={() => onDetail(manifest)}
      >
        {i18n.t("store.details_btn")}
      </button>
      {#if mode !== "discover" && hasSettings && record}
        <button
          type="button"
          class="btn-secondary"
          title={hasSettingsSchema ? undefined : "Configure on /screen"}
          onclick={handleConfigure}
        >
          {i18n.t("store.configure_btn")}
        </button>
      {/if}
    </div>

    <div class="right-btns">
      {#if mode === "discover"}
        {#if installedRec}
          {#if updateTarget}
            <button
              type="button"
              class="btn-primary"
              onclick={() => pluginsStore.updatePlugin(pluginId)}
            >
              Update v{updateTarget.version}
            </button>
          {:else}
            <button
              type="button"
              class="btn-installed"
              onclick={() => onGoInstalled?.()}
            >
              <span class="icon">check</span>
              <span>{i18n.t("store.installed_badge")}</span>
            </button>
          {/if}
        {:else}
          <button
            type="button"
            class="btn-primary"
            onclick={() => onInstall?.(manifest)}
          >
            {i18n.t("store.install_btn")}
          </button>
        {/if}
      {:else if mode === "external"}
        {#if updateTarget}
          <button
            type="button"
            class="btn-primary"
            onclick={() => pluginsStore.updatePlugin(pluginId)}
          >
            Update v{updateTarget.version}
          </button>
        {/if}
        {#if record}
          <button
            type="button"
            class="btn-danger-ghost"
            onclick={() => onUninstall?.(record)}
          >
            {i18n.t("store.uninstall_btn")}
          </button>
        {/if}
      {/if}
    </div>
  </div>
</article>

<style>
  .plugin-card {
    position: relative;
    flex: 1;
    height: 100%;
    background: var(--bg-surface);
    border: 1px solid var(--border);
    border-radius: 16px;
    padding: 16px;
    display: flex;
    flex-direction: column;
    gap: 12px;
    transition:
      transform 0.24s cubic-bezier(0.22, 1, 0.36, 1),
      box-shadow 0.24s cubic-bezier(0.22, 1, 0.36, 1),
      border-color 0.2s ease,
      opacity 0.25s ease,
      filter 0.25s ease;

    &:hover {
      transform: translateY(-2px);
      border-color: var(--border-strong);
      box-shadow:
        0 10px 24px -12px rgba(0, 0, 0, 0.14),
        0 2px 6px -2px rgba(0, 0, 0, 0.06);
      z-index: 2;

      .icon-wrap {
        transform: scale(1.06);
      }

      .pill {
        border-color: var(--border-strong);
      }
    }

    &.has-update {
      border-color: rgba(52, 211, 153, 0.38);
      box-shadow: 0 0 0 1px rgba(52, 211, 153, 0.1);

      &:hover {
        border-color: rgba(52, 211, 153, 0.62);
        box-shadow:
          0 12px 26px -12px rgba(16, 185, 129, 0.24),
          0 0 0 1px rgba(52, 211, 153, 0.22);
      }
    }

    &.disabled {
      opacity: 0.56;
      filter: grayscale(0.5);

      &:hover {
        opacity: 0.84;
        filter: grayscale(0.15);
      }
    }
  }

  .card-head {
    display: flex;
    align-items: flex-start;
    gap: 12px;
  }

  .icon-wrap {
    flex-shrink: 0;
    transition: transform 0.26s cubic-bezier(0.22, 1, 0.36, 1);
  }

  .head-meta {
    flex: 1;
    min-width: 0;
  }

  .title-line {
    display: flex;
    align-items: center;
    gap: 6px;
    flex-wrap: wrap;

    h3 {
      margin: 0;
      font-size: 15px;
      font-weight: 600;
      white-space: nowrap;
      overflow: hidden;
      text-overflow: ellipsis;
    }
  }

  .ver-pill {
    font-size: 11px;
    font-family: ui-monospace, SFMono-Regular, monospace;
    padding: 1px 6px;
    border-radius: 999px;
    background: var(--bg-hover);
    color: var(--text-secondary);
  }

  .plat-pill {
    font-size: 10px;
    padding: 1px 6px;
    border-radius: 999px;
    background: var(--success-soft);
    color: var(--success);
    text-transform: capitalize;
  }

  .dev-pill {
    font-size: 10px;
    font-weight: 600;
    padding: 1px 6px;
    border-radius: 5px;
    background: var(--warning-soft);
    color: var(--warning);
  }

  .subline {
    margin: 3px 0 0;
    font-size: 11px;
    font-family: ui-monospace, SFMono-Regular, monospace;
    color: var(--text-muted);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .desc {
    margin: 0;
    font-size: 13px;
    color: var(--text-secondary);
    line-height: 1.5;
    display: -webkit-box;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    -webkit-box-orient: vertical;
    overflow: hidden;
  }

  .badges {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }

  .pill {
    font-size: 11px;
    padding: 2px 8px;
    border-radius: 999px;
    background: var(--bg-canvas);
    border: 1px solid var(--border);
    color: var(--text-secondary);
    transition:
      border-color 0.2s ease,
      background-color 0.2s ease;

    &.dl {
      color: var(--success);
      border-color: rgba(52, 211, 153, 0.3);
    }

    &.high,
    &.err {
      color: var(--danger);
      border-color: rgba(242, 139, 130, 0.35);
    }

    &.warn {
      color: var(--warning);
      border-color: rgba(251, 191, 36, 0.35);
    }
  }

  .card-actions {
    margin-top: auto;
    padding-top: 4px;
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 8px;
  }

  .left-btns,
  .right-btns {
    display: flex;
    gap: 6px;
    align-items: center;
  }

  .btn-primary,
  .btn-secondary,
  .btn-installed,
  .btn-danger-ghost {
    height: 34px;
    padding: 0 13px;
    border-radius: 9px;
    font-size: 13px;
    font-weight: 500;
    display: inline-flex;
    align-items: center;
    gap: 5px;
    transition:
      background-color 0.18s ease,
      color 0.18s ease,
      border-color 0.18s ease,
      box-shadow 0.2s ease,
      transform 0.14s cubic-bezier(0.22, 1, 0.36, 1);

    .icon {
      font-size: 16px;
      transition: transform 0.2s cubic-bezier(0.22, 1, 0.36, 1);
    }

    &:active {
      transform: scale(0.965);
    }
  }

  .btn-primary {
    background: var(--accent);
    color: var(--accent-fg);

    &:hover:not(:disabled) {
      box-shadow: 0 6px 14px -8px color-mix(in srgb, var(--accent) 55%, transparent);
    }

    &:disabled {
      opacity: 0.55;
    }
  }

  .btn-secondary {
    background: var(--bg-canvas);
    border: 1px solid var(--border);
    color: var(--text-primary);

    &:hover {
      border-color: var(--border-strong);
      background: var(--bg-hover);
    }
  }

  .btn-installed {
    background: var(--success-soft);
    color: var(--success);

    &:hover {
      background: var(--success);
      color: #052e16;
      box-shadow: 0 6px 14px -8px color-mix(in srgb, var(--success) 55%, transparent);

      .icon {
        transform: scale(1.12);
      }
    }
  }

  .btn-danger-ghost {
    color: var(--danger);

    &:hover {
      background: var(--danger-soft);
    }
  }

  .switch {
    appearance: none;
    width: 36px;
    height: 20px;
    border-radius: 999px;
    background: var(--border-strong);
    position: relative;
    cursor: pointer;
    flex-shrink: 0;
    transition:
      background-color 0.2s ease,
      box-shadow 0.2s ease;

    &::after {
      content: "";
      position: absolute;
      top: 2px;
      left: 2px;
      width: 16px;
      height: 16px;
      border-radius: 50%;
      background: #fff;
      box-shadow: 0 1px 2px rgba(0, 0, 0, 0.2);
      transition:
        transform 0.22s cubic-bezier(0.22, 1, 0.36, 1),
        width 0.14s ease;
    }

    &:hover {
      box-shadow: 0 0 0 3px var(--bg-hover);
    }

    &:active::after {
      width: 19px;
    }

    &:checked {
      background: var(--accent);

      &::after {
        transform: translateX(16px);
      }

      &:active::after {
        transform: translateX(13px);
      }
    }
  }

  @media (prefers-reduced-motion: reduce) {
    .plugin-card,
    .icon-wrap,
    .pill,
    .btn-primary,
    .btn-secondary,
    .btn-installed,
    .btn-danger-ghost,
    .btn-installed .icon,
    .switch,
    .switch::after {
      transition-duration: 0.01ms !important;
    }
  }
</style>
