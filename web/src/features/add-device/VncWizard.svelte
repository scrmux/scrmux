<script lang="ts">
  import { createVncDeviceApi } from '../../lib/api/onboarding';
  import { devicesStore } from '../../lib/stores/devices.svelte';
  import { toast } from '../../lib/stores/toast.svelte';
  import {i18n} from '../../lib/stores/i18n.svelte';

  let { onClose }: { onClose: () => void } = $props();

  let displayName = $state('');
  let ip = $state('');
  let port = $state(5900);
  let password = $state('');
  let saving = $state(false);
  let errorMsg = $state('');

  async function handleSubmit(e: SubmitEvent) {
    e.preventDefault();
    errorMsg = '';

    if (!ip.trim()) {
      errorMsg = i18n.t('wizard.vnc_ip_required');
      return;
    }
    if (!port || port < 1 || port > 65535) {
      errorMsg = i18n.t('common.port_range_error');
      return;
    }

    saving = true;
    try {
      await createVncDeviceApi({
        displayName: displayName.trim() || `${ip.trim()}:${port}`,
        ip: ip.trim(),
        port: Number(port),
        password,
      });
      await devicesStore.refresh(true);
      toast.show(i18n.t('wizard.vnc_created'), 'success');
      onClose();
    } catch (err) {
      errorMsg = err instanceof Error ? err.message : i18n.t('common.create_failed');
    } finally {
      saving = false;
    }
  }
</script>

<form class="vnc-form" onsubmit={handleSubmit}>
  {#if errorMsg}
    <div class="alert" role="alert">
      <span class="icon">error</span>
      <span>{errorMsg}</span>
    </div>
  {/if}

  <label class="field">
    <span>{i18n.t('common.display_name')}</span>
    <input type="text" bind:value={displayName} placeholder={i18n.t('common.display_name_example')} disabled={saving} />
  </label>

  <div class="grid">
    <label class="field">
      <span>{i18n.t('wizard.host_ip')}</span>
      <input type="text" bind:value={ip} placeholder={i18n.t('common.ip_example')} disabled={saving} />
    </label>
    <label class="field">
      <span>{i18n.t('common.port')}</span>
      <input type="number" bind:value={port} min={1} max={65535} disabled={saving} />
    </label>
  </div>

  <label class="field">
    <span>{i18n.t('wizard.vnc_password_optional')}</span>
    <input type="password" bind:value={password} placeholder={i18n.t('wizard.vnc_password_placeholder')} disabled={saving} />
  </label>

  <div class="actions">
    <button type="button" class="btn-secondary" onclick={onClose}>{i18n.t('common.cancel')}</button>
    <button type="submit" class="btn-primary" disabled={saving}>
      {saving ? i18n.t('common.creating') : i18n.t('wizard.vnc_create_btn')}
    </button>
  </div>
</form>

<style>
  .vnc-form { display: flex; flex-direction: column; gap: 14px; }
  .alert {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 9px 12px;
    border-radius: 9px;
    background: var(--danger-soft);
    color: var(--danger);
    font-size: 13px;
  }
  .grid { display: grid; grid-template-columns: 2fr 1fr; gap: 10px; }
  .field {
    display: flex;
    flex-direction: column;
    gap: 5px;
    font-size: 12px;
    color: var(--text-secondary);
    input {
      height: 36px;
      padding: 0 10px;
      border-radius: 8px;
      border: 1px solid var(--border-strong);
      background: var(--bg-canvas);
      color: var(--text-primary);
      font-size: 13px;
      outline: none;
      &:focus { border-color: var(--accent); }
    }
  }
  .actions { display: flex; justify-content: flex-end; gap: 8px; margin-top: 6px; }
  .btn-primary, .btn-secondary { height: 36px; padding: 0 14px; border-radius: 9px; font-size: 13px; font-weight: 500; }
  .btn-primary { background: var(--accent); color: var(--accent-fg); &:disabled { opacity: 0.55; } }
  .btn-secondary { background: var(--bg-canvas); border: 1px solid var(--border-strong); color: var(--text-primary); }
</style>