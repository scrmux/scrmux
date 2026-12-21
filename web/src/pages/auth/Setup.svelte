<script lang="ts">
  import AuthLayout from './AuthLayout.svelte';
  import { setupAdminApi } from '../../lib/api/auth';
  import { toast } from '../../lib/stores/toast.svelte';
  import { i18n } from '../../lib/stores/i18n.svelte';

  let username = $state('admin');
  let password = $state('');
  let confirmPassword = $state('');
  let errorMsg = $state('');
  let submitting = $state(false);
  let usernameInput = $state<HTMLInputElement>();

  $effect(() => {
    usernameInput?.focus();
  });

  async function handleSubmit(e: SubmitEvent) {
    e.preventDefault();
    errorMsg = '';

    const trimmedUser = username.trim();
    if (!trimmedUser) {
      errorMsg = i18n.t('auth.username_required');
      return;
    }
    if (password.length < 8) {
      errorMsg = i18n.t('auth.password_too_short');
      return;
    }
    if (password !== confirmPassword) {
      errorMsg = i18n.t('auth.password_mismatch');
      return;
    }

    submitting = true;
    try {
      await setupAdminApi(trimmedUser, password);
      toast.show(i18n.t('auth.setup_success'), 'success');
      window.location.replace('/login');
    } catch (err) {
      const status = (err as { status?: number })?.status;
      errorMsg = err instanceof Error ? err.message : i18n.t('auth.setup_failed');
      if (status === 409) {
        toast.show(i18n.t('auth.already_initialized'));
        setTimeout(() => window.location.replace('/login'), 1200);
      }
    } finally {
      submitting = false;
    }
  }
</script>

<AuthLayout title={i18n.t('auth.setup_title')} subtitle={i18n.t('auth.setup_subtitle')}>
  <form class="form" onsubmit={handleSubmit}>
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
        autocomplete="username"
        placeholder="例如 admin"
        disabled={submitting}
      />
    </label>

    <label class="field">
      <span>{i18n.t('auth.password_min_8')}</span>
      <input
        type="password"
        bind:value={password}
        autocomplete="new-password"
        placeholder="请输入强密码"
        disabled={submitting}
      />
    </label>

    <label class="field">
      <span>{i18n.t('auth.confirm_password')}</span>
      <input
        type="password"
        bind:value={confirmPassword}
        autocomplete="new-password"
        placeholder="再次输入密码"
        disabled={submitting}
      />
    </label>

    <button type="submit" class="btn-primary" disabled={submitting}>
      {submitting ? i18n.t('common.creating') : i18n.t('auth.setup_submit')}
    </button>
  </form>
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

  .btn-primary {
    margin-top: 6px;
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
</style>