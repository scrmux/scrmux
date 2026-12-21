<script lang="ts">
  import Modal from './Modal.svelte';
  import SchemaForm from './SchemaForm.svelte';
  import { configStore, normalizeDriverValues } from '../stores/config.svelte';
  import { toast } from '../stores/toast.svelte';
  import type { Device } from '../types/device';
  import { i18n } from '../stores/i18n.svelte';

  let {
    device,
    mode = 'edit',
    remoteConfig = {},
    onClose,
  }: {
    device: Device | null;
    mode?: 'edit' | 'remote';
    remoteConfig?: Record<string, string>;
    onClose: () => void;
  } = $props();

  let loading = $state(false);
  let universalOverrides = $state<Record<string, unknown>>({});
  let driverValues = $state<Record<string, unknown>>({});

  const uniSchema = $derived(configStore.schemas.get('universal') || []);
  const drvSchema = $derived(
    device ? configStore.schemas.get(device.device_type.toLowerCase()) || [] : []
  );
  const globalFallbackValues = $derived(configStore.getUniversalDefaults());

  // 远端配置只读视图的分组数据（对齐原 openRemoteConfigModal）
  const remoteUniSchema = $derived(
    uniSchema.filter((p) => p.name === 'video_codec' || p.name === 'audio_codec')
  );
  const remoteDriverValues = $derived(
    device ? normalizeDriverValues(device.device_type.toLowerCase(), drvSchema, remoteConfig) : {}
  );
  const remoteExtraEntries = $derived.by(() => {
    const known = new Set([...uniSchema.map((p) => p.name), ...drvSchema.map((p) => p.name)]);
    return Object.entries(remoteConfig || {}).filter(([k]) => !known.has(k));
  });

  $effect(() => {
    if (!device) return;
    let cancelled = false;
    loading = true;

    Promise.all([
      configStore.ensureSchema('universal'),
      configStore.ensureSchema(device.device_type),
    ]).then(() => {
      if (cancelled || !device) return;
      const entry = configStore.getDeviceEntry(device.device_uuid);
      // 通用区仅回填本设备的显式覆盖值，留空项自动继承全局设置
      universalOverrides = { ...entry.universal };
      // 驱动区回填设备值或驱动默认值
      driverValues = { ...configStore.getDriverFormValues(device.device_uuid, device.device_type) };
      loading = false;
    });

    return () => {
      cancelled = true;
    };
  });

  function handleSave() {
    if (!device) return;
    configStore.saveDeviceConfig(
      device.device_uuid,
      { ...universalOverrides },
      { ...driverValues }
    );
    toast.show(i18n.t('devices.config_saved'), 'success');
    onClose();
  }

  function handleReset() {
    if (!device) return;
    configStore.resetDeviceConfig(device.device_uuid);
    universalOverrides = {};
    driverValues = { ...configStore.getDriverFormValues(device.device_uuid, device.device_type) };
    toast.show(i18n.t('devices.config_reset'));
  }
</script>

<Modal
  open={Boolean(device)}
  title={mode === 'remote'
    ? `Remote · ${device?.device_display_name || device?.device_id || ''}`
    : `Configure · ${device?.device_display_name || device?.device_id || ''}`}
  width="560px"
  {onClose}
>
  {#if loading}
    <p class="empty">Loading...</p>
  {:else if mode === 'remote'}
    <div class="sections">
      {#if remoteUniSchema.length > 0}
        <section>
          <h3>{i18n.t('devices.config_universal_readonly')}</h3>
          <SchemaForm schema={remoteUniSchema} values={remoteConfig} readonly />
        </section>
      {/if}

      {#if drvSchema.length > 0}
        <section>
          <h3>{device?.device_type?.toUpperCase()} {i18n.t('devices.config_driver_readonly')}</h3>
          <SchemaForm schema={drvSchema} values={remoteDriverValues} readonly />
        </section>
      {/if}

      {#if remoteExtraEntries.length > 0}
        <section>
          <h3>{i18n.t('devices.config_runtime_title')}</h3>
          <div class="remote-list">
            {#each remoteExtraEntries as [k, v] (k)}
              <div class="kv">
                <span class="k">{k}</span>
                <span class="v">{v}</span>
              </div>
            {/each}
          </div>
        </section>
      {/if}
    </div>
  {:else}
    <div class="sections">
      <section>
        <h3>{i18n.t('devices.config_universal_title')}</h3>
        <SchemaForm
          schema={uniSchema}
          bind:values={universalOverrides}
          allowEmptyInherit={true}
          {globalFallbackValues}
        />
      </section>

      {#if drvSchema.length > 0}
        <section>
          <h3>{device?.device_type?.toUpperCase()} {i18n.t('devices.config_driver_title')}</h3>
          <SchemaForm schema={drvSchema} bind:values={driverValues} />
        </section>
      {/if}
    </div>
  {/if}

  {#snippet footer()}
    {#if mode === 'edit'}
      <button type="button" class="btn-ghost" onclick={handleReset}>{i18n.t('common.reset_defaults')}</button>
      <div class="spacer"></div>
      <button type="button" class="btn-secondary" onclick={onClose}>{i18n.t('common.cancel')}</button>
      <button type="button" class="btn-primary" onclick={handleSave}>{i18n.t('common.save')}</button>
    {:else}
      <button type="button" class="btn-secondary" onclick={onClose}>{i18n.t('common.close')}</button>
    {/if}
  {/snippet}
</Modal>

<style>
  .sections { display: flex; flex-direction: column; gap: 20px; }
  h3 {
    margin: 0 0 10px;
    font-size: 12px;
    font-weight: 600;
    text-transform: uppercase;
    letter-spacing: 0.04em;
    color: var(--text-muted);
  }

  .remote-list { display: flex; flex-direction: column; gap: 8px; }
  .kv {
    display: flex;
    justify-content: space-between;
    padding: 9px 12px;
    border-radius: 8px;
    background: var(--bg-canvas);
    border: 1px solid var(--border);
    font-size: 13px;
  }
  .k { color: var(--text-secondary); }
  .v { font-family: ui-monospace, SFMono-Regular, monospace; color: var(--text-primary); }
  .empty { margin: 0; font-size: 13px; color: var(--text-muted); }

  .spacer { flex: 1; }

  .btn-primary,
  .btn-secondary,
  .btn-ghost {
    height: 36px;
    padding: 0 14px;
    border-radius: 9px;
    font-size: 13px;
    font-weight: 500;
  }
  .btn-primary { background: var(--accent); color: var(--accent-fg); }
  .btn-secondary { background: var(--bg-canvas); border: 1px solid var(--border); color: var(--text-primary); }
  .btn-ghost { color: var(--text-secondary); &:hover { color: var(--text-primary); } }
</style>