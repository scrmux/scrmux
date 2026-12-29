export interface PluginSettingField {
  key: string;
  label?: string;
  description?: string;
  type?: 'string' | 'text' | 'textarea' | 'password' | 'number' | 'boolean' | 'select' | 'range' | 'slider' | 'color' | string;
  default?: unknown;
  placeholder?: string;
  min?: number;
  max?: number;
  step?: number;
  options?: Array<string | number | { label?: string; value: string | number }>;
}

export interface PluginManifest {
  id: string;
  name: string;
  version: string;
  description?: string;
  author?: string;
  icon?: string;
  iconPath?: string;
  scope?: 'session' | 'global';
  exclusiveSlots?: string[];
  category?: string;
  tags?: string[];
  entryUrl?: string;
  homepage?: string;
  repository?: string;
  permissions?: string[];
  sdkVersion?: string;
  sdk_version?: string;
  match?: {
    platforms?: string[];
    protocols?: string[];
  };
  settings?: PluginSettingField[];
  /** 插件是否通过 ctx.ui.onConfigure() 注册了自定义配置器 */
  hasConfigurator?: boolean;
  [key: string]: unknown;
}

export interface PersistedExternalPlugin {
  id: string;
  url: string;
  manifest: PluginManifest;
  isDev: boolean;
  builtin: boolean;
}

export interface PermissionDisplayInfo {
  id: string;
  label: string;
  desc: string;
  level: 'safe' | 'warn' | 'high';
}

export interface SdkCompatibility {
  mismatch: boolean;
  level: 'ok' | 'warn' | 'err';
  pluginVersion: string;
  hostVersion: string;
}

export type StoreTab = 'discover' | 'installed' | 'developer';