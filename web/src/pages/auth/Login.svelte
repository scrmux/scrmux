<script lang="ts">
  import AuthLayout from './AuthLayout.svelte';
  import { getSafeRedirectTarget, loginWithPasswordApi } from '../../lib/api/auth';
  import { checkPasskeySupport, loginWithPasskey } from '../../lib/auth/passkeys';
  import { toast } from '../../lib/stores/toast.svelte';
  import { i18n } from '../../lib/stores/i18n.svelte';

  let username = $state('');
  let password = $state('');
  let errorMsg = $state('');
  let submitting = $state(false);
  let passkeyBusy = $state(false);
  let usernameInput = $state<HTMLInputElement>();

  const passkeySupport = checkPasskeySupport();

  $effect(() => {
    usernameInput?.focus();
  });

  function redirectAfterLogin() {
    const target = getSafeRedirectTarget();
    window.location.replace(target);
  }

  async function handlePasswordSubmit(e: SubmitEvent) {
    e.preventDefault();
    errorMsg = '';

    if (!username.trim()) {
      errorMsg = i18n.t('auth.username_required');
      return;
    }
    if (!password) {
      errorMsg = i18n.t('auth.password_required');
      return;
    }

    submitting = true;
    try {
      await loginWithPasswordApi(username, password);
      toast.show(i18n.t('auth.login_success'), 'success');
      redirectAfterLogin();
    } catch (err) {
      errorMsg = err instanceof Error ? err.message : i18n.t('auth.login_failed');
    } finally {
      submitting = false;
    }
  }

  async function handlePasskeyLogin() {
    errorMsg = '';
    if (!username.trim()) {
      errorMsg = i18n.t('auth.passkey_username_required');
      usernameInput?.focus();
      return;
    }

    passkeyBusy = true;
    try {
      await loginWithPasskey(username);
      toast.show(i18n.t('auth.passkey_login_success'), 'success');
      redirectAfterLogin();
    } catch (err) {
      errorMsg = err instanceof Error ? err.message : i18n.t('auth.passkey_login_failed');
    } finally {
      passkeyBusy = false;
    }
  }
</script>

<AuthLayout title={i18n.t('auth.login_title')} subtitle={i18n.t('auth.use_admin_or_passkey')}>
  <form class="form" onsubmit={handlePasswordSubmit}>
    {#if errorMsg}
      <div class="alert" role="alert">
        <span class="icon">error</span>
        <span>{errorMsg}</span>
      </div>
    {/if}

    <label class="field">
      <span>{i18n.t('auth.username')}</span>
      <input
        bind:this={usernameInput}
        type="text"
        bind:value={username}
        autocomplete="username webauthn"
        placeholder="输入管理员用户名"
        disabled={submitting || passkeyBusy}
      />
    </label>

    <label class="field">
      <span>{i18n.t('auth.password')}</span>
      <input
        type="password"
        bind:value={password}
        autocomplete="current-password"
        placeholder="输入密码"
        disabled={submitting || passkeyBusy}
      />
    </label>

    <button type="submit" class="btn-primary" disabled={submitting || passkeyBusy}>
      {submitting ? i18n.t('auth.logging_in') : i18n.t('auth.login_btn')}
    </button>
  </form>

  <div class="divider"><span>{i18n.t('common.or')}</span></div>

  <button
    type="button"
    class="btn-passkey"
    disabled={!passkeySupport.supported || submitting || passkeyBusy}
    title={passkeySupport.reason || '使用 Passkey 登录'}
    onclick={handlePasskeyLogin}
  >
    <span class="icon">passkey</span>
    <span>{passkeyBusy ? i18n.t('auth.passkey_waiting') : i18n.t('auth.passkey_login_btn')}</span>
  </button>

  {#if !passkeySupport.supported}
    <p class="passkey-hint">{i18n.t('auth.passkey_unsupported')}: {passkeySupport.reason}</p>
  {/if}
</AuthLayout>

<style>
  .form { display: flex; flex-direction: column; gap: 14px; }

  .alert {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 10px 12px;
    border-radius: 10px;
    background: var(--danger-soft);
    color: var(--danger);
    font-size: 13px;
    .icon { font-size: 18px; flex-shrink: 0; }
  }

  .field {
    display: flex;
    flex-direction: column;
    gap: 6px;
    font-size: 13px;
    color: var(--text-secondary);

    input {
      height: 40px;
      padding: 0 12px;
      border-radius: 10px;
      border: 1px solid var(--border-strong);
      background: var(--bg-canvas);
      color: var(--text-primary);
      font-size: 14px;
      outline: none;

      &:focus { border-color: var(--accent); }
      &:disabled { opacity: 0.6; }
    }
  }

  .btn-primary,
  .btn-passkey {
    width: 100%;
    height: 40px;
    border-radius: 10px;
    font-size: 14px;
    font-weight: 500;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 8px;
  }

  .btn-primary {
    margin-top: 4px;
    background: var(--accent);
    color: var(--accent-fg);
    &:hover:not(:disabled) { opacity: 0.92; }
    &:disabled { opacity: 0.55; cursor: not-allowed; }
  }

  .btn-passkey {
    background: var(--bg-canvas);
    color: var(--text-primary);
    border: 1px solid var(--border-strong);
    &:hover:not(:disabled) { background: var(--bg-hover); }
    &:disabled { opacity: 0.45; cursor: not-allowed; }
  }

  .divider {
    display: flex;
    align-items: center;
    gap: 12px;
    margin: 18px 0;
    color: var(--text-muted);
    font-size: 12px;

    &::before, &::after {
      content: '';
      flex: 1;
      height: 1px;
      background: var(--border);
    }
  }

  .passkey-hint {
    margin: 8px 0 0;
    font-size: 11px;
    color: var(--text-muted);
    text-align: center;
    line-height: 1.5;
  }
</style>