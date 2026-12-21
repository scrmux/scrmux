<script lang="ts">
  import Modal from '../../lib/components/Modal.svelte';
  import {
    deletePasskeyApi,
    fetchAccountApi,
    setPasswordEnabledApi,
    updatePasswordApi,
    type AccountInfo,
    type PasskeyItem,
  } from '../../lib/api/account';
  import { checkPasskeySupport, registerPasskey } from '../../lib/auth/passkeys';
  import { app } from '../../lib/stores/app.svelte';
  import { toast } from '../../lib/stores/toast.svelte';

  const encoder = new TextEncoder();
  const passkeySupport = checkPasskeySupport();
  const currentHost = window.location.hostname.toLowerCase();

  let loading = $state(true);
  let loadError = $state('');
  let account = $state<AccountInfo | null>(null);

  // 修改密码表单
  let currentPassword = $state('');
  let newPassword = $state('');
  let confirmPassword = $state('');
  let passwordSaving = $state(false);

  // 密码登录开关
  let toggleBusy = $state(false);

  // 注册 Passkey 弹窗
  let addKeyOpen = $state(false);
  let newKeyName = $state('');
  let registeringKey = $state(false);
  let keyNameInput = $state<HTMLInputElement>();

  // 删除 Passkey 确认弹窗
  let deleteTarget = $state<PasskeyItem | null>(null);
  let deletingKey = $state(false);

  const hasPasskeyForCurrentHost = $derived(
    Boolean(account?.passkeys.some((k) => k.rp_id.toLowerCase() === currentHost))
  );

  const canDisablePassword = $derived(passkeySupport.supported && hasPasskeyForCurrentHost);

  async function loadAccount() {
    if (!app.canManageAccount) {
      loading = false;
      return;
    }
    loading = true;
    loadError = '';
    try {
      account = await fetchAccountApi();
    } catch (err) {
      loadError = err instanceof Error ? err.message : '加载账户信息失败';
    } finally {
      loading = false;
    }
  }

  $effect(() => {
    loadAccount();
  });

  $effect(() => {
    if (addKeyOpen && keyNameInput) {
      keyNameInput.focus();
    }
  });

  async function handleChangePassword(e: SubmitEvent) {
    e.preventDefault();
    const byteLen = encoder.encode(newPassword).length;
    if (!currentPassword) {
      toast.show('请输入当前密码', 'error');
      return;
    }
    if (byteLen < 8 || byteLen > 72) {
      toast.show('新密码长度需在 8 到 72 字节之间', 'error');
      return;
    }
    if (newPassword !== confirmPassword) {
      toast.show('两次输入的新密码不一致', 'error');
      return;
    }

    passwordSaving = true;
    try {
      await updatePasswordApi(currentPassword, newPassword);
      currentPassword = '';
      newPassword = '';
      confirmPassword = '';
      toast.show('管理员密码已更新', 'success');
    } catch (err) {
      toast.show(err instanceof Error ? err.message : '修改密码失败', 'error');
    } finally {
      passwordSaving = false;
    }
  }

  async function handleTogglePasswordLogin(nextEnabled: boolean) {
    if (!account || toggleBusy) return;
    if (!nextEnabled && !canDisablePassword) {
      toast.show('请先通过 HTTPS 域名为当前域名注册至少一个 Passkey', 'error');
      return;
    }

    toggleBusy = true;
    try {
      await setPasswordEnabledApi(nextEnabled);
      account = { ...account, password_enabled: nextEnabled };
      toast.show(nextEnabled ? '已启用密码登录' : '已禁用密码登录（仅限 Passkey 登录）', 'success');
    } catch (err) {
      toast.show(err instanceof Error ? err.message : '更新失败', 'error');
    } finally {
      toggleBusy = false;
    }
  }

  async function handleRegisterPasskey(e: SubmitEvent) {
    e.preventDefault();
    const trimmed = newKeyName.trim();
    const byteLen = encoder.encode(trimmed).length;
    if (!trimmed || byteLen > 100) {
      toast.show('请输入 Passkey 名称（不超过 100 字节）', 'error');
      return;
    }

    registeringKey = true;
    try {
      await registerPasskey(trimmed);
      addKeyOpen = false;
      newKeyName = '';
      toast.show('Passkey 绑定成功', 'success');
      await loadAccount();
    } catch (err) {
      toast.show(err instanceof Error ? err.message : 'Passkey 绑定失败', 'error');
    } finally {
      registeringKey = false;
    }
  }

  async function confirmDeletePasskey() {
    if (!deleteTarget || deletingKey) return;
    deletingKey = true;
    try {
      await deletePasskeyApi(deleteTarget.id);
      deleteTarget = null;
      toast.show('Passkey 已删除', 'success');
      await loadAccount();
    } catch (err) {
      toast.show(err instanceof Error ? err.message : '删除失败', 'error');
    } finally {
      deletingKey = false;
    }
  }

  function formatDate(iso: string): string {
    const d = new Date(iso);
    return Number.isNaN(d.getTime()) ? iso : d.toLocaleString();
  }
</script>

<section class="page">
  <header class="page-header">
    <h1>账户与安全</h1>
    <p class="subtitle">管理管理员密码、登录方式与 WebAuthn Passkey</p>
  </header>

  {#if !app.canManageAccount}
    <div class="card">
      <p class="muted">当前为 Demo 模式或 PIN 快捷登录，无法修改管理员账户安全设置。请使用管理员账号重新登录。</p>
    </div>
  {:else if loading && !account}
    <div class="card"><p class="muted">正在加载账户信息...</p></div>
  {:else if loadError}
    <div class="card">
      <p class="err-text">{loadError}</p>
      <button type="button" class="btn-secondary" onclick={loadAccount}>重试</button>
    </div>
  {:else if account}
    <!-- 基本信息与密码登录开关 -->
    <div class="card">
      <div class="row">
        <div>
          <div class="row-title">管理员账号</div>
          <div class="row-desc mono">{account.username}</div>
        </div>
        <span class="badge">Admin</span>
      </div>

      <div class="divider"></div>

      <div class="row">
        <div>
          <div class="row-title">允许密码登录</div>
          <div class="row-desc">
            {#if account.password_enabled}
              关闭后将仅允许通过 Passkey 登录（需先在当前 HTTPS 域名绑定至少一个 Passkey）
            {:else}
              当前已禁用密码登录，仅支持 Passkey 登录
            {/if}
          </div>
        </div>
        <input
          type="checkbox"
          class="switch"
          checked={account.password_enabled}
          disabled={toggleBusy || (account.password_enabled && !canDisablePassword)}
          title={account.password_enabled && !canDisablePassword
            ? '请先在当前 HTTPS 域名绑定至少一个 Passkey'
            : ''}
          onchange={(e) => handleTogglePasswordLogin((e.currentTarget as HTMLInputElement).checked)}
        />
      </div>
    </div>

    <!-- Passkey 列表与绑定 -->
    <div class="card">
      <div class="section-head">
        <div>
          <h2>Passkey（无密码验证器）</h2>
          <p class="row-desc">使用 Touch ID、Windows Hello、手机生物识别或硬件安全密钥登录</p>
        </div>
        <button
          type="button"
          class="btn-primary"
          disabled={!passkeySupport.supported}
          title={passkeySupport.reason || '添加新 Passkey'}
          onclick={() => (addKeyOpen = true)}
        >
          <span class="icon">add</span>
          <span>添加 Passkey</span>
        </button>
      </div>

      {#if !passkeySupport.supported}
        <div class="notice">{passkeySupport.reason}</div>
      {/if}

      {#if account.passkeys.length === 0}
        <p class="muted">尚未绑定任何 Passkey。</p>
      {:else}
        <div class="key-list">
          {#each account.passkeys as key (key.id)}
            {const isLastRequired = $derived(!account.password_enabled && account.passkeys.length <= 1)}
            <div class="key-item">
              <div class="key-info">
                <span class="icon key-icon">passkey</span>
                <div>
                  <div class="key-name">{key.name}</div>
                  <div class="key-meta">
                    <span class="mono">{key.rp_id}</span>
                    <span>·</span>
                    <span>创建于 {formatDate(key.created_at)}</span>
                  </div>
                </div>
              </div>
              <button
                type="button"
                class="btn-icon-danger"
                disabled={isLastRequired}
                title={isLastRequired ? '请先启用密码登录再删除最后一个 Passkey' : '删除此 Passkey'}
                onclick={() => (deleteTarget = key)}
              >
                <span class="icon">delete</span>
              </button>
            </div>
          {/each}
        </div>
      {/if}
    </div>

    <!-- 修改密码 -->
    <form class="card" onsubmit={handleChangePassword}>
      <h2>修改密码</h2>
      <div class="form-grid">
        <label class="field">
          <span>当前密码</span>
          <input
            type="password"
            bind:value={currentPassword}
            autocomplete="current-password"
            disabled={passwordSaving}
          />
        </label>
        <label class="field">
          <span>新密码（8–72 字节）</span>
          <input
            type="password"
            bind:value={newPassword}
            autocomplete="new-password"
            disabled={passwordSaving}
          />
        </label>
        <label class="field">
          <span>确认新密码</span>
          <input
            type="password"
            bind:value={confirmPassword}
            autocomplete="new-password"
            disabled={passwordSaving}
          />
        </label>
      </div>
      <div class="actions">
        <button type="submit" class="btn-primary" disabled={passwordSaving}>
          {passwordSaving ? '更新中...' : '更新密码'}
        </button>
      </div>
    </form>
  {/if}
</section>

<!-- 添加 Passkey 弹窗 -->
<Modal open={addKeyOpen} title="添加 Passkey" onClose={() => (addKeyOpen = false)}>
  <form class="modal-form" onsubmit={handleRegisterPasskey}>
    <label class="field">
      <span>设备 / 密钥名称</span>
      <input
        bind:this={keyNameInput}
        type="text"
        bind:value={newKeyName}
        placeholder="例如：MacBook Touch ID / 手机指纹"
        disabled={registeringKey}
      />
    </label>
    <p class="row-desc">提交后浏览器将唤起系统验证器完成绑定。</p>
  </form>

  {#snippet footer()}
    <button type="button" class="btn-secondary" onclick={() => (addKeyOpen = false)}>取消</button>
    <button
      type="button"
      class="btn-primary"
      disabled={registeringKey}
      onclick={(e) => handleRegisterPasskey(e as unknown as SubmitEvent)}
    >
      {registeringKey ? '等待验证器...' : '开始绑定'}
    </button>
  {/snippet}
</Modal>

<!-- 删除 Passkey 确认弹窗 -->
<Modal open={Boolean(deleteTarget)} title="删除 Passkey" onClose={() => (deleteTarget = null)}>
  <p class="muted">
    确定删除 Passkey「{deleteTarget?.name}」？删除后将无法再使用该验证器登录。
  </p>

  {#snippet footer()}
    <button type="button" class="btn-secondary" onclick={() => (deleteTarget = null)}>取消</button>
    <button type="button" class="btn-danger" disabled={deletingKey} onclick={confirmDeletePasskey}>
      {deletingKey ? '删除中...' : '确认删除'}
    </button>
  {/snippet}
</Modal>

<style>
  .page { display: flex; flex-direction: column; gap: 20px; max-width: 760px; }
  .page-header h1 { margin: 0; font-size: 22px; font-weight: 600; }
  .subtitle { margin: 4px 0 0; font-size: 13px; color: var(--text-secondary); }

  .card {
    background: var(--bg-surface);
    border: 1px solid var(--border);
    border-radius: 14px;
    padding: 18px 20px;
    display: flex;
    flex-direction: column;
    gap: 14px;

    h2 { margin: 0; font-size: 15px; font-weight: 600; }
  }

  .divider { height: 1px; background: var(--border); }
  .row, .section-head {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 16px;
    flex-wrap: wrap;
  }

  .row-title { font-size: 14px; font-weight: 500; }
  .row-desc { font-size: 12px; color: var(--text-secondary); margin: 3px 0 0; line-height: 1.45; }
  .mono { font-family: ui-monospace, SFMono-Regular, monospace; }
  .muted { margin: 0; font-size: 13px; color: var(--text-secondary); line-height: 1.5; }
  .err-text { margin: 0; font-size: 13px; color: var(--danger); }

  .badge {
    font-size: 11px;
    font-weight: 500;
    padding: 3px 9px;
    border-radius: 999px;
    background: var(--accent-soft);
    color: var(--accent);
  }

  .notice {
    padding: 10px 12px;
    border-radius: 10px;
    background: var(--warning-soft);
    color: var(--warning);
    font-size: 12px;
  }

  .key-list { display: flex; flex-direction: column; gap: 8px; }
  .key-item {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 12px;
    padding: 10px 12px;
    border-radius: 10px;
    background: var(--bg-canvas);
    border: 1px solid var(--border);
  }
  .key-info { display: flex; align-items: center; gap: 10px; min-width: 0; }
  .key-icon { color: var(--accent); }
  .key-name { font-size: 13px; font-weight: 500; }
  .key-meta { display: flex; flex-wrap: wrap; gap: 6px; font-size: 11px; color: var(--text-muted); margin-top: 2px; }

  .btn-icon-danger {
    width: 32px;
    height: 32px;
    border-radius: 8px;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    color: var(--text-secondary);
    &:hover:not(:disabled) { background: var(--danger-soft); color: var(--danger); }
    &:disabled { opacity: 0.35; cursor: not-allowed; }
  }

  .form-grid, .modal-form { display: flex; flex-direction: column; gap: 12px; }
  .field {
    display: flex;
    flex-direction: column;
    gap: 5px;
    font-size: 12px;
    color: var(--text-secondary);

    input {
      height: 38px;
      padding: 0 12px;
      border-radius: 9px;
      border: 1px solid var(--border-strong);
      background: var(--bg-canvas);
      color: var(--text-primary);
      font-size: 13px;
      outline: none;
      &:focus { border-color: var(--accent); }
      &:disabled { opacity: 0.6; }
    }
  }

  .actions { display: flex; justify-content: flex-end; }

  .btn-primary, .btn-secondary, .btn-danger {
    height: 36px;
    padding: 0 14px;
    border-radius: 9px;
    font-size: 13px;
    font-weight: 500;
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .btn-primary {
    background: var(--accent);
    color: var(--accent-fg);
    &:disabled { opacity: 0.45; cursor: not-allowed; }
  }
  .btn-secondary { background: var(--bg-canvas); border: 1px solid var(--border-strong); color: var(--text-primary); }
  .btn-danger { background: var(--danger); color: #fff; &:disabled { opacity: 0.5; } }

  .switch {
    appearance: none;
    width: 38px;
    height: 22px;
    border-radius: 999px;
    background: var(--border-strong);
    position: relative;
    cursor: pointer;
    transition: background-color 0.15s;

    &::after {
      content: '';
      position: absolute;
      top: 3px;
      left: 3px;
      width: 16px;
      height: 16px;
      border-radius: 50%;
      background: #fff;
      transition: transform 0.15s;
    }

    &:checked {
      background: var(--accent);
      &::after { transform: translateX(16px); }
    }
    &:disabled { opacity: 0.45; cursor: not-allowed; }
  }
</style>
