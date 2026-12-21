export const REPO_URL = "https://github.com/scrmux/scrmux";
export const RELEASES_URL = `${REPO_URL}/releases`;

const KEY_CACHE = "scrmux_release_latest_cache";
const DEFAULT_CACHE_TTL = 30 * 60 * 1000;
const IS_RELEASE_VERSION = /^v?\d+\.\d+\.\d+$/i;

export interface ReleaseInfo {
    tag_name: string;
    name: string;
    body: string;
    html_url: string;
    published_at: string;
}

export type ReleaseFetchResult =
    | { status: "ok"; data: ReleaseInfo }
    | { status: "rate_limited" | "error"; data: null };

export type InlineToken =
    | { type: "text" | "code" | "bold"; text: string }
    | { type: "link"; text: string; href: string };

export type ReleaseBlock =
    | { type: "heading"; level: 3 | 4; tokens: InlineToken[] }
    | { type: "paragraph"; tokens: InlineToken[] }
    | { type: "list"; items: InlineToken[][] };

export function isReleaseVersion(version: string): boolean {
    return IS_RELEASE_VERSION.test(version.trim());
}

function parseRepo(repoUrl: string): { owner: string; repo: string } | null {
    const match = String(repoUrl || "").match(
        /github\.com\/([^/]+)\/([^/#?]+)/i,
    );
    if (!match) return null;
    return { owner: match[1], repo: match[2].replace(/\.git$/i, "") };
}

function parseCoreVersion(v: string) {
    const match = String(v || "")
        .trim()
        .match(/^v?(\d+)\.(\d+)\.(\d+)/i);
    if (!match) return null;
    return {
        major: Number(match[1]),
        minor: Number(match[2]),
        patch: Number(match[3]),
    };
}

export function compareSemver(a: string, b: string): -1 | 0 | 1 | null {
    const pa = parseCoreVersion(a);
    const pb = parseCoreVersion(b);
    if (!pa || !pb) return null;
    for (const key of ["major", "minor", "patch"] as const) {
        if (pa[key] !== pb[key]) return pa[key] > pb[key] ? 1 : -1;
    }
    return 0;
}

function pickReleaseFields(
    data: Record<string, unknown> | null,
): ReleaseInfo | null {
    if (!data || typeof data.tag_name !== "string" || !data.tag_name) {
        return null;
    }
    return {
        tag_name: data.tag_name,
        name:
            typeof data.name === "string" && data.name
                ? data.name
                : data.tag_name,
        body: typeof data.body === "string" ? data.body : "",
        html_url: typeof data.html_url === "string" ? data.html_url : "",
        published_at:
            typeof data.published_at === "string" ? data.published_at : "",
    };
}

export async function fetchLatestRelease(
    bypassCache: boolean,
    repoUrl = REPO_URL,
): Promise<ReleaseFetchResult> {
    const repoInfo = parseRepo(repoUrl);
    if (!repoInfo) return { status: "error", data: null };

    if (!bypassCache) {
        try {
            const raw = localStorage.getItem(KEY_CACHE);
            if (raw) {
                const cached = JSON.parse(raw) as {
                    fetchedAt?: number;
                    data?: ReleaseInfo;
                };
                if (
                    cached?.data?.tag_name &&
                    typeof cached.fetchedAt === "number"
                ) {
                    const age = Date.now() - cached.fetchedAt;
                    if (age >= 0 && age < DEFAULT_CACHE_TTL) {
                        return { status: "ok", data: cached.data };
                    }
                }
            }
        } catch {
            // 忽略损坏缓存或受限存储
        }
    }

    const res = await fetch(
        `https://api.github.com/repos/${repoInfo.owner}/${repoInfo.repo}/releases/latest`,
        { headers: { Accept: "application/vnd.github+json" } },
    );
    if (res.status === 403 || res.status === 429) {
        return { status: "rate_limited", data: null };
    }
    if (!res.ok) {
        return { status: "error", data: null };
    }

    const release = pickReleaseFields(
        (await res.json()) as Record<string, unknown>,
    );
    if (!release) {
        return { status: "error", data: null };
    }

    try {
        localStorage.setItem(
            KEY_CACHE,
            JSON.stringify({ fetchedAt: Date.now(), data: release }),
        );
    } catch {
        // 忽略存储空间不足
    }
    return { status: "ok", data: release };
}

export function formatReleaseDate(iso: string): string {
    if (!iso) return "";
    const d = new Date(iso);
    if (Number.isNaN(d.getTime())) return "";
    return d.toISOString().slice(0, 10);
}

const INLINE_PATTERN =
    /`([^`]+)`|\*\*([^*]+)\*\*|\[([^\]]+)\]\((https?:\/\/[^\s)]+)\)|(https?:\/\/[^\s<>)]+)/g;

function parseInlineTokens(line: string): InlineToken[] {
    const tokens: InlineToken[] = [];
    const re = new RegExp(INLINE_PATTERN.source, "g");
    let lastIndex = 0;

    for (const match of line.matchAll(re)) {
        const index = match.index ?? 0;
        if (index > lastIndex) {
            tokens.push({
                type: "text",
                text: line.slice(lastIndex, index),
            });
        }

        if (match[1] !== undefined) {
            tokens.push({ type: "code", text: match[1] });
        } else if (match[2] !== undefined) {
            tokens.push({ type: "bold", text: match[2] });
        } else if (match[3] !== undefined && match[4] !== undefined) {
            tokens.push({ type: "link", text: match[3], href: match[4] });
        } else if (match[5] !== undefined) {
            const rawUrl = match[5];
            const trimmedUrl = rawUrl.replace(/[.,;:!?]+$/, "");
            const trailing = rawUrl.slice(trimmedUrl.length);
            tokens.push({ type: "link", text: trimmedUrl, href: trimmedUrl });
            if (trailing) {
                tokens.push({ type: "text", text: trailing });
            }
        }

        lastIndex = index + match[0].length;
    }

    if (lastIndex < line.length) {
        tokens.push({ type: "text", text: line.slice(lastIndex) });
    }
    return tokens;
}

export function parseReleaseBody(body: string): ReleaseBlock[] {
    const text = String(body || "").trim();
    if (!text) return [];

    const lines = text.replace(/\r\n/g, "\n").split("\n");
    const blocks: ReleaseBlock[] = [];
    let currentList: InlineToken[][] | null = null;

    const flushList = () => {
        if (currentList && currentList.length > 0) {
            blocks.push({ type: "list", items: currentList });
        }
        currentList = null;
    };

    for (const rawLine of lines) {
        const line = rawLine.trim();
        if (!line) {
            flushList();
            continue;
        }

        const headingMatch = line.match(/^(#{1,4})\s+(.+)$/);
        if (headingMatch) {
            flushList();
            const level: 3 | 4 = headingMatch[1].length <= 2 ? 3 : 4;
            blocks.push({
                type: "heading",
                level,
                tokens: parseInlineTokens(headingMatch[2]),
            });
            continue;
        }

        const listMatch = line.match(/^[-*+]\s+(.+)$/);
        if (listMatch) {
            if (!currentList) currentList = [];
            currentList.push(parseInlineTokens(listMatch[1]));
            continue;
        }

        flushList();
        blocks.push({ type: "paragraph", tokens: parseInlineTokens(line) });
    }

    flushList();
    return blocks;
}