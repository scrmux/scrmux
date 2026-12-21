<script lang="ts">
  import { fade, fly } from 'svelte/transition';
  import { flip } from 'svelte/animate';
  import { cubicOut } from 'svelte/easing';
  import Modal from '../lib/components/Modal.svelte';
  import PluginCard from '../lib/components/PluginCard.svelte';
  import PluginDetailModal from '../lib/components/PluginDetailModal.svelte';
  import PluginSettingsModal from '../lib/components/PluginSettingsModal.svelte';
  import { pluginsStore } from '../lib/stores/plugins.svelte';
  import { toast } from '../lib/stores/toast.svelte';
  import { i18n } from '../lib/stores/i18n.svelte';
  import type {
    PersistedExternalPlugin,
    PluginManifest,
    StoreTab,
  } from '../lib/types/plugin';

  const reducedMotion =
    typeof window !== 'undefined' &&
    window.matchMedia('(prefers-reduced-motion: reduce)').matches;

  let activeTab = $state<StoreTab>('discover');
  let query = $state('');
  let platform = $state('all');
  let category = $state('all');

  // 弹窗状态
  let detailPlugin = $state<PluginManifest | null>(null);
  let settingsRecord = $state<PersistedExternalPlugin | null>(null);
  let uninstallTarget = $state<PersistedExternalPlugin | null>(null);
  let clearDataOnUninstall = $state(false);

  // 开发者标签页表单
  let registryInput = $state('');
  let devUrl = $state('');
  let devId = $state('');
  let devName = $state('');
  let devInstalling = $state(false);

  $effect(() => {
    pluginsStore.refreshCatalog(false).then(() => {
      registryInput = pluginsStore.registryUrl;
    });
  });

  const filteredCatalog = $derived(
    pluginsStore.filterCatalog({ query, platform, category }),
  );

  function openSettingsById(pluginId: string) {
    const rec = pluginsStore.getInstalledRecord(pluginId);
    if (rec) settingsRecord = rec;
  }

  function handleInstallClick(plugin: PluginManifest) {
    const perms = pluginsStore.getPermissions(plugin.permissions);
    const hasHighRisk = perms.some((p) => p.level === 'high');
    // 声明高风险权限时先打开详情页确认，否则直接一键安装
    if (hasHighRisk) {
      detailPlugin = plugin;
      return;
    }
    pluginsStore.installFromCatalog(plugin);
  }

  async function handleSaveRegistry(e: SubmitEvent) {
    e.preventDefault();
    await pluginsStore.updateRegistryUrl(registryInput);
    registryInput = pluginsStore.registryUrl;
  }

  async function handleResetRegistry() {
    await pluginsStore.updateRegistryUrl('');
    registryInput = pluginsStore.registryUrl;
  }

  async function handleDevInstall(e: SubmitEvent) {
    e.preventDefault();
    if (!devUrl.trim() || devInstalling) return;
    devInstalling = true;
    try {
      await pluginsStore.installDevPlugin(devUrl, devId, devName);
      devUrl = '';
      devId = '';
      devName = '';
      activeTab = 'installed';
    } catch (err) {
      toast.show(
        err instanceof Error ? err.message : i18n.t('store.dev_install_failed'),
        'error',
      );
    } finally {
      devInstalling = false;
    }
  }

  function confirmUninstall() {
    if (!uninstallTarget) return;
    pluginsStore.uninstallPlugin(uninstallTarget.id, clearDataOnUninstall);
    uninstallTarget = null;
    clearDataOnUninstall = false;
  }
</script>

<section class="page">
  <header class="page-header">
    <div>
      <h1>{i18n.t('store.title')}</h1>
      <p class="subtitle">{i18n.t('store.subtitle')}</p>
    </div>

    <div class="tabs" role="tablist">
      <button
        type="button"
        role="tab"
        class={['tab', { active: activeTab === 'discover' }]}
        onclick={() => (activeTab = 'discover')}
      >
        {i18n.t('store.tab_discover')}
      </button>
      <button
        type="button"
        role="tab"
        class={['tab', { active: activeTab === 'installed' }]}
        onclick={() => (activeTab = 'installed')}
      >
        <span>{i18n.t('store.installed_badge')}</span>
        {#if pluginsStore.installed.length + pluginsStore.builtins.length > 0}
          <span class="tab-count">
            {pluginsStore.installed.length + pluginsStore.builtins.length}
          </span>
        {/if}
        {#if pluginsStore.updatableCount > 0}
          <span
            class="update-dot"
            title={`${pluginsStore.updatableCount} ${i18n.t('store.updatable')}`}
          ></span>
        {/if}
      </button>
      <button
        type="button"
        role="tab"
        class={['tab', { active: activeTab === 'developer' }]}
        onclick={() => (activeTab = 'developer')}
      >
        {i18n.t('store.tab_developer')}
      </button>
    </div>
  </header>

  {#if activeTab === 'discover'}
    <div class="tab-panel" in:fade={{ duration: reducedMotion ? 0 : 160 }}>
      <div class="filter-bar">
        <div class="search-wrap">
          <span class="icon">search</span>
          <input
            type="search"
            bind:value={query}
            placeholder={i18n.t('store.search_placeholder')}
          />
        </div>

        <select bind:value={platform} aria-label="Filter by platform">
          <option value="all">{i18n.t('store.filter_all_platforms')}</option>
          {#each pluginsStore.supportedPlatforms as p (p)}
            <option value={p}>{p}</option>
          {/each}
        </select>

        <select bind:value={category} aria-label="Filter by category">
          {#each pluginsStore.categories as c (c)}
            <option value={c}>
              {c === 'all' ? i18n.t('store.filter_all_categories') : c}
            </option>
          {/each}
        </select>

        <button
          type="button"
          class="btn-secondary"
          disabled={pluginsStore.loadingCatalog}
          onclick={() => pluginsStore.refreshCatalog(true)}
        >
          <span class={['icon', { spin: pluginsStore.loadingCatalog }]}>
            refresh
          </span>
          <span>{i18n.t('common.refresh')}</span>
        </button>
      </div>

      {#if pluginsStore.loadingCatalog && pluginsStore.catalog.length === 0}
        <div class="state-box">
          <span class="icon spin">progress_activity</span>
          <p>{i18n.t('store.loading_catalog')}</p>
        </div>
      {:else if pluginsStore.catalogError && pluginsStore.catalog.length === 0}
        <div class="state-box">
          <span class="icon err">cloud_off</span>
          <p>{i18n.t('store.load_failed')}: {pluginsStore.catalogError}</p>
          <button
            type="button"
            class="btn-secondary"
            onclick={() => pluginsStore.refreshCatalog(true)}
          >
            {i18n.t('common.retry')}
          </button>
        </div>
      {:else if filteredCatalog.length === 0}
        <div class="state-box">
          <span class="icon">extension_off</span>
          <p>{i18n.t('store.empty_search')}</p>
        </div>
      {:else}
        <div class="plugin-grid">
          {#each filteredCatalog as plugin, index (plugin.id)}
            <div
              class="grid-item"
              animate:flip={{ duration: reducedMotion ? 0 : 240, easing: cubicOut }}
            >
              <PluginCard
                mode="discover"
                manifest={plugin}
                {index}
                onDetail={(m) => (detailPlugin = m)}
                onInstall={handleInstallClick}
                onGoInstalled={() => (activeTab = 'installed')}
              />
            </div>
          {/each}
        </div>
      {/if}
    </div>
  {:else if activeTab === 'installed'}
    <div class="tab-panel" in:fade={{ duration: reducedMotion ? 0 : 160 }}>
      {#if pluginsStore.updatableCount > 0}
        <div
          class="update-banner"
          in:fly={{ y: -6, duration: reducedMotion ? 0 : 200, easing: cubicOut }}
        >
          <span>{i18n.t('store.updates_available')}</span>
          <button
            type="button"
            class="btn-primary"
            onclick={() => pluginsStore.updateAllPlugins()}
          >
            {i18n.t('store.update_all')}
          </button>
        </div>
      {/if}

      <!-- 分区 1：社区与外部插件 -->
      <div class="group-section">
        <h2 class="group-title">
          {i18n.t('store.group_external')} ({pluginsStore.installed.length})
        </h2>
        {#if pluginsStore.installed.length === 0}
          <div class="state-box compact">
            <p>{i18n.t('store.empty_external')}</p>
            <button
              type="button"
              class="btn-primary"
              onclick={() => (activeTab = 'discover')}
            >
              {i18n.t('store.browse_btn')}
            </button>
          </div>
        {:else}
          <div class="plugin-grid">
            {#each pluginsStore.installed as rec, index (rec.id)}
              <div
                class="grid-item"
                animate:flip={{ duration: reducedMotion ? 0 : 240, easing: cubicOut }}
              >
                <PluginCard
                  mode="external"
                  manifest={rec.manifest}
                  record={rec}
                  {index}
                  onDetail={(m) => (detailPlugin = m)}
                  onConfigure={(r) => (settingsRecord = r)}
                  onUninstall={(r) => {
                    clearDataOnUninstall = false;
                    uninstallTarget = r;
                  }}
                />
              </div>
            {/each}
          </div>
        {/if}
      </div>

      <!-- 分区 2：内置系统插件 -->
      <div class="group-section">
        <h2 class="group-title">
          {i18n.t('store.group_builtin')} ({pluginsStore.builtins.length})
        </h2>
        <div class="plugin-grid">
          {#each pluginsStore.builtins as rec, index (rec.id)}
            <div
              class="grid-item"
              animate:flip={{ duration: reducedMotion ? 0 : 240, easing: cubicOut }}
            >
              <PluginCard
                mode="builtin"
                manifest={rec.manifest}
                record={rec}
                {index}
                onDetail={(m) => (detailPlugin = m)}
                onConfigure={(r) => (settingsRecord = r)}
              />
            </div>
          {/each}
        </div>
      </div>

      <p class="sync-note">{i18n.t('store.sync_note')}</p>
    </div>
  {:else}
    <div class="tab-panel" in:fade={{ duration: reducedMotion ? 0 : 160 }}>
      <div class="dev-layout">
        <form class="dev-card" onsubmit={handleSaveRegistry}>
          <h2>{i18n.t('store.dev_registry_title')}</h2>
          <p class="dev-desc">{i18n.t('store.dev_registry_desc')}</p>
          <div class="inline-row">
            <input
              type="url"
              bind:value={registryInput}
              placeholder={pluginsStore.defaultRegistryUrl}
            />
            <button type="submit" class="btn-primary">
              {i18n.t('store.dev_registry_save')}
            </button>
            <button
              type="button"
              class="btn-secondary"
              onclick={handleResetRegistry}
            >
              {i18n.t('common.reset_defaults')}
            </button>
          </div>
        </form>

        <form class="dev-card" onsubmit={handleDevInstall}>
          <h2>{i18n.t('store.dev_sideload_title')}</h2>
          <p class="dev-desc">
            {i18n.t('store.dev_entry_hint')}
            {i18n.t('store.dev_sideload_desc')}
          </p>
          <div class="dev-form">
            <label class="field">
              <span>{i18n.t('store.dev_entry_url')}</span>
              <input
                type="url"
                required
                bind:value={devUrl}
                placeholder="http://localhost:3001/index.js"
                disabled={devInstalling}
              />
            </label>
            <div class="two-col">
              <label class="field">
                <span>{i18n.t('store.dev_plugin_id')}</span>
                <input
                  type="text"
                  bind:value={devId}
                  placeholder="例如 dev.my.plugin"
                  disabled={devInstalling}
                />
              </label>
              <label class="field">
                <span>{i18n.t('common.display_name_optional')}</span>
                <input
                  type="text"
                  bind:value={devName}
                  placeholder="我的测试插件"
                  disabled={devInstalling}
                />
              </label>
            </div>
            <div class="dev-actions">
              <button
                type="submit"
                class="btn-primary"
                disabled={devInstalling}
              >
                {devInstalling
                  ? i18n.t('store.dev_installing')
                  : i18n.t('store.dev_install_btn')}
              </button>
            </div>
          </div>
        </form>

        <div class="dev-card">
          <h2>{i18n.t('store.dev_runtime_title')}</h2>
          <div class="kv-grid">
            <div class="kv">
              <span class="k">{i18n.t('store.dev_sdk_version')}</span>
              <span class="v mono">
                {pluginsStore.hostSdkVersion || 'unknown'}
              </span>
            </div>
            <div class="kv">
              <span class="k">{i18n.t('store.dev_current_registry')}</span>
              <span class="v mono">{pluginsStore.registryUrl}</span>
            </div>
            <div class="kv">
              <span class="k">{i18n.t('store.group_external')}</span>
              <span class="v mono">
                {pluginsStore.installed.length}（{i18n.t('store.disabled')} {pluginsStore.disabledIds.size}）
              </span>
            </div>
          </div>
        </div>
      </div>
    </div>
  {/if}
</section>

<PluginDetailModal
  plugin={detailPlugin}
  onClose={() => (detailPlugin = null)}
  onOpenSettings={openSettingsById}
/>

<PluginSettingsModal
  record={settingsRecord}
  onClose={() => (settingsRecord = null)}
/>

<Modal
  open={Boolean(uninstallTarget)}
  title={i18n.t('store.uninstall_title')}
  onClose={() => (uninstallTarget = null)}
>
  <div class="uninstall-body">
    <p>
      {i18n.t('store.uninstall_confirm')}{uninstallTarget?.manifest?.name ||
        uninstallTarget?.id}{i18n.t('common.question_mark')}
    </p>
    <label class="check-row">
      <input type="checkbox" bind:checked={clearDataOnUninstall} />
      <span>{i18n.t('store.uninstall_clear_data')}</span>
    </label>
  </div>

  {#snippet footer()}
    <button
      type="button"
      class="btn-secondary"
      onclick={() => (uninstallTarget = null)}
    >
      {i18n.t('common.cancel')}
    </button>
    <button type="button" class="btn-danger" onclick={confirmUninstall}>
      {i18n.t('store.uninstall_confirm_btn')}
    </button>
  {/snippet}
</Modal>

<style>
  .page {
    display: flex;
    flex-direction: column;
    gap: 20px;
  }

  .tab-panel {
    display: flex;
    flex-direction: column;
    gap: 20px;
  }

  .page-header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 16px;
    flex-wrap: wrap;

    h1 {
      margin: 0;
      font-size: 22px;
      font-weight: 600;
    }
  }

  .subtitle {
    margin: 4px 0 0;
    font-size: 13px;
    color: var(--text-secondary);
  }

  .tabs {
    display: inline-flex;
    padding: 4px;
    border-radius: 12px;
    background: var(--bg-surface);
    border: 1px solid var(--border);
    gap: 4px;
  }

  .tab {
    position: relative;
    height: 32px;
    padding: 0 14px;
    border-radius: 8px;
    font-size: 13px;
    font-weight: 500;
    color: var(--text-secondary);
    display: inline-flex;
    align-items: center;
    gap: 6px;
    transition:
      background-color 0.18s ease,
      color 0.18s ease,
      transform 0.14s cubic-bezier(0.22, 1, 0.36, 1);

    &:hover {
      color: var(--text-primary);
    }

    &:active {
      transform: scale(0.96);
    }

    &.active {
      background: var(--accent-soft);
      color: var(--accent);
    }
  }

  .tab-count {
    font-size: 11px;
    font-family: ui-monospace, SFMono-Regular, monospace;
    padding: 0 5px;
    border-radius: 999px;
    background: var(--bg-hover);
  }

  .update-dot {
    position: relative;
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: var(--success);

    &::after {
      content: '';
      position: absolute;
      inset: -1px;
      border-radius: 50%;
      border: 1.5px solid var(--success);
      opacity: 0;
      pointer-events: none;
      animation: update-ping 2s cubic-bezier(0.22, 1, 0.36, 1) infinite;
    }
  }

  @keyframes update-ping {
    0% {
      transform: scale(0.95);
      opacity: 0.72;
    }
    75%,
    100% {
      transform: scale(2.2);
      opacity: 0;
    }
  }

  .filter-bar {
    display: flex;
    gap: 10px;
    flex-wrap: wrap;
    align-items: center;
  }

  .search-wrap {
    flex: 1;
    min-width: 220px;
    display: flex;
    align-items: center;
    gap: 8px;
    height: 38px;
    padding: 0 12px;
    border-radius: 10px;
    background: var(--bg-surface);
    border: 1px solid var(--border);
    transition: border-color 0.18s ease, box-shadow 0.18s ease;

    &:focus-within {
      border-color: var(--accent);
      box-shadow: 0 0 0 3px var(--accent-soft);
    }

    .icon {
      font-size: 18px;
      color: var(--text-muted);
    }

    input {
      flex: 1;
      border: none;
      background: transparent;
      color: var(--text-primary);
      font-size: 13px;
      outline: none;
    }
  }

  select {
    height: 38px;
    padding: 0 12px;
    border-radius: 10px;
    background: var(--bg-surface);
    border: 1px solid var(--border);
    color: var(--text-primary);
    font-size: 13px;
    outline: none;
    transition: border-color 0.18s ease;

    &:focus {
      border-color: var(--accent);
    }
  }

  .update-banner {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 12px;
    padding: 12px 16px;
    border-radius: 12px;
    background: var(--success-soft);
    border: 1px solid rgba(52, 211, 153, 0.35);
    color: var(--success);
    font-size: 13px;
    font-weight: 500;
  }

  .plugin-grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(340px, 1fr));
    gap: 16px;
  }

  .grid-item {
    display: flex;
    flex-direction: column;
    min-width: 0;
  }

  .btn-primary,
  .btn-secondary,
  .btn-danger {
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
      border-color 0.18s ease,
      box-shadow 0.2s ease,
      transform 0.14s cubic-bezier(0.22, 1, 0.36, 1);

    .icon {
      font-size: 16px;
    }

    &:active:not(:disabled) {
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

    &:hover:not(:disabled) {
      border-color: var(--border-strong);
      background: var(--bg-hover);
    }
  }

  .btn-danger {
    background: var(--danger);
    color: #fff;
  }

  .sync-note {
    margin: 4px 0 0;
    font-size: 12px;
    color: var(--text-muted);
  }

  .state-box {
    padding: 60px 20px;
    border-radius: 16px;
    border: 1px dashed var(--border-strong);
    background: var(--bg-surface);
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 12px;
    color: var(--text-secondary);

    .icon {
      font-size: 38px;
      opacity: 0.7;
    }

    .err {
      color: var(--danger);
    }

    p {
      margin: 0;
      font-size: 14px;
    }

    &.compact {
      padding: 32px 20px;
    }
  }

  .dev-layout {
    display: flex;
    flex-direction: column;
    gap: 16px;
    max-width: 780px;
  }

  .dev-card {
    background: var(--bg-surface);
    border: 1px solid var(--border);
    border-radius: 14px;
    padding: 18px 20px;
    display: flex;
    flex-direction: column;
    gap: 12px;
    transition: border-color 0.2s ease;

    &:hover {
      border-color: var(--border-strong);
    }

    h2 {
      margin: 0;
      font-size: 15px;
      font-weight: 600;
    }

    input {
      height: 36px;
      padding: 0 11px;
      border-radius: 8px;
      border: 1px solid var(--border-strong);
      background: var(--bg-canvas);
      color: var(--text-primary);
      font-size: 13px;
      outline: none;
      transition: border-color 0.18s ease;

      &:focus {
        border-color: var(--accent);
      }
    }
  }

  .dev-desc {
    margin: 0;
    font-size: 12px;
    color: var(--text-secondary);
  }

  .inline-row {
    display: flex;
    gap: 8px;
    flex-wrap: wrap;

    input {
      flex: 1;
      min-width: 220px;
    }
  }

  .dev-form {
    display: flex;
    flex-direction: column;
    gap: 12px;
  }

  .two-col {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 10px;
  }

  .field {
    display: flex;
    flex-direction: column;
    gap: 5px;
    font-size: 12px;
    color: var(--text-secondary);
  }

  .dev-actions {
    display: flex;
    justify-content: flex-end;
  }

  .kv-grid {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  .kv {
    display: flex;
    justify-content: space-between;
    gap: 12px;
    padding: 8px 12px;
    border-radius: 8px;
    background: var(--bg-canvas);
    border: 1px solid var(--border);
    font-size: 12px;
  }

  .k {
    color: var(--text-secondary);
  }

  .v {
    color: var(--text-primary);
    word-break: break-all;
    text-align: right;
  }

  .mono {
    font-family: ui-monospace, SFMono-Regular, monospace;
  }

  .uninstall-body {
    display: flex;
    flex-direction: column;
    gap: 12px;
    font-size: 14px;
    color: var(--text-secondary);

    p {
      margin: 0;
    }
  }

  .check-row {
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: 13px;
    color: var(--text-primary);
    cursor: pointer;
  }

  .group-section {
    display: flex;
    flex-direction: column;
    gap: 12px;
  }

  .group-title {
    margin: 0;
    font-size: 13px;
    font-weight: 600;
    color: var(--text-secondary);
  }

  .spin {
    animation: spin 1s linear infinite;
  }

  @keyframes spin {
    to {
      transform: rotate(360deg);
    }
  }

  @media (max-width: 640px) {
    .two-col,
    .plugin-grid {
      grid-template-columns: 1fr;
    }
  }

  @media (prefers-reduced-motion: reduce) {
    .tab,
    .search-wrap,
    select,
    .btn-primary,
    .btn-secondary,
    .btn-danger,
    .dev-card,
    .dev-card input {
      transition-duration: 0.01ms !important;
    }

    .update-dot::after {
      animation: none;
    }
  }
</style>