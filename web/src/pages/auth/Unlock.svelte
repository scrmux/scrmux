<script lang="ts">
  import AuthLayout from './AuthLayout.svelte';
  import { getSafeRedirectTarget, unlockWithPinApi } from '../../lib/api/auth';
  import { toast } from '../../lib/stores/toast.svelte';

  let pin = $state('');
  let errorMsg = $state('');
  let leftTries = $state<number | null>(null);
  let lockUntilMs = $state<number | null>(null);
  let remainingSec = $state(0);
  let submitting = $state(false);
  let pinInput = $state<HTMLInputElement>();

  const isLocked = $derived(remainingSec > 0);

  $effect(() => {
    pinInput?.focus();
  });

  // 根据 lockUntil 自动维护 1 秒倒计时，弹窗/页面卸载自动清理
  $effect(() => {
    if (!lockUntilMs) {
      remainingSec = 0;
      return;
    }

    const tick = () => {
      const diff = Math.ceil((lockUntilMs! - Date.now()) / 1000);
      if (diff <= 0) {
        remainingSec = 0;
        lockUntilMs = null;
      } else {
        remainingSec = diff;
      }
    };

    tick();
    const timer = window.setInterval(tick, 1000);
    return () => window.clearInterval(timer);
  });

  function formatCountdown(sec: number): string {
    const m = Math.floor(sec / 60);
    const s = sec % 60;
    return m > 0 ? `${m} 分 ${String(s).padStart(2, '0')} 秒` : `${s} 秒`;
  }

  async function handleSubmit(e: SubmitEvent) {
    e.preventDefault();
    if (isLocked || submitting) return;
    errorMsg = '';

    if (!pin.trim()) {
      errorMsg = '请输入 PIN 码';
      return;
    }

    submitting = true;
    try {
      const { status, data } = await unlockWithPinApi(pin);

      if (status === 200 && data.result === 'success') {
        toast.show('解锁成功', 'success');
        window.location.replace(getSafeRedirectTarget());
        return;
      }

      leftTries = typeof data.leftTries === 'number' ? data.leftTries : null;

      if (data.lockUntil) {
        const parsed = Date.parse(data.lockUntil);
        if (!Number.isNaN(parsed) && parsed > Date.now()) {
          lockUntilMs = parsed;
        }
      }

      if (status === 429) {
        errorMsg = data.message || '尝试次数过多，服务处于全局冷却中';
      } else if (data.result === 'failed') {
        errorMsg = data.message || 'PIN 码错误';
      } else {
        errorMsg = data.message || '无法使用 PIN 解锁';
      }

      pin = '';
      pinInput?.focus();
    } catch (err) {
      errorMsg = err instanceof Error ? err.message : '网络请求失败';
    } finally {
      submitting = false;
    }
  }
</script>

<AuthLayout title="PIN 快捷解锁" subtitle="受信任局域网快捷访问（有效期 2 小时，不含账户管理权限）">
  <form class="form" onsubmit={handleSubmit}>
    {#if errorMsg || isLocked}
      <div class={['alert', { warning: isLocked }]} role="alert">
        <span class="icon">{isLocked ? 'timer' : 'error'}</span>
        <div class="alert-body">
          {#if errorMsg}
            <div>{errorMsg}</div>
          {/if}
          {#if isLocked}
            <div>请在 {formatCountdown(remainingSec)} 后重试</div>
          {:else if leftTries !== null && leftTries > 0}
            <div>剩余尝试次数：{leftTries}</div>
          {/if}
        </div>
      </div>
    {/if}

    <label class="field">
      <span>PIN 码</span>
      <input
        bind:this={pinInput}
        type="password"
        inputmode="numeric"
        bind:value={pin}
        autocomplete="one-time-code"
        placeholder="输入局域网解锁 PIN"
        disabled={submitting || isLocked}
      />
    </label>

    <button type="submit" class="btn-primary" disabled={submitting || isLocked}>
      {#if isLocked}
        已锁定 ({formatCountdown(remainingSec)})
      {:else if submitting}
        验证中...
      {:else}
        解锁
      {/if}
    </button>
  </form>

  <div class="alt-entry">
    <a href="/login?account=1">使用管理员账号 / Passkey 登录 →</a>
  </div>
</AuthLayout>

<style>
  .form { display: flex; flex-direction: column; gap: 14px; }

  .alert {
    display: flex;
    align-items: flex-start;
    gap: 8px;
    padding: 10px 12px;
    border-radius: 10px;
    background: var(--danger-soft);
    color: var(--danger);
    font-size: 13px;
    line-height: 1.45;
    .icon { font-size: 18px; flex-shrink: 0; margin-top: 1px; }

    &.warning {
      background: var(--warning-soft);
      color: var(--warning);
    }
  }

  .alert-body { display: flex; flex-direction: column; gap: 2px; }

  .field {
    display: flex;
    flex-direction: column;
    gap: 6px;
    font-size: 13px;
    color: var(--text-secondary);

    input {
      height: 42px;
      padding: 0 12px;
      border-radius: 10px;
      border: 1px solid var(--border-strong);
      background: var(--bg-canvas);
      color: var(--text-primary);
      font-size: 16px;
      letter-spacing: 0.14em;
      text-align: center;
      outline: none;

      &:focus { border-color: var(--accent); }
      &:disabled { opacity: 0.55; }
    }
  }

  .btn-primary {
    margin-top: 4px;
    width: 100%;
    height: 40px;
    border-radius: 10px;
    background: var(--accent);
    color: var(--accent-fg);
    font-size: 14px;
    font-weight: 500;
    &:hover:not(:disabled) { opacity: 0.92; }
    &:disabled { opacity: 0.55; cursor: not-allowed; }
  }

  .alt-entry {
    margin-top: 20px;
    padding-top: 16px;
    border-top: 1px solid var(--border);
    text-align: center;

    a {
      font-size: 13px;
      color: var(--accent);
      text-decoration: none;
      &:hover { text-decoration: underline; }
    }
  }
</style>