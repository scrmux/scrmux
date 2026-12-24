<script lang="ts">
  import { fly, slide } from 'svelte/transition';
  import {
    connectAndroidApi,
    createAndroidQRApi,
    discoverAndroidApi,
    pairAndroidCodeApi,
    pairAndroidQRApi,
    type AndroidQRChallenge,
    type DiscoveredAndroidService,
  } from '../../lib/api/onboarding';
  import { devicesStore } from '../../lib/stores/devices.svelte';
  import { toast } from '../../lib/stores/toast.svelte';
  import type { Device } from '../../lib/types/device';
  import { i18n } from '../../lib/stores/i18n.svelte';

  let {
    onClose,
    onStreamDevice,
  }: {
    onClose: () => void;
    onStreamDevice: (device: Device) => void;
  } = $props();

  type Step = 'pair' | 'connect' | 'done';
  let step = $state<Step>('pair');

  // 共享发现状态
  let scanning = $state(false);
  let discovered = $state<DiscoveredAndroidService[]>([]);
  let errorMsg = $state('');

  // Step 1: 配对状态
  let selectedPairKey = $state('');
  let pairCode = $state('');
  let pairing = $state(false);
  let qrOpen = $state(false);
  let manualPairOpen = $state(false);
  let manualPairIp = $state('');
  let manualPairPort = $state('');
  let qrChallenge = $state<AndroidQRChallenge | null>(null);
  let qrStatus = $state('');

  // Step 1 -> Step 2 传递的上下文
  let pairedIPs = $state<string[]>([]);

  // Step 2: 连接状态
  let connecting = $state(false);
  let manualConnIp = $state('');
  let manualConnPort = $state('');

  // Step 3: 已连接的设备
  let connectedDevice = $state<Device | null>(null);

  const pairingServices = $derived(
    discovered.filter((d) => d.serviceType === 'pairing' || d.serviceType === 'unknown')
  );
  const connectServices = $derived(
    discovered.filter((d) => d.serviceType === 'connect' || d.serviceType === 'unknown')
  );

  function serviceKey(s: DiscoveredAndroidService): string {
    return `${s.name}|${s.ip}:${s.port}`;
  }

  function matchesPairedHost(s: DiscoveredAndroidService): boolean {
    if (!pairedIPs.length) return false;
    return pairedIPs.some((ip) => ip === s.ip || s.addresses.includes(ip));
  }

  async function runDiscover(signal?: AbortSignal) {
    scanning = true;
    errorMsg = '';
    try {
      discovered = await discoverAndroidApi(signal);
    } catch (err) {
      if ((err as Error).name !== 'AbortError') {
        errorMsg = err instanceof Error ? err.message : '扫描失败';
      }
    } finally {
      scanning = false;
    }
  }

  // 进入配对或连接步骤时自动扫一次，切步或关闭自动中止
  $effect(() => {
    if (step !== 'pair' && step !== 'connect') return;
    const ctrl = new AbortController();
    runDiscover(ctrl.signal);
    return () => ctrl.abort();
  });

  // 展开二维码配对时自动生成挑战并轮询匹配设备，折叠/切步/关闭自动清理
  $effect(() => {
    if (step !== 'pair' || !qrOpen) {
      qrChallenge = null;
      qrStatus = '';
      return;
    }

    const ctrl = new AbortController();
    let timer: number | undefined;
    let active = true;

    (async () => {
      try {
        qrStatus = i18n.t('wizard.android_qr_generating');
        const challenge = await createAndroidQRApi(ctrl.signal);
        if (!active) return;
        qrChallenge = challenge;
        qrStatus = i18n.t('wizard.android_qr_scan_hint');

        const poll = async () => {
          if (!active) return;
          try {
            const list = await discoverAndroidApi(ctrl.signal);
            if (!active) return;
            discovered = list;
            const match = list.find(
              (s) => s.name === challenge.service || s.name.includes(challenge.service)
            );
            if (match && match.ip && match.port) {
              qrStatus = i18n.t('wizard.android_qr_found');
              await pairAndroidQRApi(
                {
                  device_ip: match.ip,
                  device_addresses: match.addresses,
                  device_port: match.port,
                  password: challenge.password,
                },
                ctrl.signal
              );
              if (!active) return;
              onPairSuccess([match.ip, ...match.addresses]);
              return;
            }
          } catch (err) {
            if ((err as Error).name === 'AbortError') return;
          }
          if (active) timer = window.setTimeout(poll, 2000);
        };

        timer = window.setTimeout(poll, 1800);
      } catch (err) {
        if ((err as Error).name !== 'AbortError') {
          qrStatus = err instanceof Error ? err.message : i18n.t('wizard.android_qr_failed');
        }
      }
    })();

    return () => {
      active = false;
      ctrl.abort();
      if (timer) window.clearTimeout(timer);
    };
  });

  function onPairSuccess(ips: string[]) {
    pairedIPs = [...new Set(ips.filter(Boolean))];
    manualConnIp = pairedIPs[0] || '';
    qrOpen = false;
    toast.show(i18n.t('wizard.android_pair_success'), 'success');
    step = 'connect';
  }

  async function submitCodePair(ip: string, port: number, addresses?: string[]) {
    errorMsg = '';
    const cleanedCode = pairCode.trim();
    if (!/^\d{6}$/.test(cleanedCode)) {
      errorMsg = i18n.t('wizard.android_pair_code_invalid');
      return;
    }
    if (!ip.trim() || !port) {
      errorMsg = i18n.t('wizard.invalid_ip_port');
      return;
    }

    pairing = true;
    try {
      await pairAndroidCodeApi({
        device_ip: ip.trim(),
        device_addresses: addresses,
        device_port: port,
        code: cleanedCode,
      });
      onPairSuccess([ip.trim(), ...(addresses || [])]);
    } catch (err) {
      errorMsg = err instanceof Error ? err.message : i18n.t('wizard.pair_failed');
    } finally {
      pairing = false;
    }
  }

  async function submitConnect(ip: string, port: number, addresses?: string[]) {
    errorMsg = '';
    if (!ip.trim() || !port) {
      errorMsg = i18n.t('wizard.invalid_ip_port');
      return;
    }

    connecting = true;
    try {
      await connectAndroidApi({
        device_ip: ip.trim(),
        device_addresses: addresses,
        device_port: port,
      });
      await devicesStore.refresh(true);
      const targetIps = [ip.trim(), ...(addresses || [])];
      connectedDevice =
        devicesStore.devices.find(
          (d) =>
            d.device_type === 'android' &&
            (targetIps.includes(d.device_ip || '') ||
              d.device_id === `${ip.trim()}:${port}`)
        ) || null;
      toast.show(i18n.t('wizard.android_connected'), 'success');
      step = 'done';
    } catch (err) {
      errorMsg = err instanceof Error ? err.message : i18n.t('wizard.connection_failed');
    } finally {
      connecting = false;
    }
  }
</script>

<div class="wizard">
  <div class="stepper">
    <span class={['step', { active: step === 'pair', done: step !== 'pair' }]}>{i18n.t('wizard.step_android_pair')}</span>
    <span class="arrow">→</span>
    <span class={['step', { active: step === 'connect', done: step === 'done' }]}>{i18n.t('wizard.step_android_connect')}</span>
    <span class="arrow">→</span>
    <span class={['step', { active: step === 'done' }]}>{i18n.t('wizard.step_android_done')}</span>
  </div>

  {#if errorMsg}
    <div class="alert" role="alert">
      <span class="icon">error</span>
      <span>{errorMsg}</span>
    </div>
  {/if}

  {#if step === 'pair'}
    <div class="stage" in:fly={{ x: 16, duration: 150 }}>
      <div class="stage-head">
        <p class="hint">{i18n.t('wizard.android_pair_hint')}</p>
        <button type="button" class="btn-icon" onclick={() => runDiscover()} disabled={scanning} title={i18n.t('common.rescan')}>
          <span class={['icon', { spin: scanning }]}>refresh</span>
        </button>
      </div>

      <div class="service-box">
        {#if scanning && pairingServices.length === 0}
          <p class="empty">{i18n.t('wizard.android_scanning_pair')}</p>
        {:else if pairingServices.length === 0}
          <p class="empty">{i18n.t('wizard.android_no_pair_service')}</p>
        {:else}
          {#each pairingServices as svc (serviceKey(svc))}
            {const key = $derived(serviceKey(svc))}
            <div class={['svc-item', { selected: selectedPairKey === key }]}>
              <button type="button" class="svc-main" onclick={() => (selectedPairKey = key)}>
                <div class="svc-title">{svc.name}</div>
                <div class="svc-sub">{svc.ip}:{svc.port}</div>
              </button>

              {#if selectedPairKey === key}
                <div class="inline-pair" transition:slide={{ duration: 140 }}>
                  <input
                    type="text"
                    inputmode="numeric"
                    maxlength={6}
                    placeholder={i18n.t('wizard.android_pair_code')}
                    bind:value={pairCode}
                  />
                  <button
                    type="button"
                    class="btn-primary"
                    disabled={pairing}
                    onclick={() => submitCodePair(svc.ip, svc.port, svc.addresses)}
                  >
                    {pairing ? i18n.t('wizard.pairing') : i18n.t('wizard.pair_btn')}
                  </button>
                </div>
              {/if}
            </div>
          {/each}
        {/if}
      </div>

      <!-- 折叠：二维码配对 -->
      <div class="accordion">
        <button type="button" class="acc-trigger" onclick={() => (qrOpen = !qrOpen)}>
          <span class="icon">{qrOpen ? 'expand_more' : 'chevron_right'}</span>
          <span>{i18n.t('wizard.android_pair_use_qr')}</span>
        </button>
        {#if qrOpen}
          <div class="acc-body qr-box" transition:slide={{ duration: 150 }}>
            {#if qrChallenge?.image}
              <img src={qrChallenge.image} alt="Android Pair QR" class="qr-img" />
            {/if}
            <p class="qr-status">{qrStatus}</p>
          </div>
        {/if}
      </div>

      <!-- 折叠：手动输入配对地址 -->
      <div class="accordion">
        <button type="button" class="acc-trigger" onclick={() => (manualPairOpen = !manualPairOpen)}>
          <span class="icon">{manualPairOpen ? 'expand_more' : 'chevron_right'}</span>
          <span>{i18n.t('wizard.android_pair_manual')}</span>
        </button>
        {#if manualPairOpen}
          <div class="acc-body manual-grid" transition:slide={{ duration: 150 }}>
            <input type="text" placeholder={i18n.t('wizard.device_ip_example')} bind:value={manualPairIp} />
            <input type="number" placeholder={i18n.t('wizard.android_pair_port')} bind:value={manualPairPort} />
            <input type="text" inputmode="numeric" maxlength={6} placeholder={i18n.t('wizard.android_pair_code')} bind:value={pairCode} />
            <button
              type="button"
              class="btn-primary"
              disabled={pairing}
              onclick={() => submitCodePair(manualPairIp, Number(manualPairPort))}
            >
              {pairing ? i18n.t('wizard.pairing') : i18n.t('wizard.pair_start')}
            </button>
          </div>
        {/if}
      </div>

      <div class="skip-bar">
        <button type="button" class="link-btn" onclick={() => { errorMsg = ''; step = 'connect'; }}>
          {i18n.t('wizard.android_skip_to_connect')}
        </button>
      </div>
    </div>
  {:else if step === 'connect'}
    <div class="stage" in:fly={{ x: 16, duration: 150 }}>
      <div class="stage-head">
        <p class="hint">
          {#if pairedIPs.length}
            {i18n.t('wizard.android_paired_status')}
          {:else}
            {i18n.t('wizard.android_connect_hint')}
          {/if}
        </p>
        <button type="button" class="btn-icon" onclick={() => runDiscover()} disabled={scanning} title="重新扫描">
          <span class={['icon', { spin: scanning }]}>refresh</span>
        </button>
      </div>

      <div class="service-box">
        {#if scanning && connectServices.length === 0}
          <p class="empty">{i18n.t('wizard.android_scanning_connect')}</p>
        {:else if connectServices.length === 0}
          <p class="empty">{i18n.t('wizard.android_no_connect_service')}</p>
        {:else}
          {#each connectServices as svc (serviceKey(svc))}
            {const matched = $derived(matchesPairedHost(svc))}
            <div class={['svc-item row-flex', { highlighted: matched }]}>
              <div class="svc-main-static">
                <div class="svc-title">
                  {svc.name}
                  {#if matched}<span class="match-tag">刚配对</span>{/if}
                </div>
                <div class="svc-sub">{svc.ip}:{svc.port}</div>
              </div>
              <button
                type="button"
                class="btn-primary"
                disabled={connecting}
                onclick={() => submitConnect(svc.ip, svc.port, svc.addresses)}
              >
                {connecting ? i18n.t('common.connecting') : i18n.t('wizard.connect_btn')}
              </button>
            </div>
          {/each}
        {/if}
      </div>

      <div class="manual-connect">
        <div class="section-title">{i18n.t('wizard.android_manual_connect')}</div>
        <div class="manual-grid">
          <input type="text" placeholder={i18n.t('wizard.device_ip')} bind:value={manualConnIp} />
          <input type="number" placeholder={i18n.t('wizard.android_debug_port_hint')} bind:value={manualConnPort} />
          <button
            type="button"
            class="btn-secondary"
            disabled={connecting}
            onclick={() => submitConnect(manualConnIp, Number(manualConnPort) || 5555)}
          >
            {connecting ? i18n.t('common.connecting') : i18n.t('wizard.android_manual_connect')}
          </button>
        </div>
      </div>

      <div class="skip-bar">
        <button type="button" class="link-btn" onclick={() => { errorMsg = ''; step = 'pair'; }}>
          {i18n.t('wizard.android_back_to_pair')}
        </button>
      </div>
    </div>
  {:else}
    <div class="stage done-stage" in:fly={{ x: 16, duration: 150 }}>
      <span class="icon ok-icon">check_circle</span>
      <h3>{i18n.t('wizard.android_ready_title')}</h3>
      <p class="hint">{i18n.t('wizard.android_ready_hint')}</p>
      <div class="done-actions">
        {#if connectedDevice}
          <button
            type="button"
            class="btn-primary"
            onclick={() => {
              const target = connectedDevice!;
              onClose();
              onStreamDevice(target);
            }}
          >
            <span class="icon">play_arrow</span>
            <span>{i18n.t('wizard.android_stream_now')}</span>
          </button>
        {/if}
        <button type="button" class="btn-secondary" onclick={onClose}>{i18n.t('common.done')}</button>
      </div>
    </div>
  {/if}
</div>

<style>
  .wizard { display: flex; flex-direction: column; gap: 14px; }

  .stepper {
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: 12px;
    color: var(--text-muted);
    padding-bottom: 10px;
    border-bottom: 1px solid var(--border);
  }
  .step {
    padding: 3px 9px;
    border-radius: 999px;
    &.active { background: var(--accent-soft); color: var(--accent); font-weight: 600; }
    &.done { color: var(--success); }
  }

  .alert {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 9px 12px;
    border-radius: 9px;
    background: var(--danger-soft);
    color: var(--danger);
    font-size: 13px;
    .icon { font-size: 18px; }
  }

  .stage { display: flex; flex-direction: column; gap: 12px; }
  .stage-head { display: flex; align-items: flex-start; justify-content: space-between; gap: 10px; }
  .hint { margin: 0; font-size: 13px; color: var(--text-secondary); line-height: 1.5; }

  .btn-icon {
    width: 34px;
    height: 34px;
    border-radius: 8px;
    border: 1px solid var(--border);
    color: var(--text-secondary);
    display: inline-flex;
    align-items: center;
    justify-content: center;
    flex-shrink: 0;
    &:hover { color: var(--text-primary); border-color: var(--border-strong); }
  }

  .service-box {
    border: 1px dashed var(--border-strong);
    border-radius: 12px;
    padding: 10px;
    display: flex;
    flex-direction: column;
    gap: 8px;
    background: var(--bg-canvas);
  }
  .empty { margin: 12px 6px; text-align: center; font-size: 12px; color: var(--text-muted); line-height: 1.5; }

  .svc-item {
    border: 1px solid var(--border);
    border-radius: 10px;
    background: var(--bg-surface);
    padding: 10px 12px;
    &.selected, &.highlighted { border-color: var(--accent); }
    &.row-flex { display: flex; align-items: center; justify-content: space-between; gap: 10px; }
  }
  .svc-main { width: 100%; text-align: left; }
  .svc-main-static { min-width: 0; flex: 1; }
  .svc-title { font-size: 13px; font-weight: 500; display: flex; align-items: center; gap: 6px; }
  .svc-sub { font-size: 11px; font-family: ui-monospace, SFMono-Regular, monospace; color: var(--text-muted); margin-top: 2px; }

  .match-tag {
    font-size: 10px;
    padding: 1px 6px;
    border-radius: 999px;
    background: var(--success-soft);
    color: var(--success);
  }

  .inline-pair {
    display: flex;
    gap: 8px;
    margin-top: 10px;
    padding-top: 10px;
    border-top: 1px solid var(--border);
    input { flex: 1; }
  }

  .accordion { border-top: 1px solid var(--border); padding-top: 8px; }
  .acc-trigger {
    width: 100%;
    display: flex;
    align-items: center;
    gap: 6px;
    font-size: 13px;
    font-weight: 500;
    color: var(--text-secondary);
    padding: 4px 0;
    &:hover { color: var(--text-primary); }
  }
  .acc-body { padding-top: 10px; }

  .qr-box { display: flex; flex-direction: column; align-items: center; gap: 10px; }
  .qr-img { width: 180px; height: 180px; border-radius: 12px; background: #fff; padding: 8px; }
  .qr-status { margin: 0; font-size: 12px; color: var(--text-secondary); text-align: center; }

  .manual-connect {
    border-top: 1px solid var(--border);
    padding-top: 12px;
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .section-title { font-size: 12px; font-weight: 600; color: var(--text-muted); }

  .manual-grid {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 8px;
    button { grid-column: span 2; }
  }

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

  .btn-primary, .btn-secondary {
    height: 36px;
    padding: 0 14px;
    border-radius: 9px;
    font-size: 13px;
    font-weight: 500;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 6px;
  }
  .btn-primary { background: var(--accent); color: var(--accent-fg); &:disabled { opacity: 0.55; } }
  .btn-secondary { background: var(--bg-canvas); border: 1px solid var(--border-strong); color: var(--text-primary); }

  .skip-bar { display: flex; justify-content: flex-end; padding-top: 4px; }
  .link-btn { font-size: 12px; color: var(--accent); &:hover { text-decoration: underline; } }

  .done-stage { align-items: center; text-align: center; padding: 20px 8px; }
  .ok-icon { font-size: 46px; color: var(--success); }
  .done-stage h3 { margin: 4px 0 0; font-size: 17px; }
  .done-actions { display: flex; gap: 10px; margin-top: 12px; }

  .spin { animation: spin 1s linear infinite; }
  @keyframes spin { to { transform: rotate(360deg); } }
</style>
