// scripts/strip-i18n-args.mjs
import fs from 'node:fs';
import path from 'node:path';

const cliArgs = process.argv.slice(2);
const dryRun = cliArgs.includes('--dry-run');
const dirIdx = cliArgs.indexOf('--dir');
const targetDir = path.resolve(dirIdx !== -1 && cliArgs[dirIdx + 1] ? cliArgs[dirIdx + 1] : './web');
const outIdx = cliArgs.indexOf('--out');
const outFile = outIdx !== -1 && cliArgs[outIdx + 1] ? path.resolve(cliArgs[outIdx + 1]) : null;

const SKIP_DIRS = new Set(['node_modules', 'dist', '.svelte-kit', 'build', '.git']);
const TARGET_EXTS = new Set(['.svelte', '.ts', '.js', '.mts', '.mjs', '.tsx', '.jsx']);
const REGEX_KEYWORDS = new Set([
  'return', 'case', 'throw', 'typeof', 'void', 'delete',
  'in', 'instanceof', 'new', 'of', 'await', 'yield', 'else', 'do',
]);

function skipString(src, i, quote) {
  i++;
  while (i < src.length) {
    const ch = src[i];
    if (ch === '\\') {
      i += 2;
      continue;
    }
    if (ch === quote) return i + 1;
    i++;
  }
  return i;
}

function skipLineComment(src, i) {
  const nl = src.indexOf('\n', i + 2);
  return nl === -1 ? src.length : nl + 1;
}

function skipBlockComment(src, i) {
  const end = src.indexOf('*/', i + 2);
  return end === -1 ? src.length : end + 2;
}

function skipTemplateLiteral(src, i) {
  i++;
  while (i < src.length) {
    const ch = src[i];
    if (ch === '\\') {
      i += 2;
      continue;
    }
    if (ch === '`') return i + 1;
    if (ch === '$' && src[i + 1] === '{') {
      i = skipBraceBlock(src, i + 1);
      continue;
    }
    i++;
  }
  return i;
}

function skipBraceBlock(src, i) {
  let depth = 0;
  while (i < src.length) {
    const ch = src[i];
    if (ch === "'" || ch === '"') {
      i = skipString(src, i, ch);
      continue;
    }
    if (ch === '`') {
      i = skipTemplateLiteral(src, i);
      continue;
    }
    if (ch === '/' && src[i + 1] === '/') {
      i = skipLineComment(src, i);
      continue;
    }
    if (ch === '/' && src[i + 1] === '*') {
      i = skipBlockComment(src, i);
      continue;
    }
    if (ch === '{') depth++;
    else if (ch === '}') {
      depth--;
      if (depth === 0) return i + 1;
    }
    i++;
  }
  return i;
}

function isRegexStart(src, slashIdx) {
  let i = slashIdx - 1;
  while (i >= 0 && /\s/.test(src[i])) i--;
  if (i < 0) return true;
  const prev = src[i];
  if ('(,=:;!?&|{}[+-*%^~<>'.includes(prev)) return true;
  if (/[a-zA-Z0-9_$]/.test(prev)) {
    let start = i;
    while (start > 0 && /[a-zA-Z0-9_$]/.test(src[start - 1])) start--;
    return REGEX_KEYWORDS.has(src.slice(start, i + 1));
  }
  return false;
}

function skipRegexLiteral(src, slashIdx) {
  let i = slashIdx + 1;
  let inCharClass = false;
  while (i < src.length) {
    const ch = src[i];
    if (ch === '\n' || ch === '\r') return null;
    if (ch === '\\') {
      i += 2;
      continue;
    }
    if (ch === '[') inCharClass = true;
    else if (ch === ']') inCharClass = false;
    else if (ch === '/' && !inCharClass) {
      i++;
      while (i < src.length && /[a-zA-Z]/.test(src[i])) i++;
      return i;
    }
    i++;
  }
  return null;
}

function matchI18nCall(src, i) {
  if (!src.startsWith('i18n', i)) return -1;
  const prev = i > 0 ? src[i - 1] : '';
  if (/[a-zA-Z0-9_$]/.test(prev)) return -1;
  let j = i + 4;
  while (j < src.length && /\s/.test(src[j])) j++;
  if (src[j] !== '.') return -1;
  j++;
  while (j < src.length && /\s/.test(src[j])) j++;
  if (src[j] !== 't') return -1;
  if (/[a-zA-Z0-9_$]/.test(src[j + 1] || '')) return -1;
  j++;
  while (j < src.length && /\s/.test(src[j])) j++;
  if (src[j] !== '(') return -1;
  return j;
}

function parseCallArgs(src, openParenIdx) {
  const args = [];
  let i = openParenIdx + 1;
  let argStart = i;
  let parenDepth = 0;
  let braceDepth = 0;
  let bracketDepth = 0;

  while (i < src.length) {
    const ch = src[i];
    if (ch === "'" || ch === '"') {
      i = skipString(src, i, ch);
      continue;
    }
    if (ch === '`') {
      i = skipTemplateLiteral(src, i);
      continue;
    }
    if (ch === '/' && src[i + 1] === '/') {
      i = skipLineComment(src, i);
      continue;
    }
    if (ch === '/' && src[i + 1] === '*') {
      i = skipBlockComment(src, i);
      continue;
    }
    if (ch === '(') parenDepth++;
    else if (ch === ')') {
      if (parenDepth === 0 && braceDepth === 0 && bracketDepth === 0) {
        args.push({ start: argStart, end: i, raw: src.slice(argStart, i) });
        return { args, closeParenIdx: i };
      }
      if (parenDepth > 0) parenDepth--;
    } else if (ch === '{') braceDepth++;
    else if (ch === '}') {
      if (braceDepth > 0) braceDepth--;
    } else if (ch === '[') bracketDepth++;
    else if (ch === ']') {
      if (bracketDepth > 0) bracketDepth--;
    } else if (ch === ',' && parenDepth === 0 && braceDepth === 0 && bracketDepth === 0) {
      args.push({ start: argStart, end: i, raw: src.slice(argStart, i) });
      argStart = i + 1;
    }
    i++;
  }
  return null;
}

function hasUnescapedInterpolation(body) {
  for (let i = 0; i < body.length; i++) {
    if (body[i] === '\\') {
      i++;
      continue;
    }
    if (body[i] === '$' && body[i + 1] === '{') return true;
  }
  return false;
}

function decodeStringBody(body) {
  return body.replace(
    /\\(u\{[0-9a-fA-F]+\}|u[0-9a-fA-F]{4}|x[0-9a-fA-F]{2}|[nrtbfv'"\\`])/g,
    (_, esc) => {
      if (esc.startsWith('u{')) return String.fromCodePoint(parseInt(esc.slice(2, -1), 16));
      if (esc.startsWith('u') || esc.startsWith('x')) return String.fromCharCode(parseInt(esc.slice(1), 16));
      const map = { n: '\n', r: '\r', t: '\t', b: '\b', f: '\f', v: '\v' };
      return map[esc] ?? esc;
    }
  );
}

function extractStaticKey(expr) {
  const s = expr.trim();
  if (s.length < 2) return null;
  const first = s[0];
  const last = s[s.length - 1];
  if ((first === "'" && last === "'") || (first === '"' && last === '"')) {
    if (skipString(s, 0, first) === s.length) {
      return decodeStringBody(s.slice(1, -1));
    }
  }
  if (first === '`' && last === '`') {
    const body = s.slice(1, -1);
    if (skipTemplateLiteral(s, 0) === s.length && !hasUnescapedInterpolation(body)) {
      return decodeStringBody(body);
    }
  }
  return null;
}

function applySliceReplacements(src, replacements, sliceStart, sliceEnd) {
  const sorted = [...replacements].sort((a, b) => b.start - a.start);
  let out = src.slice(sliceStart, sliceEnd);
  for (const r of sorted) {
    out = out.slice(0, r.start - sliceStart) + r.replacement + out.slice(r.end - sliceStart);
  }
  return out;
}

function getLineNumber(src, idx) {
  let line = 1;
  for (let i = 0; i < idx; i++) {
    if (src.charCodeAt(i) === 10) line++;
  }
  return line;
}

function scanJs(src, start, end, ctx, stopAtCloseBrace) {
  let i = start;
  let braceDepth = 0;

  while (i < end) {
    const ch = src[i];

    if (ch === "'" || ch === '"') {
      i = skipString(src, i, ch);
      continue;
    }
    if (ch === '`') {
      i++;
      while (i < end) {
        const tc = src[i];
        if (tc === '\\') {
          i += 2;
          continue;
        }
        if (tc === '`') {
          i++;
          break;
        }
        if (tc === '$' && src[i + 1] === '{') {
          i = scanJs(src, i + 2, end, ctx, true);
          continue;
        }
        i++;
      }
      continue;
    }
    if (ch === '/' && src[i + 1] === '/') {
      i = skipLineComment(src, i);
      continue;
    }
    if (ch === '/' && src[i + 1] === '*') {
      i = skipBlockComment(src, i);
      continue;
    }
    if (ch === '/' && isRegexStart(src, i)) {
      const next = skipRegexLiteral(src, i);
      if (next !== null && next <= end) {
        i = next;
        continue;
      }
    }

    if (ch === '{') {
      braceDepth++;
      i++;
      continue;
    }
    if (ch === '}') {
      if (stopAtCloseBrace && braceDepth === 0) return i + 1;
      if (braceDepth > 0) braceDepth--;
      i++;
      continue;
    }

    const parenIdx = matchI18nCall(src, i);
    if (parenIdx !== -1 && parenIdx < end) {
      const parsed = parseCallArgs(src, parenIdx);
      if (parsed && parsed.closeParenIdx < end) {
        const { args, closeParenIdx } = parsed;
        const firstTrimmed = (args[0]?.raw ?? '').trim();

        if (firstTrimmed.length > 0) {
          const line = getLineNumber(src, i);
          const staticKey = extractStaticKey(firstTrimmed);
          if (staticKey !== null) {
            if (!ctx.keys.has(staticKey)) ctx.keys.set(staticKey, []);
            ctx.keys.get(staticKey).push(`${ctx.relPath}:${line}`);
          } else {
            ctx.dynamicCalls.push({ loc: `${ctx.relPath}:${line}`, expr: firstTrimmed });
          }

          // 先递归处理第一个参数内部可能嵌套的 i18n.t(...)，避免替换区间重叠
          const innerReplacements = [];
          scanJs(src, args[0].start, args[0].end, { ...ctx, replacements: innerReplacements }, false);

          if (args.length > 1) {
            const deleted = src.slice(args[0].end, closeParenIdx);
            if (/(?<![\w$])i18n\s*\.\s*t\s*\(/.test(deleted)) {
              ctx.nestedWarnings.push(`${ctx.relPath}:${line}`);
            }
            const cleanedFirst = applySliceReplacements(
              src,
              innerReplacements,
              args[0].start,
              args[0].end
            ).trim();
            ctx.replacements.push({
              start: i,
              end: closeParenIdx + 1,
              replacement: `i18n.t(${cleanedFirst})`,
            });
          } else if (innerReplacements.length > 0) {
            ctx.replacements.push(...innerReplacements);
          }
        }

        i = closeParenIdx + 1;
        continue;
      }
    }

    i++;
  }

  return i;
}

function findTagClose(src, startIdx) {
  let i = startIdx;
  while (i < src.length) {
    const ch = src[i];
    if (ch === "'" || ch === '"') {
      i = skipString(src, i, ch);
      continue;
    }
    if (ch === '>') return i;
    i++;
  }
  return -1;
}

function scanSvelte(src, ctx) {
  let i = 0;
  while (i < src.length) {
    if (src.startsWith('<!--', i)) {
      const endComment = src.indexOf('-->', i + 4);
      i = endComment === -1 ? src.length : endComment + 3;
      continue;
    }
    if (src.startsWith('<script', i) && /[\s>]/.test(src[i + 7] || '')) {
      const openEnd = findTagClose(src, i + 7);
      if (openEnd !== -1) {
        if (src[openEnd - 1] === '/') {
          i = openEnd + 1;
          continue;
        }
        const closeRe = /<\/script\s*>/gi;
        closeRe.lastIndex = openEnd + 1;
        const match = closeRe.exec(src);
        if (match) {
          scanJs(src, openEnd + 1, match.index, ctx, false);
          i = match.index + match[0].length;
          continue;
        }
      }
    }
    if (src.startsWith('<style', i) && /[\s>]/.test(src[i + 6] || '')) {
      const openEnd = findTagClose(src, i + 6);
      if (openEnd !== -1) {
        if (src[openEnd - 1] === '/') {
          i = openEnd + 1;
          continue;
        }
        const closeRe = /<\/style\s*>/gi;
        closeRe.lastIndex = openEnd + 1;
        const match = closeRe.exec(src);
        if (match) {
          i = match.index + match[0].length;
          continue;
        }
      }
    }
    if (src[i] === '{') {
      i = scanJs(src, i + 1, src.length, ctx, true);
      continue;
    }
    i++;
  }
}

function walkFiles(dir, result = []) {
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    if (entry.isDirectory()) {
      if (SKIP_DIRS.has(entry.name)) continue;
      walkFiles(path.join(dir, entry.name), result);
    } else if (entry.isFile()) {
      if (entry.name.endsWith('.d.ts')) continue;
      if (TARGET_EXTS.has(path.extname(entry.name))) {
        result.push(path.join(dir, entry.name));
      }
    }
  }
  return result;
}

if (!fs.existsSync(targetDir)) {
  console.error(`Directory not found: ${targetDir}`);
  process.exit(1);
}

const files = walkFiles(targetDir);
const keys = new Map();
const dynamicCalls = [];
const nestedWarnings = [];
let modifiedFiles = 0;
let totalReplaced = 0;

for (const filePath of files) {
  const src = fs.readFileSync(filePath, 'utf-8');
  const relPath = path.relative(process.cwd(), filePath).replaceAll('\\', '/');
  const ctx = { relPath, replacements: [], keys, dynamicCalls, nestedWarnings };

  if (filePath.endsWith('.svelte')) {
    scanSvelte(src, ctx);
  } else {
    scanJs(src, 0, src.length, ctx, false);
  }

  if (ctx.replacements.length > 0) {
    modifiedFiles++;
    totalReplaced += ctx.replacements.length;
    console.log(`${dryRun ? '[dry-run] ' : ''}${relPath}: ${ctx.replacements.length} replacement(s)`);
    if (!dryRun) {
      const next = applySliceReplacements(src, ctx.replacements, 0, src.length);
      fs.writeFileSync(filePath, next, 'utf-8');
    }
  }
}

const sortedKeys = [...keys.keys()].sort((a, b) => a.localeCompare(b));

console.log(`\nScanned ${files.length} files.`);
console.log(`${dryRun ? 'Would replace' : 'Replaced'} ${totalReplaced} call(s) across ${modifiedFiles} file(s).`);

console.log(`\n=== Static Keys (${sortedKeys.length}) ===`);
for (const key of sortedKeys) {
  console.log(key);
}

if (dynamicCalls.length > 0) {
  console.log(`\n=== Dynamic Key Calls (${dynamicCalls.length}) ===`);
  for (const item of dynamicCalls) {
    console.log(`${item.loc} -> i18n.t(${item.expr})`);
  }
}

if (nestedWarnings.length > 0) {
  console.log(`\n=== Warning: Removed args contained nested i18n.t() ===`);
  for (const loc of nestedWarnings) {
    console.log(loc);
  }
}

if (outFile) {
  const content = outFile.endsWith('.json')
    ? JSON.stringify({ keys: sortedKeys, dynamicCalls }, null, 2) + '\n'
    : sortedKeys.join('\n') + '\n';
  fs.writeFileSync(outFile, content, 'utf-8');
  console.log(`\nSaved key list to ${outFile}`);
}