import { i18n } from './i18n.svelte';
import { toast } from './toast.svelte';

const KEY_LAST_SEEN = 'scrmux_release_last_seen';
const KEY_IGNORED = 'scrmux_release_ignored';
const KEY_CACHE = 'scrmux_release_latest_cache';
const DEFAULT_CACHE_TTL = 30 * 60 * 1000;
const DEFAULT_REPO_URL = 'https://github.com/scrmux/scrmux';
const IS_RELEASE_VERSION = /^v?\d+\.\d+\.\d+$/i;

export type ReleaseMode = 'update-available' | 'just-updated';

export interface ReleaseInfo {
  tag_name: string;
  name: string;
  body: string;
  html_url: string;
  published_at: string;
}

type FetchResult =
  | { status: 'ok'; data: ReleaseInfo }
  | { status: 'not_found' | 'rate_limited' | 'error'; data: null };

interface CoreVersion {
  major: number;
  minor: number;
  patch: number;
  normalized: string;
}

function readStorage(key: string): string | null {
  try {
    return localStorage.getItem(key);
  } catch {
    return null;
  }
}

function writeStorage(key: string, value: string): void {
  try {
    localStorage.setItem(key, value);
  } catch {
    // 忽略存储空间不足或隐私模式异常
  }
}

function parseRepo(repoUrl: string): { owner: string; repo: string } | null {
  const match = String(repoUrl || '').match(/github\.com\/([^/]+)\/([^/#?]+)/i);
  if (!match) return null;
  return { owner: match[1], repo: match[2].replace(/\.git$/i, '') };
}

function parseCoreVersion(v: string): CoreVersion | null {
  const match = String(v || '').trim().match(/^v?(\d+)\.(\d+)\.(\d+)/i);
  if (!match) return null;
  return {
    major: Number(match[1]),
    minor: Number(match[2]),
    patch: Number(match[3]),
    normalized: `${match[1]}.${match[2]}.${match[3]}`,
  };
}

function normalizeVersion(v: string): string {
  return parseCoreVersion(v)?.normalized || String(v || '').trim().replace(/^v/i, '');
}

function compareSemver(a: string, b: string): -1 | 0 | 1 | null {
  const pa = parseCoreVersion(a);
  const pb = parseCoreVersion(b);
  if (!pa || !pb) return null;
  for (const key of ['major', 'minor', 'patch'] as const) {
    if (pa[key] !== pb[key]) return pa[key] > pb[key] ? 1 : -1;
  }
  return 0;
}

function pickReleaseFields(data: Record<string, unknown> | null): ReleaseInfo | null {
  if (!data || typeof data.tag_name !== 'string' || !data.tag_name) return null;
  return {
    tag_name: data.tag_name,
    name: typeof data.name === 'string' && data.name ? data.name : data.tag_name,
    body: typeof data.body === 'string' ? data.body : '',
    html_url: typeof data.html_url === 'string' ? data.html_url : '',
    published_at: typeof data.published_at === 'string' ? data.published_at : '',
  };
}

async function fetchLatestRelease(
  owner: string,
  repo: string,
  options: { cacheTtl: number; bypassCache: boolean }
): Promise<FetchResult> {
  if (!options.bypassCache) {
    const raw = readStorage(KEY_CACHE);
    if (raw) {
      try {
        const cached = JSON.parse(raw) as { fetchedAt?: number; data?: ReleaseInfo };
        if (cached?.data?.tag_name && typeof cached.fetchedAt === 'number') {
          if (Date.now() - cached.fetchedAt < options.cacheTtl) {
            return { status: 'ok', data: cached.data };
          }
        }
      } catch {
        // 忽略损坏缓存
      }
    }
  }

  const res = await fetch(`https://api.github.com/repos/${owner}/${repo}/releases/latest`, {
    headers: { Accept: 'application/vnd.github+json' },
  });

  if (res.status === 403 || res.status === 429) {
    return { status: 'rate_limited', data: null };
  }
  if (!res.ok) {
    return { status: res.status === 404 ? 'not_found' : 'error', data: null };
  }

  const release = pickReleaseFields((await res.json()) as Record<string, unknown>);
  if (!release) {
    return { status: 'error', data: null };
  }

  writeStorage(KEY_CACHE, JSON.stringify({ fetchedAt: Date.now(), data: release }));
  return { status: 'ok', data: release };
}

async function fetchReleaseByTag(
  owner: string,
  repo: string,
  version: string
): Promise<FetchResult> {
  const raw = String(version || '').trim();
  const candidates = /^v/i.test(raw) ? [raw, raw.slice(1)] : [`v${raw}`, raw];

  for (const tag of candidates) {
    const res = await fetch(
      `https://api.github.com/repos/${owner}/${repo}/releases/tags/${encodeURIComponent(tag)}`,
      { headers: { Accept: 'application/vnd.github+json' } }
    );
    if (res.ok) {
      const release = pickReleaseFields((await res.json()) as Record<string, unknown>);
      return release ? { status: 'ok', data: release } : { status: 'error', data: null };
    }
    if (res.status === 403 || res.status === 429) {
      return { status: 'rate_limited', data: null };
    }
    if (res.status !== 404) {
      return { status: 'error', data: null };
    }
  }

  return { status: 'not_found', data: null };
}

function createReleaseStore() {
  let open = $state(false);
  let mode = $state<ReleaseMode>('update-available');
  let activeRelease = $state<ReleaseInfo | null>(null);
  let latestRelease = $state<ReleaseInfo | null>(null);
  let currentVersion = $state('');
  let repoUrl = $state(DEFAULT_REPO_URL);
  let checking = $state(false);
  let hasUpdate = $state(false);

  function showModal(nextMode: ReleaseMode, rel: ReleaseInfo) {
    mode = nextMode;
    activeRelease = rel;
    open = true;
  }

  function close() {
    open = false;
  }

  function ignoreActiveUpdate() {
    if (mode === 'update-available' && activeRelease) {
      writeStorage(KEY_IGNORED, normalizeVersion(activeRelease.tag_name));
    }
    open = false;
  }

  async function check(options: {
    currentVersion: string;
    repoUrl?: string;
    cacheTtl?: number;
    manual?: boolean;
  }) {
    if (checking) return;

    const targetRepoUrl = options.repoUrl || DEFAULT_REPO_URL;
    const repoInfo = parseRepo(targetRepoUrl);
    const rawCurrent = String(options.currentVersion || '').trim();
    const manual = Boolean(options.manual);
    const isReleaseVer = IS_RELEASE_VERSION.test(rawCurrent);

    if (!repoInfo || !rawCurrent) return;
    if (!manual && !isReleaseVer) return;

    currentVersion = rawCurrent;
    repoUrl = targetRepoUrl;
    const normalizedCurrent = normalizeVersion(rawCurrent);
    const lastSeen = readStorage(KEY_LAST_SEEN);
    const ignoredVersion = readStorage(KEY_IGNORED);

    let justUpdated = false;
    if (isReleaseVer && !manual) {
      if (!lastSeen) {
        writeStorage(KEY_LAST_SEEN, normalizedCurrent);
      } else {
        const cmpLast = compareSemver(normalizedCurrent, lastSeen);
        if (cmpLast !== null && cmpLast > 0) {
          justUpdated = true;
        } else if (cmpLast !== null && cmpLast < 0) {
          writeStorage(KEY_LAST_SEEN, normalizedCurrent);
        }
      }
    }

    checking = true;
    try {
      const latestResult = await fetchLatestRelease(repoInfo.owner, repoInfo.repo, {
        cacheTtl: options.cacheTtl ?? DEFAULT_CACHE_TTL,
        bypassCache: manual || justUpdated,
      });

      if (latestResult.status !== 'ok') {
        if (manual) {
          const msg =
            latestResult.status === 'rate_limited'
              ? i18n.t('release.rate_limited')
              : i18n.t('release.check_failed');
          toast.show(msg, 'error');
        }
        return;
      }

      const latest = latestResult.data;
      latestRelease = latest;
      const cmpLatest = compareSemver(latest.tag_name, normalizedCurrent);
      const normalizedLatest = normalizeVersion(latest.tag_name);
      hasUpdate = cmpLatest !== null && cmpLatest > 0;

      // 1. 手动检查分支：忽略“已忽略版本”，直接给出明确反馈
      if (manual) {
        if (cmpLatest !== null && cmpLatest > 0) {
          showModal('update-available', latest);
        } else if (cmpLatest === null) {
          toast.show(`${i18n.t('release.latest_prefix')} ${latest.tag_name}`, 'info');
        } else {
          toast.show(i18n.t('release.up_to_date'), 'success');
        }
        return;
      }

      // 2. 自动检查：优先提示存在更新版本
      if (cmpLatest !== null && cmpLatest > 0) {
        if (justUpdated) {
          writeStorage(KEY_LAST_SEEN, normalizedCurrent);
        }
        if (ignoredVersion !== normalizedLatest) {
          showModal('update-available', latest);
          return;
        }
      }

      // 3. 刚升级完首次打开：展示当前版本的更新日志（仅一次）
      if (justUpdated) {
        let currentRelease: ReleaseInfo | null = null;
        if (compareSemver(latest.tag_name, normalizedCurrent) === 0) {
          currentRelease = latest;
        } else {
          const tagResult = await fetchReleaseByTag(repoInfo.owner, repoInfo.repo, rawCurrent);
          if (tagResult.status === 'ok') {
            currentRelease = tagResult.data;
          } else if (tagResult.status === 'not_found') {
            writeStorage(KEY_LAST_SEEN, normalizedCurrent);
            return;
          } else {
            return;
          }
        }

        if (currentRelease) {
          writeStorage(KEY_LAST_SEEN, normalizedCurrent);
          showModal('just-updated', currentRelease);
        }
      }
    } catch {
      if (manual) {
        toast.show(i18n.t('release.check_failed'), 'error');
      }
    } finally {
      checking = false;
    }
  }

  return {
    get open() { return open; },
    get mode() { return mode; },
    get release() { return activeRelease; },
    get latestRelease() { return latestRelease; },
    get currentVersion() { return currentVersion; },
    get repoUrl() { return repoUrl; },
    get checking() { return checking; },
    get hasUpdate() { return hasUpdate; },
    check,
    close,
    ignoreActiveUpdate,
  };
}

export const releaseStore = createReleaseStore();