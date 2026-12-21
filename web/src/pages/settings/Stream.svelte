<script lang="ts">
  import SchemaForm from '../../lib/components/SchemaForm.svelte';
  import { configStore } from '../../lib/stores/config.svelte';
  import { toast } from '../../lib/stores/toast.svelte';
  import { i18n } from '../../lib/stores/i18n.svelte';

  let loading = $state(true);
  let values = $state<Record<string, unknown>>({});

  const schema = $derived(configStore.schemas.get('universal') || []);

  $effect(() => {
    let cancelled = false;
    loading = true;
    configStore.ensureSchema('universal').then(() => {
      if (cancelled) return;
      values = { ...configStore.getUniversalDefaults() };
      loading = false;
    });
    return () => {
      cancelled = true;
    };
  });

  function handleSave() {
    configStore.setUniversalDefaults({ ...values });
    toast.show(i18n.t('settings.stream_saved'), 'success');
  }

  function handleReset() {
    configStore.resetUniversalDefaults();
    values = { ...configStore.getUniversalDefaults() };
    toast.show(i18n.t('settings.stream_restored'), 'success');
  }
</script>

<section class="page">
  <header class="page-header">
    <h1>{i18n.t('settings.stream_title')}</h1>
    <p class="subtitle">{i18n.t('settings.stream_subtitle')}</p>
  </header>

  <div class="card">
    {#if loading}
      <p class="empty">{i18n.t('devices.config_loading')}</p>
    {:else}
      <SchemaForm {schema} bind:values />

      <div class="actions">
        <button type="button" class="btn-ghost" onclick={handleReset}>{i18n.t('common.reset_defaults')}</button>
        <button type="button" class="btn-primary" onclick={handleSave}>{i18n.t('common.save')}</button>
      </div>
    {/if}
  </div>
</section>

<style>
  .page { display: flex; flex-direction: column; gap: 20px; max-width: 760px; }
  .page-header h1 { margin: 0; font-size: 22px; font-weight: 600; }
  .subtitle { margin: 4px 0 0; font-size: 13px; color: var(--text-secondary); }

  .card {
    background: var(--bg-surface);
    border: 1px solid var(--border);
    border-radius: 14px;
    padding: 20px;
    display: flex;
    flex-direction: column;
    gap: 18px;
  }

  .empty { margin: 0; font-size: 13px; color: var(--text-muted); }

  .actions {
    display: flex;
    justify-content: flex-end;
    gap: 10px;
    padding-top: 12px;
    border-top: 1px solid var(--border);
  }

  .btn-primary,
  .btn-ghost {
    height: 36px;
    padding: 0 16px;
    border-radius: 9px;
    font-size: 13px;
    font-weight: 500;
  }
  .btn-primary { background: var(--accent); color: var(--accent-fg); }
  .btn-ghost { color: var(--text-secondary); &:hover { color: var(--text-primary); } }
</style>