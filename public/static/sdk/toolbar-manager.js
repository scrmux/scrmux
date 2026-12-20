// /static/sdk/toolbar-manager.js
import { i18n } from '../i18n.js';
import { PERMISSIONS, PluginPermissionError, normalizePermissions } from './permissions.js';
import { ToolbarFloatingController } from './toolbar/floating-controller.js';
import { ToolbarFolderOverlay } from './toolbar/folder-overlay.js';

const STORAGE_TOOLBAR_LAYOUT_KEY = 'scrmux:toolbar:layout';
export const SYSTEM_ANCHOR_TOKEN = 'sep:system';

const LEGACY_TOKEN_ALIASES = Object.freeze({
    'scrmux.host:pluginStoreToggleBtn': 'scrmux.builtin.plugin-store:pluginStoreToggleBtn',
});

const DEFAULT_BUTTON_ICON_PATH =
    'M20.5 11H19V7c0-1.1-.9-2-2-2h-4V3.5C13 2.12 11.88 1 10.5 1S8 2.12 8 3.5V5H4c-1.1 0-1.99.9-1.99 2v3.8H3.5c1.49 0 2.7 1.21 2.7 2.7s-1.21 2.7-2.7 2.7H2V20c0 1.1.9 2 2 2h3.8v-1.5c0-1.49 1.21-2.7 2.7-2.7 1.49 0 2.7 1.21 2.7 2.7V22H17c1.1 0 2-.9 2-2v-4h1.5c1.38 0 2.5-1.12 2.5-2.5S21.88 11 20.5 11z';

const MINI_ENTER_ICON_PATH =
    'M7.41 18.59L8.83 20 12 16.83 15.17 20l1.41-1.41L12 14l-4.59 4.59zm9.18-13.18L15.17 4 12 7.17 8.83 4 7.41 5.41 12 10l4.59-4.59z';
const MINI_EXIT_ICON_PATH =
    'M12 5.83L15.17 9l1.41-1.41L12 3 7.41 7.59 8.83 9 12 5.83zm0 12.34l-3.17-3.17-1.41 1.41L12 21l4.59-4.59L15.17 15 12 18.17z';


export function isSeparatorToken(token) {
    return typeof token === 'string' && token.startsWith('sep:') && token.length > 4;
}

export function isFoldToken(token) {
    return typeof token === 'string' && token.startsWith('fold:') && token.length > 5;
}

export function isButtonToken(token) {
    return (
        typeof token === 'string' &&
        !isSeparatorToken(token) &&
        !isFoldToken(token) &&
        token.indexOf(':') > 0 &&
        token.indexOf(':') < token.length - 1
    );
}

export function parseButtonToken(token) {
    const idx = token.indexOf(':');
    return {
        pluginId: token.slice(0, idx),
        buttonId: token.slice(idx + 1),
    };
}

function isSafeIconUrl(url) {
    if (typeof url !== 'string') return false;
    return /^(https?:\/\/|\/|\.\.?\/|data:image\/(png|jpeg|jpg|webp|gif|svg\+xml)[;,])/i.test(url.trim());
}

function createSvgIcon(pathData) {
    const svgNS = 'http://www.w3.org/2000/svg';
    const svg = document.createElementNS(svgNS, 'svg');
    svg.setAttribute('viewBox', '0 0 24 24');
    svg.setAttribute('fill', 'currentColor');
    svg.setAttribute('aria-hidden', 'true');

    const path = document.createElementNS(svgNS, 'path');
    path.setAttribute('d', pathData || DEFAULT_BUTTON_ICON_PATH);
    svg.appendChild(path);
    return svg;
}

function resolveTitle(meta, fallback) {
    if (meta?.titleKey && i18n?.t) {
        const translated = i18n.t(meta.titleKey);
        if (translated && translated !== meta.titleKey) {
            return translated;
        }
    }
    return meta?.title || fallback || '';
}

function hasUiPermission(manifest, isSystem = false) {
    if (isSystem) return true;
    const granted = normalizePermissions(manifest?.permissions, {
        pluginId: manifest?.id,
        warnUnknown: false,
    });
    return granted.has(PERMISSIONS.UI);
}

/**
 * 为工具栏上的文件夹入口生成 2×2 缩略图标预览
 * @param {Array<{ element: HTMLButtonElement }>} entries
 * @returns {HTMLDivElement}
 */
function createFolderPreviewNode(entries) {
    const grid = document.createElement('div');
    grid.className = 'scrmux-tb-fold-preview';

    const previewItems = entries.slice(0, 4);
    for (const item of previewItems) {
        const slot = document.createElement('span');
        slot.className = 'scrmux-tb-fold-preview-slot';
        const iconNode = item.element.querySelector('svg, img');
        if (iconNode) {
            const clone = iconNode.cloneNode(true);
            if (clone instanceof Element) {
                clone.removeAttribute('id');
            }
            slot.appendChild(clone);
        } else {
            slot.appendChild(createSvgIcon(DEFAULT_BUTTON_ICON_PATH));
        }
        grid.appendChild(slot);
    }
    return grid;
}

export class ToolbarManager {
    /**
     * @param {{
     *   storage?: Storage | null,
     *   layoutStorageKey?: string,
     *   floatingController?: ToolbarFloatingController,
     *   folderOverlay?: ToolbarFolderOverlay,
     * }} [options]
     */
    constructor(options = {}) {
        this.storage = options.storage !== undefined
            ? options.storage
            : (typeof localStorage !== 'undefined' ? localStorage : null);
        this.layoutStorageKey = options.layoutStorageKey ?? STORAGE_TOOLBAR_LAYOUT_KEY;
        this.floating = options.floatingController ?? new ToolbarFloatingController({
            storage: this.storage,
        });
        this.folderOverlay = options.folderOverlay ?? new ToolbarFolderOverlay({
            storage: this.storage,
        });

        /** @type {HTMLElement | null} */
        this.container = null;
        /** @type {HTMLElement | null} 按钮列表内部承载层，与主题 chrome 装饰节点隔离 */
        this.itemsEl = null;

        /** @type {string[]} 有序 Token 列表 */
        this.layoutTokens = this.#loadLayout();
        /** @type {Map<string, object>} token -> 按钮元数据（来自 manifest 或运行时绑定） */
        this.buttonMeta = new Map();
        /** @type {Map<string, { element: HTMLButtonElement, pluginId: string, buttonId: string }>} */
        this.mountedButtons = new Map();
        /** @type {Set<Function>} */
        this.subscribers = new Set();

        /** @type {HTMLButtonElement | null} */
        this.miniBtn = null;
        this.floating.on('minimizechange', () => this.#syncMiniButton());

        /** @type {string | null} 当前打开的文件夹 token */
        this.activeFoldToken = null;
        /** @type {((token: string) => void) | null} 文件夹右上角 '+' 按钮回调 */
        this.folderAddHandler = null;

        /** @type {Map<string, { foldBtn: HTMLButtonElement, entries: Array<{ element: HTMLButtonElement, token: string }> }>} */
        this.foldGroups = new Map();
        /** @type {MutationObserver | null} 监听折叠态按钮的 is-active 变化，实时同步角标 */
        this.foldStateObserver =
            typeof MutationObserver !== 'undefined'
                ? new MutationObserver(() => this.#syncFoldBadges())
                : null;
        this.renderScheduled = false;
        this.autoButtonSeq = 0;

        this.floating.on('move', () => {
            if (this.folderOverlay.isOpen()) {
                this.folderOverlay.close();
            }
        });
    }

    get floatingState() {
        return this.floating.state;
    }

    getFolderLayout(token) {
        return this.folderOverlay.getFolderLayout(token);
    }

    setFolderLayout(token, layout) {
        this.folderOverlay.setFolderLayout(token, layout);
        this.#notifySubscribers();
        if (this.activeFoldToken === token) {
            this.render();
        }
    }

    exportFolderMeta() {
        return this.folderOverlay.exportFolderMeta();
    }

    importFolderMeta(meta) {
        this.folderOverlay.importFolderMeta(meta);
        this.#notifySubscribers();
        this.render();
    }

    /**
     * 绑定文件夹右上角 '+' 按钮的处理函数（如唤起 toolbar-layout 编辑器）
     * @param {((token: string) => void) | null} handler
     */
    setFolderAddHandler(handler) {
        this.folderAddHandler = typeof handler === 'function' ? handler : null;
    }

    #loadLayout() {
        if (!this.storage) return [SYSTEM_ANCHOR_TOKEN];
        try {
            const raw = this.storage.getItem(this.layoutStorageKey);
            if (raw) {
                const parsed = JSON.parse(raw);
                if (Array.isArray(parsed)) {
                    let migrated = false;
                    const mapped = parsed.map((t) => {
                        if (typeof t === 'string' && LEGACY_TOKEN_ALIASES[t]) {
                            migrated = true;
                            return LEGACY_TOKEN_ALIASES[t];
                        }
                        return t;
                    });
                    const valid = Array.from(
                        new Set(mapped.filter((t) => isButtonToken(t) || isSeparatorToken(t) || isFoldToken(t)))
                    );
                    if (valid.length > 0) {
                        if (migrated) {
                            this.storage.setItem(this.layoutStorageKey, JSON.stringify(valid));
                        }
                        return valid;
                    }
                }
            }
        } catch (err) {
            console.warn('[ToolbarManager] Failed to load toolbar layout:', err);
        }
        return [SYSTEM_ANCHOR_TOKEN];
    }

    #persistLayout() {
        if (!this.storage) return;
        try {
            this.storage.setItem(this.layoutStorageKey, JSON.stringify(this.layoutTokens));
        } catch (err) {
            console.warn('[ToolbarManager] Failed to persist toolbar layout:', err);
        }
    }

    
    setMinimized(minimized) {
        this.floating.setMinimized(minimized);
    }

    toggleMinimized() {
        return this.floating.toggleMinimized();
    }

    #createMiniButton() {
        const btn = document.createElement('button');
        btn.type = 'button';
        btn.tabIndex = -1;
        btn.className = 'scrmux-tb-btn scrmux-tb-mini-btn';
        btn.dataset.toolbarRole = 'mini-toggle';
        btn.addEventListener('click', () => this.toggleMinimized());
        return btn;
    }

    #syncMiniButton() {
        if (!this.miniBtn) return;
        const isMini = Boolean(this.floating.state.minimized);
        const label = isMini
            ? resolveTitle({ titleKey: 'toolbar_expand', title: 'Expand Toolbar' }, 'Expand Toolbar')
            : resolveTitle({ titleKey: 'toolbar_minimize', title: 'Mini Mode' }, 'Mini Mode');

        this.miniBtn.title = label;
        this.miniBtn.setAttribute('aria-label', label);
        this.miniBtn.setAttribute('aria-pressed', String(isMini));
        this.miniBtn.replaceChildren(createSvgIcon(isMini ? MINI_EXIT_ICON_PATH : MINI_ENTER_ICON_PATH));
    }


    #notifySubscribers() {
        if (this.subscribers.size === 0) return;
        const snapshot = this.getToolbarLayout();
        for (const listener of Array.from(this.subscribers)) {
            try {
                listener(snapshot);
            } catch (err) {
                console.error('[ToolbarManager] Subscriber error:', err);
            }
        }
    }

    subscribe(listener) {
        if (typeof listener !== 'function') return () => { };
        this.subscribers.add(listener);
        return () => this.subscribers.delete(listener);
    }

    attachContainer(containerEl) {
        this.container = containerEl;
        this.itemsEl = document.createElement('div');
        this.itemsEl.className = 'scrmux-tb-items';
        this.container.replaceChildren(this.itemsEl);

        this.miniBtn = this.#createMiniButton();
        this.floating.attach(this.container, this.itemsEl);
        this.#syncMiniButton();
        this.render();
    }

    // =========================================================================
    // 浮动定位、吸附与主题装饰代理 API
    // =========================================================================

    getFloatingState() {
        return this.floating.getFloatingState();
    }

    setOrientation(orientation) {
        this.floating.setOrientation(orientation);
    }

    setAnchor(anchor, offsetRatio) {
        this.floating.setAnchor(anchor, offsetRatio);
    }

    setPosition(pos) {
        this.floating.setPosition(pos);
    }

    setDraggable(enabled, options = {}) {
        this.floating.setDraggable(enabled, options);
    }

    addChrome(element, slot = 'before') {
        return this.floating.addChrome(element, slot);
    }

    on(event, handler) {
        return this.floating.on(event, handler);
    }

    reposition() {
        this.floating.reposition();
    }

    // =========================================================================
    // 按钮注册、生命周期与排序渲染逻辑
    // =========================================================================

    #ensureTokenInLayout(token, { isSystem = false } = {}) {
        if (this.layoutTokens.includes(token)) return false;

        if (isSystem) {
            const anchorIdx = this.layoutTokens.indexOf(SYSTEM_ANCHOR_TOKEN);
            if (anchorIdx !== -1) {
                this.layoutTokens.splice(anchorIdx, 0, token);
            } else {
                this.layoutTokens.unshift(token);
            }
        } else {
            this.layoutTokens.push(token);
        }

        this.#persistLayout();
        return true;
    }

    registerManifest(manifest, { isSystem = false } = {}) {
        if (!manifest || !manifest.id || !Array.isArray(manifest.toolbarButtons)) return;
        if (manifest.toolbarButtons.length === 0) return;

        if (!hasUiPermission(manifest, isSystem)) {
            console.warn(
                `[ToolbarManager] Plugin "${manifest.id}" declares toolbarButtons without "${PERMISSIONS.UI}" permission; skipped.`
            );
            return;
        }

        let metaUpdated = false;
        let layoutChanged = false;
        for (const item of manifest.toolbarButtons) {
            if (!item || typeof item.id !== 'string' || !item.id.trim()) continue;
            const buttonId = item.id.trim();
            const token = `${manifest.id}:${buttonId}`;

            this.buttonMeta.set(token, {
                token,
                pluginId: manifest.id,
                buttonId,
                title: item.title || buttonId,
                titleKey: item.titleKey || '',
                iconPath: item.iconPath || manifest.iconPath || '',
                icon: item.icon || manifest.icon || '',
                toggle: Boolean(item.toggle),
                isSystem: Boolean(isSystem),
            });
            metaUpdated = true;

            if (this.#ensureTokenInLayout(token, { isSystem })) {
                layoutChanged = true;
            }
        }

        if (metaUpdated || layoutChanged) {
            this.#notifySubscribers();
        }
        if (layoutChanged) {
            this.scheduleRender();
        }
    }

    unregisterPlugin(pluginId) {
        const prefix = `${pluginId}:`;
        let changed = false;

        for (const token of Array.from(this.mountedButtons.keys())) {
            if (token.startsWith(prefix)) {
                this.mountedButtons.delete(token);
                changed = true;
            }
        }
        for (const token of Array.from(this.buttonMeta.keys())) {
            if (token.startsWith(prefix)) {
                this.buttonMeta.delete(token);
                changed = true;
            }
        }

        const nextLayout = this.layoutTokens.filter((token) => !token.startsWith(prefix));
        if (nextLayout.length !== this.layoutTokens.length) {
            this.layoutTokens = nextLayout;
            this.#persistLayout();
            changed = true;
        }

        if (changed) {
            this.#notifySubscribers();
            this.scheduleRender();
        }
    }

    bindButton(pluginId, options = {}, { signal = null, isSystem = false, hasToolbarPermission = false } = {}) {
        if (!isSystem && !hasToolbarPermission) {
            throw new PluginPermissionError(pluginId, PERMISSIONS.UI, 'ui.addButton()');
        }

        const rawId = typeof options.id === 'string' && options.id.trim()
            ? options.id.trim()
            : `btn-${++this.autoButtonSeq}`;
        const token = `${pluginId}:${rawId}`;
        const existingMeta = this.buttonMeta.get(token);

        if (!existingMeta && !options.iconPath && !options.icon) {
            console.warn(
                `[ToolbarManager] Button "${token}" was not found in manifest.toolbarButtons and has no iconPath; falling back to default icon.`
            );
        }

        const mergedMeta = {
            token,
            pluginId,
            buttonId: rawId,
            title: options.title || existingMeta?.title || rawId,
            titleKey: options.titleKey || existingMeta?.titleKey || '',
            iconPath: options.iconPath || existingMeta?.iconPath || DEFAULT_BUTTON_ICON_PATH,
            icon: options.icon || existingMeta?.icon || '',
            toggle: options.toggle !== undefined ? Boolean(options.toggle) : Boolean(existingMeta?.toggle),
            isSystem: existingMeta?.isSystem ?? Boolean(isSystem),
        };

        const btn = document.createElement('button');
        btn.type = 'button';
        btn.id = rawId;
        btn.className = options.className
            ? `scrmux-tb-btn ${options.className}`
            : 'scrmux-tb-btn';
        btn.dataset.toolbarToken = token;

        const resolvedTitle = resolveTitle(mergedMeta, rawId);
        btn.title = resolvedTitle;
        btn.setAttribute('aria-label', resolvedTitle);

        if (mergedMeta.icon && isSafeIconUrl(mergedMeta.icon)) {
            const img = document.createElement('img');
            img.src = mergedMeta.icon.trim();
            img.alt = '';
            img.style.cssText =
                'width:var(--scrmux-tb-icon-size, 18px);height:var(--scrmux-tb-icon-size, 18px);object-fit:contain;border-radius:4px;pointer-events:none;';
            btn.appendChild(img);
        } else {
            btn.appendChild(createSvgIcon(mergedMeta.iconPath));
        }

        if (signal?.aborted) {
            return btn;
        }

        this.buttonMeta.set(token, mergedMeta);
        this.#ensureTokenInLayout(token, { isSystem: mergedMeta.isSystem });

        if (typeof options.onClick === 'function') {
            btn.addEventListener('click', options.onClick, signal ? { signal } : undefined);
        }

        this.mountedButtons.set(token, {
            element: btn,
            pluginId,
            buttonId: rawId,
        });

        if (signal) {
            signal.addEventListener(
                'abort',
                () => {
                    const current = this.mountedButtons.get(token);
                    if (current && current.element === btn) {
                        this.mountedButtons.delete(token);
                        this.#notifySubscribers();
                        this.scheduleRender();
                    }
                },
                { once: true }
            );
        }

        this.#notifySubscribers();
        this.scheduleRender();
        return btn;
    }

    scheduleRender() {
        if (this.renderScheduled) return;
        this.renderScheduled = true;
        queueMicrotask(() => {
            this.renderScheduled = false;
            this.render();
        });
    }

    #openFolder(token, entries, anchorEl) {
        this.activeFoldToken = token;
        const folderItems = entries.map((entry) => {
            const meta = this.buttonMeta.get(entry.token);
            return {
                element: entry.element,
                label: entry.element.title || resolveTitle(meta, entry.buttonId),
            };
        });

        this.folderOverlay.open({
            token,
            anchorEl,
            toolbarAnchor: this.floatingState.anchor,
            defaultTitle: this.folderOverlay.getFolderName(token, 'Tools'),
            items: folderItems,
            onAdd: this.folderAddHandler ? () => this.folderAddHandler(token) : null,
            onClose: () => {
                if (this.activeFoldToken === token) {
                    this.activeFoldToken = null;
                    this.#syncFoldBadges();
                }
            },
        });
        this.#syncFoldBadges();
    }

    #syncFoldBadges() {
        for (const [token, group] of this.foldGroups) {
            const isOpen = this.activeFoldToken === token;
            group.foldBtn.classList.toggle('is-active', isOpen);
            group.foldBtn.setAttribute('aria-expanded', String(isOpen));

            let activeCount = 0;
            for (const item of group.entries) {
                if (item.element.classList.contains('is-active')) {
                    activeCount++;
                }
            }

            let badge = group.foldBtn.querySelector('.scrmux-tb-folder-badge');
            if (activeCount > 0) {
                if (!badge) {
                    badge = document.createElement('span');
                    badge.className = 'scrmux-tb-folder-badge';
                    group.foldBtn.appendChild(badge);
                }
                badge.textContent = String(activeCount);
            } else if (badge) {
                badge.remove();
            }
        }
    }

    render() {
        if (!this.container || !this.itemsEl) return;

        const tokens = this.layoutTokens;
        const fragment = document.createDocumentFragment();
        if (this.miniBtn) {
            fragment.appendChild(this.miniBtn);
        }
        this.foldGroups.clear();
        this.foldStateObserver?.disconnect();

        let hasEmittedContent = false;
        let pendingSepToken = null;
        let activeFolderEntries = null;

        const flushPendingSeparator = () => {
            if (!pendingSepToken) return;
            const sep = document.createElement('div');
            sep.className = 'scrmux-tb-sep';
            sep.dataset.toolbarToken = pendingSepToken;
            fragment.appendChild(sep);
            pendingSepToken = null;
        };

        let i = 0;
        while (i < tokens.length) {
            const token = tokens[i];

            if (isSeparatorToken(token)) {
                if (hasEmittedContent && !pendingSepToken) {
                    pendingSepToken = token;
                }
                i++;
                continue;
            }

            if (isFoldToken(token)) {
                const foldedEntries = [];
                let j = i + 1;
                while (j < tokens.length && !isSeparatorToken(tokens[j]) && !isFoldToken(tokens[j])) {
                    const mounted = this.mountedButtons.get(tokens[j]);
                    if (mounted) {
                        foldedEntries.push({ ...mounted, token: tokens[j] });
                    }
                    j++;
                }

                if (foldedEntries.length > 0) {
                    flushPendingSeparator();
                    const isOpen = this.activeFoldToken === token;
                    const folderName = this.folderOverlay.getFolderName(token, 'Tools');

                    const foldBtn = document.createElement('button');
                    foldBtn.type = 'button';
                    foldBtn.className = isOpen
                        ? 'scrmux-tb-btn scrmux-tb-fold-btn is-active'
                        : 'scrmux-tb-btn scrmux-tb-fold-btn';
                    foldBtn.dataset.toolbarToken = token;
                    foldBtn.setAttribute('aria-expanded', String(isOpen));
                    foldBtn.title = `${folderName} (${foldedEntries.length})`;
                    foldBtn.appendChild(createFolderPreviewNode(foldedEntries));

                    foldBtn.addEventListener('click', () => {
                        if (this.activeFoldToken === token) {
                            this.folderOverlay.close();
                        } else {
                            this.#openFolder(token, foldedEntries, foldBtn);
                        }
                    });

                    fragment.appendChild(foldBtn);
                    this.foldGroups.set(token, { foldBtn, entries: foldedEntries });

                    for (const item of foldedEntries) {
                        this.foldStateObserver?.observe(item.element, {
                            attributes: true,
                            attributeFilter: ['class'],
                        });
                    }

                    if (isOpen) {
                        activeFolderEntries = foldedEntries;
                    }
                    hasEmittedContent = true;
                }

                i = j;
                continue;
            }

            if (isButtonToken(token)) {
                const mounted = this.mountedButtons.get(token);
                if (mounted) {
                    flushPendingSeparator();
                    fragment.appendChild(mounted.element);
                    hasEmittedContent = true;
                }
            }

            i++;
        }

        // 仅更新内部按钮承载层，保留主题插件挂载在 container 下的 chrome 装饰元素
        this.itemsEl.replaceChildren(fragment);
        this.#syncFoldBadges();

        // 若当前有打开的文件夹弹窗，同步刷新其内部列表（若已为空则自动关闭）
        if (this.activeFoldToken) {
            const activeGroup = this.foldGroups.get(this.activeFoldToken);
            if (activeFolderEntries && activeFolderEntries.length > 0) {
                this.folderOverlay.updateItems(
                    activeFolderEntries.map((entry) => {
                        const meta = this.buttonMeta.get(entry.token);
                        return {
                            element: entry.element,
                            label: entry.element.title || resolveTitle(meta, entry.buttonId),
                        };
                    }),
                    {
                        anchorEl: activeGroup?.foldBtn ?? null,
                        toolbarAnchor: this.floatingState.anchor,
                    }
                );
            } else {
                this.folderOverlay.close();
            }
        }
    }

    // =========================================================================
    // 布局编辑器插件专用读写 API（受 PERMISSIONS.UI 权限保护）
    // =========================================================================

    getToolbarLayout() {
        return this.layoutTokens.map((token) => {
            if (isSeparatorToken(token)) {
                return { token, kind: 'separator' };
            }
            if (isFoldToken(token)) {
                return {
                    token,
                    kind: 'fold',
                    expanded: this.activeFoldToken === token,
                    folderName: this.folderOverlay.getFolderName(token, ''),
                    grid: this.folderOverlay.getFolderLayout(token),
                };
            }
            const { pluginId, buttonId } = parseButtonToken(token);
            const meta = this.buttonMeta.get(token);
            return {
                token,
                kind: 'button',
                pluginId,
                buttonId,
                title: resolveTitle(meta, buttonId),
                iconPath: meta?.iconPath || DEFAULT_BUTTON_ICON_PATH,
                icon: meta?.icon || '',
                toggle: Boolean(meta?.toggle),
                isSystem: Boolean(meta?.isSystem),
                mounted: this.mountedButtons.has(token),
                registered: Boolean(meta),
            };
        });
    }

    setToolbarLayout(nextTokens) {
        if (!Array.isArray(nextTokens)) {
            throw new TypeError('setToolbarLayout() expects an array of toolbar tokens.');
        }

        const deduped = [];
        const seen = new Set();
        for (const raw of nextTokens) {
            if (typeof raw !== 'string') continue;
            const token = raw.trim();
            if (!token || seen.has(token)) continue;
            if (isButtonToken(token) || isSeparatorToken(token) || isFoldToken(token)) {
                seen.add(token);
                deduped.push(token);
            }
        }

        if (!seen.has(SYSTEM_ANCHOR_TOKEN)) {
            seen.add(SYSTEM_ANCHOR_TOKEN);
            deduped.unshift(SYSTEM_ANCHOR_TOKEN);
        }

        for (const [token, meta] of this.buttonMeta) {
            if (seen.has(token)) continue;
            seen.add(token);
            if (meta.isSystem) {
                const anchorIdx = deduped.indexOf(SYSTEM_ANCHOR_TOKEN);
                if (anchorIdx !== -1) {
                    deduped.splice(anchorIdx, 0, token);
                } else {
                    deduped.unshift(token);
                }
            } else {
                deduped.push(token);
            }
        }

        if (
            Array.isArray(this.layoutTokens) &&
            this.layoutTokens.length === deduped.length &&
            this.layoutTokens.every((token, idx) => token === deduped[idx])
        ) {
            return;
        }

        this.layoutTokens = deduped;
        this.#persistLayout();
        this.#notifySubscribers();
        this.render();
    }

    resetToolbarLayout() {
        const regularTokens = [];
        const systemTokens = [];

        for (const [token, meta] of this.buttonMeta) {
            if (meta.isSystem) {
                systemTokens.push(token);
            } else {
                regularTokens.push(token);
            }
        }

        this.folderOverlay.close();
        this.layoutTokens = [...systemTokens, SYSTEM_ANCHOR_TOKEN, ...regularTokens];
        this.#persistLayout();
        this.#notifySubscribers();
        this.render();
    }
}

export const toolbarManager = new ToolbarManager();