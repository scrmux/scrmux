// scripts/split-i18n.mjs
import fs from 'node:fs';
import path from 'node:path';
import vm from 'node:vm';

const srcPath = path.resolve('public/static/i18n.js');
const outDir = path.resolve('public/static/locales');

const code = fs.readFileSync(srcPath, 'utf-8');
const match = code.match(/const\s+translations\s*=\s*(\{[\s\S]*?\n\});/);
if (!match) {
  console.error('Could not locate `const translations = {...};` in public/static/i18n.js');
  process.exit(1);
}

const translations = vm.runInNewContext(`(${match[1]})`);

// 旧键名映射到标准语种代码
const langMap = [
  { code: 'en', oldKey: 'en', label: 'English' },
  { code: 'zh', oldKey: 'cn', label: '简体中文' },
  { code: 'ja', oldKey: 'jp', label: '日本語' },
];

fs.mkdirSync(outDir, { recursive: true });

for (const { code: langCode, oldKey } of langMap) {
  const dict = {};
  for (const [key, entry] of Object.entries(translations)) {
    if (entry && typeof entry === 'object' && typeof entry[oldKey] === 'string') {
      dict[key] = entry[oldKey];
    }
  }
  fs.writeFileSync(
    path.join(outDir, `${langCode}.json`),
    JSON.stringify(dict, null, 2) + '\n',
    'utf-8'
  );
}

const manifest = langMap.map(({ code: langCode, label }) => ({ code: langCode, label }));
fs.writeFileSync(
  path.join(outDir, 'index.json'),
  JSON.stringify(manifest, null, 2) + '\n',
  'utf-8'
);

console.log(`Generated ${manifest.length} locale files in ${outDir}`);