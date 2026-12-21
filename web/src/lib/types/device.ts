export interface Device {
  device_uuid: string;
  device_type: string;
  device_id?: string;
  device_display_name?: string;
  device_ip?: string;
  device_ipv6?: string;
  device_port?: number | string;
  device_connection_ip?: string;
  device_availability?: string;
  device_adb_state?: string;
  device_pairing?: string;
  device_streaming?: boolean;
  device_stream_config?: Record<string, string>;
}

export interface StreamingStatus {
  streaming: boolean;
  config: Record<string, string>;
}

export type DeviceFilter = 'all' | 'streaming' | 'android' | 'gamestream' | 'vnc' | 'other';