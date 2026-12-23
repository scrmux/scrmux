import { SvelteSet } from 'svelte/reactivity';
import { i18n } from './i18n.svelte';
import { toast } from './toast.svelte';
import type {
    PermissionDisplayInfo,
    PersistedExternalPlugin,
    PluginManifest,
    PluginSettingField,
    SdkCompatibility,
} from '../types/plugin';

function importRuntime(url: string): Promise<Record<string, any>> {
    return import(/* @vite-ignore */ url);
}

interface SdkModules {
    PluginStoreClient: new () => {
        getRegistryUrl(): string;
        setRegistryUrl(url: string, opts?: { persist?: boolean }): void;
        resolvePluginEntryUrl(entryUrl: string): string;
        fetchCatalog(opts?: {
            forceBust?: boolean;
            invalidRegistryMessage?: string;
        }): Promise<{ plugins: PluginManifest[]; stats: Record<string, number> | null }>;
        reportInstall(pluginId: string): Promise<{ counted?: boolean } | null>;
        extractCategories(plugins: PluginManifest[]): string[];
        filterPlugins(
            plugins: PluginManifest[],
            criteria?: { query?: string; platform?: string; category?: string }
        ): PluginManifest[];
    };
    normalizeDisplayPermissions(raw?: string[] | null): string[];
    getPermissionDisplayInfo(
        perm: string,
        helpers: {
            t: (key: string, params?: Record<string, string | number>) => string;
            tWithFallback: (key: string, fallback: string, params?: Record<string, string | number>) => string;
        }
    ): PermissionDisplayInfo;
    SUPPORTED_PLATFORMS: readonly string[];
    ExternalPluginRegistry: new () => {
        loadDisabledIds(): Set<string>;
        saveDisabledIds(ids: Iterable<string>): void;
        loadExternalRecords(): PersistedExternalPlugin[];
        saveExternalRecords(entries: Iterable<PersistedExternalPlugin>): void;
        getRegistryUrl(): string;
        setRegistryUrl(url: string | null): void;
        buildVersionedUrl(entryUrl: string, version?: string | number): string;
    };
    DEFAULT_REGISTRY_URL: string;
    STORAGE_EXTERNAL_KEY: string;
    STORAGE_DISABLED_KEY: string;
    compareVersion(remoteVer: string, localVer: string): number;
    checkSdkCompatibility(pluginSdkVer?: string | null, hostSdkVer?: string): SdkCompatibility;
    PluginStorageStore: new (opts?: {
        getSettingsSchema?: (pluginId: string) => PluginSettingField[] | null | undefined;
    }) => {
        getData(pluginId: string): Record<string, unknown>;
        setData(pluginId: string, data: Record<string, unknown>): void;
        clear(pluginId: string, opts?: { purgeCache?: boolean }): void;
        resetToDefaults(pluginId: string): Record<string, unknown>;
        dispose(): void;
    };
    SDK_VERSION: string;
}

function createPluginsStore() {
    let initialized = $state(false);
    let loadingCatalog = $state(false);
    let catalogError = $state('');
    let hostSdkVersion = $state('');
    let defaultRegistryUrl = $state('https://scrmux.github.io/scrmux-plugins/registry.json');
    let registryUrl = $state('');
    let supportedPlatforms = $state<readonly string[]>(['android', 'linux', 'windows', 'macos']);
    let builtins = $state<PersistedExternalPlugin[]>([]);
    let catalog = $state<PluginManifest[]>([]);
    let stats = $state<Record<string, number> | null>(null);
    let installed = $state<PersistedExternalPlugin[]>([]);
    const disabledIds = new SvelteSet<string>();

    // 运行时实例（无需响应式包装）
    let mods: SdkModules | null = null;
    let client = $state.raw<InstanceType<SdkModules['PluginStoreClient']> | null>(null);
    let registry: InstanceType<SdkModules['ExternalPluginRegistry']> | null = null;
    let storageStore: InstanceType<SdkModules['PluginStorageStore']> | null = null;
    let initPromise: Promise<void> | null = null;

    function syncLocalRecords() {
        if (!registry) return;
        installed = registry.loadExternalRecords();
        const nextDisabled = registry.loadDisabledIds();
        disabledIds.clear();
        for (const id of nextDisabled) disabledIds.add(id);
        registryUrl = registry.getRegistryUrl();
    }

    async function ensureInit() {
        if (initialized) return;
        if (initPromise) return initPromise;

        initPromise = (async () => {
            const [storeClientMod, registryMod, storageMod, sdkIndexMod] = await Promise.all([
                importRuntime('/static/sdk/store/store-client.js'),
                importRuntime('/static/sdk/runtime/external-registry.js'),
                importRuntime('/static/sdk/runtime/storage-store.js'),
                importRuntime('/static/sdk/index.js'),
            ]);

            mods = {
                PluginStoreClient: storeClientMod.PluginStoreClient,
                normalizeDisplayPermissions: storeClientMod.normalizeDisplayPermissions,
                getPermissionDisplayInfo: storeClientMod.getPermissionDisplayInfo,
                SUPPORTED_PLATFORMS: storeClientMod.SUPPORTED_PLATFORMS,
                ExternalPluginRegistry: registryMod.ExternalPluginRegistry,
                DEFAULT_REGISTRY_URL: registryMod.DEFAULT_REGISTRY_URL,
                STORAGE_EXTERNAL_KEY: registryMod.STORAGE_EXTERNAL_KEY,
                STORAGE_DISABLED_KEY: registryMod.STORAGE_DISABLED_KEY,
                compareVersion: registryMod.compareVersion,
                checkSdkCompatibility: registryMod.checkSdkCompatibility,
                PluginStorageStore: storageMod.PluginStorageStore,
                SDK_VERSION: sdkIndexMod.SDK_VERSION || '',
            };

            client = new mods.PluginStoreClient();
            registry = new mods.ExternalPluginRegistry();
            storageStore = new mods.PluginStorageStore({
                getSettingsSchema: (pluginId: string) =>
                    installed.find((p) => p.id === pluginId)?.manifest?.settings ||
                    builtins.find((p) => p.id === pluginId)?.manifest?.settings ||
                    null,
            });

            hostSdkVersion = mods.SDK_VERSION;
            defaultRegistryUrl = mods.DEFAULT_REGISTRY_URL;
            supportedPlatforms = mods.SUPPORTED_PLATFORMS;
            syncLocalRecords();
            builtins = await loadBuiltinPlugins();

            // 监听其他标签页（如 /screen）对外部插件列表的改动
            window.addEventListener('storage', (e) => {
                if (
                    e.key === mods?.STORAGE_EXTERNAL_KEY ||
                    e.key === mods?.STORAGE_DISABLED_KEY
                ) {
                    syncLocalRecords();
                }
            });

            initialized = true;
        })();

        return initPromise;
    }

    async function loadBuiltinPlugins(): Promise<PersistedExternalPlugin[]> {
        try {
            const mod = await importRuntime('/static/connection-default-plugins.js');
            const urls: string[] = Array.isArray(mod.BUILTIN_PLUGIN_URLS)
                ? mod.BUILTIN_PLUGIN_URLS
                : [];

            const settled = await Promise.allSettled(
                urls.map(async (url) => {
                    const pluginMod = await importRuntime(url);
                    const exported = pluginMod?.default ?? pluginMod;
                    const rawManifest =
                        exported?.manifest && typeof exported.manifest === 'object'
                            ? exported.manifest
                            : exported;

                    if (!rawManifest || typeof rawManifest.id !== 'string') return null;

                    return {
                        id: rawManifest.id,
                        url,
                        manifest: rawManifest as PluginManifest,
                        isDev: false,
                        builtin: true,
                    } satisfies PersistedExternalPlugin;
                })
            );

            const list: PersistedExternalPlugin[] = [];
            for (const res of settled) {
                if (res.status === 'fulfilled' && res.value) {
                    list.push(res.value);
                } else if (res.status === 'rejected') {
                    console.warn('[pluginsStore] Failed to load builtin plugin manifest:', res.reason);
                }
            }
            return list;
        } catch (err) {
            console.warn('[pluginsStore] Failed to load BUILTIN_PLUGIN_URLS:', err);
            return [];
        }
    }

    async function refreshCatalog(forceBust = false) {
        await ensureInit();
        if (!client) return;
        loadingCatalog = true;
        catalogError = '';
        try {
            const result = await client.fetchCatalog({ forceBust });
            catalog = result.plugins;
            stats = result.stats;
        } catch (err) {
            catalogError = err instanceof Error ? err.message : 'Failed to load plugin catalog';
        } finally {
            loadingCatalog = false;
        }
    }

    function resolveAssetUrl(rawUrl?: string): string {
        if (!rawUrl || !client) return rawUrl || '';
        try {
            return client.resolvePluginEntryUrl(rawUrl);
        } catch {
            return rawUrl;
        }
    }

    function getPermissions(raw?: string[]): PermissionDisplayInfo[] {
        if (!mods) return [];
        const list = mods.normalizeDisplayPermissions(raw);
        return list.map((perm) =>
            mods!.getPermissionDisplayInfo(perm, {
                t: (key) => i18n.t(key),
                tWithFallback: (key, fallback) => {
                    const val = i18n.t(key);
                    return val === key ? fallback : val;
                },
            })
        );
    }

    function checkCompatibility(manifest?: PluginManifest): SdkCompatibility {
        if (!mods || !manifest) {
            return { mismatch: false, level: 'ok', pluginVersion: '', hostVersion: hostSdkVersion };
        }
        const ver = manifest.sdkVersion ?? manifest.sdk_version;
        return mods.checkSdkCompatibility(ver, hostSdkVersion);
    }

    function getInstalledRecord(pluginId: string): PersistedExternalPlugin | undefined {
        return installed.find((p) => p.id === pluginId) || builtins.find((p) => p.id === pluginId);
    }

    function getAvailableUpdate(pluginId: string): PluginManifest | null {
        if (!mods) return null;
        const local = getInstalledRecord(pluginId);
        if (!local || local.isDev) return null;
        const remote = catalog.find((p) => p.id === pluginId);
        if (!remote?.version || !remote?.entryUrl) return null;
        return mods.compareVersion(remote.version, local.manifest?.version || '0.0.0') > 0
            ? remote
            : null;
    }

    function installFromCatalog(plugin: PluginManifest) {
        if (!client || !registry) return;
        if (!plugin.id || !plugin.entryUrl) {
            toast.show('Plugin is missing a valid entry URL', 'error');
            return;
        }

        const resolvedUrl = registry.buildVersionedUrl(
            client.resolvePluginEntryUrl(plugin.entryUrl),
            plugin.version || Date.now()
        );
        const nextRecord: PersistedExternalPlugin = {
            id: plugin.id,
            url: resolvedUrl,
            manifest: {
                ...plugin,
                permissions: Array.isArray(plugin.permissions) ? [...plugin.permissions] : [],
            },
            builtin: false,
            isDev: false,
        };

        const nextList = [...installed.filter((p) => p.id !== plugin.id), nextRecord];
        registry.saveExternalRecords(nextList);
        disabledIds.delete(plugin.id);
        registry.saveDisabledIds(disabledIds);
        installed = nextList;

        void client.reportInstall(plugin.id);
        toast.show(`Installed 「${plugin.name || plugin.id}」`, 'success');
    }

    function updatePlugin(pluginId: string) {
        const remote = getAvailableUpdate(pluginId);
        if (!remote || !client || !registry) return;

        const resolvedUrl = registry.buildVersionedUrl(
            client.resolvePluginEntryUrl(remote.entryUrl!),
            remote.version
        );
        const nextList = installed.map((item) =>
            item.id === pluginId
                ? {
                    ...item,
                    url: resolvedUrl,
                    manifest: {
                        ...remote,
                        permissions: Array.isArray(remote.permissions) ? [...remote.permissions] : [],
                    },
                }
                : item
        );

        registry.saveExternalRecords(nextList);
        installed = nextList;
        toast.show(`Updated 「${remote.name || pluginId}」 to v${remote.version}`, 'success');
    }

    function updateAllPlugins() {
        const targets = installed.filter((item) => Boolean(getAvailableUpdate(item.id)));
        if (!targets.length) return;
        for (const item of targets) {
            updatePlugin(item.id);
        }
    }

    function toggleEnabled(pluginId: string, enabled: boolean) {
        if (!registry) return;
        if (enabled) {
            disabledIds.delete(pluginId);
        } else {
            disabledIds.add(pluginId);
        }
        registry.saveDisabledIds(disabledIds);
        toast.show(enabled ? 'Plugin enabled' : 'Plugin disabled');
    }

    function uninstallPlugin(pluginId: string, clearData = false) {
        if (!registry) return;
        const nextList = installed.filter((p) => p.id !== pluginId);
        registry.saveExternalRecords(nextList);
        disabledIds.delete(pluginId);
        registry.saveDisabledIds(disabledIds);
        if (clearData && storageStore) {
            storageStore.clear(pluginId, { purgeCache: true });
        }
        installed = nextList;
        toast.show('Plugin uninstalled', 'success');
    }

    async function installDevPlugin(rawUrl: string, customId = '', customName = '') {
        await ensureInit();
        if (!registry) return;

        const url = new URL(rawUrl.trim(), window.location.href).toString();
        let probedManifest: Partial<PluginManifest> | null = null;

        // 尝试动态导入探测模块导出的 manifest（失败则回退到手动/默认信息）
        try {
            const bustUrl = new URL(url);
            bustUrl.searchParams.set('_dev', String(Date.now()));
            const mod = await import(/* @vite-ignore */ bustUrl.toString());
            const exported = mod?.default ?? mod;
            if (exported?.manifest && typeof exported.manifest === 'object') {
                probedManifest = exported.manifest as Partial<PluginManifest>;
            } else if (typeof exported?.id === 'string') {
                probedManifest = exported as Partial<PluginManifest>;
            }
        } catch {
            // 某些依赖 /screen DOM 的开发插件允许跳过预探测
        }

        const id = (customId.trim() || probedManifest?.id || '').trim();
        if (!id) {
            throw new Error('Failed to automatically detect plugin ID, please manually enter the plugin ID and try again');
        }
        if (id.startsWith('scrmux.builtin.')) {
            throw new Error('External development plugin ID cannot start with scrmux.builtin.');
        }

        const manifest: PluginManifest = {
            ...(probedManifest || {}),
            id,
            name: customName.trim() || probedManifest?.name || id,
            version: probedManifest?.version || '0.0.0-dev',
            description: probedManifest?.description || `本地开发插件 (${url})`,
            permissions: Array.isArray(probedManifest?.permissions)
                ? [...probedManifest.permissions]
                : [],
        };

        const nextRecord: PersistedExternalPlugin = {
            id,
            url,
            manifest,
            builtin: false,
            isDev: true,
        };

        const nextList = [...installed.filter((p) => p.id !== id), nextRecord];
        registry.saveExternalRecords(nextList);
        disabledIds.delete(id);
        registry.saveDisabledIds(disabledIds);
        installed = nextList;
        toast.show(`Development plugin 「${manifest.name}」 installed`, 'success');
    }

    async function updateRegistryUrl(nextUrl: string) {
        await ensureInit();
        if (!client || !registry) return;
        const trimmed = nextUrl.trim();
        if (!trimmed) {
            registry.setRegistryUrl(null);
            client.setRegistryUrl(defaultRegistryUrl, { persist: false });
            registryUrl = defaultRegistryUrl;
        } else {
            client.setRegistryUrl(trimmed, { persist: true });
            registryUrl = trimmed;
        }
        await refreshCatalog(true);
        toast.show('Source URL updated', 'success');
    }

    function getPluginSettingsData(pluginId: string): Record<string, unknown> {
        return storageStore ? storageStore.getData(pluginId) : {};
    }

    function savePluginSettingsData(pluginId: string, values: Record<string, unknown>) {
        if (!storageStore) return;
        storageStore.setData(pluginId, values);
        toast.show('Plugin settings saved (synchronized to the streaming page in real time)', 'success');
    }

    function resetPluginSettingsData(pluginId: string): Record<string, unknown> {
        if (!storageStore) return {};
        const defaults = storageStore.resetToDefaults(pluginId);
        toast.show('Plugin settings reset to defaults');
        return defaults;
    }

    const categories = $derived(client ? client.extractCategories(catalog) : ['all']);
    const updatableCount = $derived(
        installed.filter((item) => Boolean(getAvailableUpdate(item.id))).length
    );

    function filterCatalog(criteria: { query: string; platform: string; category: string }) {
        if (!client) return catalog;
        return client.filterPlugins(catalog, criteria);
    }

    return {
        get initialized() { return initialized; },
        get loadingCatalog() { return loadingCatalog; },
        get catalogError() { return catalogError; },
        get hostSdkVersion() { return hostSdkVersion; },
        get defaultRegistryUrl() { return defaultRegistryUrl; },
        get registryUrl() { return registryUrl; },
        get supportedPlatforms() { return supportedPlatforms; },
        get catalog() { return catalog; },
        get stats() { return stats; },
        get installed() { return installed; },
        get builtins() { return builtins; },
        get categories() { return categories; },
        get updatableCount() { return updatableCount; },
        disabledIds,
        ensureInit,
        refreshCatalog,
        resolveAssetUrl,
        getPermissions,
        checkCompatibility,
        getInstalledRecord,
        getAvailableUpdate,
        installFromCatalog,
        updatePlugin,
        updateAllPlugins,
        toggleEnabled,
        uninstallPlugin,
        installDevPlugin,
        updateRegistryUrl,
        getPluginSettingsData,
        savePluginSettingsData,
        resetPluginSettingsData,
        filterCatalog,
    };
}

export const pluginsStore = createPluginsStore();