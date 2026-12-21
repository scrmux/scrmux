import { extractErrorMessage, readResponseBody } from '../api/http';

export interface PasskeySupport {
  supported: boolean;
  reason?: string;
}

export function checkPasskeySupport(): PasskeySupport {
  const host = window.location.hostname;
  const isHttps = window.location.protocol === 'https:' && window.isSecureContext === true;
  const hasDot = host.includes('.');
  const isIPv4 = /^\d+(\.\d+){3}$/.test(host);
  const isIPv6 = host.includes(':');
  const hasWebAuthn = Boolean(window.PublicKeyCredential);

  if (isHttps && hasDot && !isIPv4 && !isIPv6 && hasWebAuthn) {
    return { supported: true };
  }

  return {
    supported: false,
    reason: 'Passkey 需要通过 HTTPS 域名访问，且使用支持 WebAuthn 的浏览器',
  };
}

export function base64UrlEncode(input: ArrayBuffer | Uint8Array): string {
  const bytes = input instanceof Uint8Array ? input : new Uint8Array(input);
  let binary = '';
  for (let i = 0; i < bytes.length; i++) {
    binary += String.fromCharCode(bytes[i]);
  }
  return btoa(binary).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/g, '');
}

export function base64UrlDecode(str: string): Uint8Array<ArrayBuffer> {
  const base64 = str.replace(/-/g, '+').replace(/_/g, '/');
  const padded = base64.padEnd(base64.length + ((4 - (base64.length % 4)) % 4), '=');
  const binary = atob(padded);
  const buffer = new ArrayBuffer(binary.length);
  const bytes = new Uint8Array(buffer);
  for (let i = 0; i < binary.length; i++) {
    bytes[i] = binary.charCodeAt(i);
  }
  return bytes;
}

export async function loginWithPasskey(username: string): Promise<void> {
  const trimmed = username.trim();
  if (!trimmed) throw new Error('请先输入用户名');

  const beginRes = await fetch('/api/passkey/login/begin', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ username: trimmed }),
  });
  const beginBody = await readResponseBody(beginRes);
  if (!beginRes.ok || !beginBody.json?.publicKey) {
    throw new Error(extractErrorMessage(beginBody, '获取 Passkey 登录挑战失败'));
  }

  const rawPk = beginBody.json.publicKey as Record<string, unknown>;
  const allowCredentials = Array.isArray(rawPk.allowCredentials)
    ? (rawPk.allowCredentials as Array<Record<string, unknown>>).map((cred) => ({
        ...cred,
        type: 'public-key' as const,
        id: base64UrlDecode(String(cred.id)),
      }))
    : undefined;

  const publicKey: PublicKeyCredentialRequestOptions = {
    ...(rawPk as unknown as PublicKeyCredentialRequestOptions),
    challenge: base64UrlDecode(String(rawPk.challenge)),
    ...(allowCredentials ? { allowCredentials } : {}),
  };

  const credential = (await navigator.credentials.get({ publicKey })) as PublicKeyCredential | null;
  if (!credential) {
    throw new Error('已取消 Passkey 验证');
  }

  const response = credential.response as AuthenticatorAssertionResponse;
  const finishPayload: Record<string, unknown> = {
    id: credential.id,
    rawId: base64UrlEncode(credential.rawId),
    type: credential.type,
    authenticatorAttachment: credential.authenticatorAttachment ?? null,
    clientExtensionResults: credential.getClientExtensionResults(),
    response: {
      clientDataJSON: base64UrlEncode(response.clientDataJSON),
      authenticatorData: base64UrlEncode(response.authenticatorData),
      signature: base64UrlEncode(response.signature),
      ...(response.userHandle && response.userHandle.byteLength > 0
        ? { userHandle: base64UrlEncode(response.userHandle) }
        : {}),
    },
  };

  const finishRes = await fetch('/api/passkey/login/finish', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(finishPayload),
  });
  const finishBody = await readResponseBody(finishRes);
  if (!finishRes.ok) {
    throw new Error(extractErrorMessage(finishBody, 'Passkey 登录校验失败'));
  }
}

export async function registerPasskey(name: string): Promise<void> {
  const beginRes = await fetch('/api/account/passkey/begin', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ name: name.trim() }),
  });
  const beginBody = await readResponseBody(beginRes);
  if (!beginRes.ok || !beginBody.json?.publicKey) {
    throw new Error(extractErrorMessage(beginBody, '获取 Passkey 注册挑战失败'));
  }

  const rawPk = beginBody.json.publicKey as Record<string, unknown>;
  const rawUser = rawPk.user as Record<string, unknown>;
  const excludeCredentials = Array.isArray(rawPk.excludeCredentials)
    ? (rawPk.excludeCredentials as Array<Record<string, unknown>>).map((cred) => ({
        ...cred,
        type: 'public-key' as const,
        id: base64UrlDecode(String(cred.id)),
      }))
    : undefined;

  const publicKey: PublicKeyCredentialCreationOptions = {
    ...(rawPk as unknown as PublicKeyCredentialCreationOptions),
    challenge: base64UrlDecode(String(rawPk.challenge)),
    user: {
      ...(rawUser as unknown as PublicKeyCredentialUserEntity),
      id: base64UrlDecode(String(rawUser.id)),
    },
    ...(excludeCredentials ? { excludeCredentials } : {}),
  };

  const credential = (await navigator.credentials.create({ publicKey })) as PublicKeyCredential | null;
  if (!credential) {
    throw new Error('已取消 Passkey 注册');
  }

  const response = credential.response as AuthenticatorAttestationResponse;
  const transports =
    typeof response.getTransports === 'function' ? response.getTransports() : undefined;

  const finishPayload = {
    id: credential.id,
    rawId: base64UrlEncode(credential.rawId),
    type: credential.type,
    authenticatorAttachment: credential.authenticatorAttachment ?? null,
    clientExtensionResults: credential.getClientExtensionResults(),
    response: {
      clientDataJSON: base64UrlEncode(response.clientDataJSON),
      attestationObject: base64UrlEncode(response.attestationObject),
      ...(transports ? { transports } : {}),
    },
  };

  const finishRes = await fetch('/api/account/passkey/finish', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(finishPayload),
  });
  const finishBody = await readResponseBody(finishRes);
  if (!finishRes.ok) {
    throw new Error(extractErrorMessage(finishBody, 'Passkey 注册校验失败'));
  }
}