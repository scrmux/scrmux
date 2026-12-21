import { authedFetch, extractErrorMessage, readResponseBody } from './http';
import { i18n } from '../stores/i18n.svelte';

export interface ServerBootstrapConfig {
  listen: string;
  tls: boolean;
  domain: string;
  trusted_proxies: string[];
}

export interface ServerConfig {
  bootstrap: ServerBootstrapConfig;
  mcp_secret: string;
  disable_mcp: boolean;
  trusted_ips: string[];
  has_pin: boolean;
  mtu: number;
  udp_range_start: number;
  udp_range_end: number;
  ice_servers: string[];
}

export interface UpdateServerConfigPayload {
  mcp_secret?: string;
  disable_mcp?: boolean;
  trusted_ips?: string[];
  pin?: string;
  mtu?: number;
  udp_range_start?: number;
  udp_range_end?: number;
  ice_servers?: string[];
}

function parseServerConfig(json: Record<string, unknown>): ServerConfig {
  const b = (json.bootstrap && typeof json.bootstrap === 'object'
    ? json.bootstrap
    : {}) as Record<string, unknown>;

  return {
    bootstrap: {
      listen: String(b.listen ?? ''),
      tls: Boolean(b.tls),
      domain: String(b.domain ?? ''),
      trusted_proxies: Array.isArray(b.trusted_proxies) ? b.trusted_proxies.map(String) : [],
    },
    mcp_secret: String(json.mcp_secret ?? ''),
    disable_mcp: Boolean(json.disable_mcp),
    trusted_ips: Array.isArray(json.trusted_ips) ? json.trusted_ips.map(String) : [],
    has_pin: Boolean(json.has_pin),
    mtu: Number(json.mtu ?? 1200),
    udp_range_start: Number(json.udp_range_start ?? 0),
    udp_range_end: Number(json.udp_range_end ?? 0),
    ice_servers: Array.isArray(json.ice_servers) ? json.ice_servers.map(String) : [],
  };
}

export async function fetchServerConfigApi(): Promise<ServerConfig> {
  const res = await authedFetch('/api/config');
  const body = await readResponseBody(res);
  if (!res.ok) {
    throw new Error(extractErrorMessage(body, i18n.t('server.load_failed')));
  }
  return parseServerConfig(body.json || {});
}

export async function updateServerConfigApi(
  payload: UpdateServerConfigPayload
): Promise<ServerConfig> {
  const res = await authedFetch('/api/config', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  });
  const body = await readResponseBody(res);
  if (!res.ok) {
    throw new Error(extractErrorMessage(body, i18n.t('server.save_failed')));
  }
  return parseServerConfig(body.json || {});
}

export async function rotateMcpSecretApi(): Promise<ServerConfig> {
  const res = await authedFetch('/api/config/mcp-secret/rotate', {
    method: 'POST',
  });
  const body = await readResponseBody(res);
  if (!res.ok) {
    throw new Error(extractErrorMessage(body, i18n.t('server.save_failed')));
  }
  return parseServerConfig(body.json || {});
}