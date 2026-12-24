// scripts/merge-console-locales.mjs
import fs from 'node:fs';
import path from 'node:path';

const localesDir = path.resolve('public/static/locales');

/** @type {Record<string, { en: string, zh: string, ja: string }>} */
const CONSOLE_ENTRIES = {
  // Navigation & Shell
  nav_devices: { en: 'Devices', zh: '设备', ja: 'デバイス' },
  nav_store: { en: 'Plugin Store', zh: '插件商店', ja: 'プラグインストア' },
  nav_settings: { en: 'Settings', zh: '设置', ja: '設定' },
  nav_settings_general: { en: 'General', zh: '常规设置', ja: '一般設定' },
  nav_settings_stream: { en: 'Stream Defaults', zh: '默认串流参数', ja: 'デフォルト配信設定' },
  nav_settings_account: { en: 'Account & Security', zh: '账户与安全', ja: 'アカウントとセキュリティ' },
  nav_logout: { en: 'Log out', zh: '退出登录', ja: 'ログアウト' },

  // Common Actions & States
  common_cancel: { en: 'Cancel', zh: '取消', ja: 'キャンセル' },
  common_save: { en: 'Save', zh: '保存', ja: '保存' },
  common_saving: { en: 'Saving...', zh: '保存中...', ja: '保存中...' },
  common_close: { en: 'Close', zh: '关闭', ja: '閉じる' },
  common_delete: { en: 'Delete', zh: '删除', ja: '削除' },
  common_deleting: { en: 'Deleting...', zh: '删除中...', ja: '削除中...' },
  common_remove: { en: 'Remove', zh: '移除', ja: '削除' },
  common_retry: { en: 'Retry', zh: '重试', ja: '再試行' },
  common_refresh: { en: 'Refresh', zh: '刷新', ja: '更新' },
  common_reset_default: { en: 'Reset to defaults', zh: '恢复默认', ja: 'デフォルトに戻す' },
  common_done: { en: 'Done', zh: '完成', ja: '完了' },
  common_enable: { en: 'Enabled', zh: '开启', ja: '有効' },
  common_disable: { en: 'Disabled', zh: '关闭', ja: '無効' },
  common_loading_schema: { en: 'Loading parameters...', zh: '正在加载参数定义...', ja: 'パラメータ定義を読み込み中...' },
  common_no_params: { en: 'No configurable parameters', zh: '当前没有可配置的参数', ja: '設定可能なパラメータはありません' },

  // Auth Pages
  auth_login_title: { en: 'Sign in to Scrmux', zh: '登录 Scrmux', ja: 'Scrmux にログイン' },
  auth_login_subtitle: { en: 'Sign in with your administrator account or Passkey', zh: '使用管理员账号或 Passkey 访问控制台', ja: '管理者アカウントまたはパスキーでコンソールにアクセス' },
  auth_username: { en: 'Username', zh: '用户名', ja: 'ユーザー名' },
  auth_username_placeholder: { en: 'Enter admin username', zh: '输入管理员用户名', ja: '管理者ユーザー名を入力' },
  auth_password: { en: 'Password', zh: '密码', ja: 'パスワード' },
  auth_password_placeholder: { en: 'Enter password', zh: '输入密码', ja: 'パスワードを入力' },
  auth_login_btn: { en: 'Sign in', zh: '登录', ja: 'ログイン' },
  auth_logging_in: { en: 'Signing in...', zh: '登录中...', ja: 'ログイン中...' },
  auth_or: { en: 'OR', zh: '或', ja: 'または' },
  auth_passkey_login: { en: 'Sign in with Passkey', zh: '使用 Passkey 登录', ja: 'パスキーでログイン' },
  auth_passkey_waiting: { en: 'Waiting for authenticator...', zh: '等待验证器响应...', ja: '認証器の応答を待機中...' },
  auth_passkey_unsupported: { en: 'Passkey requires an HTTPS domain and a WebAuthn-compatible browser', zh: 'Passkey 需要通过 HTTPS 域名访问，且使用支持 WebAuthn 的浏览器', ja: 'パスキーには HTTPS ドメインと WebAuthn 対応ブラウザが必要です' },
  auth_setup_title: { en: 'Initialize Administrator', zh: '初始化管理员账户', ja: '管理者アカウントの初期設定' },
  auth_setup_subtitle: { en: 'Create the administrator account for first-time setup', zh: '首次使用 Scrmux，请创建唯一管理员账号', ja: '初回セットアップとして管理者アカウントを作成します' },
  auth_password_min8: { en: 'Password (at least 8 characters)', zh: '密码（至少 8 位）', ja: 'パスワード（8文字以上）' },
  auth_confirm_password: { en: 'Confirm password', zh: '确认密码', ja: 'パスワードの確認' },
  auth_create_admin: { en: 'Create Administrator', zh: '创建管理员账户', ja: '管理者アカウントを作成' },
  auth_creating: { en: 'Creating...', zh: '创建中...', ja: '作成中...' },
  auth_unlock_title: { en: 'Quick PIN Unlock', zh: 'PIN 快捷解锁', ja: 'PIN クイックロック解除' },
  auth_unlock_subtitle: { en: 'Trusted LAN quick access (valid for 2 hours, excludes account settings)', zh: '受信任局域网快捷访问（有效期 2 小时，不含账户管理权限）', ja: '信頼された LAN からの簡易アクセス（2時間有効・アカウント設定を除く）' },
  auth_pin_label: { en: 'PIN Code', zh: 'PIN 码', ja: 'PIN コード' },
  auth_pin_placeholder: { en: 'Enter LAN unlock PIN', zh: '输入局域网解锁 PIN', ja: 'LAN ロック解除用 PIN を入力' },
  auth_unlock_btn: { en: 'Unlock', zh: '解锁', ja: 'ロック解除' },
  auth_unlocking: { en: 'Verifying...', zh: '验证中...', ja: '確認中...' },
  auth_locked_countdown: { en: 'Locked ({time})', zh: '已锁定 ({time})', ja: 'ロック中 ({time})' },
  auth_left_tries: { en: 'Remaining attempts: {count}', zh: '剩余尝试次数：{count}', ja: '残り試行回数：{count}' },
  auth_use_admin_login: { en: 'Sign in with administrator account / Passkey →', zh: '使用管理员账号 / Passkey 登录 →', ja: '管理者アカウント / パスキーでログイン →' },

  // Devices Page & Card
  dev_page_title: { en: 'Connected Devices', zh: '已连接设备', ja: '接続済みデバイス' },
  dev_page_subtitle: { en: 'Manage and stream your devices', zh: '管理和串流您的设备', ja: 'デバイスの管理と画面配信を行います' },
  dev_add_device: { en: 'Add Device', zh: '添加设备', ja: 'デバイスを追加' },
  dev_add_android_title: { en: 'Android Device', zh: 'Android 设备', ja: 'Android デバイス' },
  dev_add_android_desc: { en: 'Wireless pairing with automatic connection flow', zh: '无线配对并自动衔接连接', ja: 'ワイヤレスペアリングから接続まで連続実行' },
  dev_add_gs_title: { en: 'GameStream / Sunshine', zh: 'GameStream / Sunshine', ja: 'GameStream / Sunshine' },
  dev_add_gs_desc: { en: 'Discover and pair streaming hosts', zh: '发现并配对串流主机', ja: '配信ホストを検出してペアリング' },
  dev_add_vnc_title: { en: 'VNC Device', zh: 'VNC 设备', ja: 'VNC デバイス' },
  dev_add_vnc_desc: { en: 'Manually add a remote VNC desktop', zh: '手动添加远程 VNC 桌面', ja: 'リモート VNC デスクトップを手動追加' },
  dev_filter_all: { en: 'All', zh: '全部', ja: 'すべて' },
  dev_filter_streaming: { en: 'Streaming', zh: '串流中', ja: '配信中' },
  dev_filter_ignored: { en: 'Ignored ({count})', zh: '已忽略 ({count})', ja: '非表示 ({count})' },
  dev_scanning: { en: 'Scanning devices...', zh: '正在扫描设备...', ja: 'デバイスをスキャン中...' },
  dev_empty_filtered: { en: 'No devices match the current filter', zh: '当前筛选条件下没有可显示的设备', ja: '現在のフィルターに一致するデバイスがありません' },
  dev_show_all: { en: 'Show all devices', zh: '查看全部设备', ja: 'すべてのデバイスを表示' },
  dev_status_streaming: { en: 'Streaming', zh: '串流中', ja: '配信中' },
  dev_adb_unauthorized: { en: 'ADB Unauthorized', zh: 'ADB 未授权', ja: 'ADB 未承認' },
  dev_default_stream_cfg: { en: 'Default stream settings', zh: '默认串流配置', ja: 'デフォルト配信設定' },
  dev_start_stream: { en: 'Start Stream', zh: '开始串流', ja: '配信を開始' },
  dev_join_stream: { en: 'Join Stream', zh: '加入串流', ja: '配信に参加' },
  dev_remote_config: { en: 'Show Remote Config', zh: '显示远端配置', ja: 'リモート設定表を表示' },
  dev_action_configure: { en: 'Configure device', zh: '配置设备', ja: 'デバイス設定' },
  dev_action_more: { en: 'More actions', zh: '更多操作', ja: 'その他の操作' },
  dev_action_rename: { en: 'Rename', zh: '修改显示名称', ja: '表示名を変更' },
  dev_action_ignore: { en: 'Ignore device', zh: '忽略设备', ja: 'デバイスを非表示' },
  dev_action_unignore: { en: 'Unignore device', zh: '取消忽略', ja: '非表示を解除' },
  dev_action_remove: { en: 'Remove from list', zh: '从列表移除', ja: 'リストから削除' },
  dev_rename_label: { en: 'Display Name', zh: '显示名称', ja: '表示名' },
  dev_remove_confirm: { en: 'Remove "{name}" from the device list? If the device is still discoverable, it will reappear on refresh.', zh: '确定从设备列表移除「{name}」？如果设备仍可被发现，刷新时会再次出现。', ja: '「{name}」をデバイスリストから削除しますか？検出可能な場合、更新時に再表示されます。' },
  dev_cfg_follow_global: { en: 'Follow global ({value})', zh: '跟随全局（{value}）', ja: 'グローバルに従う（{value}）' },
  dev_cfg_overridden: { en: 'Overridden', zh: '已覆盖', ja: '上書き済み' },
  dev_cfg_universal_title: { en: 'Universal Parameters (blank inherits global)', zh: '通用参数（留空继承全局）', ja: '共通パラメータ（空欄はグローバル設定を継承）' },
  dev_cfg_driver_title: { en: '{type} Driver Parameters', zh: '{type} 驱动参数', ja: '{type} ドライバーパラメータ' },
  dev_cfg_runtime_title: { en: 'Runtime Parameters', zh: '运行时参数', ja: 'ランタイムパラメータ' },

  // Add Device Wizards
  wizard_android_title: { en: 'Add Android Device', zh: '添加 Android 设备', ja: 'Android デバイスを追加' },
  wizard_gs_title: { en: 'Pair GameStream Host', zh: '配对 GameStream 主机', ja: 'GameStream ホストをペアリング' },
  wizard_vnc_title: { en: 'Create VNC Device', zh: '创建 VNC 设备', ja: 'VNC デバイスを作成' },
  wizard_step_pair: { en: '1. Pair', zh: '1. 配对', ja: '1. ペアリング' },
  wizard_step_connect: { en: '2. Connect', zh: '2. 连接', ja: '2. 接続' },
  wizard_step_done: { en: '3. Done', zh: '3. 完成', ja: '3. 完了' },
  wizard_android_pair_hint: { en: 'Open "Wireless debugging → Pair device with pairing code" on your phone, select a discovered service and enter the 6-digit code, or scan the QR code.', zh: '在手机「无线调试 → 使用配对码配对」打开配对页，选择发现的服务输入 6 位码，或使用二维码。', ja: '端末で「ワイヤレスデバッグ → ペアリングコードによるデバイスのペアリング」を開き、検出されたサービスに6桁のコードを入力するか QR コードでペアリングしてください。' },
  wizard_android_qr_toggle: { en: 'Pair with QR code', zh: '使用二维码配对', ja: 'QR コードでペアリング' },
  wizard_android_manual_pair: { en: 'Enter pairing address manually', zh: '手动输入配对地址', ja: 'ペアリング先アドレスを手動入力' },
  wizard_android_skip_to_connect: { en: 'Already paired? Skip to connect →', zh: '设备已配对？跳过此步直接连接 →', ja: 'ペアリング済みですか？接続へスキップ →' },
  wizard_android_back_to_pair: { en: '← Back to pairing', zh: '← 返回配对步骤', ja: '← ペアリング手順に戻る' },
  wizard_android_just_paired: { en: 'Just paired', zh: '刚配对', ja: 'ペアリング完了' },
  wizard_android_ready: { en: 'Android device is ready', zh: 'Android 设备已就绪', ja: 'Android デバイスの準備が整いました' },
  wizard_android_ready_hint: { en: 'The device list has been refreshed. You can start streaming now.', zh: '设备列表已自动刷新，现在可以直接开始串流。', ja: 'デバイスリストを更新しました。今すぐ配信を開始できます。' },
  wizard_android_stream_now: { en: 'Start Streaming Now', zh: '立即开始串流', ja: '今すぐ配信を開始' },

  // Settings Pages
  settings_general_subtitle: { en: 'Manage interface language, appearance theme, and local cache', zh: '管理界面语言、主题外观与本地缓存数据', ja: '表示言語、外観テーマ、ローカルキャッシュを管理します' },
  settings_language: { en: 'Language', zh: '界面语言', ja: '表示言語' },
  settings_language_desc: { en: 'Shared across Console and streaming sessions', zh: '控制台与串流页共享此语言设置', ja: 'コンソールと配信画面で共通の言語設定を使用します' },
  settings_theme: { en: 'Appearance Theme', zh: '界面主题', ja: '外観テーマ' },
  settings_theme_desc: { en: 'Switch between dark, light, or system appearance', zh: '切换暗色、浅色或跟随系统外观', ja: 'ダーク、ライト、またはシステム設定に追従します' },
  settings_theme_dark: { en: 'Dark', zh: '暗色', ja: 'ダーク' },
  settings_theme_light: { en: 'Light', zh: '浅色', ja: 'ライト' },
  settings_theme_system: { en: 'System', zh: '跟随系统', ja: 'システムに合わせる' },
  settings_danger_zone: { en: 'Data & Maintenance', zh: '数据与维护', ja: 'データとメンテナンス' },
  settings_clear_desc: { en: 'Reset all locally saved global settings, per-device configs, ignored devices, and theme preferences', zh: '重置所有保存在浏览器的全局参数、设备独立配置、忽略列表与主题偏好', ja: 'ブラウザに保存されたグローバル設定、デバイス個別設定、非表示リスト、テーマ設定をすべて初期化します' },
  settings_clear_btn: { en: 'Clear Local Data', zh: '清空本地数据', ja: 'ローカルデータを消去' },
  settings_stream_subtitle: { en: 'Default streaming options for new devices and non-overridden fields', zh: '作为所有新设备和未单独配置设备的通用默认参数', ja: '新規デバイスや個別未設定の項目に適用される既定の配信パラメータ' },
  account_subtitle: { en: 'Manage administrator password, sign-in methods, and WebAuthn Passkeys', zh: '管理管理员密码、登录方式与 WebAuthn Passkey', ja: '管理者パスワード、ログイン方式、WebAuthn パスキーを管理します' },
  account_unavailable: { en: 'Account security settings are unavailable in Demo mode or PIN login. Sign in with your administrator account.', zh: '当前为 Demo 模式或 PIN 快捷登录，无法修改管理员账户安全设置。请使用管理员账号重新登录。', ja: 'デモモードまたは PIN ログイン中はアカウント設定を変更できません。管理者アカウントで再ログインしてください。' },
  account_admin_label: { en: 'Administrator Account', zh: '管理员账号', ja: '管理者アカウント' },
  account_password_login: { en: 'Allow Password Sign-in', zh: '允许密码登录', ja: 'パスワードログインを許可' },
  account_password_login_on_desc: { en: 'When disabled, only Passkey sign-in is allowed (requires a Passkey registered on this HTTPS domain)', zh: '关闭后将仅允许通过 Passkey 登录（需先在当前 HTTPS 域名绑定至少一个 Passkey）', ja: '無効にするとパスキーでのみログイン可能になります（この HTTPS ドメインにパスキー登録が必要）' },
  account_password_login_off_desc: { en: 'Password sign-in is disabled; Passkey only', zh: '当前已禁用密码登录，仅支持 Passkey 登录', ja: 'パスワードログインは無効です（パスキー専用）' },
  account_passkeys_title: { en: 'Passkeys (Passwordless Authenticators)', zh: 'Passkey（无密码验证器）', ja: 'パスキー（パスワードレス認証器）' },
  account_passkeys_desc: { en: 'Sign in using Touch ID, Windows Hello, mobile biometrics, or security keys', zh: '使用 Touch ID、Windows Hello、手机生物识别或硬件安全密钥登录', ja: 'Touch ID、Windows Hello、生体認証、またはセキュリティキーでログインします' },
  account_add_passkey: { en: 'Add Passkey', zh: '添加 Passkey', ja: 'パスキーを追加' },
  account_no_passkeys: { en: 'No Passkeys registered yet.', zh: '尚未绑定任何 Passkey。', ja: '登録済みのパスキーはまだありません。' },
  account_change_password: { en: 'Change Password', zh: '修改密码', ja: 'パスワードを変更' },
  account_current_password: { en: 'Current Password', zh: '当前密码', ja: '現在のパスワード' },
  account_new_password: { en: 'New Password (8–72 bytes)', zh: '新密码（8–72 字节）', ja: '新しいパスワード（8〜72 バイト）' },
  account_update_password: { en: 'Update Password', zh: '更新密码', ja: 'パスワードを更新' },

  // Plugin Store
  store_ui_subtitle: { en: 'Browse, install, and manage Scrmux extensions and MCP Agent skills', zh: '浏览、安装与管理 Scrmux 扩展插件与 MCP Agent 技能', ja: 'Scrmux 拡張プラグインや MCP Agent スキルを検索・管理します' },
  store_ui_tab_discover: { en: 'Discover', zh: '探索商店', ja: 'ストアを探す' },
  store_ui_tab_installed: { en: 'Installed', zh: '已安装', ja: 'インストール済み' },
  store_ui_tab_developer: { en: 'Developer', zh: '开发者', ja: '開発者' },
  store_ui_search_placeholder: { en: 'Search plugins by name, ID, author, or tag...', zh: '按名称、ID、作者或标签搜索插件...', ja: '名前・ID・作者・タグでプラグインを検索...' },
  store_ui_all_platforms: { en: 'All Platforms', zh: '所有平台', ja: 'すべてのプラットフォーム' },
  store_ui_all_categories: { en: 'All Categories', zh: '全部分类', ja: 'すべてのカテゴリ' },
  store_ui_details: { en: 'Details', zh: '详情', ja: '詳細' },
  store_ui_configure: { en: 'Configure', zh: '配置', ja: '設定' },
  store_ui_install: { en: 'Install', zh: '安装', ja: 'インストール' },
  store_ui_installed: { en: 'Installed', zh: '已安装', ja: 'インストール済み' },
  store_ui_uninstall: { en: 'Uninstall', zh: '卸载', ja: 'アンインストール' },
  store_ui_update_all: { en: 'Update All', zh: '全部更新', ja: 'すべて更新' },
  store_ui_perm_count: { en: '{count} permissions', zh: '{count} 项权限', ja: '権限 {count} 件' },
  store_ui_group_external: { en: 'Community & External Plugins ({count})', zh: '社区与外部插件 ({count})', ja: 'コミュニティ・外部プラグイン ({count})' },
  store_ui_group_builtin: { en: 'Built-in System Plugins ({count})', zh: '内置系统插件 ({count})', ja: '組み込みシステムプラグイン ({count})' },
  store_ui_sync_note: { en: 'Plugin settings sync in real time via browser storage. Refresh open streaming tabs after installing, uninstalling, or toggling plugins.', zh: '提示：插件配置数据通过浏览器存储实时同步至串流页；安装、卸载或启停插件后，刷新已打开的串流标签页即可生效。', ja: 'ヒント：プラグイン設定はブラウザストレージ経由で配信画面へリアルタイム同期されます。インストール・削除・有効化切替後は、開いている配信タブを再読み込みしてください。' },
  store_ui_dev_registry: { en: 'Registry URL', zh: '插件源地址（Registry URL）', ja: 'レジストリ URL' },
  store_ui_dev_sideload: { en: 'Sideload Dev Plugin (Dev URL)', zh: '侧载开发插件（Dev URL）', ja: '開発用プラグインのサイドロード（Dev URL）' },
  store_ui_dev_runtime: { en: 'Host Runtime Info', zh: '宿主运行时信息', ja: 'ホストランタイム情報' },
};

const langs = ['en', 'zh', 'ja'];
for (const lang of langs) {
  const filePath = path.join(localesDir, `${lang}.json`);
  const existing = fs.existsSync(filePath)
    ? JSON.parse(fs.readFileSync(filePath, 'utf-8'))
    : {};

  const merged = { ...existing };
  for (const [key, entry] of Object.entries(CONSOLE_ENTRIES)) {
    merged[key] = entry[lang];
  }

  fs.writeFileSync(filePath, JSON.stringify(merged, null, 2) + '\n', 'utf-8');
  console.log(`Updated ${filePath} (+${Object.keys(CONSOLE_ENTRIES).length} console keys)`);
}