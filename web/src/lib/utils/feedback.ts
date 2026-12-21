import { REPO_URL } from "./release";

export interface DiagnosticEnv {
    version?: string;
    commit?: string;
    buildTime?: string;
    context?: string;
}

// 如果你想兼容旧版 feedback.js 的已展示状态，把这里的键名改成原文件里的 KEY_SHOWN / KEY_COUNT
const KEY_DISMISSED = "scrmux_feedback_dismissed";
const KEY_SUCCESS_COUNT = "scrmux_feedback_success_count";

export function buildDiagnosticBlock(env: DiagnosticEnv = {}): string {
    const lines = [
        `- Scrmux version: ${env.version || "unknown"}`,
        `- Commit: ${env.commit || "unknown"}`,
        `- Built at: ${env.buildTime || "unknown"}`,
        `- Secure context (HTTPS/localhost): ${
            typeof window !== "undefined" ? String(window.isSecureContext) : "unknown"
        }`,
        `- User-Agent: ${
            typeof navigator !== "undefined" ? navigator.userAgent : "unknown"
        }`,
    ];
    if (env.context) {
        lines.push(`- Context: ${env.context}`);
    }
    return lines.join("\n");
}

export function buildIssueUrl(
    env: DiagnosticEnv = {},
    repoUrl = REPO_URL,
): string {
    const title = env.context
        ? `[Bug] ${env.context}`
        : "[Feedback] ";
    const body = [
        "### Describe the issue",
        "<!-- What happened, and what did you expect? -->",
        "",
        "### Environment",
        buildDiagnosticBlock(env),
        "",
        "### Steps to reproduce",
        "1. ",
        "2. ",
    ].join("\n");

    const params = new URLSearchParams({ title, body });
    return `${repoUrl.replace(/\/+$/, "")}/issues/new?${params.toString()}`;
}

export function isFeedbackDismissed(): boolean {
    try {
        return localStorage.getItem(KEY_DISMISSED) === "true";
    } catch {
        return true;
    }
}

export function dismissFeedbackHint(): void {
    try {
        localStorage.setItem(KEY_DISMISSED, "true");
    } catch {
        // 忽略受限存储
    }
}

/**
 * 在真正成功的操作节点调用（例如串流稳定持续 >2 分钟，或成功安装插件）
 */
export function recordPositiveMilestone(): number {
    try {
        const next = Number(localStorage.getItem(KEY_SUCCESS_COUNT) || 0) + 1;
        localStorage.setItem(KEY_SUCCESS_COUNT, String(next));
        return next;
    } catch {
        return 0;
    }
}

export function shouldShowFeedbackHint(threshold = 5): boolean {
    if (isFeedbackDismissed()) return false;
    try {
        return Number(localStorage.getItem(KEY_SUCCESS_COUNT) || 0) >= threshold;
    } catch {
        return false;
    }
}