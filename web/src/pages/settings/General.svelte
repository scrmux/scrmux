<script lang="ts">
  import Modal from '../../lib/components/Modal.svelte';
  import { app, type ThemeMode } from '../../lib/stores/app.svelte';
  import { i18n } from '../../lib/stores/i18n.svelte';
  import { toast } from '../../lib/stores/toast.svelte';

  let confirmClearOpen = $state(false);

  async function handleLangChange(e: Event) {
    const code = (e.currentTarget as HTMLSelectElement).value;
    await i18n.setLang(code);
    toast.show(i18n.t('common.saved'), 'success');
  }

  function handleClearStorage() {
    try {
      localStorage.clear();
      window.location.reload();
    } catch {
      toast.show(i18n.t('settings.clear_storage_failed'), 'error');
    }
  }
</script>

<section class="page">
  <header class="page-header">
    <h1>{i18n.t('nav.settings_general')}</h1>
    <p class="subtitle">{i18n.t('settings.general_subtitle')}</p>
  </header>

  <div class="card">
    <div class="row">
      <div>
        <div class="row-title">{i18n.t('settings.language')}</div>
        <div class="row-desc">{i18n.t('settings.language_desc')}</div>
      </div>
      <select value={i18n.lang} onchange={handleLangChange}>
        {#each i18n.locales as locale (locale.code)}
          <option value={locale.code}>{locale.label}</option>
        {/each}
      </select>
    </div>

    <div class="divider"></div>

    <div class="row">
      <div>
        <div class="row-title">{i18n.t('settings.theme')}</div>
        <div class="row-desc">{i18n.t('settings.theme_desc')}</div>
      </div>
      <select
        value={app.theme}
        onchange={(e) => app.setTheme((e.currentTarget as HTMLSelectElement).value as ThemeMode)}
      >
        <option value="dark">{i18n.t('settings.theme_dark')}</option>
        <option value="light">{i18n.t('settings.theme_light')}</option>
        <option value="system">{i18n.t('settings.theme_system')}</option>
      </select>
    </div>
  </div>

  <div class="card danger-card">
    <div class="danger-title">{i18n.t('settings.maintenance_title')}</div>
    <div class="row">
      <div>
        <div class="row-title">{i18n.t('settings.clear_storage')}</div>
        <div class="row-desc">{i18n.t('settings.clear_storage_desc')}</div>
      </div>
      <button type="button" class="btn-danger-outline" onclick={() => (confirmClearOpen = true)}>
        {i18n.t('settings.clear_storage_btn')}
      </button>
    </div>
  </div>
</section>

<Modal
  open={confirmClearOpen}
  title={i18n.t('settings.clear_storage')}
  onClose={() => (confirmClearOpen = false)}
>
  <p class="confirm-text">
    {i18n.t('settings.clear_storage_confirm')}
  </p>

  {#snippet footer()}
    <button type="button" class="btn-secondary" onclick={() => (confirmClearOpen = false)}>取消</button>
    <button type="button" class="btn-danger" onclick={handleClearStorage}>确认清空</button>
  {/snippet}
</Modal>

<style>
  .page { display: flex; flex-direction: column; gap: 20px; max-width: 760px; }

  .page-header {
    h1 { margin: 0; font-size: 22px; font-weight: 600; }
  }
  .subtitle { margin: 4px 0 0; font-size: 13px; color: var(--text-secondary); }

  .card {
    background: var(--bg-surface);
    border: 1px solid var(--border);
    border-radius: 14px;
    padding: 18px 20px;
    display: flex;
    flex-direction: column;
    gap: 16px;
  }

  .danger-card { border-color: rgba(242, 139, 130, 0.3); }
  .danger-title {
    font-size: 12px;
    font-weight: 600;
    color: var(--danger);
    text-transform: uppercase;
    letter-spacing: 0.04em;
  }

  .divider { height: 1px; background: var(--border); }

  .row {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 16px;
    flex-wrap: wrap;
  }
  .row-title { font-size: 14px; font-weight: 500; }
  .row-desc { font-size: 12px; color: var(--text-secondary); margin-top: 3px; line-height: 1.45; }

  select {
    height: 36px;
    min-width: 148px;
    padding: 0 10px;
    border-radius: 8px;
    border: 1px solid var(--border-strong);
    background: var(--bg-canvas);
    color: var(--text-primary);
    font-size: 13px;
    outline: none;
    &:focus { border-color: var(--accent); }
  }

  .btn-danger-outline,
  .btn-secondary,
  .btn-danger {
    height: 36px;
    padding: 0 14px;
    border-radius: 9px;
    font-size: 13px;
    font-weight: 500;
  }

  .btn-danger-outline {
    color: var(--danger);
    border: 1px solid rgba(242, 139, 130, 0.45);
    background: var(--danger-soft);
    &:hover { background: var(--danger); color: #fff; }
  }
  .btn-secondary { background: var(--bg-canvas); border: 1px solid var(--border-strong); color: var(--text-primary); }
  .btn-danger { background: var(--danger); color: #fff; }

  .confirm-text { margin: 0; font-size: 14px; line-height: 1.6; color: var(--text-secondary); }
</style>