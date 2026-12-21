import { authedFetch, extractErrorMessage, readResponseBody } from './http';

export interface PasskeyItem {
  id: string;
  name: string;
  rp_id: string;
  created_at: string;
}

export interface AccountInfo {
  username: string;
  password_enabled: boolean;
  passkeys: PasskeyItem[];
}

export async function fetchAccountApi(): Promise<AccountInfo> {
  const res = await authedFetch('/api/account');
  const body = await readResponseBody(res);
  if (!res.ok) {
    throw new Error(extractErrorMessage(body, `获取账户信息失败 (HTTP ${res.status})`));
  }
  const json = body.json || {};
  return {
    username: String(json.username || ''),
    password_enabled: Boolean(json.password_enabled),
    passkeys: Array.isArray(json.passkeys) ? (json.passkeys as PasskeyItem[]) : [],
  };
}

export async function updatePasswordApi(currentPassword: string, newPassword: string): Promise<void> {
  const res = await authedFetch('/api/account/password', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      current_password: currentPassword,
      password: newPassword,
    }),
  });
  const body = await readResponseBody(res);
  if (!res.ok) {
    throw new Error(extractErrorMessage(body, `修改密码失败 (HTTP ${res.status})`));
  }
}

export async function setPasswordEnabledApi(enabled: boolean): Promise<void> {
  const res = await authedFetch('/api/account/password-enabled', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ enabled }),
  });
  const body = await readResponseBody(res);
  if (!res.ok) {
    throw new Error(extractErrorMessage(body, `更新密码登录状态失败 (HTTP ${res.status})`));
  }
}

export async function deletePasskeyApi(id: string): Promise<void> {
  const res = await authedFetch('/api/account/passkey/delete', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ id }),
  });
  const body = await readResponseBody(res);
  if (!res.ok) {
    throw new Error(extractErrorMessage(body, `删除 Passkey 失败 (HTTP ${res.status})`));
  }
}