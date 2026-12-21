<script lang="ts">
  import SchemaForm from '../../lib/components/SchemaForm.svelte';
  import { configStore } from '../../lib/stores/config.svelte';
  import { toast } from '../../lib/stores/toast.svelte';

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
    toast.show('默认串流参数已保存', 'success');
  }

  function handleReset() {
    configStore.resetUniversalDefaults();
    values = { ...configStore.getUniversalDefaults() };
    toast.show('已恢复默认串流参数');
  }
</script>

<section class="page">
  <header class="page-header">
    <h1>默认串流参数</h1>
    <p class="subtitle">作为所有新设备和未单独配置设备的通用默认参数</p>
  </header>

  <div class="card">
    {#if loading}
      <p class="empty">正在加载参数定义...</p>
    {:else}
      <SchemaForm {schema} bind:values />

      <div class="actions">
        <button type="button" class="btn-ghost" onclick={handleReset}>恢复默认</button>
        <button type="button" class="btn-primary" onclick={handleSave}>保存更改</button>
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