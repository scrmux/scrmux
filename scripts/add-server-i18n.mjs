// scripts/add-server-i18n.mjs
import fs from 'node:fs';
import path from 'node:path';

const dir = path.resolve('public/static/locales/console');

const ENTRIES = {
    'nav.settings_server': ['Server Config', '服务配置', 'サーバー設定'],
    'server.title': ['Server Configuration', '服务配置', 'サーバー設定'],
    'server.subtitle': ['Manage LAN PIN unlock, MCP bearer secret, and WebRTC network settings stored in config.yml', '管理 config.yml 中的局域网 PIN 解锁、MCP 密钥与 WebRTC 网络参数', 'config.yml に保存される LAN PIN 解錠、MCP シークレット、WebRTC 設定を管理します'],
    'server.unavailable': ['Server configuration is unavailable in Demo mode or PIN login. Sign in with your administrator account.', 'Demo 模式或 PIN 快捷登录下无法查看和修改服务配置，请使用管理员账号重新登录。', 'デモモードまたは PIN ログイン中はサーバー設定を変更できません。管理者アカウントで再ログインしてください。'],
    'server.loading': ['Loading server configuration...', '正在加载服务配置...', 'サーバー設定を読み込み中...'],
    'server.load_failed': ['Failed to load server configuration', '加载服务配置失败', 'サーバー設定の読み込みに失敗しました'],
    'server.save_failed': ['Failed to save server configuration', '保存服务配置失败', 'サーバー設定の保存に失敗しました'],
    'server.bootstrap_title': ['Startup Parameters (Read-only)', '启动参数（只读）', '起動パラメータ（読み取り専用）'],
    'server.bootstrap_desc': ['Values loaded from config.yml. Changes require editing config.yml and restarting Scrmux. CLI flags or env vars may override listen, TLS, and domain at runtime.', '以下为 config.yml 中的启动参数，修改需编辑文件并重启服务（命令行或环境变量可在运行时覆盖 listen、TLS 与 domain）。', 'config.yml から読み込まれた値です。変更するにはファイルを編集して再起動してください（起動引数や環境変数で上書きされる場合があります）。'],
    'server.listen': ['Listen address', '监听地址', 'リッスンアドレス'],
    'server.tls': ['TLS', 'TLS', 'TLS'],
    'server.domain': ['Domain', '域名', 'ドメイン'],
    'server.trusted_proxies': ['Trusted proxies', '受信任反向代理', '信頼済みプロキシ'],
    'server.none': ['None', '无', 'なし'],
    'server.pin_title': ['LAN PIN Unlock', '局域网 PIN 解锁', 'LAN PIN ロック解除'],
    'server.pin_desc': ['PIN is write-only and never returned in plaintext. Takes effect on the next unlock request.', 'PIN 采用只写模式保存且不会明文回传，修改后在下一次解锁请求生效。', 'PIN は書き込み専用で平文は返されません。次回の解除リクエストから有効になります。'],
    'server.pin_status_on': ['Enabled', '已启用', '有効'],
    'server.pin_status_off': ['Disabled', '未启用', '無効'],
    'server.pin_new_label': ['New 6-digit PIN', '新 6 位 PIN 码', '新しい 6 桁 PIN'],
    'server.pin_placeholder': ['Enter 6 digits', '输入 6 位数字', '6 桁の数字を入力'],
    'server.pin_invalid': ['PIN must be exactly 6 digits', 'PIN 必须为 6 位数字', 'PIN は 6 桁の数字で入力してください'],
    'server.pin_save_btn': ['Update PIN', '更新 PIN', 'PIN を更新'],
    'server.pin_disable_btn': ['Disable PIN', '禁用 PIN', 'PIN を無効化'],
    'server.pin_updated': ['PIN updated', 'PIN 已更新', 'PIN を更新しました'],
    'server.pin_disabled': ['PIN unlock disabled', '已禁用 PIN 解锁', 'PIN ロック解除を無効にしました'],
    'server.trusted_ips_label': ['Trusted IPs / CIDRs', '受信任 IP / CIDR 列表', '信頼済み IP / CIDR'],
    'server.trusted_ips_hint': ['One IP or CIDR prefix per line (e.g. 127.0.0.1, ::1, 192.168.0.0/24).', '每行一个 IP 或 CIDR 网段（如 127.0.0.1、::1、192.168.0.0/24）。', '1 行に 1 つの IP または CIDR を入力してください。'],
    'server.trusted_ips_save_btn': ['Save Trusted IPs', '保存受信任列表', '信頼リストを保存'],
    'server.trusted_ips_saved': ['Trusted IPs updated', '受信任 IP 列表已更新', '信頼済み IP を更新しました'],
    'server.mcp_title': ['MCP Endpoint & Bearer Secret', 'MCP 接口与 Bearer 密钥', 'MCP エンドポイントと Bearer シークレット'],
    'server.mcp_desc': ['Controls third-party Bearer access at /mcp. Console JWT sessions use /api/mcp.', '用于控制第三方客户端通过 Bearer 访问 /mcp；控制台内会话使用独立的 /api/mcp。', '外部クライアント向けの /mcp Bearer 認証を管理します。'],
    'server.mcp_disable_toggle': ['Disable /mcp endpoint', '禁用 /mcp 接口', '/mcp を無効化'],
    'server.mcp_disable_desc': ['Whether to disable the /mcp endpoint. Applies immediately', '是否禁用 /mcp 接口，立即生效', '/mcp を無効化するかどうか。即時反映'],
    'server.mcp_enabled_toast': ['MCP endpoint enabled', '已启用 MCP 接口', 'MCP を有効にしました'],
    'server.mcp_disabled_toast': ['MCP endpoint disabled', '已禁用 MCP 接口', 'MCP を無効にしました'],
    'server.mcp_secret_label': ['MCP Bearer Secret', 'MCP Bearer 密钥', 'MCP Bearer シークレット'],
    'server.mcp_secret_save_btn': ['Save Secret', '保存密钥', 'シークレットを保存'],
    'server.mcp_secret_saved': ['MCP secret saved', 'MCP 密钥已保存', 'MCP シークレットを保存しました'],
    'server.mcp_secret_empty': ['MCP secret cannot be empty while MCP is enabled', '启用 MCP 时密钥不能为空', 'MCP 有効時はシークレットを空にできません'],
    'server.mcp_secret_rotate_btn': ['Rotate Secret', '轮换密钥', 'シークレットを再生成'],
    'server.mcp_secret_rotate_title': ['Rotate MCP Secret', '轮换 MCP 密钥', 'MCP シークレットの再生成'],
    'server.mcp_secret_rotate_confirm': ['Generate a new random Bearer secret? Existing third-party MCP clients using the old secret will lose access until updated.', '将生成全新的随机 Bearer 密钥，仍在使用旧密钥的第三方 MCP 客户端会立即失效，确定继续？', '新しいランダムシークレットを生成しますか？古い値を使用中の外部 MCP クライアントは接続できなくなります。'],
    'server.mcp_secret_rotated': ['MCP secret rotated', 'MCP 密钥已轮换', 'MCP シークレットを再生成しました'],
    'server.show_secret': ['Show secret', '显示密钥', 'シークレットを表示'],
    'server.hide_secret': ['Hide secret', '隐藏密钥', 'シークレットを隠す'],
    'server.copy_secret': ['Copy secret', '复制密钥', 'シークレットをコピー'],
    'server.copied': ['Copied to clipboard', '已复制到剪贴板', 'クリップボードにコピーしました'],
    'server.copy_failed': ['Copy failed', '复制失败', 'コピーに失敗しました'],
    'server.mcp_cfg_title': ['Client Configuration (mcp.json)', '客户端配置生成（mcp.json）', 'クライアント設定生成（mcp.json）'],
    'server.mcp_cfg_desc': ['Generate a ready-to-use HTTP MCP config using the saved Bearer secret.', '基于当前已保存的密钥自动生成可导入的 mcp.json。', '保存済みのシークレットからそのまま使える mcp.json を生成します。'],
    'server.mcp_cfg_disabled_hint': ['The /mcp endpoint is currently disabled. Enable it above before connecting.', '当前 /mcp 接口处于禁用状态，连接前请先在上方开启。', '現在 /mcp は無効です。接続する前に上で有効にしてください。'],
    'server.mcp_cfg_unsaved_hint': ['Unsaved secret changes detected. This config still uses the last saved secret.', '检测到未保存的密钥修改，下方配置仍使用上一次保存的值。', '未保存のシークレット変更があります。下の設定は保存済みの値を使用します。'],
    'server.mcp_cfg_secret_missing': ['No MCP secret is saved yet. A placeholder is used instead.', '尚未保存 MCP 密钥，暂以占位符代替。', 'MCP シークレットが未保存のためプレースホルダーを使用しています。'],
    'server.mcp_cfg_endpoint_label': ['MCP endpoint URL', 'MCP 接入地址', 'MCP エンドポイント URL'],
    'server.mcp_cfg_format_label': ['Format', '配置格式', '形式'],
    'server.mcp_cfg_format_generic': ['Standard (mcpServers)', '通用（mcpServers）', '標準（mcpServers）'],
    'server.mcp_cfg_format_vscode': ['VS Code (servers)', 'VS Code（servers）', 'VS Code（servers）'],
    'server.mcp_cfg_placeholder_toggle': ['Use placeholder instead of plaintext secret', '使用占位符替代明文密钥', '平文シークレットの代わりにプレースホルダーを使用'],
    'server.mcp_cfg_copy_btn': ['Copy JSON', '复制 JSON', 'JSON をコピー'],
    'server.mcp_cfg_download_btn': ['Download mcp.json', '下载 mcp.json', 'mcp.json をダウンロード'],
    'server.mcp_cfg_git_warn': ['Do not commit mcp.json containing a real secret to version control.', '请勿将包含真实密钥的 mcp.json 提交到代码仓库。', '実際のシークレットを含む mcp.json をリポジトリにコミットしないでください。'],
    'server.webrtc_title': ['WebRTC & Network', 'WebRTC 与网络', 'WebRTC とネットワーク'],
    'server.webrtc_desc': ['Applies to new streaming sessions only; active connections are not interrupted.', '保存后仅对新建立的串流会话生效，不会中断当前正在进行的连接。', '保存後の新規配信セッションから適用されます。既存の接続は切断されません。'],
    'server.mtu_label': ['MTU (576–1500)', 'MTU（576–1500）', 'MTU（576〜1500）'],
    'server.mtu_invalid': ['MTU must be an integer between 576 and 1500', 'MTU 必须为 576 到 1500 之间的整数', 'MTU は 576〜1500 の整数で入力してください'],
    'server.udp_start_label': ['UDP range start', 'UDP 起始端口', 'UDP 開始ポート'],
    'server.udp_end_label': ['UDP range end', 'UDP 结束端口', 'UDP 終了ポート'],
    'server.udp_hint': ['Set both to 0 to let the OS assign ports, or specify 1024–65535 with start ≤ end.', '两项均设为 0 表示由系统自动分配，或填写 1024–65535 且起始端口 ≤ 结束端口。', '両方 0 で OS 自動割り当て、または 1024〜65535 の範囲で開始 ≤ 終了を指定してください。'],
    'server.udp_invalid': ['UDP port range must be both 0 or 1024–65535 with start ≤ end', 'UDP 端口范围需同为 0，或位于 1024–65535 且起始 ≤ 结束', 'UDP ポート範囲は両方 0、または 1024〜65535 で開始 ≤ 終了にしてください'],
    'server.ice_label': ['ICE / STUN / TURN Servers', 'ICE / STUN / TURN 服务器', 'ICE / STUN / TURN サーバー'],
    'server.ice_hint': ['One URL per line (stun:, stuns:, turn:, or turns:).', '每行一个地址（支持 stun:、stuns:、turn:、turns:）。', '1 行に 1 つの URL（stun: / stuns: / turn: / turns:）を入力してください。'],
    'server.webrtc_save_btn': ['Save Network Settings', '保存网络设置', 'ネットワーク設定を保存'],
    'server.webrtc_saved': ['WebRTC settings updated', 'WebRTC 网络参数已更新', 'WebRTC 設定を更新しました'],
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