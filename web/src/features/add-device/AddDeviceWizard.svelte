<script module lang="ts">
  export type AddDeviceKind = 'android' | 'gamestream' | 'vnc';
</script>

<script lang="ts">
  import Modal from '../../lib/components/Modal.svelte';
  import AndroidWizard from './AndroidWizard.svelte';
  import GameStreamWizard from './GameStreamWizard.svelte';
  import VncWizard from './VncWizard.svelte';
  import type { Device } from '../../lib/types/device';
  import { i18n } from '../../lib/stores/i18n.svelte';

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
    android: i18n.t('wizard.android_title'),
    gamestream: i18n.t('wizard.gamestream_title'),
    vnc: i18n.t('wizard.vnc_title'),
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