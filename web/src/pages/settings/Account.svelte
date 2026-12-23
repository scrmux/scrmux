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

  import { i18n } from '../../lib/stores/i18n.svelte';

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
      loadError = err instanceof Error ? err.message : 'Load account failed';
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
      toast.show(i18n.t('account.password_current_required'), 'error');
      return;
    }
    if (byteLen < 8 || byteLen > 72) {
      toast.show(i18n.t('account.password_new_length_error'), 'error');
      return;
    }
    if (newPassword !== confirmPassword) {
      toast.show(i18n.t('auth.password_mismatch'), 'error');
      return;
    }

    passwordSaving = true;
    try {
      await updatePasswordApi(currentPassword, newPassword);
      currentPassword = '';
      newPassword = '';
      confirmPassword = '';
      toast.show(i18n.t('account.password_updated'), 'success');
    } catch (err) {
      toast.show(err instanceof Error ? err.message : '修改密码失败', 'error');
    } finally {
      passwordSaving = false;
    }
  }

  async function handleTogglePasswordLogin(nextEnabled: boolean) {
    if (!account || toggleBusy) return;
    if (!nextEnabled && !canDisablePassword) {
      toast.show(i18n.t('account.passkey_register_first'), 'error');
      return;
    }

    toggleBusy = true;
    try {
      await setPasswordEnabledApi(nextEnabled);
      account = { ...account, password_enabled: nextEnabled };
      toast.show(nextEnabled ? i18n.t('account.password_login_enabled') : i18n.t('account.password_login_disabled'), 'success');
    } catch (err) {
      toast.show(err instanceof Error ? err.message : 'Failed', 'error');
    } finally {
      toggleBusy = false;
    }
  }

  async function handleRegisterPasskey(e: SubmitEvent) {
    e.preventDefault();
    const trimmed = newKeyName.trim();
    const byteLen = encoder.encode(trimmed).length;
    if (!trimmed || byteLen > 100) {
      toast.show(i18n.t('account.passkey_name_required'), 'error');
      return;
    }

    registeringKey = true;
    try {
      await registerPasskey(trimmed);
      addKeyOpen = false;
      newKeyName = '';
      toast.show(i18n.t('account.passkey_registered'), 'success');
      await loadAccount();
    } catch (err) {
      toast.show(err instanceof Error ? err.message : i18n.t('account.passkey_register_failed'), 'error');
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
      toast.show(i18n.t('account.passkey_deleted'), 'success');
      await loadAccount();
    } catch (err) {
      toast.show(err instanceof Error ? err.message : i18n.t('common.delete_failed'), 'error');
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
    <h1>{i18n.t('account.title')}</h1>
    <p class="subtitle">{i18n.t('account.subtitle')}</p>
  </header>

  {#if !app.canManageAccount}
    <div class="card">
      <p class="muted">PIN login is not allowed for changing account settings.</p>
    </div>
  {:else if loading && !account}
    <div class="card"><p class="muted">Loading account information...</p></div>
  {:else if loadError}
    <div class="card">
      <p class="err-text">{loadError}</p>
      <button type="button" class="btn-secondary" onclick={loadAccount}>Retry</button>
    </div>
  {:else if account}
    <!-- 基本信息与密码登录开关 -->
    <div class="card">
      <div class="row">
        <div>
          <div class="row-title">{i18n.t('account.admin_label')}</div>
          <div class="row-desc mono">{account.username}</div>
        </div>
        <span class="badge">Admin</span>
      </div>

      <div class="divider"></div>

      <div class="row">
        <div>
          <div class="row-title">{i18n.t('account.password_login_toggle')}</div>
          <div class="row-desc">
            {#if account.password_enabled}
              {i18n.t('account.password_login_enabled')}
            {:else}
              {i18n.t('account.password_login_disabled')}
            {/if}
          </div>
        </div>
        <input
          type="checkbox"
          class="switch"
          checked={account.password_enabled}
          disabled={toggleBusy || (account.password_enabled && !canDisablePassword)}
          title={account.password_enabled && !canDisablePassword
            ? 'Please bind at least one Passkey on the current HTTPS domain before disabling password login'
            : ''}
          onchange={(e) => handleTogglePasswordLogin((e.currentTarget as HTMLInputElement).checked)}
        />
      </div>
    </div>

    <!-- Passkey 列表与绑定 -->
    <div class="card">
      <div class="section-head">
        <div>
          <h2>{i18n.t('account.passkey_section_title')}</h2>
          <p class="row-desc">{i18n.t('account.passkey_section_desc')}</p>
        </div>
        <button
          type="button"
          class="btn-primary"
          disabled={!passkeySupport.supported}
          title={passkeySupport.reason || 'Add new Passkey'}
          onclick={() => (addKeyOpen = true)}
        >
          <span class="icon">add</span>
          <span>Add Passkey</span>
        </button>
      </div>

      {#if !passkeySupport.supported}
        <div class="notice">{passkeySupport.reason || 'Passkey not supported'}</div>
      {/if}

      {#if account.passkeys.length === 0}
        <p class="muted">{i18n.t('account.passkey_empty')}</p>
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
                    <span>{i18n.t('created_at')} {formatDate(key.created_at)}</span>
                  </div>
                </div>
              </div>
              <button
                type="button"
                class="btn-icon-danger"
                disabled={isLastRequired}
                title={isLastRequired ? 'Please enable password login before deleting the last Passkey' : 'Delete this Passkey'}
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
      <h2>{i18n.t('account.password_change_title')}</h2>
      <div class="form-grid">
        <label class="field">
          <span>{i18n.t('account.password_current_label')}</span>
          <input
            type="password"
            bind:value={currentPassword}
            autocomplete="current-password"
            disabled={passwordSaving}
          />
        </label>
        <label class="field">
          <span>{i18n.t('account.password_new_label')}</span>
          <input
            type="password"
            bind:value={newPassword}
            autocomplete="new-password"
            disabled={passwordSaving}
          />
        </label>
        <label class="field">
          <span>{i18n.t('account.password_new_confirm')}</span>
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
          {passwordSaving ? i18n.t('common.updating') : i18n.t('account.password_update_btn')}
        </button>
      </div>
    </form>
  {/if}
</section>

<!-- 添加 Passkey 弹窗 -->
<Modal open={addKeyOpen} title="Add Passkey" onClose={() => (addKeyOpen = false)}>
  <form class="modal-form" onsubmit={handleRegisterPasskey}>
    <label class="field">
      <span>{i18n.t('account.passkey_name_label')}</span>
      <input
        bind:this={keyNameInput}
        type="text"
        bind:value={newKeyName}
        placeholder={i18n.t('account.passkey_name_placeholder')}
        disabled={registeringKey}
      />
    </label>
    <p class="row-desc">{i18n.t('account.passkey_register_hint')}</p>
  </form>

  {#snippet footer()}
    <button type="button" class="btn-secondary" onclick={() => (addKeyOpen = false)}>{i18n.t('common.cancel')}</button>
    <button
      type="button"
      class="btn-primary"
      disabled={registeringKey}
      onclick={(e) => handleRegisterPasskey(e as unknown as SubmitEvent)}
    >
      {registeringKey ? i18n.t('auth.passkey_waiting') : i18n.t('account.passkey_register_btn')}
    </button>
  {/snippet}
</Modal>

<!-- 删除 Passkey 确认弹窗 -->
<Modal open={Boolean(deleteTarget)} title={i18n.t('account.passkey_delete_title')} onClose={() => (deleteTarget = null)}>
  <p class="muted">
    {i18n.t('account.passkey_delete_confirm')}
  </p>

  {#snippet footer()}
    <button type="button" class="btn-secondary" onclick={() => (deleteTarget = null)}>{i18n.t('common.cancel')}</button>
    <button type="button" class="btn-danger" disabled={deletingKey} onclick={confirmDeletePasskey}>
      {deletingKey ? i18n.t('common.deleting') : i18n.t('account.passkey_delete_btn')}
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
