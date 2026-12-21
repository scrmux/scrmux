// public/static/i18n.js
const STORAGE_KEY = 'scrmux_lang';
const FALLBACK_LOCALES = [
  { code: 'en', label: 'English' },
  { code: 'zh', label: '简体中文' },
  { code: 'ja', label: '日本語' },
];

async function fetchJson(url) {
  const res = await fetch(url);
  if (!res.ok) throw new Error(`HTTP ${res.status}`);
  return res.json();
}

let locales = FALLBACK_LOCALES;
try {
  locales = await fetchJson('/static/locales/index.json');
} catch {
  // use fallback list
}

const supportedCodes = locales.map((l) => l.code);

function pickInitialLang() {
  const stored = localStorage.getItem(STORAGE_KEY);
  if (stored && supportedCodes.includes(stored)) return stored;
  const browser = (navigator.language || '').slice(0, 2);
  return supportedCodes.includes(browser) ? browser : 'en';
}

const dictCache = new Map();

async function ensureDict(code) {
  if (dictCache.has(code)) return dictCache.get(code);
  try {
    const data = await fetchJson(`/static/locales/${code}.json`);
    dictCache.set(code, data);
    return data;
  } catch {
    return {};
  }
}

class I18n {
  constructor() {
    this.lang = pickInitialLang();
  }

  async setLang(lang) {
    if (!supportedCodes.includes(lang)) return;
    await ensureDict(lang);
    this.lang = lang;
    localStorage.setItem(STORAGE_KEY, lang);
    this.apply();
  }

  getLang() {
    return this.lang;
  }

  t(key, params) {
    const cur = dictCache.get(this.lang) || {};
    const en = dictCache.get('en') || {};
    const text = cur[key] ?? en[key] ?? key;
    if (!params || typeof params !== 'object') return text;
    return text.replace(/\{(\w+)\}/g, (match, name) =>
      Object.prototype.hasOwnProperty.call(params, name) ? String(params[name]) : match
    );
  }

  apply() {
    document.documentElement.lang = this.lang === 'zh' ? 'zh-CN' : this.lang;
    for (const el of document.querySelectorAll('[data-i18n]')) {
      const text = this.t(el.getAttribute('data-i18n'));
      if (el.tagName === 'INPUT' && el.hasAttribute('placeholder')) {
        el.placeholder = text;
      } else {
        el.textContent = text;
      }
    }
    for (const el of document.querySelectorAll('[data-i18n-placeholder]')) {
      el.placeholder = this.t(el.getAttribute('data-i18n-placeholder'));
    }
    for (const el of document.querySelectorAll('[data-i18n-title]')) {
      el.title = this.t(el.getAttribute('data-i18n-title'));
    }
  }
}

export const i18n = new I18n();
export default i18n;

// 模块解析阶段并行加载英文兜底 + 当前语种
await Promise.all([ensureDict('en'), ensureDict(i18n.lang)]);

if (document.readyState === 'loading') {
  document.addEventListener('DOMContentLoaded', () => i18n.apply());
} else {
  i18n.apply();
}