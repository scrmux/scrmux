import { extractErrorMessage, readResponseBody } from './http';

export interface UnlockResponse {
  result: 'success' | 'failed' | 'error';
  message?: string;
  token?: string;
  leftTries?: number;
  lockUntil?: string;
}

/** 仅允许站内相对路径（以单个 / 开头，防止开放重定向） */
export function getSafeRedirectTarget(search = window.location.search): string {
  const params = new URLSearchParams(search);
  const redirect = params.get('redirect');
  if (redirect && redirect.startsWith('/') && !redirect.startsWith('//')) {
    return redirect;
  }
  return '/console/devices';
}

export async function setupAdminApi(username: string, password: string): Promise<{ message: string }> {
  const res = await fetch('/api/setup', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ username: username.trim(), password }),
  });
  const body = await readResponseBody(res);
  if (!res.ok) {
    const err = new Error(extractErrorMessage(body, `Setup failed (HTTP ${res.status})`)) as Error & {
      status?: number;
    };
    err.status = res.status;
    throw err;
  }
  return {
    message: typeof body.json?.message === 'string' ? body.json.message : 'Setup successful',
  };
}

export async function loginWithPasswordApi(username: string, password: string): Promise<void> {
  const res = await fetch('/api/login', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ username: username.trim(), password }),
  });
  const body = await readResponseBody(res);
  if (!res.ok) {
    throw new Error(extractErrorMessage(body, `Login failed (HTTP ${res.status})`));
  }
}

export async function unlockWithPinApi(pin: string): Promise<{ status: number; data: UnlockResponse }> {
  const res = await fetch('/api/unlock', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ pin }),
  });
  const body = await readResponseBody(res);
  const json = body.json;

  if (json && typeof json.result === 'string') {
    return {
      status: res.status,
      data: {
        result: json.result as UnlockResponse['result'],
        message: typeof json.message === 'string' ? json.message : undefined,
        token: typeof json.token === 'string' ? json.token : undefined,
        leftTries: typeof json.leftTries === 'number' ? json.leftTries : undefined,
        lockUntil: typeof json.lockUntil === 'string' ? json.lockUntil : undefined,
      },
    };
  }

  return {
    status: res.status,
    data: {
      result: 'error',
      message: extractErrorMessage(body, `Unlock failed (HTTP ${res.status})`),
    },
  };
}