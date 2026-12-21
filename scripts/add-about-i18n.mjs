// scripts/add-about-i18n.mjs
import fs from 'node:fs';
import path from 'node:path';

const dir = path.resolve('public/static/locales/console');

const ENTRIES = {
  'nav.about': ['About', '关于', 'このアプリについて'],
  'about.title': ['About Scrmux', '关于 Scrmux', 'Scrmux について'],
  'about.subtitle': ['Build metadata, community links, and open-source licensing', '查看构建信息、社区链接与开源协议', 'ビルド情報、コミュニティリンク、オープンソースライセンス'],
  'about.project_desc': ['All-in-one remote screen multiplexer for human control and AI agents.', '面向人工控制与 AI Agent 的一体化远端屏幕多路复用控制台。', '人の操作と AI エージェントの両方に対応したリモート画面マルチプレクサ。'],
  'about.dev_build_badge': ['Dev build', '开发构建', '開発ビルド'],
  'about.build_title': ['Build Information', '构建信息', 'ビルド情報'],
  'about.version': ['Version', '版本号', 'バージョン'],
  'about.commit': ['Commit', '提交哈希', 'コミット'],
  'about.build_time': ['Build time', '构建时间', 'ビルド日時'],
  'about.commit_link_title': ['View commit on GitHub', '在 GitHub 查看此提交', 'GitHub でこのコミットを表示'],
  'about.no_build_info': ['Build metadata is not available in this session.', '当前会话未提供构建元数据。', 'このセッションではビルド情報を取得できません。'],
  'about.copy_info_btn': ['Copy Build Info', '复制构建信息', 'ビルド情報をコピー'],
  'about.copied': ['Build info copied', '已复制构建信息', 'ビルド情報をコピーしました'],
  'about.copy_failed': ['Copy failed', '复制失败', 'コピーに失敗しました'],
  'about.links_title': ['Community & Repositories', '社区与仓库', 'コミュニティとリポジトリ'],
  'about.link_github_title': ['GitHub Repository', '主仓库（GitHub）', 'GitHub リポジトリ'],
  'about.link_github_desc': ['Source code, documentation, and roadmap.', '查看源码、文档与项目进展。', 'ソースコード、ドキュメント、開発状況。'],
  'about.link_plugins_title': ['Plugin Repository', '官方插件仓库', 'プラグインリポジトリ'],
  'about.link_plugins_desc': ['Official extensions, agent skills, and store index.', '浏览官方扩展、Agent 技能与商店索引。', '公式拡張機能、エージェントスキル、ストア索引。'],
  'about.link_discord_title': ['Discord Community', 'Discord 社区', 'Discord コミュニティ'],
  'about.link_discord_desc': ['Chat with users, share plugins, and get quick help.', '交流使用经验、分享插件与获取反馈。', 'ユーザー同士の交流、プラグイン共有、質問など。'],
  'about.link_releases_title': ['Releases & Changelog', '版本发布记录', 'リリースと変更履歴'],
  'about.link_releases_desc': ['Download prebuilt binaries and read release notes.', '获取历史构建包与更新日志。', 'ビルド済みバイナリの取得とリリースノート。'],
  'about.link_issues_title': ['Report an Issue', '问题反馈', '不具合の報告'],
  'about.link_issues_desc': ['Submit bug reports or feature requests on GitHub.', '在 GitHub 提交 Bug 报告或功能建议。', 'GitHub でバグ報告や機能要望を送信。'],
  'about.license_title': ['Open Source License', '开源协议', 'オープンソースライセンス'],
  'about.license_name': ['GNU Affero General Public License v3.0', 'GNU Affero 通用公共许可证 v3.0', 'GNU Affero 一般公衆利用許諾書 v3.0'],
  'about.license_desc': ['Scrmux is free and open-source software licensed under AGPL-3.0. Modified versions offered over a network generally must make their corresponding source code available under the same license.', 'Scrmux 基于 AGPL-3.0 协议开源。修改后通过网络对外提供服务时，通常需要以相同协议公开对应源代码。', 'Scrmux は AGPL-3.0 の下で公開されているオープンソースソフトウェアです。改変してネットワーク越しに提供する場合、原則として同一ライセンスでソースコードを公開する必要があります。'],
  'about.license_view_btn': ['View LICENSE', '查看协议全文', 'LICENSE を表示'],
  'about.stack_title': ['Built With', '核心技术栈', '主な技術スタック'],
  'about.stack_desc': ['Powered by open-source libraries and web standards.', '感谢以下开源项目与 Web 标准。', '以下のオープンソースプロジェクトと Web 標準を利用しています。'],
};

const langs = [
  { code: 'en', idx: 0 },
  { code: 'zh', idx: 1 },
  { code: 'ja', idx: 2 },
];

for (const { code, idx } of langs) {
  const filePath = path.join(dir, `${code}.json`);
  const existing = fs.existsSync(filePath)
    ? JSON.parse(fs.readFileSync(filePath, 'utf-8'))
    : {};
  const merged = { ...existing };
  for (const [key, vals] of Object.entries(ENTRIES)) {
    merged[key] = vals[idx];
  }
  const sorted = Object.fromEntries(
    Object.keys(merged).sort((a, b) => a.localeCompare(b)).map((k) => [k, merged[k]])
  );
  fs.writeFileSync(filePath, JSON.stringify(sorted, null, 2) + '\n', 'utf-8');
  console.log(`Updated ${filePath}`);
}