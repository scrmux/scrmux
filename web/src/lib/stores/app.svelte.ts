import { authedFetch } from '../api/http';

export type AuthRoute = '/login' | '/setup' | '/unlock';
export type ConsoleRoute =
  | '/devices'
  | '/store'
  | '/settings/general'
  | '/settings/stream'
  | '/settings/account'
  | '/settings/server'
  | '/about';
export type Route = AuthRoute | ConsoleRoute;

export type ThemeMode = 'dark' | 'light' | 'system';

export interface BootstrapInfo {
  version: string;
  commit: string;
  build_time: string;
  is_demo: boolean;
  login_method: string;
  mcp_enabled: boolean;
}

const CONSOLE_BASE = '/console';
const AUTH_ROUTES: AuthRoute[] = ['/login', '/setup', '/unlock'];
const CONSOLE_ROUTES: ConsoleRoute[] = [
  '/devices',
  '/store',
  '/settings/general',
  '/settings/stream',
  '/settings/account',
  '/settings/server',
  '/about',
];

function parseRoute(pathname: string): Route {
  const clean = pathname.replace(/\/+$/, '') || '/';
  if (AUTH_ROUTES.includes(clean as AuthRoute)) {
    return clean as AuthRoute;
  }
  const stripped = clean.startsWith(CONSOLE_BASE) ? clean.slice(CONSOLE_BASE.length) : clean;
  const normalized = (stripped || '/devices') as ConsoleRoute;
  return CONSOLE_ROUTES.includes(normalized) ? normalized : '/devices';
}

function createAppState() {
  let route = $state<Route>(parseRoute(window.location.pathname));
  let theme = $state<ThemeMode>((localStorage.getItem('scrmux_theme') as ThemeMode) || 'dark');
  let mobileMenuOpen = $state(false);
  let ready = $state(AUTH_ROUTES.includes(parseRoute(window.location.pathname) as AuthRoute));
  let bootstrap = $state<BootstrapInfo>({
    version: '',
    commit: '',
    build_time: '',
    is_demo: false,
    login_method: '',
    mcp_enabled: false,
  });

  const isAuthPage = $derived(AUTH_ROUTES.includes(route as AuthRoute));

  function applyTheme(mode: ThemeMode) {
    const resolved =
      mode === 'system'
        ? window.matchMedia('(prefers-color-scheme: dark)').matches
          ? 'dark'
          : 'light'
        : mode;
    document.documentElement.dataset.theme = resolved;
  }

  function setTheme(next: ThemeMode) {
    theme = next;
    localStorage.setItem('scrmux_theme', next);
    applyTheme(next);
  }

  function navigate(next: ConsoleRoute) {
    if (route !== next) {
      route = next;
      window.history.pushState(null, '', `${CONSOLE_BASE}${next}`);
    }
    mobileMenuOpen = false;
  }

  async function init() {
    applyTheme(theme);
    window.addEventListener('popstate', () => {
      route = parseRoute(window.location.pathname);
    });

    if (AUTH_ROUTES.includes(route as AuthRoute)) {
      ready = true;
      return;
    }

    try {
      const res = await authedFetch('/api/console/bootstrap');
      if (res.ok) {
        bootstrap = await res.json();
      }
      ready = true;
    } catch (err) {
      console.warn('Bootstrap failed:', err);
    }
  }

  async function logout() {
    await fetch('/api/logout', { method: 'POST' });
    window.location.replace('/login?account=1');
  }

  return {
    get route() { return route; },
    get isAuthPage() { return isAuthPage; },
    get ready() { return ready; },
    get theme() { return theme; },
    get mobileMenuOpen() { return mobileMenuOpen; },
    set mobileMenuOpen(v: boolean) { mobileMenuOpen = v; },
    get bootstrap() { return bootstrap; },
    get canManageAccount() {
      return !bootstrap.is_demo && bootstrap.login_method !== 'pin';
    },
    setTheme,
    navigate,
    init,
    logout,
  };
}

export const app = createAppState();