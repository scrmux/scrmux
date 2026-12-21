export type SchemaOption =
  | string
  | number
  | { label?: string; value: string | number };

export interface ConfigParamSchema {
  name: string;
  type: 'boolean' | 'select' | 'slider' | 'number' | 'string' | 'text' | string;
  label?: string;
  description?: string;
  required?: boolean;
  default?: unknown;
  default_value?: unknown;
  defaultValue?: unknown;
  options?: SchemaOption[];
  min?: number;
  max?: number;
  step?: number;
  unit?: string;
  badge?: boolean;
}

export interface DeviceConfigEntry {
  ignored?: boolean;
  universal?: Record<string, unknown>;
  driver_config?: Record<string, unknown>;
  /** 兼容 Phase 2B 早期写入的旧键名 */
//   driver?: Record<string, unknown>;
}