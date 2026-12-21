<script lang="ts">
  import AuthLayout from './AuthLayout.svelte';
  import { getSafeRedirectTarget, unlockWithPinApi } from '../../lib/api/auth';
  import { toast } from '../../lib/stores/toast.svelte';
  import { i18n } from '../../lib/stores/i18n.svelte';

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
    return m > 0 ? `${m} m ${String(s).padStart(2, '0')} s` : `${s} s`;
  }

  async function handleSubmit(e: SubmitEvent) {
    e.preventDefault();
    if (isLocked || submitting) return;
    errorMsg = '';

    if (!pin.trim()) {
      errorMsg = i18n.t('auth.pin_required');
      return;
    }

    submitting = true;
    try {
      const { status, data } = await unlockWithPinApi(pin);

      if (status === 200 && data.result === 'success') {
        toast.show(i18n.t('auth.pin_unlocked'), 'success');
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
        errorMsg = data.message || i18n.t('auth.pin_too_many_attempts');
      } else if (data.result === 'failed') {
        errorMsg = data.message || i18n.t('auth.pin_incorrect');
      } else {
        errorMsg = data.message || i18n.t('auth.pin_unavailable');
      }

      pin = '';
      pinInput?.focus();
    } catch (err) {
      errorMsg = err instanceof Error ? err.message : i18n.t('common.network_error');
    } finally {
      submitting = false;
    }
  }
</script>

<AuthLayout title={i18n.t('auth.pin_title')} subtitle={i18n.t('auth.pin_subtitle')}>
  <form class="form" onsubmit={handleSubmit}>
    {#if errorMsg || isLocked}
      <div class={['alert', { warning: isLocked }]} role="alert">
        <span class="icon">{isLocked ? 'timer' : 'error'}</span>
        <div class="alert-body">
          {#if errorMsg}
            <div>{errorMsg}</div>
          {/if}
          {#if isLocked}
            <div>
              {i18n.t('auth.pin_retry_after')} {formatCountdown(remainingSec)}.</div>
          {:else if leftTries !== null && leftTries > 0}
            <div>{i18n.t('auth.pin_remaining_attempts')}: {leftTries}</div>
          {/if}
        </div>
      </div>
    {/if}

    <label class="field">
      <span>{i18n.t('auth.pin')}</span>
      <input
        bind:this={pinInput}
        type="password"
        inputmode="numeric"
        bind:value={pin}
        autocomplete="one-time-code"
        placeholder={i18n.t('auth.pin_placeholder')}
        disabled={submitting || isLocked}
      />
    </label>

    <button type="submit" class="btn-primary" disabled={submitting || isLocked}>
      {#if isLocked}
        {i18n.t('auth.pin_locked')} ({formatCountdown(remainingSec)})
      {:else if submitting}
        Verifying...
      {:else}
        Unlock
      {/if}
    </button>
  </form>

  <div class="alt-entry">
    <a href="/login?account=1">{i18n.t('auth.use_admin_or_passkey')}</a>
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