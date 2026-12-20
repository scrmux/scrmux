// /static/sdk/toolbar/folder-overlay.js

const STYLE_ELEMENT_ID = 'scrmux-tb-folder-style';
const STORAGE_FOLDER_NAMES_KEY = 'scrmux:toolbar:folder-names';
const PAGE_SIZE = 12; // 3 x 4 网格

const DEFAULT_FOLDER_CSS = `
.scrmux-tb-folder-backdrop {
    position: fixed;
    inset: 0;
    z-index: 950;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    padding: 24px 16px;
    background: rgba(10, 12, 18, 0.48);
    backdrop-filter: blur(18px);
    -webkit-backdrop-filter: blur(18px);
    opacity: 0;
    transition: opacity 0.18s ease;
    box-sizing: border-box;
    user-select: none;
    -webkit-user-select: none;
}
.scrmux-tb-folder-backdrop.is-open {
    opacity: 1;
}
.scrmux-tb-folder-backdrop[hidden] {
    display: none;
}

.scrmux-tb-folder-shell {
    width: min(340px, calc(100vw - 32px));
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 14px;
    transform: scale(0.94);
    transition: transform 0.2s cubic-bezier(0.2, 0.9, 0.3, 1);
}
.scrmux-tb-folder-backdrop.is-open .scrmux-tb-folder-shell {
    transform: scale(1);
}

.scrmux-tb-folder-header {
    width: 100%;
    display: flex;
    align-items: center;
    justify-content: center;
    position: relative;
    min-height: 36px;
}

.scrmux-tb-folder-title {
    margin: 0;
    padding: 4px 12px;
    border-radius: 10px;
    color: #ffffff;
    font-size: 22px;
    font-weight: 600;
    letter-spacing: 0.3px;
    text-align: center;
    cursor: text;
    max-width: calc(100% - 80px);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    text-shadow: 0 2px 10px rgba(0, 0, 0, 0.35);
}
.scrmux-tb-folder-title:hover {
    background: rgba(255, 255, 255, 0.1);
}

.scrmux-tb-folder-title-input {
    width: min(220px, calc(100% - 80px));
    padding: 4px 10px;
    border: 1px solid rgba(255, 255, 255, 0.35);
    border-radius: 10px;
    background: rgba(255, 255, 255, 0.14);
    color: #ffffff;
    font-size: 20px;
    font-weight: 600;
    text-align: center;
    outline: none;
}

.scrmux-tb-folder-add-btn {
    position: absolute;
    right: 4px;
    top: 50%;
    transform: translateY(-50%);
    width: 30px;
    height: 30px;
    border-radius: 50%;
    border: 1.5px solid rgba(255, 255, 255, 0.65);
    background: rgba(255, 255, 255, 0.1);
    color: #ffffff;
    font-size: 18px;
    line-height: 1;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    cursor: pointer;
    padding: 0;
    transition: background 0.15s, transform 0.15s;
}
.scrmux-tb-folder-add-btn:hover {
    background: rgba(255, 255, 255, 0.24);
}
.scrmux-tb-folder-add-btn[hidden] {
    display: none;
}

.scrmux-tb-folder-card {
    width: 100%;
    padding: 18px 10px 14px;
    border-radius: 28px;
    background: var(--scrmux-tb-folder-bg, rgba(32, 35, 44, 0.72));
    border: 1px solid var(--scrmux-tb-border, rgba(255, 255, 255, 0.14));
    box-shadow: 0 18px 48px rgba(0, 0, 0, 0.45);
    box-sizing: border-box;
    overflow: hidden;
}

.scrmux-tb-folder-pages {
    display: flex;
    overflow-x: auto;
    scroll-snap-type: x mandatory;
    scroll-behavior: smooth;
    scrollbar-width: none;
    -ms-overflow-style: none;
}
.scrmux-tb-folder-pages::-webkit-scrollbar {
    display: none;
}

.scrmux-tb-folder-page {
    flex: 0 0 100%;
    width: 100%;
    scroll-snap-align: center;
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    row-gap: 16px;
    column-gap: 8px;
    padding: 4px 6px;
    box-sizing: border-box;
}

.scrmux-tb-folder-cell {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 6px;
    min-width: 0;
}

.scrmux-tb-folder-cell > .scrmux-tb-btn {
    width: 54px;
    height: 54px;
    border-radius: 16px;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    flex-shrink: 0;
    box-shadow: 0 4px 12px rgba(0, 0, 0, 0.2);
}

.scrmux-tb-folder-cell > .scrmux-tb-btn svg,
.scrmux-tb-folder-cell > .scrmux-tb-btn img {
    width: 24px !important;
    height: 24px !important;
}

.scrmux-tb-folder-label {
    width: 100%;
    font-size: 11px;
    line-height: 1.25;
    color: rgba(255, 255, 255, 0.92);
    text-align: center;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    padding: 0 2px;
    box-sizing: border-box;
}

.scrmux-tb-folder-dots {
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 8px;
    min-height: 12px;
}
.scrmux-tb-folder-dots[hidden] {
    display: none;
}

.scrmux-tb-folder-dot {
    width: 7px;
    height: 7px;
    border-radius: 50%;
    border: none;
    padding: 0;
    background: rgba(255, 255, 255, 0.35);
    cursor: pointer;
    transition: background 0.15s, transform 0.15s;
}
.scrmux-tb-folder-dot.is-active {
    background: #ffffff;
    transform: scale(1.2);
}

/* 工具栏本体上的 2x2 文件夹缩略按钮与活跃角标 */
.scrmux-tb-fold-btn {
    position: relative;
}
.scrmux-tb-fold-preview {
    width: 20px;
    height: 20px;
    display: grid;
    grid-template-columns: repeat(2, 1fr);
    grid-template-rows: repeat(2, 1fr);
    gap: 2px;
    align-items: center;
    justify-items: center;
    pointer-events: none;
}
.scrmux-tb-fold-preview-slot {
    width: 8px;
    height: 8px;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    opacity: 0.9;
}
.scrmux-tb-fold-preview-slot svg,
.scrmux-tb-fold-preview-slot img {
    width: 8px !important;
    height: 8px !important;
    display: block;
    object-fit: contain;
}
.scrmux-tb-folder-badge {
    position: absolute;
    top: -3px;
    right: -3px;
    min-width: 15px;
    height: 15px;
    padding: 0 4px;
    border-radius: 999px;
    background: #ef4444;
    color: #ffffff;
    font-size: 10px;
    font-weight: 700;
    line-height: 15px;
    text-align: center;
    box-sizing: border-box;
    pointer-events: none;
    box-shadow: 0 1px 4px rgba(0, 0, 0, 0.4);
}
`;

function ensureDefaultStyles() {
    if (typeof document === 'undefined') return;
    if (document.getElementById(STYLE_ELEMENT_ID)) return;
    const style = document.createElement('style');
    style.id = STYLE_ELEMENT_ID;
    style.textContent = DEFAULT_FOLDER_CSS;
    document.head.appendChild(style);
}

/**
 * 居中展开式文件夹弹窗（Android / One UI 风格，支持 3×4 分页网格、标题就地编辑与点击即关）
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
        this.namesStorageKey = options.namesStorageKey ?? STORAGE_FOLDER_NAMES_KEY;
        this.pageSize = options.pageSize ?? PAGE_SIZE;

        /** @type {Record<string, string>} */
        this.folderNames = this.#loadNames();

        this.activeToken = null;
        this.currentPage = 0;
        this.totalPages = 1;
        this.onCloseCallback = null;
        this.onAddCallback = null;

        /** @type {HTMLElement | null} */
        this.backdrop = null;
        this.refs = {};
        /** @type {AbortController | null} */
        this.keyAbort = null;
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

    isOpen() {
        return Boolean(this.activeToken && this.backdrop && !this.backdrop.hidden);
    }

    getActiveToken() {
        return this.activeToken;
    }

    /**
     * 打开文件夹弹窗
     * @param {{
     *   token: string,
     *   defaultTitle?: string,
     *   items: Array<{ element: HTMLButtonElement, label: string }>,
     *   onAdd?: (() => void) | null,
     *   onClose?: (() => void) | null,
     * }} params
     */
    open({ token, defaultTitle = 'Folder', items, onAdd = null, onClose = null }) {
        ensureDefaultStyles();
        this.#ensureDOM();

        this.activeToken = token;
        this.currentPage = 0;
        this.onAddCallback = typeof onAdd === 'function' ? onAdd : null;
        this.onCloseCallback = typeof onClose === 'function' ? onClose : null;

        this.refs.titleEl.textContent = this.getFolderName(token, defaultTitle);
        this.refs.titleEl.hidden = false;
        this.refs.titleInput.hidden = true;
        this.refs.addBtn.hidden = !this.onAddCallback;

        this.updateItems(items);

        if (this.keyAbort) this.keyAbort.abort();
        this.keyAbort = new AbortController();
        document.addEventListener(
            'keydown',
            (e) => {
                if (e.key === 'Escape' && this.isOpen()) {
                    e.preventDefault();
                    e.stopPropagation();
                    this.close();
                }
            },
            { capture: true, signal: this.keyAbort.signal }
        );

        this.backdrop.hidden = false;
        requestAnimationFrame(() => {
            this.backdrop?.classList.add('is-open');
        });
    }

    /**
     * 在弹窗保持打开的情况下刷新网格内容
     * @param {Array<{ element: HTMLButtonElement, label: string }>} items
     */
    updateItems(items) {
        if (!this.backdrop) return;
        const list = Array.isArray(items) ? items : [];
        if (list.length === 0) {
            this.close();
            return;
        }

        const pagesEl = this.refs.pagesEl;
        const dotsEl = this.refs.dotsEl;
        const pageCount = Math.max(1, Math.ceil(list.length / this.pageSize));
        this.totalPages = pageCount;
        this.currentPage = Math.min(this.currentPage, pageCount - 1);

        const pagesFrag = document.createDocumentFragment();
        for (let p = 0; p < pageCount; p++) {
            const page = document.createElement('div');
            page.className = 'scrmux-tb-folder-page';
            const slice = list.slice(p * this.pageSize, (p + 1) * this.pageSize);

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
        pagesEl.replaceChildren(pagesFrag);

        if (pageCount > 1) {
            const dotsFrag = document.createDocumentFragment();
            for (let p = 0; p < pageCount; p++) {
                const dot = document.createElement('button');
                dot.type = 'button';
                dot.className = p === this.currentPage ? 'scrmux-tb-folder-dot is-active' : 'scrmux-tb-folder-dot';
                dot.setAttribute('aria-label', `Page ${p + 1}`);
                dot.addEventListener('click', () => this.#scrollToPage(p));
                dotsFrag.appendChild(dot);
            }
            dotsEl.replaceChildren(dotsFrag);
            dotsEl.hidden = false;
        } else {
            dotsEl.replaceChildren();
            dotsEl.hidden = true;
        }
    }

    close() {
        if (!this.activeToken && (!this.backdrop || this.backdrop.hidden)) return;

        if (this.keyAbort) {
            this.keyAbort.abort();
            this.keyAbort = null;
        }

        const cb = this.onCloseCallback;
        this.activeToken = null;
        this.onCloseCallback = null;
        this.onAddCallback = null;

        if (this.backdrop) {
            this.backdrop.classList.remove('is-open');
            this.backdrop.hidden = true;
            this.refs.pagesEl?.replaceChildren();
        }

        if (typeof cb === 'function') {
            cb();
        }
    }

    #ensureDOM() {
        if (this.backdrop) return;

        const backdrop = document.createElement('div');
        backdrop.className = 'scrmux-tb-folder-backdrop';
        backdrop.hidden = true;

        // 拦截交互，避免穿透到远端画面
        for (const evt of ['pointerdown', 'touchstart', 'wheel']) {
            backdrop.addEventListener(evt, (e) => e.stopPropagation());
        }
        backdrop.addEventListener('click', (e) => {
            if (e.target === backdrop) {
                this.close();
            }
        });

        const shell = document.createElement('div');
        shell.className = 'scrmux-tb-folder-shell';

        // Header：可点击重命名的标题 + 可选 '+' 按钮
        const header = document.createElement('div');
        header.className = 'scrmux-tb-folder-header';

        const titleEl = document.createElement('h2');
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

        const addBtn = document.createElement('button');
        addBtn.type = 'button';
        addBtn.className = 'scrmux-tb-folder-add-btn';
        addBtn.textContent = '+';
        addBtn.hidden = true;
        addBtn.addEventListener('click', () => {
            const fn = this.onAddCallback;
            this.close();
            fn?.();
        });

        header.append(titleEl, titleInput, addBtn);

        // Card + 分页容器
        const card = document.createElement('div');
        card.className = 'scrmux-tb-folder-card';

        const pagesEl = document.createElement('div');
        pagesEl.className = 'scrmux-tb-folder-pages';

        // 点击文件夹内的任意插件按钮后，等其自身 click 执行完即自动关闭文件夹
        pagesEl.addEventListener('click', (e) => {
            const target = e.target;
            if (target instanceof Element && target.closest('.scrmux-tb-btn')) {
                queueMicrotask(() => this.close());
            }
        });

        pagesEl.addEventListener(
            'scroll',
            () => {
                const w = pagesEl.clientWidth;
                if (w <= 0) return;
                const nextPage = Math.round(pagesEl.scrollLeft / w);
                if (nextPage !== this.currentPage && nextPage >= 0 && nextPage < this.totalPages) {
                    this.currentPage = nextPage;
                    this.#syncDots();
                }
            },
            { passive: true }
        );

        card.appendChild(pagesEl);

        const dotsEl = document.createElement('div');
        dotsEl.className = 'scrmux-tb-folder-dots';
        dotsEl.hidden = true;

        shell.append(header, card, dotsEl);
        backdrop.appendChild(shell);
        document.body.appendChild(backdrop);

        this.backdrop = backdrop;
        this.refs = { titleEl, titleInput, addBtn, pagesEl, dotsEl };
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

    #scrollToPage(pageIdx) {
        const pagesEl = this.refs.pagesEl;
        if (!pagesEl) return;
        pagesEl.scrollTo({ left: pageIdx * pagesEl.clientWidth, behavior: 'smooth' });
        this.currentPage = pageIdx;
        this.#syncDots();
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