import { authedFetch, extractErrorMessage, readResponseBody } from './http';
import {i18n} from '../stores/i18n.svelte';

export interface DiscoveredAndroidService {
  name: string;
  serviceType: 'pairing' | 'connect' | 'unknown';
  ip: string;
  addresses: string[];
  port: number;
}

export interface AndroidQRChallenge {
  service: string;
  password: string;
  image: string;
}

export interface DiscoveredGameStreamHost {
  id: string;
  name: string;
  ip: string;
  addresses: string[];
  port: number;
  paired: boolean;
}

function normalizeAndroidService(raw: Record<string, unknown>): DiscoveredAndroidService {
  const rawType = String(
    raw.service_type ?? raw.serviceType ?? raw.type ?? raw.kind ?? raw.mode ?? ''
  ).toLowerCase();
  const name = String(raw.instance_name ?? raw.service_name ?? raw.name ?? raw.host ?? '');
  const ip = String(raw.device_ip ?? raw.ip ?? raw.ipv4 ?? raw.host ?? '');
  const addresses = Array.isArray(raw.device_addresses)
    ? raw.device_addresses.map(String)
    : Array.isArray(raw.addresses)
      ? raw.addresses.map(String)
      : ip
        ? [ip]
        : [];
  const port = Number(raw.device_port ?? raw.port ?? 0);

  let serviceType: DiscoveredAndroidService['serviceType'] = 'unknown';
  if (rawType.includes('pair')) serviceType = 'pairing';
  else if (rawType.includes('connect') || rawType.includes('tls')) serviceType = 'connect';

  return {
    name: name || `${ip}:${port}`,
    serviceType,
    ip: ip || addresses[0] || '',
    addresses,
    port,
  };
}

function normalizeGameStreamHost(raw: Record<string, unknown>): DiscoveredGameStreamHost {
  const ip = String(raw.device_ip ?? raw.ip ?? raw.preferred_ip ?? raw.ipv4 ?? '');
  const addresses = Array.isArray(raw.addresses)
    ? raw.addresses.map(String)
    : Array.isArray(raw.ips)
      ? raw.ips.map(String)
      : ip
        ? [ip]
        : [];
  return {
    id: String(raw.device_id ?? raw.id ?? raw.name ?? ip),
    name: String(raw.name ?? raw.device_id ?? raw.host ?? ip),
    ip: ip || addresses[0] || '',
    addresses,
    port: Number(raw.device_port ?? raw.port ?? 47989),
    paired: Boolean(raw.paired ?? raw.device_pairing === 'credentials_present'),
  };
}

export async function discoverAndroidApi(signal?: AbortSignal): Promise<DiscoveredAndroidService[]> {
  const res = await authedFetch('/api/android/discover', { method: 'POST', signal });
  const body = await readResponseBody(res);
  if (!res.ok) throw new Error(extractErrorMessage(body, i18n.t('wizard.android_scan_failed')));
  const list = Array.isArray(body.json?.devices) ? body.json.devices : [];
  return list.map((item) => normalizeAndroidService(item as Record<string, unknown>));
}

export async function pairAndroidCodeApi(payload: {
  device_ip: string;
  device_addresses?: string[];
  device_port: number;
  code: string;
}): Promise<void> {
  const res = await authedFetch('/api/android/pair', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  });
  const body = await readResponseBody(res);
  if (!res.ok) throw new Error(extractErrorMessage(body, i18n.t('wizard.pair_failed')));
}

export async function createAndroidQRApi(signal?: AbortSignal): Promise<AndroidQRChallenge> {
  const res = await authedFetch('/api/android/qr', { method: 'POST', signal });
  const body = await readResponseBody(res);
  if (!res.ok) throw new Error(extractErrorMessage(body, i18n.t('wizard.android_qr_failed')));
  return {
    service: String(body.json?.service || ''),
    password: String(body.json?.password || ''),
    image: String(body.json?.image || ''),
  };
}

export async function pairAndroidQRApi(payload: {
  device_ip: string;
  device_addresses?: string[];
  device_port: number;
  password: string;
}, signal?: AbortSignal): Promise<void> {
  const res = await authedFetch('/api/android/qr/pair', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
    signal,
  });
  const body = await readResponseBody(res);
  if (!res.ok) throw new Error(extractErrorMessage(body, i18n.t('wizard.android_qr_pair_failed')));
}

export async function connectAndroidApi(payload: {
  device_ip: string;
  device_addresses?: string[];
  device_port: number;
}): Promise<void> {
  const res = await authedFetch('/api/android/connect', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  });
  const body = await readResponseBody(res);
  if (!res.ok) throw new Error(extractErrorMessage(body, i18n.t('wizard.android_connect_failed')));
}

export async function discoverGameStreamApi(signal?: AbortSignal): Promise<DiscoveredGameStreamHost[]> {
  const res = await authedFetch('/api/gamestream/discover', { signal });
  const body = await readResponseBody(res);
  if (!res.ok) throw new Error(extractErrorMessage(body, i18n.t('wizard.gamestream_scan_failed')));
  const list = Array.isArray(body.json?.devices) ? body.json.devices : [];
  return list.map((item) => normalizeGameStreamHost(item as Record<string, unknown>));
}

export async function pairGameStreamApi(payload: {
  device_id?: string;
  device_ip: string;
  device_port: number;
  pin: string;
}): Promise<void> {
  const res = await authedFetch('/api/gamestream/pair', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  });
  const body = await readResponseBody(res);
  if (!res.ok) throw new Error(extractErrorMessage(body, i18n.t('wizard.gamestream_pair_failed')));
}

export async function createVncDeviceApi(payload: {
  displayName: string;
  ip: string;
  port: number;
  password: string;
}): Promise<string> {
  const res = await authedFetch('/api/vnc/create', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  });
  const body = await readResponseBody(res);
  if (!res.ok) throw new Error(extractErrorMessage(body, i18n.t('wizard.vnc_create_failed')));
  return String(body.json?.deviceUUID || '');
}