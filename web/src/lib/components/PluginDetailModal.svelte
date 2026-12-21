<script lang="ts">
  import Modal from './Modal.svelte';
  import PluginIcon from './PluginIcon.svelte';
  import { pluginsStore } from '../stores/plugins.svelte';
  import type { PluginManifest } from '../types/plugin';
  import {i18n} from '../stores/i18n.svelte';

  let {
    plugin,
    onClose,
    onOpenSettings,
  }: {
    plugin: PluginManifest | null;
    onClose: () => void;
    onOpenSettings?: (pluginId: string) => void;
  } = $props();

  const installedRecord = $derived(plugin ? pluginsStore.getInstalledRecord(plugin.id) : undefined);
  const updateTarget = $derived(plugin ? pluginsStore.getAvailableUpdate(plugin.id) : null);
  const permissions = $derived(plugin ? pluginsStore.getPermissions(plugin.permissions) : []);
  const compat = $derived(plugin ? pluginsStore.checkCompatibility(plugin) : null);
  const downloads = $derived(
    plugin && pluginsStore.stats && typeof pluginsStore.stats[plugin.id] === 'number'
      ? pluginsStore.stats[plugin.id]
      : null
  );
  const platforms = $derived(plugin?.match?.platforms || []);
</script>

<Modal open={Boolean(plugin)} title={plugin?.name || i18n.t('store.detail_title')} width="560px" {onClose}>
  {#if plugin}
    <div class="detail">
      <div class="hero">
        <PluginIcon icon={plugin.icon} iconPath={plugin.iconPath} name={plugin.name || plugin.id} size={52} />
        <div class="hero-meta">
          <div class="title-row">
            <h3>{plugin.name || plugin.id}</h3>
            <span class="ver">v{plugin.version}</span>
            {#if installedRecord?.isDev}
              <span class="dev-badge">DEV</span>
            {/if}
          </div>
          <div class="sub">
            <span class="mono">{plugin.id}</span>
            {#if plugin.author}<span>· by {plugin.author}</span>{/if}
            {#if downloads !== null}<span>· ↓ {downloads}</span>{/if}
          </div>
          {#if platforms.length > 0}
            <div class="chips">
              {#each platforms as p (p)}
                <span class="plat-chip">{p}</span>
              {/each}
            </div>
          {/if}
        </div>
      </div>

      {#if compat?.mismatch}
        <div class={['compat-banner', compat.level]}>
          <span class="icon">{compat.level === 'err' ? 'error' : 'warning'}</span>
          <span>
            SDK Difference: Plugin built for v{compat.pluginVersion}, current host is v{compat.hostVersion}
            {compat.level === 'err' ? '(Potential compatibility risk)' : '(Generally backward compatible)'}
          </span>
        </div>
      {/if}

      {#if plugin.description}
        <p class="desc">{plugin.description}</p>
      {/if}

      {#if plugin.tags?.length}
        <div class="chips">
          {#each plugin.tags as tag (tag)}
            <span class="tag-chip">#{tag}</span>
          {/each}
        </div>
      {/if}

      <section class="perm-section">
        <h4>声明权限 ({permissions.length})</h4>
        {#if permissions.length === 0}
          <p class="muted">{i18n.t('store.no_permissions')}</p>
        {:else}
          <div class="perm-list">
            {#each permissions as perm (perm.id)}
              <div class="perm-item">
                <div class="perm-head">
                  <span class="perm-name">{perm.label}</span>
                  <span class={['risk', perm.level]}>
                    {perm.level === 'high' ? i18n.t('store.risk_high') : perm.level === 'warn' ? i18n.t('store.risk_medium') : i18n.t('store.risk_low')}
                  </span>
                </div>
                <p class="perm-desc">{perm.desc}</p>
              </div>
            {/each}
          </div>
        {/if}
      </section>

      {#if plugin.homepage || plugin.repository}
        <div class="links">
          {#if plugin.homepage}
            <a href={plugin.homepage} target="_blank" rel="noopener noreferrer">{i18n.t('store.homepage')} ↗</a>
          {/if}
          {#if plugin.repository}
            <a href={plugin.repository} target="_blank" rel="noopener noreferrer">{i18n.t('store.repository')} ↗</a>
          {/if}
        </div>
      {/if}
    </div>
  {/if}

  {#snippet footer()}
    {#if plugin}
      {#if installedRecord}
        {#if plugin.settings?.length && onOpenSettings}
          <button
            type="button"
            class="btn-secondary"
            onclick={() => {
              const id = plugin.id;
              onClose();
              onOpenSettings(id);
            }}
          >
            {i18n.t('store.configure_params_btn')}
          </button>
        {/if}
        {#if updateTarget}
          <button
            type="button"
            class="btn-primary"
            onclick={() => pluginsStore.updatePlugin(plugin.id)}
          >
            {i18n.t('store.update_to')} v{updateTarget.version}
          </button>
        {:else}
          <button type="button" class="btn-secondary" onclick={onClose}>{i18n.t('common.close')}</button>
        {/if}
      {:else}
        <button type="button" class="btn-secondary" onclick={onClose}>{i18n.t('common.cancel')}</button>
        <button
          type="button"
          class="btn-primary"
          onclick={() => {
            pluginsStore.installFromCatalog(plugin);
            onClose();
          }}
        >
          {i18n.t('store.install_btn')}
        </button>
      {/if}
    {/if}
  {/snippet}
</Modal>

<style>
  .detail { display: flex; flex-direction: column; gap: 16px; }
  .hero { display: flex; gap: 14px; align-items: flex-start; }
  .hero-meta { flex: 1; min-width: 0; }
  .title-row { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
  h3 { margin: 0; font-size: 16px; font-weight: 600; }

  .ver {
    font-size: 11px;
    font-family: ui-monospace, SFMono-Regular, monospace;
    padding: 2px 7px;
    border-radius: 999px;
    background: var(--bg-hover);
    color: var(--text-secondary);
  }
  .dev-badge {
    font-size: 10px;
    font-weight: 600;
    padding: 2px 6px;
    border-radius: 5px;
    background: var(--warning-soft);
    color: var(--warning);
  }

  .sub {
    margin-top: 4px;
    font-size: 12px;
    color: var(--text-muted);
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .mono { font-family: ui-monospace, SFMono-Regular, monospace; }

  .compat-banner {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 10px 12px;
    border-radius: 10px;
    font-size: 12px;
    line-height: 1.45;
    &.warn { background: var(--warning-soft); color: var(--warning); }
    &.err { background: var(--danger-soft); color: var(--danger); }
  }

  .desc { margin: 0; font-size: 13px; color: var(--text-secondary); line-height: 1.6; }

  .chips { display: flex; flex-wrap: wrap; gap: 6px; margin-top: 6px; }
  .plat-chip {
    font-size: 11px;
    padding: 2px 8px;
    border-radius: 999px;
    background: var(--success-soft);
    color: var(--success);
    text-transform: capitalize;
  }
  .tag-chip {
    font-size: 11px;
    padding: 2px 8px;
    border-radius: 999px;
    background: var(--bg-canvas);
    border: 1px solid var(--border);
    color: var(--text-secondary);
  }

  .perm-section h4 {
    margin: 0 0 8px;
    font-size: 12px;
    font-weight: 600;
    color: var(--text-muted);
    text-transform: uppercase;
    letter-spacing: 0.04em;
  }
  .muted { margin: 0; font-size: 13px; color: var(--text-muted); }

  .perm-list { display: flex; flex-direction: column; gap: 8px; }
  .perm-item {
    padding: 10px 12px;
    border-radius: 10px;
    background: var(--bg-canvas);
    border: 1px solid var(--border);
  }
  .perm-head { display: flex; justify-content: space-between; align-items: center; gap: 8px; }
  .perm-name { font-size: 13px; font-weight: 500; }
  .perm-desc { margin: 4px 0 0; font-size: 12px; color: var(--text-secondary); line-height: 1.45; }

  .risk {
    font-size: 10px;
    padding: 2px 7px;
    border-radius: 999px;
    &.safe { background: var(--success-soft); color: var(--success); }
    &.warn { background: var(--warning-soft); color: var(--warning); }
    &.high { background: var(--danger-soft); color: var(--danger); }
  }

  .links {
    display: flex;
    gap: 14px;
    a { font-size: 12px; color: var(--accent); text-decoration: none; &:hover { text-decoration: underline; } }
  }

  .btn-primary, .btn-secondary {
    height: 36px;
    padding: 0 14px;
    border-radius: 9px;
    font-size: 13px;
    font-weight: 500;
  }
  .btn-primary { background: var(--accent); color: var(--accent-fg); }
  .btn-secondary { background: var(--bg-canvas); border: 1px solid var(--border-strong); color: var(--text-primary); }
</style>