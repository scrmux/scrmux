import { SvelteMap, SvelteSet } from 'svelte/reactivity';
import type { Device, DeviceFilter, StreamingStatus } from '../types/device';
import {
  fetchDeviceList,
  fetchStreamingStatus,
  removeDeviceApi,
  renameDeviceApi,
} from '../api/devices';
import { toast } from './toast.svelte';
import { i18n } from './i18n.svelte';

const POLL_INTERVAL_MS = 3000;
const IGNORED_STORAGE_KEY = 'scrmux_ignored_devices';

function loadIgnoredSet(): string[] {
  try {
    const raw = localStorage.getItem(IGNORED_STORAGE_KEY);
    if (raw) {
      const parsed = JSON.parse(raw);
      if (Array.isArray(parsed)) return parsed.map(String);
    }
    // 兼容旧版 global_settings._device_config 中保存的忽略标记
    const legacy = localStorage.getItem('global_settings');
    if (legacy) {
      const cfg = JSON.parse(legacy)?._device_config;
      if (cfg && typeof cfg === 'object') {
        return Object.entries(cfg)
          .filter(([, v]) => Boolean((v as { ignored?: boolean })?.ignored))
          .map(([k]) => k);
      }
    }
  } catch {
    // ignore storage errors
  }
  return [];
}

function normalizeCategory(type?: string): Exclude<DeviceFilter, 'all' | 'streaming'> {
  const t = (type || '').toLowerCase();
  if (t === 'android') return 'android';
  if (t === 'gamestream') return 'gamestream';
  if (t === 'vnc') return 'vnc';
  return 'other';
}

function createDevicesStore() {
  let devices = $state<Device[]>([]);
  let loading = $state(false);
  let error = $state<string | null>(null);
  let filter = $state<DeviceFilter>('all');
  let showIgnored = $state(false);

  const streamingMap = new SvelteMap<string, StreamingStatus>();
  const ignoredIds = new SvelteSet<string>(loadIgnoredSet());
  const removingIds = new SvelteSet<string>();

  let generation = 0;
  let pollingBusy = false;

  function persistIgnored() {
    try {
      localStorage.setItem(IGNORED_STORAGE_KEY, JSON.stringify([...ignoredIds]));
    } catch {
      // ignore
    }
  }

  async function pollStatuses(force = false) {
    if (pollingBusy) return;
    if (!force && document.visibilityState !== 'visible') return;
    const uuids = devices.map((d) => d.device_uuid).filter(Boolean);
    if (!uuids.length) return;

    pollingBusy = true;
    const gen = generation;
    try {
      const results = await Promise.all(
        uuids.map(async (uuid) => [uuid, await fetchStreamingStatus(uuid)] as const)
      );
      if (gen !== generation) return;
      for (const [uuid, status] of results) {
        streamingMap.set(uuid, status);
      }
    } finally {
      pollingBusy = false;
    }
  }

  async function refresh(silent = false) {
    generation += 1;
    const gen = generation;
    loading = true;
    error = null;

    try {
      const list = await fetchDeviceList();
      if (gen !== generation) return;
      devices = list;

      streamingMap.clear();
      for (const d of list) {
        if (!d.device_uuid) continue;
        streamingMap.set(d.device_uuid, {
          streaming: Boolean(d.device_streaming),
          config:
            d.device_stream_config && typeof d.device_stream_config === 'object'
              ? d.device_stream_config
              : {},
        });
      }

      if (!silent) {
        toast.show(`Refreshed. Found: ${list.length} devices`, 'success');
      }
    } catch (err) {
      error = err instanceof Error ? err.message : 'Failed to fetch device list';
      toast.show('Failed to fetch device list', 'error');
    } finally {
      if (gen === generation) loading = false;
    }
  }

  function startPolling(): () => void {
    const timer = window.setInterval(() => pollStatuses(false), POLL_INTERVAL_MS);
    const onVisible = () => {
      if (document.visibilityState === 'visible') pollStatuses(true);
    };
    const onPageShow = () => pollStatuses(true);

    document.addEventListener('visibilitychange', onVisible);
    window.addEventListener('pageshow', onPageShow);

    return () => {
      window.clearInterval(timer);
      document.removeEventListener('visibilitychange', onVisible);
      window.removeEventListener('pageshow', onPageShow);
    };
  }

  function toggleIgnore(uuid: string) {
    if (ignoredIds.has(uuid)) {
      ignoredIds.delete(uuid);
      toast.show(i18n.t('devices.unignored'));
    } else {
      ignoredIds.add(uuid);
      toast.show(i18n.t('devices.ignored'));
    }
    persistIgnored();
  }

  async function removeDevice(uuid: string) {
    if (!uuid || removingIds.has(uuid)) return;
    removingIds.add(uuid);
    try {
      await removeDeviceApi(uuid);
      generation += 1;
      devices = devices.filter((d) => d.device_uuid !== uuid);
      streamingMap.delete(uuid);
      toast.show(i18n.t('devices.removed'), 'success');
    } catch (err) {
      toast.show(`Rename failed: ${err instanceof Error ? err.message : 'Unknown error'}`, 'error');
    } finally {
      removingIds.delete(uuid);
    }
  }

  async function renameDevice(uuid: string, nextName: string) {
    const trimmed = nextName.trim();
    await renameDeviceApi(uuid, trimmed);
    devices = devices.map((d) =>
      d.device_uuid === uuid ? { ...d, device_display_name: trimmed } : d
    );
    toast.show(i18n.t('devices.rename_updated'), 'success');
  }

  const ignoredCount = $derived(
    devices.filter((d) => ignoredIds.has(d.device_uuid)).length
  );

  const streamingCount = $derived(
    devices.filter((d) => streamingMap.get(d.device_uuid)?.streaming).length
  );

  const visibleDevices = $derived(
    devices.filter((d) => {
      if (!showIgnored && ignoredIds.has(d.device_uuid)) return false;
      if (filter === 'all') return true;
      if (filter === 'streaming') return Boolean(streamingMap.get(d.device_uuid)?.streaming);
      return normalizeCategory(d.device_type) === filter;
    })
  );

  return {
    get devices() { return devices; },
    get visibleDevices() { return visibleDevices; },
    get loading() { return loading; },
    get error() { return error; },
    get filter() { return filter; },
    set filter(v: DeviceFilter) { filter = v; },
    get showIgnored() { return showIgnored; },
    set showIgnored(v: boolean) { showIgnored = v; },
    get ignoredCount() { return ignoredCount; },
    get streamingCount() { return streamingCount; },
    streamingMap,
    ignoredIds,
    removingIds,
    refresh,
    startPolling,
    toggleIgnore,
    removeDevice,
    renameDevice,
  };
}

export const devicesStore = createDevicesStore();