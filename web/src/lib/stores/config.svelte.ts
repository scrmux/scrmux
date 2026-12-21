import { SvelteMap } from 'svelte/reactivity';
import { authedFetch } from '../api/http';
import type { ConfigParamSchema, DeviceConfigEntry } from '../types/schema';

const STORAGE_KEY = 'global_settings';

const DEFAULT_SETTINGS: Record<string, unknown> = {
  protocol_transport: 'webrtc',
  video_codec: 'h264',
  audio_codec: 'opus',
  plugin_clipboard_broadcast: false,
  _device_config: {},
};

function readGlobalStorage(): Record<string, unknown> {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    if (raw) {
      const parsed = JSON.parse(raw);
      if (parsed && typeof parsed === 'object') {
        return { ...DEFAULT_SETTINGS, ...parsed };
      }
    }
  } catch {
    // ignore
  }
  return { ...DEFAULT_SETTINGS };
}

export function getParamDefault(param: ConfigParamSchema): unknown {
  if (param.default !== undefined) return param.default;
  if (param.default_value !== undefined) return param.default_value;
  if (param.defaultValue !== undefined) return param.defaultValue;
  if (param.type === 'boolean') return false;
  if (param.options?.length) {
    const first = param.options[0];
    return typeof first === 'object' ? first.value : first;
  }
  return '';
}

function normalizeSchemaResponse(raw: unknown): ConfigParamSchema[] {
  if (Array.isArray(raw)) return raw as ConfigParamSchema[];
  if (raw && typeof raw === 'object') {
    const obj = raw as Record<string, unknown>;
    if (Array.isArray(obj.params)) return obj.params as ConfigParamSchema[];
    if (Array.isArray(obj.config)) return obj.config as ConfigParamSchema[];
  }
  return [];
}

/** 对齐旧版 device-config-ui.js 的 video_bit_rate 单位兼容转换 */
export function normalizeDriverValues(
  deviceType: string,
  schema: ConfigParamSchema[],
  values: Record<string, unknown>,
  legacyBare = false
): Record<string, unknown> {
  const result = { ...values };
  const bitrate = schema.find((p) => p.name === 'video_bit_rate');
  const value = result.video_bit_rate;
  if (!bitrate || value === undefined || value === null || value === '') return result;

  if (bitrate.type !== 'slider' && typeof value === 'number') {
    result.video_bit_rate = `${value}M`;
    return result;
  }
  if (
    bitrate.type !== 'slider' ||
    (deviceType !== 'android' && deviceType !== 'gamestream') ||
    typeof value !== 'string' ||
    value.trim() === ''
  ) {
    return result;
  }

  const match = value.trim().match(/^(\d+(?:\.\d+)?)\s*([kmg])?$/i);
  if (!match || (!match[2] && !legacyBare)) return result;

  const unit = (match[2] || '').toUpperCase();
  const factor =
    unit === 'G'
      ? 1000
      : unit === 'M'
        ? 1
        : unit === 'K'
          ? 0.001
          : deviceType === 'gamestream'
            ? 0.001
            : 0.000001;
  const mbps = Number(match[1]) * factor;
  result.video_bit_rate = legacyBare ? Math.round(mbps) : mbps;
  return result;
}

function createConfigStore() {
  let settings = $state<Record<string, unknown>>(readGlobalStorage());
  const schemas = new SvelteMap<string, ConfigParamSchema[]>();
  const inflight = new Map<string, Promise<ConfigParamSchema[]>>();

  function persist() {
    try {
      localStorage.setItem(STORAGE_KEY, JSON.stringify(settings));
    } catch {
      // ignore
    }
  }

  async function ensureSchema(deviceType: string): Promise<ConfigParamSchema[]> {
    const key = (deviceType || 'unknown').toLowerCase();
    const cached = schemas.get(key);
    if (cached) return cached;

    const existing = inflight.get(key);
    if (existing) return existing;

    const req = (async () => {
      try {
        const res = await authedFetch(
          `/api/device/configDescription?device_type=${encodeURIComponent(key)}`
        );
        if (!res.ok) return [];
        const list = normalizeSchemaResponse(await res.json());
        schemas.set(key, list);
        return list;
      } catch {
        return [];
      } finally {
        inflight.delete(key);
      }
    })();

    inflight.set(key, req);
    return req;
  }

  function getUniversalDefaults(): Record<string, unknown> {
    const schema = schemas.get('universal') || [];
    const out: Record<string, unknown> = {};
    for (const p of schema) {
      const stored = settings[p.name];
      out[p.name] =
        stored !== undefined && stored !== null && stored !== ''
          ? stored
          : getParamDefault(p);
    }
    return out;
  }

  function setUniversalDefaults(values: Record<string, unknown>) {
    settings = { ...settings, ...values };
    persist();
  }

  function resetUniversalDefaults() {
    const schema = schemas.get('universal') || [];
    const next = { ...settings };
    for (const p of schema) {
      delete next[p.name];
    }
    settings = next;
    persist();
  }

  function getDeviceEntry(uuid: string): {
    ignored: boolean;
    universal: Record<string, unknown>;
    driver_config: Record<string, unknown>;
  } {
    const map = settings._device_config as Record<string, DeviceConfigEntry> | undefined;
    const raw = map?.[uuid];
    return {
      ignored: Boolean(raw?.ignored),
      universal: raw?.universal && typeof raw.universal === 'object' ? raw.universal : {},
      driver_config: raw?.driver_config && typeof raw.driver_config === 'object' ? raw.driver_config : {},
    };
  }

  function saveDeviceConfig(
    uuid: string,
    universalOverrides: Record<string, unknown>,
    driverConfig: Record<string, unknown>
  ) {
    const prevMap = (settings._device_config as Record<string, DeviceConfigEntry>) || {};
    const prevEntry = prevMap[uuid] || {};

    // 只保留非空覆盖项，留空字段不存储以保证始终继承全局设置
    const cleanUniversal: Record<string, unknown> = {};
    for (const [k, v] of Object.entries(universalOverrides)) {
      if (v !== undefined && v !== null && v !== '') {
        cleanUniversal[k] = v;
      }
    }

    const cleanDriver: Record<string, unknown> = {};
    for (const [k, v] of Object.entries(driverConfig)) {
      if (v !== undefined && v !== null && v !== '') {
        cleanDriver[k] = v;
      }
    }

    settings = {
      ...settings,
      _device_config: {
        ...prevMap,
        [uuid]: {
          ignored: Boolean(prevEntry.ignored),
          universal: cleanUniversal,
          driver_config: cleanDriver,
        },
      },
    };
    persist();
  }

  function resetDeviceConfig(uuid: string) {
    const prevMap = (settings._device_config as Record<string, DeviceConfigEntry>) || {};
    const prevEntry = prevMap[uuid] || {};
    settings = {
      ...settings,
      _device_config: {
        ...prevMap,
        [uuid]: {
          ignored: Boolean(prevEntry.ignored),
          universal: {},
          driver_config: {},
        },
      },
    };
    persist();
  }

  /** 供设备配置表单初始化驱动段：合并已存 driver_config 与 Schema 默认值 */
  function getDriverFormValues(uuid: string, deviceType: string): Record<string, unknown> {
    const type = deviceType.toLowerCase();
    const drvSchema = schemas.get(type) || [];
    const entry = getDeviceEntry(uuid);
    const normalized = normalizeDriverValues(type, drvSchema, entry.driver_config, true);

    const out: Record<string, unknown> = {};
    for (const p of drvSchema) {
      const val = normalized[p.name];
      out[p.name] = val !== undefined && val !== null && val !== '' ? val : getParamDefault(p);
    }
    return out;
  }

  /** 计算最终生效的串流参数：通用项按「设备覆盖 -> 全局设置 -> Schema 默认」回退 */
  function getMergedConfig(uuid: string, deviceType: string) {
    const type = deviceType.toLowerCase();
    const uniSchema = schemas.get('universal') || [];
    const drvSchema = schemas.get(type) || [];
    const entry = getDeviceEntry(uuid);
    const globalDefaults = getUniversalDefaults();
    const driverValues = normalizeDriverValues(type, drvSchema, entry.driver_config, true);

    const universal: Record<string, unknown> = {};
    const uniKeys = new Set([...uniSchema.map((p) => p.name), ...Object.keys(entry.universal)]);
    for (const key of uniKeys) {
      const devVal = entry.universal[key];
      if (devVal !== undefined && devVal !== null && devVal !== '') {
        universal[key] = devVal;
      } else if (globalDefaults[key] !== undefined && globalDefaults[key] !== '') {
        universal[key] = globalDefaults[key];
      } else if (settings[key] !== undefined && settings[key] !== '') {
        universal[key] = settings[key];
      }
    }

    const driver: Record<string, unknown> = {};
    for (const p of drvSchema) {
      const devVal = driverValues[p.name];
      if (devVal !== undefined && devVal !== null && devVal !== '') {
        driver[p.name] = devVal;
      } else {
        const def = getParamDefault(p);
        if (def !== undefined && def !== null && def !== '') driver[p.name] = def;
      }
    }
    for (const [k, v] of Object.entries(driverValues)) {
      if (!(k in driver) && v !== undefined && v !== null && v !== '') {
        driver[k] = v;
      }
    }

    return {
      universal,
      driver,
      combined: { ...universal, ...driver },
    };
  }

  function formatConfigSummary(uuid: string, deviceType: string): string {
    const uniSchema = schemas.get('universal') || [];
    const drvSchema = schemas.get(deviceType.toLowerCase()) || [];
    const { universal, driver } = getMergedConfig(uuid, deviceType);

    const parts: string[] = [];
    const collect = (list: ConfigParamSchema[], vals: Record<string, unknown>) => {
      for (const p of list) {
        const val = vals[p.name];
        if (val === undefined || val === null || val === '') continue;
        const isCore = [
          'protocol_transport',
          'transport_protocol',
          'video_codec',
          'audio_codec',
        ].includes(p.name);
        if (!p.badge && !isCore) continue;

        if (p.type === 'boolean') {
          if (val === true || val === 'true') parts.push(p.label || p.name);
        } else {
          let text = String(val);
          if (p.name === 'video_bit_rate') {
            const num = Number(val);
            if (p.type === 'slider' && p.unit) text = `${val}${p.unit}`;
            else if (num >= 1_000_000) text = `${Math.round(num / 1_000_000)}M`;
            else if (num >= 1_000) text = `${Math.round(num / 1_000)}K`;
          } else if (p.name === 'max_fps' || p.name === 'frameRate') {
            text = `${val}FPS`;
          } else if (p.name.includes('codec') || p.name.includes('protocol')) {
            text = text.toUpperCase();
          }
          parts.push(text);
        }
      }
    };

    collect(uniSchema, universal);
    collect(drvSchema, driver);
    return parts.length ? parts.join(' · ') : '默认串流配置';
  }

  return {
    schemas,
    ensureSchema,
    getUniversalDefaults,
    setUniversalDefaults,
    resetUniversalDefaults,
    getDeviceEntry,
    getDriverFormValues,
    saveDeviceConfig,
    resetDeviceConfig,
    getMergedConfig,
    formatConfigSummary,
  };
}

export const configStore = createConfigStore();