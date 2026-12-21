export interface LocaleMeta {
  code: string;
  label: string;
}

const STORAGE_KEY = 'scrmux_lang';
const DEFAULT_LOCALES: LocaleMeta[] = [
  { code: 'en', label: 'English' },
  { code: 'zh', label: '简体中文' },
  { code: 'ja', label: '日本語' },
];

function createI18nStore() {
  let locales = $state<LocaleMeta[]>(DEFAULT_LOCALES);
  let lang = $state<string>(localStorage.getItem(STORAGE_KEY) || 'en');
  let currentDict = $state<Record<string, string>>({});
  let fallbackDict = $state<Record<string, string>>({});
  let loaded = $state(false);

  const cache = new Map<string, Record<string, string>>();

  async function fetchLocale(code: string): Promise<Record<string, string>> {
    const hit = cache.get(code);
    if (hit) return hit;
    try {
      const res = await fetch(`/static/locales/${encodeURIComponent(code)}.json`);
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

  async function init() {
    try {
      const res = await fetch('/static/locales/index.json');
      if (res.ok) {
        const list = (await res.json()) as LocaleMeta[];
        if (Array.isArray(list) && list.length > 0) locales = list;
      }
    } catch {
      // keep default list
    }

    const supported = locales.map((l) => l.code);
    const stored = localStorage.getItem(STORAGE_KEY);
    const browser = (navigator.language || '').slice(0, 2);
    const initial =
      stored && supported.includes(stored)
        ? stored
        : supported.includes(browser)
          ? browser
          : 'en';

    const [en, cur] = await Promise.all([fetchLocale('en'), fetchLocale(initial)]);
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

  function t(key: string, fallback?: string, params?: Record<string, string | number>): string {
    const raw = currentDict[key] ?? fallbackDict[key] ?? fallback ?? key;
    if (!params) return raw;
    return raw.replace(/\{(\w+)\}/g, (match, name) =>
      Object.prototype.hasOwnProperty.call(params, name) ? String(params[name]) : match
    );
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