export type InlineToken =
  | { type: 'text' | 'code' | 'bold'; text: string }
  | { type: 'link'; text: string; href: string };

export type ReleaseBlock =
  | { type: 'heading'; level: 3 | 4; tokens: InlineToken[] }
  | { type: 'paragraph'; tokens: InlineToken[] }
  | { type: 'list'; items: InlineToken[][] };

const INLINE_PATTERN =
  /`([^`]+)`|\*\*([^*]+)\*\*|\[([^\]]+)\]\((https?:\/\/[^\s)]+)\)|(https?:\/\/[^\s<>)]+)/g;

export function parseInlineTokens(line: string): InlineToken[] {
  const tokens: InlineToken[] = [];
  const re = new RegExp(INLINE_PATTERN.source, 'g');
  let lastIndex = 0;

  for (const match of line.matchAll(re)) {
    const index = match.index ?? 0;
    if (index > lastIndex) {
      tokens.push({ type: 'text', text: line.slice(lastIndex, index) });
    }

    if (match[1] !== undefined) {
      tokens.push({ type: 'code', text: match[1] });
    } else if (match[2] !== undefined) {
      tokens.push({ type: 'bold', text: match[2] });
    } else if (match[3] !== undefined && match[4] !== undefined) {
      tokens.push({ type: 'link', text: match[3], href: match[4] });
    } else if (match[5] !== undefined) {
      const rawUrl = match[5];
      const trimmedUrl = rawUrl.replace(/[.,;:!?]+$/, '');
      const trailing = rawUrl.slice(trimmedUrl.length);
      tokens.push({ type: 'link', text: trimmedUrl, href: trimmedUrl });
      if (trailing) {
        tokens.push({ type: 'text', text: trailing });
      }
    }

    lastIndex = index + match[0].length;
  }

  if (lastIndex < line.length) {
    tokens.push({ type: 'text', text: line.slice(lastIndex) });
  }

  return tokens;
}

export function parseReleaseBody(body: string): ReleaseBlock[] {
  const text = String(body || '').trim();
  if (!text) return [];

  const lines = text.replace(/\r\n/g, '\n').split('\n');
  const blocks: ReleaseBlock[] = [];
  let currentList: InlineToken[][] | null = null;

  const flushList = () => {
    if (currentList && currentList.length > 0) {
      blocks.push({ type: 'list', items: currentList });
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
        type: 'heading',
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
    blocks.push({ type: 'paragraph', tokens: parseInlineTokens(line) });
  }

  flushList();
  return blocks;
}

export function formatReleaseDate(iso: string): string {
  if (!iso) return '';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return '';
  return d.toISOString().slice(0, 10);
}