<script module lang="ts">
  export type AddDeviceKind = 'android' | 'gamestream' | 'vnc';
</script>

<script lang="ts">
  import Modal from '../../lib/components/Modal.svelte';
  import AndroidWizard from './AndroidWizard.svelte';
  import GameStreamWizard from './GameStreamWizard.svelte';
  import VncWizard from './VncWizard.svelte';
  import type { Device } from '../../lib/types/device';

  let {
    kind,
    onClose,
    onStreamDevice,
  }: {
    kind: AddDeviceKind | null;
    onClose: () => void;
    onStreamDevice: (device: Device) => void;
  } = $props();

  const titles: Record<AddDeviceKind, string> = {
    android: '添加 Android 设备',
    gamestream: '配对 GameStream 主机',
    vnc: '创建 VNC 设备',
  };
</script>

<Modal
  open={Boolean(kind)}
  title={kind ? titles[kind] : ''}
  width="520px"
  {onClose}
>
  {#if kind === 'android'}
    <AndroidWizard {onClose} {onStreamDevice} />
  {:else if kind === 'gamestream'}
    <GameStreamWizard {onClose} />
  {:else if kind === 'vnc'}
    <VncWizard {onClose} />
  {/if}
</Modal>