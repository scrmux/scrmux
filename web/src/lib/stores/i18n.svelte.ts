export interface LocaleMeta {
  code: string;
  label: string;
}

const STORAGE_KEY = 'scrmux_lang';
const DEFAULT_LOCALE = 'en';
const DEFAULT_LOCALES: LocaleMeta[] = [
  { code: 'en', label: 'English' },
  { code: 'zh', label: '简体中文' },
  { code: 'ja', label: '日本語' },
];

function createI18nStore() {
  let locales = $state<LocaleMeta[]>(DEFAULT_LOCALES);
  let lang = $state<string>(localStorage.getItem(STORAGE_KEY) || DEFAULT_LOCALE);
  let currentDict = $state<Record<string, string>>({});
  let fallbackDict = $state<Record<string, string>>({});
  let loaded = $state(false);

  const cache = new Map<string, Record<string, string>>();

  async function fetchLocale(code: string): Promise<Record<string, string>> {
    const hit = cache.get(code);
    if (hit) return hit;
    try {
      const res = await fetch(`/static/locales/console/${encodeURIComponent(code)}.json`);
      if (!res.ok) return {};
      const data = (await res.json()) as Record<string, string>;
      cache.set(code, data);
      return data;
    } catch {
      return {};
    }
  }

  function syncHtmlLang(code: string) {
    document.documentElement.lang = code === 'zh' ? 'zh-CN' : code;
  }
  function matchLocale(raw: string, supported: string[]): string | null {
    const normalized = raw.trim().toLowerCase().replace(/_/g, '-');
    if (!normalized) return null;

    const exact = supported.find((code) => code.toLowerCase() === normalized);
    if (exact) return exact;

    // 若不希望繁体系统匹配到简体 zh（改回退英文），取消下面注释：
    // if (/^zh-(tw|hk|mo|hant)/.test(normalized)) return null;

    const base = normalized.split('-')[0];
    return supported.find((code) => code.toLowerCase() === base) ?? null;
  }

  function pickInitialLang(supported: string[]): string {
    try {
      const stored = localStorage.getItem(STORAGE_KEY);
      if (stored) {
        const matched = matchLocale(stored, supported);
        if (matched) return matched;
      }
    } catch {
      // ignore storage errors
    }

    if (typeof navigator !== 'undefined') {
      const candidates = navigator.languages?.length
        ? navigator.languages
        : navigator.language
          ? [navigator.language]
          : [];
      for (const tag of candidates) {
        const matched = matchLocale(tag, supported);
        if (matched) return matched;
      }
    }

    return supported.includes('en') ? 'en' : (supported[0] ?? 'en');
  }


  async function init() {
    try {
      // 如果已将 index.json 移到隔离目录，改成 '/static/locales/console/index.json'
      const res = await fetch('/static/locales/index.json');
      if (res.ok) {
        const list = (await res.json()) as LocaleMeta[];
        if (Array.isArray(list) && list.length > 0) locales = list;
      }
    } catch {
      // keep default list
    }

    const supported = locales.map((l) => l.code);
    const initial = pickInitialLang(supported);

    const enPromise = fetchLocale('en');
    const curPromise = initial === 'en' ? enPromise : fetchLocale(initial);
    const [en, cur] = await Promise.all([enPromise, curPromise]);
    fallbackDict = en;
    currentDict = cur;
    lang = initial;
    syncHtmlLang(initial);
    loaded = true;
  }

  async function setLang(code: string) {
    if (!locales.some((l) => l.code === code)) return;
    const dict = await fetchLocale(code);
    currentDict = dict;
    lang = code;
    localStorage.setItem(STORAGE_KEY, code);
    syncHtmlLang(code);
  }

  function t(key: string): string {
    return currentDict[key] ?? fallbackDict[key] ?? key;
  }

  return {
    get locales() { return locales; },
    get lang() { return lang; },
    get loaded() { return loaded; },
    init,
    setLang,
    t,
  };
}

export const i18n = createI18nStore();