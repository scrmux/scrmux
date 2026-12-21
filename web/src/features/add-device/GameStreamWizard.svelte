<script lang="ts">
  import {
    discoverGameStreamApi,
    pairGameStreamApi,
    type DiscoveredGameStreamHost,
  } from '../../lib/api/onboarding';
  import { devicesStore } from '../../lib/stores/devices.svelte';
  import { toast } from '../../lib/stores/toast.svelte';

  let { onClose }: { onClose: () => void } = $props();

  let scanning = $state(false);
  let hosts = $state<DiscoveredGameStreamHost[]>([]);
  let deviceId = $state('');
  let ip = $state('');
  let port = $state(47989);
  let pin = $state(generatePin());
  let pairing = $state(false);
  let errorMsg = $state('');

  function generatePin(): string {
    return String(Math.floor(1000 + Math.random() * 9000));
  }

  async function scan(signal?: AbortSignal) {
    scanning = true;
    errorMsg = '';
    try {
      hosts = await discoverGameStreamApi(signal);
    } catch (err) {
      if ((err as Error).name !== 'AbortError') {
        errorMsg = err instanceof Error ? err.message : '扫描失败';
      }
    } finally {
      scanning = false;
    }
  }

  $effect(() => {
    const ctrl = new AbortController();
    scan(ctrl.signal);
    return () => ctrl.abort();
  });

  function selectHost(h: DiscoveredGameStreamHost) {
    deviceId = h.id;
    ip = h.ip;
    port = h.port || 47989;
  }

  async function submitPair(e: SubmitEvent) {
    e.preventDefault();
    errorMsg = '';
    if (!ip.trim()) {
      errorMsg = '请先选择或填写主机 IP';
      return;
    }
    if (!/^\d{4}$/.test(pin.trim())) {
      errorMsg = 'PIN 必须为 4 位数字';
      return;
    }

    pairing = true;
    try {
      await pairGameStreamApi({
        device_id: deviceId.trim() || ip.trim(),
        device_ip: ip.trim(),
        device_port: Number(port) || 47989,
        pin: pin.trim(),
      });
      await devicesStore.refresh(true);
      toast.show('GameStream 主机配对成功', 'success');
      onClose();
    } catch (err) {
      errorMsg = err instanceof Error ? err.message : '配对失败';
    } finally {
      pairing = false;
    }
  }
</script>

<form class="gs-wizard" onsubmit={submitPair}>
  {#if errorMsg}
    <div class="alert" role="alert">
      <span class="icon">error</span>
      <span>{errorMsg}</span>
    </div>
  {/if}

  <div class="head">
    <p class="hint">选择发现的 Sunshine / Wolf / GameStream 主机或手动输入 IP，点击配对后在主机端输入下方 PIN。</p>
    <button type="button" class="btn-icon" onclick={() => scan()} disabled={scanning} title="刷新主机">
      <span class={['icon', { spin: scanning }]}>refresh</span>
    </button>
  </div>

  <div class="host-list">
    {#if scanning && hosts.length === 0}
      <p class="empty">正在扫描局域网主机...</p>
    {:else if hosts.length === 0}
      <p class="empty">未发现主机，可在下方手动输入 IP 地址。</p>
    {:else}
      {#each hosts as h (h.id + h.ip)}
        <button
          type="button"
          class={['host-item', { selected: ip === h.ip }]}
          onclick={() => selectHost(h)}
        >
          <div>
            <div class="h-name">{h.name}</div>
            <div class="h-sub">{h.ip}:{h.port}</div>
          </div>
          {#if h.paired}<span class="tag">已有凭据</span>{/if}
        </button>
      {/each}
    {/if}
  </div>

  <div class="grid">
    <label class="field">
      <span>主机 IP</span>
      <input type="text" bind:value={ip} placeholder="如 192.168.1.50" disabled={pairing} />
    </label>
    <label class="field">
      <span>端口</span>
      <input type="number" bind:value={port} disabled={pairing} />
    </label>
  </div>

  <div class="pin-box">
    <div>
      <div class="pin-label">配对 PIN 码（在 Sunshine / Wolf 界面输入）</div>
      <div class="pin-code">{pin}</div>
    </div>
    <button type="button" class="btn-secondary" disabled={pairing} onclick={() => (pin = generatePin())}>
      换一个
    </button>
  </div>

  <div class="actions">
    <button type="button" class="btn-secondary" onclick={onClose}>取消</button>
    <button type="submit" class="btn-primary" disabled={pairing}>
      {pairing ? '等待主机确认 PIN...' : '开始配对'}
    </button>
  </div>
</form>

<style>
  .gs-wizard { display: flex; flex-direction: column; gap: 14px; }
  .head { display: flex; justify-content: space-between; gap: 10px; }
  .hint { margin: 0; font-size: 13px; color: var(--text-secondary); line-height: 1.5; }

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
  }

  .host-list {
    border: 1px dashed var(--border-strong);
    border-radius: 12px;
    padding: 8px;
    background: var(--bg-canvas);
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  .empty { margin: 10px 4px; text-align: center; font-size: 12px; color: var(--text-muted); }

  .host-item {
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding: 9px 12px;
    border-radius: 9px;
    background: var(--bg-surface);
    border: 1px solid var(--border);
    text-align: left;
    &.selected { border-color: var(--accent); }
  }
  .h-name { font-size: 13px; font-weight: 500; }
  .h-sub { font-size: 11px; font-family: ui-monospace, SFMono-Regular, monospace; color: var(--text-muted); }
  .tag { font-size: 10px; padding: 2px 6px; border-radius: 999px; background: var(--accent-soft); color: var(--accent); }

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
    }
  }

  .pin-box {
    display: flex;
    align-items: center;
    justify-content: space-between;
    padding: 12px 14px;
    border-radius: 12px;
    background: var(--bg-canvas);
    border: 1px solid var(--border);
  }
  .pin-label { font-size: 11px; color: var(--text-muted); }
  .pin-code {
    font-size: 26px;
    font-weight: 700;
    letter-spacing: 0.25em;
    font-family: ui-monospace, SFMono-Regular, monospace;
    color: var(--accent);
    margin-top: 2px;
  }

  .actions { display: flex; justify-content: flex-end; gap: 8px; margin-top: 4px; }
  .btn-primary, .btn-secondary { height: 36px; padding: 0 14px; border-radius: 9px; font-size: 13px; font-weight: 500; }
  .btn-primary { background: var(--accent); color: var(--accent-fg); &:disabled { opacity: 0.55; } }
  .btn-secondary { background: var(--bg-canvas); border: 1px solid var(--border-strong); color: var(--text-primary); }

  .spin { animation: spin 1s linear infinite; }
  @keyframes spin { to { transform: rotate(360deg); } }
</style>