<script lang="ts">
  import AuthLayout from './AuthLayout.svelte';
  import { setupAdminApi } from '../../lib/api/auth';
  import { toast } from '../../lib/stores/toast.svelte';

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
      errorMsg = '请输入管理员用户名';
      return;
    }
    if (password.length < 8) {
      errorMsg = '密码长度不能少于 8 位';
      return;
    }
    if (password !== confirmPassword) {
      errorMsg = '两次输入的密码不一致';
      return;
    }

    submitting = true;
    try {
      await setupAdminApi(trimmedUser, password);
      toast.show('初始化成功，请登录', 'success');
      window.location.replace('/login');
    } catch (err) {
      const status = (err as { status?: number })?.status;
      errorMsg = err instanceof Error ? err.message : '初始化失败';
      if (status === 409) {
        toast.show('系统已完成初始化，正在前往登录页');
        setTimeout(() => window.location.replace('/login'), 1200);
      }
    } finally {
      submitting = false;
    }
  }
</script>

<AuthLayout title="初始化管理员账户" subtitle="首次使用 Scrmux，请创建唯一管理员账号">
  <form class="form" onsubmit={handleSubmit}>
    {#if errorMsg}
      <div class="alert" role="alert">
        <span class="icon">error</span>
        <span>{errorMsg}</span>
      </div>
    {/if}

    <label class="field">
      <span>用户名</span>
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
      <span>密码（至少 8 位）</span>
      <input
        type="password"
        bind:value={password}
        autocomplete="new-password"
        placeholder="请输入强密码"
        disabled={submitting}
      />
    </label>

    <label class="field">
      <span>确认密码</span>
      <input
        type="password"
        bind:value={confirmPassword}
        autocomplete="new-password"
        placeholder="再次输入密码"
        disabled={submitting}
      />
    </label>

    <button type="submit" class="btn-primary" disabled={submitting}>
      {submitting ? '创建中...' : '创建管理员账户'}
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