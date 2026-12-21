const AUTH_PATHS = new Set(['/login', '/setup', '/unlock']);

export function isAuthPath(pathname = window.location.pathname): boolean {
  const normalized = pathname.replace(/\/+$/, '') || '/';
  return AUTH_PATHS.has(normalized);
}

export async function readResponseBody(res: Response): Promise<{ json: Record<string, unknown> | null; text: string }> {
  const ct = res.headers.get('content-type') || '';
  if (ct.includes('application/json')) {
    try {
      const json = (await res.json()) as Record<string, unknown>;
      return { json, text: '' };
    } catch {
      return { json: null, text: '' };
    }
  }
  const text = await res.text().catch(() => '');
  return { json: null, text: text.trim() };
}

export function extractErrorMessage(
  body: { json: Record<string, unknown> | null; text: string },
  fallback: string
): string {
  const err = body.json?.error ?? body.json?.message;
  if (typeof err === 'string' && err.trim()) return err;
  if (body.text) return body.text;
  return fallback;
}

/**
 * 用于需要登录态的控制台接口：遇到 401 或被中间件重定向到认证页时，直接跳往登录/解锁页。
 */
export async function authedFetch(input: RequestInfo | URL, init?: RequestInit): Promise<Response> {
  const res = await fetch(input, init);

  if (res.redirected) {
    try {
      const targetPath = new URL(res.url).pathname.replace(/\/+$/, '') || '/';
      if (AUTH_PATHS.has(targetPath) && !isAuthPath()) {
        const back = `${window.location.pathname}${window.location.search}`;
        const nextUrl =
          targetPath === '/login'
            ? `/login?redirect=${encodeURIComponent(back)}`
            : targetPath;
        window.location.replace(nextUrl);
        throw new Error('Authentication required');
      }
    } catch (e) {
      if (e instanceof Error && e.message === 'Authentication required') throw e;
    }
  }

  if (res.status === 401 && !isAuthPath()) {
    const back = `${window.location.pathname}${window.location.search}`;
    window.location.replace(`/login?redirect=${encodeURIComponent(back)}`);
    throw new Error('Unauthorized');
  }

  return res;
}