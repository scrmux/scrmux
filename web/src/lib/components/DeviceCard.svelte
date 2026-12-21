<script lang="ts">
  import type { Device, StreamingStatus } from '../types/device';
  import { i18n } from '../stores/i18n.svelte';

  let {
    device,
    status,
    configSummary,
    ignored = false,
    removing = false,
    onStream,
    onConfigure,
    onRemoteConfig,
    onRename,
    onToggleIgnore,
    onRemove,
  }: {
    device: Device;
    status?: StreamingStatus;
    configSummary?: string;
    ignored?: boolean;
    removing?: boolean;
    onStream: (device: Device) => void;
    onConfigure: (device: Device) => void;
    onRemoteConfig: (device: Device) => void;
    onRename: (device: Device) => void;
    onToggleIgnore: (device: Device) => void;
    onRemove: (device: Device) => void;
  } = $props();

  let menuOpen = $state(false);
  let menuWrap: HTMLDivElement | undefined = $state();

  const isStreaming = $derived(Boolean(status?.streaming));
  const isOnline = $derived(
    isStreaming || (device.device_availability || '').toLowerCase() === 'online'
  );
  const displayName = $derived(
    device.device_display_name || device.device_id || device.device_uuid
  );

  const deviceIcon = $derived.by(() => {
    const t = (device.device_type || '').toLowerCase();
    if (t === 'gamestream') return 'sports_esports';
    if (['linux', 'xvfb', 'windows', 'desktop', 'vnc'].includes(t)) return 'desktop_windows';
    return 'smartphone';
  });

  const subLine = $derived.by(() => {
    const endpoints = [device.device_ip, device.device_ipv6]
      .filter((ip): ip is string => Boolean(ip && ip !== '0'))
      .map((ip) =>
        device.device_port ? `${ip.includes(':') ? `[${ip}]` : ip}:${device.device_port}` : ip
      );
    return [device.device_id, ...endpoints].filter(Boolean).join(' · ');
  });

  const metaLine = $derived.by(() => {
    const cfg = status?.config || {};
    const parts: string[] = [];
    if (cfg.protocol_transport || cfg.transport_protocol) {
      parts.push(String(cfg.protocol_transport || cfg.transport_protocol).toUpperCase());
    }
    if (cfg.video_codec) parts.push(String(cfg.video_codec).toUpperCase());
    if (cfg.audio_codec) parts.push(String(cfg.audio_codec).toUpperCase());
    if (cfg.video_bit_rate) parts.push(String(cfg.video_bit_rate));
    if (parts.length) return parts.join(' · ');
    return configSummary || i18n.t('devices.default_config')
  });

  function handleWindowClick(e: MouseEvent) {
    if (menuOpen && menuWrap && !menuWrap.contains(e.target as Node)) {
      menuOpen = false;
    }
  }
</script>

<svelte:window onclick={handleWindowClick} />

<article class={['card', { ignored, streaming: isStreaming }]}>
  <div class="card-top">
    <div class="identity">
      <div class="avatar">
        <span class="icon">{deviceIcon}</span>
        <span
          class={['status-dot', { live: isStreaming, online: !isStreaming && isOnline }]}
          title={isStreaming ? i18n.t('devices.status_streaming') : device.device_availability || 'unknown'}
        ></span>
      </div>

      <div class="titles">
        <h3 title={displayName}>{displayName}</h3>
        <div class="tags">
          <span class="type-tag">{device.device_type || 'unknown'}</span>
          {#if isStreaming}
            <span class="live-tag">{i18n.t('devices.status_streaming')}</span>
          {:else if device.device_availability}
            <span class="state-text">{device.device_availability}</span>
          {/if}
          {#if device.device_adb_state === 'unauthorized'}
            <span class="warn-tag">{i18n.t('devices.adb_unauthorized')}</span>
          {/if}
        </div>
        {#if subLine}
          <p class="subline" title={subLine}>{subLine}</p>
        {/if}
      </div>
    </div>

    <div class="card-actions" bind:this={menuWrap}>
      <button
        type="button"
        class="action-btn"
        title={i18n.t('devices.configure')}
        onclick={() => onConfigure(device)}
      >
        <span class="icon">settings</span>
      </button>

      <button
        type="button"
        class="action-btn"
        title={i18n.t('devices.more_actions')}
        aria-expanded={menuOpen}
        onclick={() => (menuOpen = !menuOpen)}
      >
        <span class="icon">more_vert</span>
      </button>

      {#if menuOpen}
        <div class="dropdown" role="menu">
          <button
            type="button"
            role="menuitem"
            onclick={() => { menuOpen = false; onRename(device); }}
          >
            <span class="icon">edit</span>
            <span>{i18n.t('devices.rename')}</span>
          </button>
          <button
            type="button"
            role="menuitem"
            onclick={() => { menuOpen = false; onToggleIgnore(device); }}
          >
            <span class="icon">{ignored ? 'visibility' : 'visibility_off'}</span>
            <span>{ignored ? i18n.t('devices.unignored') : i18n.t('devices.ignore')}</span>
          </button>
          <div class="divider"></div>
          <button
            type="button"
            role="menuitem"
            class="danger"
            disabled={removing}
            onclick={() => { menuOpen = false; onRemove(device); }}
          >
            <span class="icon">delete</span>
            <span>{i18n.t('devices.remove')}</span>
          </button>
        </div>
      {/if}
    </div>
  </div>

  <div class="meta-bar" title={device.device_pairing === 'credentials_present' ? i18n.t('wizard.gamestream_credentials_saved') : ''}>
    <span class="meta-text">{metaLine}</span>
    {#if device.device_pairing === 'credentials_present'}
      <span class="icon cred-icon" title={i18n.t('wizard.gamestream_credentials_present')}>verified_user</span>
    {/if}
  </div>

  <div class="card-footer">
    {#if isStreaming}
      <button type="button" class="btn-live" onclick={() => onStream(device)}>
        <span class="icon">cast_connected</span>
        <span>{i18n.t('devices.join_stream')}</span>
      </button>
      <button type="button" class="btn-sub" onclick={() => onRemoteConfig(device)}>
        <span class="icon">tune</span>
        <span>{i18n.t('devices.remote_config')}</span>
      </button>
    {:else}
      <button type="button" class="btn-start" onclick={() => onStream(device)}>
        <span class="icon">play_arrow</span>
        <span>{i18n.t('devices.start_stream')}</span>
      </button>
    {/if}
  </div>
</article>

<style>
  .card {
    background: var(--bg-surface);
    border: 1px solid var(--border);
    border-radius: 16px;
    padding: 16px;
    display: flex;
    flex-direction: column;
    gap: 14px;
    transition: border-color 0.15s, opacity 0.15s;

    &:hover { border-color: var(--border-strong); }
    &.streaming { border-color: rgba(52, 211, 153, 0.35); }
    &.ignored { opacity: 0.48; filter: grayscale(0.6); }
  }

  .card-top {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    gap: 8px;
  }

  .identity {
    display: flex;
    align-items: flex-start;
    gap: 12px;
    min-width: 0;
    flex: 1;
  }

  .avatar {
    position: relative;
    width: 38px;
    height: 38px;
    border-radius: 10px;
    background: var(--accent-soft);
    color: var(--accent);
    display: flex;
    align-items: center;
    justify-content: center;
    flex-shrink: 0;
  }

  .status-dot {
    position: absolute;
    right: -2px;
    bottom: -2px;
    width: 10px;
    height: 10px;
    border-radius: 50%;
    background: var(--text-muted);
    border: 2px solid var(--bg-surface);

    &.online { background: var(--success); }
    &.live {
      background: var(--success);
      box-shadow: 0 0 0 3px var(--success-soft);
    }
  }

  .titles {
    min-width: 0;
    flex: 1;

    h3 {
      margin: 0;
      font-size: 15px;
      font-weight: 600;
      white-space: nowrap;
      overflow: hidden;
      text-overflow: ellipsis;
    }
  }

  .tags {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
    margin-top: 4px;
  }

  .type-tag {
    font-size: 10px;
    font-family: ui-monospace, SFMono-Regular, monospace;
    text-transform: uppercase;
    padding: 1px 6px;
    border-radius: 5px;
    background: var(--bg-hover);
    color: var(--text-secondary);
  }

  .live-tag {
    font-size: 11px;
    font-weight: 500;
    color: var(--success);
  }

  .state-text {
    font-size: 11px;
    color: var(--text-muted);
    text-transform: capitalize;
  }

  .warn-tag {
    font-size: 11px;
    padding: 1px 6px;
    border-radius: 5px;
    background: var(--warning-soft);
    color: var(--warning);
  }

  .subline {
    margin: 5px 0 0;
    font-size: 11px;
    font-family: ui-monospace, SFMono-Regular, monospace;
    color: var(--text-muted);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .card-actions {
    position: relative;
    display: flex;
    align-items: center;
    gap: 2px;
    flex-shrink: 0;
  }

  .action-btn {
    width: 30px;
    height: 30px;
    border-radius: 8px;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    color: var(--text-secondary);

    .icon { font-size: 18px; }
    &:hover { background: var(--bg-hover); color: var(--text-primary); }
  }

  .dropdown {
    position: absolute;
    top: 34px;
    right: 0;
    min-width: 156px;
    padding: 4px;
    border-radius: 10px;
    background: var(--bg-elevated);
    border: 1px solid var(--border-strong);
    box-shadow: var(--shadow-lg);
    z-index: 20;
    display: flex;
    flex-direction: column;
    gap: 2px;

    button {
      display: flex;
      align-items: center;
      gap: 8px;
      width: 100%;
      padding: 7px 10px;
      border-radius: 7px;
      font-size: 13px;
      color: var(--text-primary);
      text-align: left;

      .icon { font-size: 17px; color: var(--text-secondary); }
      &:hover { background: var(--bg-hover); }
      &.danger {
        color: var(--danger);
        .icon { color: var(--danger); }
        &:hover { background: var(--danger-soft); }
      }
      &:disabled { opacity: 0.5; cursor: not-allowed; }
    }
  }

  .divider {
    height: 1px;
    background: var(--border);
    margin: 3px 4px;
  }

  .meta-bar {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    padding: 7px 10px;
    border-radius: 8px;
    background: var(--bg-canvas);
    border: 1px solid var(--border);
  }

  .meta-text {
    font-size: 11px;
    font-family: ui-monospace, SFMono-Regular, monospace;
    color: var(--text-secondary);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .cred-icon {
    font-size: 15px;
    color: var(--text-muted);
    flex-shrink: 0;
  }

  .card-footer {
    margin-top: auto;
    display: flex;
    gap: 8px;
  }

  .btn-start,
  .btn-live,
  .btn-sub {
    height: 38px;
    border-radius: 10px;
    font-size: 13px;
    font-weight: 500;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 6px;
    transition: background-color 0.15s, color 0.15s, border-color 0.15s;

    .icon { font-size: 18px; }
  }

  .btn-start {
    width: 100%;
    background: var(--bg-hover);
    color: var(--accent);
    border: 1px solid transparent;

    &:hover {
      background: var(--accent);
      color: var(--accent-fg);
    }
  }

  .btn-live {
    flex: 1;
    background: var(--success-soft);
    color: var(--success);
    border: 1px solid rgba(52, 211, 153, 0.35);

    &:hover {
      background: var(--success);
      color: #052e16;
    }
  }

  .btn-sub {
    padding: 0 12px;
    background: var(--bg-canvas);
    color: var(--text-secondary);
    border: 1px solid var(--border);

    &:hover {
      border-color: var(--border-strong);
      color: var(--text-primary);
    }
  }
</style>