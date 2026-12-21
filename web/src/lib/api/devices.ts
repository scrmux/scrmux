import type { Device, StreamingStatus } from '../types/device';
import { authedFetch } from './http';

export async function fetchDeviceList(): Promise<Device[]> {
  const res = await authedFetch('/api/device/list');
  if (!res.ok) throw new Error(`HTTP ${res.status}`);
  const data = await res.json();
  return Array.isArray(data.devices) ? data.devices : [];
}

export async function fetchStreamingStatus(uuid: string): Promise<StreamingStatus> {
  if (!uuid) return { streaming: false, config: {} };
  try {
    const res = await authedFetch(`/api/device/streaming/status?device_uuid=${encodeURIComponent(uuid)}`);
    if (!res.ok) return { streaming: false, config: {} };
    const data = await res.json();
    return {
      streaming: Boolean(data.device_streaming),
      config:
        data.device_stream_config && typeof data.device_stream_config === 'object'
          ? data.device_stream_config
          : {},
    };
  } catch {
    return { streaming: false, config: {} };
  }
}

export async function removeDeviceApi(uuid: string): Promise<void> {
  const res = await authedFetch('/api/device/remove', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ device_uuid: uuid }),
  });
  if (!res.ok) {
    const err = await res.json().catch(() => ({}));
    throw new Error(err.error || `HTTP ${res.status}`);
  }
}

export async function renameDeviceApi(uuid: string, displayName: string): Promise<void> {
  // 注：字段名请与 webservice/apiDevices.go 中 handleUpdateDeviceDisplayName 核对
  const res = await authedFetch('/api/device/updateDisplayName', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ device_uuid: uuid, device_display_name: displayName }),
  });
  if (!res.ok) {
    const err = await res.json().catch(() => ({}));
    throw new Error(err.error || `HTTP ${res.status}`);
  }
}

export function buildStreamUrl(
  device: Device,
  status?: StreamingStatus,
  mergedConfig: Record<string, unknown> = {}
): string {
  const isJoining = Boolean(status?.streaming);
  const remoteConfig = status?.config || {};

  const payload: Record<string, unknown> = {
    device_uuid: device.device_uuid || '',
    device_type: device.device_type || '',
    device_id: device.device_id || '',
    device_ip:
      device.device_type === 'gamestream'
        ? device.device_connection_ip || device.device_ip || device.device_ipv6 || ''
        : device.device_ip || '',
    device_port:
      device.device_port !== undefined && device.device_port !== null
        ? String(device.device_port)
        : '',
    ...mergedConfig,
  };

  if (isJoining) {
    payload.join = 'true';
    if (remoteConfig.video_codec) payload.video_codec = remoteConfig.video_codec;
    if (remoteConfig.audio_codec) payload.audio_codec = remoteConfig.audio_codec;
  }

  const params = new URLSearchParams();
  for (const [k, v] of Object.entries(payload)) {
    if (v !== undefined && v !== null && v !== '') {
      params.set(k, String(v));
    }
  }

  return `/screen/${encodeURIComponent(device.device_uuid)}?${params.toString()}`;
}