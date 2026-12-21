<script lang="ts">
  import Modal from './Modal.svelte';
  import { pluginsStore } from '../stores/plugins.svelte';
  import type { PersistedExternalPlugin, PluginSettingField } from '../types/plugin';
  import { i18n } from '../stores/i18n.svelte';
  let {
    record,
    onClose,
  }: {
    record: PersistedExternalPlugin | null;
    onClose: () => void;
  } = $props();

  let values = $state<Record<string, unknown>>({});

  const fields = $derived<PluginSettingField[]>(record?.manifest?.settings || []);

  $effect(() => {
    if (!record) return;
    const saved = pluginsStore.getPluginSettingsData(record.id);
    const next: Record<string, unknown> = {};
    for (const f of fields) {
      next[f.key] = saved[f.key] !== undefined ? saved[f.key] : (f.default ?? '');
    }
    values = next;
  });

  function handleSave() {
    if (!record) return;
    pluginsStore.savePluginSettingsData(record.id, { ...values });
    onClose();
  }

  function handleReset() {
    if (!record) return;
    const defaults = pluginsStore.resetPluginSettingsData(record.id);
    const next: Record<string, unknown> = {};
    for (const f of fields) {
      next[f.key] = defaults[f.key] !== undefined ? defaults[f.key] : (f.default ?? '');
    }
    values = next;
  }
</script>

<Modal
  open={Boolean(record)}
  title={`Configure · ${record?.manifest?.name || record?.id || ''}`}
  width="520px"
  {onClose}
>
  {#if fields.length === 0}
    <p class="empty">{i18n.t('store.no_settings')}</p>
  {:else}
    <div class="fields">
      {#each fields as field (field.key)}
        {const hasOptions = $derived(Array.isArray(field.options) && field.options.length > 0)}
        <div class="field-row">
          <div class="meta">
            <label for={`pset-${field.key}`}>{field.label || field.key}</label>
            {#if field.description}
              <p class="desc">{field.description}</p>
            {/if}
          </div>

          <div class="ctrl">
            {#if field.type === 'boolean'}
              <input
                id={`pset-${field.key}`}
                type="checkbox"
                class="switch"
                checked={Boolean(values[field.key])}
                onchange={(e) => {
                  values[field.key] = (e.currentTarget as HTMLInputElement).checked;
                }}
              />
            {:else if hasOptions}
              <select
                id={`pset-${field.key}`}
                value={String(values[field.key] ?? '')}
                onchange={(e) => {
                  values[field.key] = (e.currentTarget as HTMLSelectElement).value;
                }}
              >
                {#each field.options! as opt (typeof opt === 'object' ? String(opt.value) : String(opt))}
                  {const val = $derived(typeof opt === 'object' ? String(opt.value) : String(opt))}
                  {const lbl = $derived(typeof opt === 'object' ? String(opt.label ?? opt.value) : String(opt))}
                  <option value={val}>{lbl}</option>
                {/each}
              </select>
            {:else if field.type === 'textarea'}
              <textarea
                id={`pset-${field.key}`}
                rows={3}
                placeholder={field.placeholder || ''}
                value={String(values[field.key] ?? '')}
                oninput={(e) => {
                  values[field.key] = (e.currentTarget as HTMLTextAreaElement).value;
                }}
              ></textarea>
            {:else if field.type === 'number' || field.type === 'range' || field.type === 'slider'}
              <input
                id={`pset-${field.key}`}
                type="number"
                min={field.min}
                max={field.max}
                step={field.step}
                value={String(values[field.key] ?? '')}
                oninput={(e) => {
                  const raw = (e.currentTarget as HTMLInputElement).value;
                  values[field.key] = raw === '' ? '' : Number(raw);
                }}
              />
            {:else}
              <input
                id={`pset-${field.key}`}
                type={field.type === 'password' ? 'password' : field.type === 'color' ? 'color' : 'text'}
                placeholder={field.placeholder || ''}
                value={String(values[field.key] ?? '')}
                oninput={(e) => {
                  values[field.key] = (e.currentTarget as HTMLInputElement).value;
                }}
              />
            {/if}
          </div>
        </div>
      {/each}
    </div>
  {/if}

  {#snippet footer()}
    <button type="button" class="btn-ghost" onclick={handleReset}>恢复默认</button>
    <div class="spacer"></div>
    <button type="button" class="btn-secondary" onclick={onClose}>取消</button>
    <button type="button" class="btn-primary" onclick={handleSave}>保存</button>
  {/snippet}
</Modal>

<style>
  .empty { margin: 0; font-size: 13px; color: var(--text-muted); }
  .fields { display: flex; flex-direction: column; gap: 12px; }
  .field-row {
    display: flex;
    flex-direction: column;
    gap: 8px;
    padding: 12px;
    border-radius: 10px;
    background: var(--bg-canvas);
    border: 1px solid var(--border);
  }
  .meta label { font-size: 13px; font-weight: 500; }
  .desc { margin: 2px 0 0; font-size: 11px; color: var(--text-muted); line-height: 1.4; }

  input[type='text'],
  input[type='password'],
  input[type='number'],
  select,
  textarea {
    width: 100%;
    padding: 8px 10px;
    border-radius: 8px;
    border: 1px solid var(--border-strong);
    background: var(--bg-surface);
    color: var(--text-primary);
    font-size: 13px;
    font-family: inherit;
    outline: none;
    &:focus { border-color: var(--accent); }
  }

  .switch {
    appearance: none;
    width: 38px;
    height: 22px;
    border-radius: 999px;
    background: var(--border-strong);
    position: relative;
    cursor: pointer;
    &::after {
      content: '';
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
      &::after { transform: translateX(16px); }
    }
  }

  .spacer { flex: 1; }
  .btn-primary, .btn-secondary, .btn-ghost {
    height: 36px;
    padding: 0 14px;
    border-radius: 9px;
    font-size: 13px;
    font-weight: 500;
  }
  .btn-primary { background: var(--accent); color: var(--accent-fg); }
  .btn-secondary { background: var(--bg-canvas); border: 1px solid var(--border-strong); color: var(--text-primary); }
  .btn-ghost { color: var(--text-secondary); &:hover { color: var(--text-primary); } }
</style>
