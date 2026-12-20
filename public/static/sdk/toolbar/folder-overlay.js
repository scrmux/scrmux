// /static/sdk/toolbar/folder-overlay.js
const STYLE_ELEMENT_ID = 'scrmux-tb-folder-style';
const FOLDER_CSS_URL = new URL('./folder.css', import.meta.url).href;

const STORAGE_FOLDER_LAYOUTS_KEY = 'scrmux:toolbar:folder-layouts';
const STORAGE_FOLDER_NAMES_KEY = 'scrmux:toolbar:folder-names';
const PAGE_SIZE = 9; // 3 x 3 紧凑网格（超出自动分页）
const VIEWPORT_MARGIN = 12;
const ANCHOR_GAP = 10;

const SWIPE_START_THRESHOLD = 6;   // 拖动超过 6px 进入翻页态
const SWIPE_DISTANCE_RATIO = 0.25; // 慢拖超过 25% 宽度即可翻页
const SWIPE_FLICK_VELOCITY = 0.35; // 快速轻拂速度阈值 (px/ms)
const EDGE_RUBBER_DAMPING = 0.28;  // 首尾页继续拖拽的阻尼系数
const WHEEL_COOLDOWN_MS = 260;

export const FOLDER_GRID_PRESETS = Object.freeze([
    { key: '3x3', cols: 3, rows: 3, label: '3×3' },
    { key: '2x2', cols: 2, rows: 2, label: '2×2' },
    { key: '4x1', cols: 4, rows: 1, label: '4×1 (横)' },
    { key: '1x4', cols: 1, rows: 4, label: '1×4 (竖)' },
    { key: '3x2', cols: 3, rows: 2, label: '3×2' },
    { key: '3x4', cols: 3, rows: 4, label: '3×4' },
    { key: '4x3', cols: 4, rows: 3, label: '4×3' },
    { key: '4x4', cols: 4, rows: 4, label: '4×4' },
]);
const DEFAULT_GRID = Object.freeze({ cols: 3, rows: 3 });
function normalizeGrid(raw) {
    const cols = Math.max(1, Math.min(4, Math.round(Number(raw?.cols) || DEFAULT_GRID.cols)));
    const rows = Math.max(1, Math.min(6, Math.round(Number(raw?.rows) || DEFAULT_GRID.rows)));
    return { cols, rows };
}

const GEAR_ICON_PATH =
    'M19.14 12.94c.04-.31.06-.63.06-.94s-.02-.63-.06-.94l2.03-1.58a.49.49 0 0 0 .12-.61l-1.92-3.32a.49.49 0 0 0-.59-.22l-2.39.96a7.04 7.04 0 0 0-1.62-.94l-.36-2.54a.48.48 0 0 0-.48-.41h-3.84a.48.48 0 0 0-.48.41l-.36 2.54c-.59.24-1.13.57-1.62.94l-2.39-.96a.49.49 0 0 0-.59.22L2.74 8.87a.48.48 0 0 0 .12.61l2.03 1.58c-.04.31-.06.63-.06.94s.02.63.06.94l-2.03 1.58a.49.49 0 0 0-.12.61l1.92 3.32c.12.22.37.29.59.22l2.39-.96c.5.38 1.03.7 1.62.94l.36 2.54c.05.24.24.41.48.41h3.84c.24 0 .44-.17.48-.41l.36-2.54c.59-.24 1.13-.56 1.62-.94l2.39.96c.22.08.47 0 .59-.22l1.92-3.32a.49.49 0 0 0-.12-.61l-2.01-1.58zM12 15.6A3.6 3.6 0 1 1 12 8.4a3.6 3.6 0 0 1 0 7.2z';

function createGearIcon() {
    const svgNS = 'http://www.w3.org/2000/svg';
    const svg = document.createElementNS(svgNS, 'svg');
    svg.setAttribute('viewBox', '0 0 24 24');
    svg.setAttribute('fill', 'currentColor');
    svg.setAttribute('aria-hidden', 'true');

    const path = document.createElementNS(svgNS, 'path');
    path.setAttribute('d', GEAR_ICON_PATH);
    svg.appendChild(path);
    return svg;
}

function ensureDefaultStyles() {
    if (typeof document === 'undefined') return;
    if (document.getElementById(STYLE_ELEMENT_ID)) return;
    const link = document.createElement('link');
    link.id = STYLE_ELEMENT_ID;
    link.rel = 'stylesheet';
    link.href = FOLDER_CSS_URL;
    document.head.appendChild(link);
}

/**
 * 贴靠按钮旁弹出的小文件夹 Popover（支持鼠标/触屏 1:1 跟手滑动翻页、齿轮配置入口与自动贴边避让）
 */
export class ToolbarFolderOverlay {
    /**
     * @param {{
     *   storage?: Storage | null,
     *   namesStorageKey?: string,
     *   pageSize?: number,
     * }} [options]
     */
    constructor(options = {}) {
        this.storage = options.storage !== undefined
            ? options.storage
            : (typeof localStorage !== 'undefined' ? localStorage : null);
        this.layoutsStorageKey = options.layoutsStorageKey ?? STORAGE_FOLDER_LAYOUTS_KEY;
        this.namesStorageKey = options.namesStorageKey ?? STORAGE_FOLDER_NAMES_KEY;
        this.pageSize = options.pageSize ?? PAGE_SIZE;

        /** @type {Record<string, string>} */
        this.folderNames = this.#loadNames();
        /** @type {Record<string, { cols: number, rows: number }>} */
        this.folderLayouts = this.#loadLayouts();

        this.activeToken = null;
        this.currentPage = 0;
        this.totalPages = 1;
        /** @type {HTMLElement | null} */
        this.anchorEl = null;
        /** @type {'right' | 'left' | 'top' | 'bottom' | null} */
        this.toolbarAnchor = 'right';

        this.onCloseCallback = null;
        this.onAddCallback = null;

        /** @type {HTMLElement | null} */
        this.popover = null;
        this.refs = {};
        /** @type {AbortController | null} */
        this.openAbort = null;

        // 初始化时立即注入样式，确保工具栏上的 2x2 缩略图标首帧排版正确
        ensureDefaultStyles();
    }

    /**
     * @param {string} token
     * @param {string} [fallback]
     * @returns {string}
     */
    getFolderName(token, fallback = 'Folder') {
        const saved = this.folderNames[token];
        return typeof saved === 'string' && saved.trim() ? saved.trim() : fallback;
    }

    /**
     * @param {string} token
     * @param {string} name
     */
    setFolderName(token, name) {
        const trimmed = String(name || '').trim();
        if (!trimmed) {
            delete this.folderNames[token];
        } else {
            this.folderNames[token] = trimmed;
        }
        this.#saveNames();
    }
    getFolderLayout(token) {
        return normalizeGrid(this.folderLayouts[token]);
    }

    setFolderLayout(token, layout) {
        const normalized = normalizeGrid(layout);
        this.folderLayouts[token] = normalized;
        this.#saveLayouts();
    }

    exportFolderMeta() {
        return {
            names: { ...this.folderNames },
            layouts: { ...this.folderLayouts },
        };
    }

    importFolderMeta(meta) {
        if (!meta || typeof meta !== 'object') return;
        if (meta.names && typeof meta.names === 'object') {
            this.folderNames = { ...meta.names };
            this.#saveNames();
        }
        if (meta.layouts && typeof meta.layouts === 'object') {
            const next = {};
            for (const [k, v] of Object.entries(meta.layouts)) {
                next[k] = normalizeGrid(v);
            }
            this.folderLayouts = next;
            this.#saveLayouts();
        }
    }

    #loadLayouts() {
        if (!this.storage) return {};
        try {
            const raw = this.storage.getItem(this.layoutsStorageKey);
            const parsed = raw ? JSON.parse(raw) : null;
            return parsed && typeof parsed === 'object' && !Array.isArray(parsed) ? parsed : {};
        } catch {
            return {};
        }
    }

    #saveLayouts() {
        if (!this.storage) return;
        try {
            this.storage.setItem(this.layoutsStorageKey, JSON.stringify(this.folderLayouts));
        } catch {
            // ignore
        }
    }

    isOpen() {
        return Boolean(this.activeToken && this.popover && !this.popover.hidden);
    }

    getActiveToken() {
        return this.activeToken;
    }

    /**
     * 在触发按钮旁打开小文件夹
     * @param {{
     *   token: string,
     *   anchorEl: HTMLElement | null,
     *   toolbarAnchor?: 'right' | 'left' | 'top' | 'bottom' | null,
     *   defaultTitle?: string,
     *   items: Array<{ element: HTMLButtonElement, label: string }>,
     *   onAdd?: (() => void) | null,
     *   onClose?: (() => void) | null,
     * }} params
     */
    open({ token, anchorEl = null, toolbarAnchor = 'right', defaultTitle = 'Folder', items, onAdd = null, onClose = null }) {
        ensureDefaultStyles();
        this.#ensureDOM();

        this.activeToken = token;
        this.anchorEl = anchorEl;
        this.toolbarAnchor = toolbarAnchor;
        this.currentPage = 0;
        this.onAddCallback = typeof onAdd === 'function' ? onAdd : null;
        this.onCloseCallback = typeof onClose === 'function' ? onClose : null;

        this.refs.titleEl.textContent = this.getFolderName(token, defaultTitle);
        this.refs.titleEl.hidden = false;
        this.refs.titleInput.hidden = true;
        this.refs.addBtn.hidden = !this.onAddCallback;

        this.updateItems(items);

        if (this.openAbort) this.openAbort.abort();
        this.openAbort = new AbortController();
        const { signal } = this.openAbort;

        document.addEventListener(
            'pointerdown',
            (e) => {
                if (!this.isOpen()) return;
                const target = e.target;
                if (target instanceof Node && this.popover?.contains(target)) return;
                if (target instanceof Node && this.anchorEl?.contains(target)) return;
                this.close();
            },
            { capture: true, signal }
        );

        document.addEventListener(
            'keydown',
            (e) => {
                if (!this.isOpen()) return;
                if (e.key === 'Escape') {
                    e.preventDefault();
                    e.stopPropagation();
                    this.close();
                } else if (this.totalPages > 1 && this.refs.titleInput.hidden) {
                    if (e.key === 'ArrowRight') {
                        e.preventDefault();
                        this.#goToPage(this.currentPage + 1, true);
                    } else if (e.key === 'ArrowLeft') {
                        e.preventDefault();
                        this.#goToPage(this.currentPage - 1, true);
                    }
                }
            },
            { capture: true, signal }
        );

        window.addEventListener('resize', () => this.reposition(), { signal });

        this.popover.classList.remove('is-open');
        this.popover.hidden = false;
        this.#applyTrackTransform(0, false);
        this.reposition();

        requestAnimationFrame(() => {
            this.popover?.classList.add('is-open');
        });
    }

    /**
     * 在保持打开的情况下刷新网格内容与位置
     * @param {Array<{ element: HTMLButtonElement, label: string }>} items
     * @param {{ anchorEl?: HTMLElement | null, toolbarAnchor?: 'right' | 'left' | 'top' | 'bottom' | null }} [posOpts]
     */
    updateItems(items, posOpts = {}) {
        if (!this.popover) return;
        if ('anchorEl' in posOpts) this.anchorEl = posOpts.anchorEl ?? null;
        if ('toolbarAnchor' in posOpts) this.toolbarAnchor = posOpts.toolbarAnchor ?? null;

        const list = Array.isArray(items) ? items : [];
        if (list.length === 0) {
            this.close();
            return;
        }

        const { cols, rows } = this.activeToken ? this.getFolderLayout(this.activeToken) : DEFAULT_GRID;
        const pageSize = cols * rows;

        // 根据列数计算最舒服的弹窗宽度（1 列保底 118px 以容纳标题和齿轮按钮）
        const targetWidth = Math.max(118, cols * 76 + (cols - 1) * 6 + 28);
        this.popover.style.setProperty('--scrmux-tb-folder-cols', String(cols));
        this.popover.style.setProperty('--scrmux-tb-folder-width', `${targetWidth}px`);
        this.popover.dataset.cols = String(cols);

        const pagesEl = this.refs.pagesEl;
        const trackEl = this.refs.trackEl;
        const dotsEl = this.refs.dotsEl;
        const pageCount = Math.max(1, Math.ceil(list.length / pageSize));
        this.totalPages = pageCount;
        this.currentPage = Math.min(this.currentPage, pageCount - 1);

        const pagesFrag = document.createDocumentFragment();
        for (let p = 0; p < pageCount; p++) {
            const page = document.createElement('div');
            page.className = 'scrmux-tb-folder-page';
            const slice = list.slice(p * pageSize, (p + 1) * pageSize);

            for (const item of slice) {
                const cell = document.createElement('div');
                cell.className = 'scrmux-tb-folder-cell';

                const label = document.createElement('span');
                label.className = 'scrmux-tb-folder-label';
                label.textContent = item.label || item.element.title || '';

                cell.append(item.element, label);
                page.appendChild(cell);
            }
            pagesFrag.appendChild(page);
        }
        trackEl.replaceChildren(pagesFrag);
        pagesEl.classList.toggle('is-swipeable', pageCount > 1);
        this.#applyTrackTransform(0, false);

        if (pageCount > 1) {
            const dotsFrag = document.createDocumentFragment();
            for (let p = 0; p < pageCount; p++) {
                const dot = document.createElement('button');
                dot.type = 'button';
                dot.className = p === this.currentPage ? 'scrmux-tb-folder-dot is-active' : 'scrmux-tb-folder-dot';
                dot.setAttribute('aria-label', `Page ${p + 1}`);
                dot.addEventListener('click', () => this.#goToPage(p, true));
                dotsFrag.appendChild(dot);
            }
            dotsEl.replaceChildren(dotsFrag);
            dotsEl.hidden = false;
        } else {
            dotsEl.replaceChildren();
            dotsEl.hidden = true;
        }

        if (!this.popover.hidden) {
            this.reposition();
        }
    }

    /**
     * 根据触发按钮坐标与工具栏贴靠方向计算 Popover 位置，并限制在视口内
     */
    reposition() {
        if (!this.popover || this.popover.hidden) return;

        const vw = window.visualViewport?.width || window.innerWidth;
        const vh = window.visualViewport?.height || window.innerHeight;
        const popW = this.popover.offsetWidth || 268;
        const popH = this.popover.offsetHeight || 220;

        let left = (vw - popW) / 2;
        let top = (vh - popH) / 2;
        let origin = 'center center';

        if (this.anchorEl && this.anchorEl.isConnected) {
            const rect = this.anchorEl.getBoundingClientRect();
            const btnCenterX = rect.left + rect.width / 2;
            const btnCenterY = rect.top + rect.height / 2;

            let side = 'left';
            if (this.toolbarAnchor === 'right') side = 'left';
            else if (this.toolbarAnchor === 'left') side = 'right';
            else if (this.toolbarAnchor === 'top') side = 'bottom';
            else if (this.toolbarAnchor === 'bottom') side = 'top';
            else side = btnCenterX >= vw / 2 ? 'left' : 'right';

            if (side === 'left') {
                left = rect.left - popW - ANCHOR_GAP;
                top = btnCenterY - popH / 2;
                origin = 'right center';
            } else if (side === 'right') {
                left = rect.right + ANCHOR_GAP;
                top = btnCenterY - popH / 2;
                origin = 'left center';
            } else if (side === 'bottom') {
                left = btnCenterX - popW / 2;
                top = rect.bottom + ANCHOR_GAP;
                origin = 'center top';
            } else {
                left = btnCenterX - popW / 2;
                top = rect.top - popH - ANCHOR_GAP;
                origin = 'center bottom';
            }
        }

        const clampedLeft = Math.round(
            Math.max(VIEWPORT_MARGIN, Math.min(vw - popW - VIEWPORT_MARGIN, left))
        );
        const clampedTop = Math.round(
            Math.max(VIEWPORT_MARGIN, Math.min(vh - popH - VIEWPORT_MARGIN, top))
        );

        this.popover.style.left = `${clampedLeft}px`;
        this.popover.style.top = `${clampedTop}px`;
        this.popover.style.transformOrigin = origin;
    }

    close() {
        if (!this.activeToken && (!this.popover || this.popover.hidden)) return;

        if (this.openAbort) {
            this.openAbort.abort();
            this.openAbort = null;
        }

        const cb = this.onCloseCallback;
        this.activeToken = null;
        this.anchorEl = null;
        this.onCloseCallback = null;
        this.onAddCallback = null;

        if (this.popover) {
            this.popover.classList.remove('is-open');
            this.popover.hidden = true;
            this.refs.trackEl?.replaceChildren();
        }

        if (typeof cb === 'function') {
            cb();
        }
    }

    #ensureDOM() {
        if (this.popover) return;

        const popover = document.createElement('div');
        popover.className = 'scrmux-tb-folder-popover';
        popover.hidden = true;

        // 阻止面板内交互穿透到底层串流画布
        for (const evt of ['pointerdown', 'touchstart', 'wheel']) {
            popover.addEventListener(evt, (e) => e.stopPropagation());
        }

        const header = document.createElement('div');
        header.className = 'scrmux-tb-folder-header';

        const titleEl = document.createElement('div');
        titleEl.className = 'scrmux-tb-folder-title';
        titleEl.addEventListener('click', () => this.#startTitleEdit());

        const titleInput = document.createElement('input');
        titleInput.type = 'text';
        titleInput.className = 'scrmux-tb-folder-title-input';
        titleInput.maxLength = 24;
        titleInput.hidden = true;
        titleInput.addEventListener('blur', () => this.#commitTitleEdit());
        titleInput.addEventListener('keydown', (e) => {
            e.stopPropagation();
            if (e.key === 'Enter' && !e.isComposing) {
                e.preventDefault();
                titleInput.blur();
            } else if (e.key === 'Escape') {
                e.preventDefault();
                titleInput.hidden = true;
                titleEl.hidden = false;
            }
        });

        // 配置按钮（齿轮图标，保留 scrmux-tb-folder-add-btn 以兼容主题样式）
        const addBtn = document.createElement('button');
        addBtn.type = 'button';
        addBtn.className = 'scrmux-tb-folder-add-btn scrmux-tb-folder-config-btn';
        addBtn.title = 'Configure';
        addBtn.setAttribute('aria-label', 'Configure');
        addBtn.hidden = true;
        addBtn.appendChild(createGearIcon());
        addBtn.addEventListener('click', () => {
            const fn = this.onAddCallback;
            this.close();
            fn?.();
        });

        header.append(titleEl, titleInput, addBtn);

        const pagesEl = document.createElement('div');
        pagesEl.className = 'scrmux-tb-folder-pages';

        const trackEl = document.createElement('div');
        trackEl.className = 'scrmux-tb-folder-track';
        pagesEl.appendChild(trackEl);

        this.#bindSwipeGestures(pagesEl, trackEl);

        // 点完里面的插件按钮自动收起文件夹（拖拽翻页时会被捕获阶段的 suppressNextClick 拦截）
        pagesEl.addEventListener('click', (e) => {
            const target = e.target;
            if (target instanceof Element && target.closest('.scrmux-tb-btn')) {
                queueMicrotask(() => this.close());
            }
        });

        const dotsEl = document.createElement('div');
        dotsEl.className = 'scrmux-tb-folder-dots';
        dotsEl.hidden = true;

        popover.append(header, pagesEl, dotsEl);
        document.body.appendChild(popover);

        this.popover = popover;
        this.refs = { titleEl, titleInput, addBtn, pagesEl, trackEl, dotsEl };
    }

    /**
     * 绑定统一的鼠标/触屏 1:1 拖拽翻页 + 滚轮翻页手势
     * @param {HTMLElement} pagesEl
     * @param {HTMLElement} trackEl
     */
    #bindSwipeGestures(pagesEl, trackEl) {
        let pointerId = null;
        let startX = 0;
        let startY = 0;
        let lastX = 0;
        let lastTime = 0;
        let velocity = 0;
        let currentDx = 0;
        let isDragging = false;
        let suppressNextClick = false;
        let lastWheelTime = 0;

        // 防止鼠标拖过图片类图标时触发浏览器原生图片拖影
        pagesEl.addEventListener('dragstart', (e) => e.preventDefault());

        // 拖拽翻页后在捕获阶段吞掉紧随其后的 click，防止松手误触按钮
        pagesEl.addEventListener(
            'click',
            (e) => {
                if (suppressNextClick) {
                    suppressNextClick = false;
                    e.preventDefault();
                    e.stopImmediatePropagation();
                }
            },
            { capture: true }
        );

        pagesEl.addEventListener('pointerdown', (e) => {
            if (this.totalPages <= 1) return;
            if (e.pointerType === 'mouse' && e.button !== 0) return;

            pointerId = e.pointerId;
            startX = e.clientX;
            startY = e.clientY;
            lastX = e.clientX;
            lastTime = performance.now();
            velocity = 0;
            currentDx = 0;
            isDragging = false;
        });

        pagesEl.addEventListener('pointermove', (e) => {
            if (e.pointerId !== pointerId) return;

            const rawDx = e.clientX - startX;
            const rawDy = e.clientY - startY;

            if (!isDragging) {
                if (Math.hypot(rawDx, rawDy) < SWIPE_START_THRESHOLD) return;
                // 如果明显是纯纵向滑动，则不抢占
                if (Math.abs(rawDy) > Math.abs(rawDx) * 1.4) {
                    pointerId = null;
                    return;
                }
                isDragging = true;
                pagesEl.classList.add('is-dragging');
                trackEl.classList.add('is-dragging');
                pagesEl.setPointerCapture(pointerId);
            }

            const now = performance.now();
            const dt = now - lastTime;
            if (dt > 0) {
                const instVelocity = (e.clientX - lastX) / dt;
                velocity = velocity * 0.4 + instVelocity * 0.6;
            }
            lastX = e.clientX;
            lastTime = now;

            // 首尾页继续往外拉时施加阻尼，松手产生回弹感
            const atStart = this.currentPage === 0 && rawDx > 0;
            const atEnd = this.currentPage === this.totalPages - 1 && rawDx < 0;
            currentDx = atStart || atEnd ? rawDx * EDGE_RUBBER_DAMPING : rawDx;

            this.#applyTrackTransform(currentDx, false);
        });

        const finishSwipe = (e) => {
            if (e.pointerId !== pointerId) return;
            if (pagesEl.hasPointerCapture(pointerId)) {
                pagesEl.releasePointerCapture(pointerId);
            }
            pointerId = null;

            if (!isDragging) return;
            isDragging = false;
            pagesEl.classList.remove('is-dragging');
            trackEl.classList.remove('is-dragging');

            suppressNextClick = true;
            requestAnimationFrame(() => {
                suppressNextClick = false;
            });

            const pageWidth = pagesEl.clientWidth || 240;
            const threshold = pageWidth * SWIPE_DISTANCE_RATIO;
            let targetPage = this.currentPage;

            if (currentDx < -threshold || (velocity < -SWIPE_FLICK_VELOCITY && currentDx < -12)) {
                targetPage = this.currentPage + 1;
            } else if (currentDx > threshold || (velocity > SWIPE_FLICK_VELOCITY && currentDx > 12)) {
                targetPage = this.currentPage - 1;
            }

            this.#goToPage(targetPage, true);
        };

        pagesEl.addEventListener('pointerup', finishSwipe);
        pagesEl.addEventListener('pointercancel', finishSwipe);

        // 桌面端滚轮/触控板翻页
        pagesEl.addEventListener(
            'wheel',
            (e) => {
                if (this.totalPages <= 1) return;
                const delta = Math.abs(e.deltaX) > Math.abs(e.deltaY) ? e.deltaX : e.deltaY;
                if (Math.abs(delta) < 10) return;

                e.preventDefault();
                const now = performance.now();
                if (now - lastWheelTime < WHEEL_COOLDOWN_MS) return;
                lastWheelTime = now;

                this.#goToPage(this.currentPage + (delta > 0 ? 1 : -1), true);
            },
            { passive: false }
        );
    }

    #goToPage(pageIdx, animate = true) {
        const clamped = Math.max(0, Math.min(this.totalPages - 1, pageIdx));
        this.currentPage = clamped;
        this.#applyTrackTransform(0, animate);
        this.#syncDots();
    }

    #applyTrackTransform(dragDx = 0, animate = true) {
        const trackEl = this.refs.trackEl;
        if (!trackEl) return;

        if (!animate) {
            trackEl.classList.add('no-transition');
        } else {
            trackEl.classList.remove('no-transition');
        }

        const basePercent = -this.currentPage * 100;
        trackEl.style.transform =
            dragDx === 0
                ? `translate3d(${basePercent}%, 0, 0)`
                : `translate3d(calc(${basePercent}% + ${dragDx.toFixed(1)}px), 0, 0)`;

        // 无过渡跳转后强制刷新样式，避免紧接着的动画被合并吞掉
        if (!animate && !trackEl.classList.contains('is-dragging')) {
            void trackEl.offsetWidth;
            trackEl.classList.remove('no-transition');
        }
    }

    #startTitleEdit() {
        if (!this.activeToken) return;
        this.refs.titleInput.value = this.refs.titleEl.textContent || '';
        this.refs.titleEl.hidden = true;
        this.refs.titleInput.hidden = false;
        this.refs.titleInput.focus();
        this.refs.titleInput.select();
    }

    #commitTitleEdit() {
        if (this.refs.titleInput.hidden || !this.activeToken) return;
        const nextName = this.refs.titleInput.value.trim();
        if (nextName) {
            this.setFolderName(this.activeToken, nextName);
            this.refs.titleEl.textContent = nextName;
        }
        this.refs.titleInput.hidden = true;
        this.refs.titleEl.hidden = false;
    }

    #syncDots() {
        const dots = this.refs.dotsEl?.querySelectorAll('.scrmux-tb-folder-dot');
        if (!dots) return;
        dots.forEach((dot, idx) => dot.classList.toggle('is-active', idx === this.currentPage));
    }

    #loadNames() {
        if (!this.storage) return {};
        try {
            const raw = this.storage.getItem(this.namesStorageKey);
            const parsed = raw ? JSON.parse(raw) : null;
            return parsed && typeof parsed === 'object' && !Array.isArray(parsed) ? parsed : {};
        } catch {
            return {};
        }
    }

    #saveNames() {
        if (!this.storage) return;
        try {
            this.storage.setItem(this.namesStorageKey, JSON.stringify(this.folderNames));
        } catch {
            // ignore
        }
    }
}