<script lang="ts">
  import DeviceCard from "../lib/components/DeviceCard.svelte";
  import Modal from "../lib/components/Modal.svelte";
  import { buildStreamUrl } from "../lib/api/devices";
  import { devicesStore } from "../lib/stores/devices.svelte";
  import { toast } from "../lib/stores/toast.svelte";
  import type { Device, DeviceFilter } from "../lib/types/device";

  import AddDeviceWizard, {
    type AddDeviceKind,
  } from "../features/add-device/AddDeviceWizard.svelte";
  import DeviceConfigModal from "../lib/components/DeviceConfigModal.svelte";
  import { configStore } from "../lib/stores/config.svelte";
  import { i18n } from "../lib/stores/i18n.svelte";

  let addMenuOpen = $state(false);
  let addMenuWrap: HTMLDivElement | undefined = $state();

  // 添加设备弹窗状态
  let wizardKind = $state<AddDeviceKind | null>(null);
  let configModal = $state<{ device: Device; mode: "edit" | "remote" } | null>(
    null,
  );

  // 在进入页面或设备列表变化时按 device_type 预加载一次 Schema
  $effect(() => {
    configStore.ensureSchema("universal");
    const types = new Set(
      devicesStore.devices.map((d) => d.device_type).filter(Boolean),
    );
    for (const t of types) configStore.ensureSchema(t);
  });

  // 重命名弹窗状态
  let renameTarget = $state<Device | null>(null);
  let renameValue = $state("");
  let renameSaving = $state(false);
  let renameInput = $state<HTMLInputElement>();

  $effect(() => {
    if (renameTarget && renameInput) {
      renameInput.focus();
      renameInput.select();
    }
  });

  // 移除确认弹窗状态
  let removeTarget = $state<Device | null>(null);

  const filters = $derived<{ key: DeviceFilter; label: string }[]>([
    { key: "all", label: i18n.t("devices.filter_all") },
    { key: "streaming", label: i18n.t("devices.filter_streaming") },
    { key: "android", label: "Android" },
    { key: "gamestream", label: "GameStream" },
    { key: "vnc", label: "VNC" },
  ]);

  // 进入设备页时拉取列表并启动轮询；离开页面时自动销毁定时器
  $effect(() => {
    devicesStore.refresh(true);
    return devicesStore.startPolling();
  });

  function handleWindowClick(e: MouseEvent) {
    if (addMenuOpen && addMenuWrap && !addMenuWrap.contains(e.target as Node)) {
      addMenuOpen = false;
    }
  }

  function handleStream(device: Device) {
    const status = devicesStore.streamingMap.get(device.device_uuid);
    const { combined } = configStore.getMergedConfig(
      device.device_uuid,
      device.device_type,
    );
    const url = buildStreamUrl(device, status, combined);
    toast.show(status?.streaming ? "正在加入串流..." : "正在启动串流...");
    window.open(url, "_blank", "noopener,noreferrer");
  }

  function openRename(device: Device) {
    renameTarget = device;
    renameValue = device.device_display_name || device.device_id || "";
  }

  async function submitRename() {
    if (!renameTarget || renameSaving) return;
    renameSaving = true;
    try {
      await devicesStore.renameDevice(renameTarget.device_uuid, renameValue);
      renameTarget = null;
    } catch (err) {
      toast.show(
        `修改失败: ${err instanceof Error ? err.message : "未知错误"}`,
        "error",
      );
    } finally {
      renameSaving = false;
    }
  }

  async function confirmRemove() {
    if (!removeTarget) return;
    const uuid = removeTarget.device_uuid;
    removeTarget = null;
    await devicesStore.removeDevice(uuid);
  }

  function openAddWizard(kind: "android" | "gamestream" | "vnc") {
    addMenuOpen = false;
    wizardKind = kind;
  }
</script>

<svelte:window onclick={handleWindowClick} />

<section class="page">
  <header class="page-header">
    <div>
      <h1>{i18n.t("devices.title")}</h1>
      <p class="subtitle">
        {i18n.t("devices.subtitle")}
      </p>
    </div>

    <div class="header-actions">
      <button
        type="button"
        class="btn-icon"
        title={i18n.t("devices.refresh_btn")}
        disabled={devicesStore.loading}
        onclick={() => devicesStore.refresh(false)}
      >
        <span class={["icon", { spin: devicesStore.loading }]}>refresh</span>
      </button>

      <div class="add-wrap" bind:this={addMenuWrap}>
        <button
          type="button"
          class="btn-primary"
          aria-expanded={addMenuOpen}
          onclick={() => (addMenuOpen = !addMenuOpen)}
        >
          <span class="icon">add</span>
          <span>{i18n.t("devices.add_btn")}</span>
          <span class="icon chevron">expand_more</span>
        </button>

        {#if addMenuOpen}
          <div class="add-menu" role="menu">
            <button
              type="button"
              role="menuitem"
              onclick={() => openAddWizard("android")}
            >
              <span class="icon">phonelink</span>
              <div>
                <div class="m-title">
                  {i18n.t("devices.add_android_title")}
                </div>
                <div class="m-desc">
                  {i18n.t("devices.add_android_desc")}
                </div>
              </div>
            </button>
            <button
              type="button"
              role="menuitem"
              onclick={() => openAddWizard("gamestream")}
            >
              <span class="icon">sports_esports</span>
              <div>
                <div class="m-title">
                  {i18n.t("devices.add_gamestream_title")}
                </div>
                <div class="m-desc">
                  {i18n.t("devices.add_gamestream_desc")}
                </div>
              </div>
            </button>
            <button
              type="button"
              role="menuitem"
              onclick={() => openAddWizard("vnc")}
            >
              <span class="icon">desktop_windows</span>
              <div>
                <div class="m-title">{i18n.t("devices.add_vnc_title")}</div>
                <div class="m-desc">
                  {i18n.t("devices.add_vnc_desc")}
                </div>
              </div>
            </button>
          </div>
        {/if}
      </div>
    </div>
  </header>

  <div class="toolbar">
    <div class="filters" role="tablist">
      {#each filters as f (f.key)}
        <button
          type="button"
          role="tab"
          class={["pill", { active: devicesStore.filter === f.key }]}
          onclick={() => (devicesStore.filter = f.key)}
        >
          <span>{f.label}</span>
          {#if f.key === "streaming" && devicesStore.streamingCount > 0}
            <span class="count">{devicesStore.streamingCount}</span>
          {/if}
        </button>
      {/each}
    </div>

    {#if devicesStore.ignoredCount > 0}
      <button
        type="button"
        class={["pill", { active: devicesStore.showIgnored }]}
        onclick={() => (devicesStore.showIgnored = !devicesStore.showIgnored)}
      >
        <span class="icon">
          {devicesStore.showIgnored ? "visibility" : "visibility_off"}
        </span>
        <span>已忽略 ({devicesStore.ignoredCount})</span>
      </button>
    {/if}
  </div>

  {#if devicesStore.loading && devicesStore.devices.length === 0}
    <div class="state-box">
      <span class="icon spin">progress_activity</span>
      <p>{i18n.t("devices.scanning")}</p>
    </div>
  {:else if devicesStore.error && devicesStore.devices.length === 0}
    <div class="state-box">
      <span class="icon err">cloud_off</span>
      <p>
        {i18n.t("devices.list_failed")}{devicesStore.error}
      </p>
      <button
        type="button"
        class="btn-secondary"
        onclick={() => devicesStore.refresh(false)}
      >
        {i18n.t("common.retry")}
      </button>
    </div>
  {:else if devicesStore.visibleDevices.length === 0}
    <div class="state-box">
      <span class="icon">phonelink_off</span>
      <p>{i18n.t("devices.empty")}</p>
      {#if devicesStore.filter !== "all"}
        <button
          type="button"
          class="btn-secondary"
          onclick={() => (devicesStore.filter = "all")}
        >
          {i18n.t("devices.show_all")}
        </button>
      {/if}
    </div>
  {:else}
    <div class="device-grid">
      {#each devicesStore.visibleDevices as device (device.device_uuid)}
        <DeviceCard
          {device}
          status={devicesStore.streamingMap.get(device.device_uuid)}
          configSummary={configStore.formatConfigSummary(
            device.device_uuid,
            device.device_type,
          )}
          ignored={devicesStore.ignoredIds.has(device.device_uuid)}
          removing={devicesStore.removingIds.has(device.device_uuid)}
          onStream={handleStream}
          onConfigure={(d) => (configModal = { device: d, mode: "edit" })}
          onRemoteConfig={(d) => (configModal = { device: d, mode: "remote" })}
          onRename={openRename}
          onToggleIgnore={(d) => devicesStore.toggleIgnore(d.device_uuid)}
          onRemove={(d) => (removeTarget = d)}
        />
      {/each}
    </div>
  {/if}
</section>

<AddDeviceWizard
  kind={wizardKind}
  onClose={() => (wizardKind = null)}
  onStreamDevice={handleStream}
/>

<DeviceConfigModal
  device={configModal?.device || null}
  mode={configModal?.mode || "edit"}
  remoteConfig={configModal
    ? devicesStore.streamingMap.get(configModal.device.device_uuid)?.config
    : {}}
  onClose={() => (configModal = null)}
/>

<!-- 重命名弹窗 -->
<Modal
  open={Boolean(renameTarget)}
  title={i18n.t("devices.rename")}
  onClose={() => (renameTarget = null)}
>
  <form
    class="form"
    onsubmit={(e) => {
      e.preventDefault();
      submitRename();
    }}
  >
    <label class="field">
      <span>{i18n.t("common.display_name")}</span>
      <input
        bind:this={renameInput}
        type="text"
        bind:value={renameValue}
        placeholder={renameTarget?.device_id || "输入设备名称"}
      />
    </label>
  </form>

  {#snippet footer()}
    <button
      type="button"
      class="btn-secondary"
      onclick={() => (renameTarget = null)}
    >
      {i18n.t("common.cancel")}
    </button>
    <button
      type="button"
      class="btn-primary"
      disabled={renameSaving}
      onclick={submitRename}
    >
      {renameSaving ? i18n.t("common.saving") : i18n.t("common.save")}
    </button>
  {/snippet}
</Modal>

<!-- 移除确认弹窗 -->
<Modal
  open={Boolean(removeTarget)}
  title={i18n.t("devices.remove")}
  onClose={() => (removeTarget = null)}
>
  <p class="confirm-text">
    {i18n.t("devices.remove_confirm")}{removeTarget?.device_display_name ||
      removeTarget?.device_id ||
      removeTarget?.device_uuid}{i18n.t("common.question_mark")}
    {i18n.t("devices.remove_hint")}
  </p>

  {#snippet footer()}
    <button
      type="button"
      class="btn-secondary"
      onclick={() => (removeTarget = null)}
    >
      {i18n.t("common.cancel")}
    </button>
    <button type="button" class="btn-danger" onclick={confirmRemove}>
      {i18n.t("common.remove")}
    </button>
  {/snippet}
</Modal>

<style>
  .page {
    display: flex;
    flex-direction: column;
    gap: 20px;
  }

  .page-header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 16px;
    flex-wrap: wrap;

    h1 {
      margin: 0;
      font-size: 22px;
      font-weight: 600;
    }
  }

  .subtitle {
    margin: 4px 0 0;
    font-size: 13px;
    color: var(--text-secondary);
  }

  .header-actions {
    display: flex;
    align-items: center;
    gap: 10px;
  }

  .btn-icon {
    width: 38px;
    height: 38px;
    border-radius: 10px;
    border: 1px solid var(--border);
    background: var(--bg-surface);
    color: var(--text-secondary);
    display: inline-flex;
    align-items: center;
    justify-content: center;

    &:hover {
      border-color: var(--border-strong);
      color: var(--text-primary);
    }
    &:disabled {
      opacity: 0.5;
    }
  }

  .btn-primary,
  .btn-secondary,
  .btn-danger {
    height: 38px;
    padding: 0 14px;
    border-radius: 10px;
    font-size: 13px;
    font-weight: 500;
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }

  .btn-primary {
    background: var(--accent);
    color: var(--accent-fg);
    &:hover {
      opacity: 0.92;
    }
    &:disabled {
      opacity: 0.5;
    }
  }

  .btn-secondary {
    background: var(--bg-surface);
    color: var(--text-primary);
    border: 1px solid var(--border);
    &:hover {
      border-color: var(--border-strong);
    }
  }

  .btn-danger {
    background: var(--danger);
    color: #ffffff;
    &:hover {
      opacity: 0.9;
    }
  }

  .add-wrap {
    position: relative;
  }
  .chevron {
    font-size: 18px;
    margin-left: -2px;
  }

  .add-menu {
    position: absolute;
    top: 44px;
    right: 0;
    width: 248px;
    padding: 6px;
    border-radius: 12px;
    background: var(--bg-elevated);
    border: 1px solid var(--border-strong);
    box-shadow: var(--shadow-lg);
    z-index: 30;
    display: flex;
    flex-direction: column;
    gap: 2px;

    button {
      display: flex;
      align-items: flex-start;
      gap: 10px;
      padding: 9px 10px;
      border-radius: 8px;
      text-align: left;

      .icon {
        color: var(--accent);
        margin-top: 1px;
      }
      &:hover {
        background: var(--bg-hover);
      }
    }
  }

  .m-title {
    font-size: 13px;
    font-weight: 500;
    color: var(--text-primary);
  }
  .m-desc {
    font-size: 11px;
    color: var(--text-secondary);
    margin-top: 2px;
  }

  .toolbar {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 12px;
    flex-wrap: wrap;
  }

  .filters {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }

  .pill {
    height: 32px;
    padding: 0 12px;
    border-radius: 999px;
    border: 1px solid var(--border);
    background: var(--bg-surface);
    color: var(--text-secondary);
    font-size: 12px;
    font-weight: 500;
    display: inline-flex;
    align-items: center;
    gap: 6px;

    .icon {
      font-size: 15px;
    }
    &:hover {
      border-color: var(--border-strong);
      color: var(--text-primary);
    }
    &.active {
      background: var(--accent-soft);
      border-color: transparent;
      color: var(--accent);
    }
  }

  .count {
    font-size: 11px;
    font-family: ui-monospace, SFMono-Regular, monospace;
    padding: 0 5px;
    border-radius: 999px;
    background: var(--success-soft);
    color: var(--success);
  }

  .device-grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(310px, 1fr));
    gap: 16px;
  }

  .state-box {
    padding: 64px 20px;
    border-radius: 16px;
    border: 1px dashed var(--border-strong);
    background: var(--bg-surface);
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 12px;
    color: var(--text-secondary);
    text-align: center;

    .icon {
      font-size: 38px;
      opacity: 0.7;
    }
    .err {
      color: var(--danger);
    }
    p {
      margin: 0;
      font-size: 14px;
    }
  }

  .field {
    display: flex;
    flex-direction: column;
    gap: 6px;
    font-size: 13px;
    color: var(--text-secondary);

    input {
      height: 38px;
      padding: 0 12px;
      border-radius: 8px;
      border: 1px solid var(--border-strong);
      background: var(--bg-canvas);
      color: var(--text-primary);
      font-size: 14px;
      outline: none;

      &:focus {
        border-color: var(--accent);
      }
    }
  }

  .confirm-text {
    margin: 0;
    font-size: 14px;
    line-height: 1.6;
    color: var(--text-secondary);
  }

  .spin {
    animation: spin 1s linear infinite;
  }
  @keyframes spin {
    to {
      transform: rotate(360deg);
    }
  }
</style>
