// scripts/rebuild-console-i18n.mjs
import fs from 'node:fs';
import path from 'node:path';

const cliArgs = process.argv.slice(2);
const dryRun = cliArgs.includes('--dry-run');
const dictOnly = cliArgs.includes('--dict-only');
const dirIdx = cliArgs.indexOf('--dir');
const targetDir = path.resolve(dirIdx !== -1 && cliArgs[dirIdx + 1] ? cliArgs[dirIdx + 1] : './web');
const outIdx = cliArgs.indexOf('--out');
const outDir = path.resolve(
  outIdx !== -1 && cliArgs[outIdx + 1] ? cliArgs[outIdx + 1] : './public/static/locales/console'
);

/**
 * 标准化 Console 词典：[en, zh, ja]（全部无占位符）
 */
const CONSOLE_DICT = {
  // === common (30) ===
  'common.cancel': ['Cancel', '取消', 'キャンセル'],
  'common.close': ['Close', '关闭', '閉じる'],
  'common.connecting': ['Connecting...', '连接中...', '接続中...'],
  'common.create_failed': ['Creation failed', '创建失败', '作成に失敗しました'],
  'common.creating': ['Creating...', '创建中...', '作成中...'],
  'common.default': ['Default', '默认', '既定'],
  'common.delete_failed': ['Delete failed', '删除失败', '削除に失敗しました'],
  'common.deleting': ['Deleting...', '删除中...', '削除中...'],
  'common.disabled': ['Disabled', '关闭', '無効'],
  'common.display_name': ['Display name', '显示名称', '表示名'],
  'common.display_name_example': ['e.g. Living Room Desktop', '例如：客厅服务器桌面', '例: リビングのデスクトップ'],
  'common.display_name_optional': ['Display name (optional)', '显示名称（可选）', '表示名（任意）'],
  'common.done': ['Done', '完成', '完了'],
  'common.enabled': ['Enabled', '开启', '有効'],
  'common.ip_example': ['192.168.1.20', '192.168.1.20', '192.168.1.20'],
  'common.network_error': ['Network request failed', '网络请求失败', 'ネットワークリクエストに失敗しました'],
  'common.or': ['OR', '或', 'または'],
  'common.port': ['Port', '端口', 'ポート'],
  'common.port_range_error': ['Port must be between 1 and 65535', '端口必须在 1 - 65535 之间', 'ポートは 1〜65535 の範囲で入力してください'],
  'common.question_mark': ['?', '？', '？'],
  'common.refresh': ['Refresh', '刷新', '更新'],
  'common.remove': ['Remove', '移除', '削除'],
  'common.rescan': ['Rescan', '重新扫描', '再スキャン'],
  'common.reset_defaults': ['Reset to defaults', '恢复默认', 'デフォルトに戻す'],
  'common.retry': ['Retry', '重试', '再試行'],
  'common.save': ['Save', '保存', '保存'],
  'common.saved': ['Saved', '已保存', '保存しました'],
  'common.saving': ['Saving...', '保存中...', '保存中...'],
  'common.toggle_theme': ['Toggle theme', '切换主题', 'テーマを切り替え'],
  'common.updating': ['Updating...', '更新中...', '更新中...'],

  // === nav (7) ===
  'nav.devices': ['Devices', '设备', 'デバイス'],
  'nav.logout': ['Log out', '退出登录', 'ログアウト'],
  'nav.settings': ['Settings', '设置', '設定'],
  'nav.settings_account': ['Account & Security', '账户与安全', 'アカウントとセキュリティ'],
  'nav.settings_general': ['General', '常规设置', '一般設定'],
  'nav.settings_stream': ['Stream Defaults', '默认串流参数', 'デフォルト配信設定'],
  'nav.store': ['Plugin Store', '插件商店', 'プラグインストア'],

  // === auth (39) ===
  'auth.already_initialized': ['System is already initialized, redirecting to sign in', '系统已完成初始化，正在前往登录页', '初期化済みです。ログイン画面へ移動します'],
  'auth.confirm_password': ['Confirm password', '确认密码', 'パスワードの確認'],
  'auth.logging_in': ['Signing in...', '登录中...', 'ログイン中...'],
  'auth.login_btn': ['Sign in', '登录', 'ログイン'],
  'auth.login_failed': ['Sign in failed', '登录失败', 'ログインに失敗しました'],
  'auth.login_subtitle': ['Sign in with your administrator account or Passkey', '使用管理员账号或 Passkey 访问控制台', '管理者アカウントまたはパスキーでコンソールにアクセス'],
  'auth.login_success': ['Signed in', '登录成功', 'ログインしました'],
  'auth.login_title': ['Sign in to Scrmux', '登录 Scrmux', 'Scrmux にログイン'],
  'auth.passkey_login_btn': ['Sign in with Passkey', '使用 Passkey 登录', 'パスキーでログイン'],
  'auth.passkey_login_failed': ['Passkey sign in failed', 'Passkey 登录失败', 'パスキーでのログインに失敗しました'],
  'auth.passkey_login_success': ['Signed in with Passkey', 'Passkey 登录成功', 'パスキーでログインしました'],
  'auth.passkey_unsupported': ['Passkey requires an HTTPS domain and a WebAuthn-compatible browser', 'Passkey 需要通过 HTTPS 域名访问，且使用支持 WebAuthn 的浏览器', 'パスキーには HTTPS ドメインと WebAuthn 対応ブラウザが必要です'],
  'auth.passkey_username_required': ['Enter your username before signing in with Passkey', '使用 Passkey 登录前请先填写用户名', 'パスキーでログインする前にユーザー名を入力してください'],
  'auth.passkey_waiting': ['Waiting for authenticator...', '等待验证器响应...', '認証器の応答を待機中...'],
  'auth.password': ['Password', '密码', 'パスワード'],
  'auth.password_min_8': ['Password (at least 8 characters)', '密码（至少 8 位）', 'パスワード（8文字以上）'],
  'auth.password_mismatch': ['Passwords do not match', '两次输入的密码不一致', '入力されたパスワードが一致しません'],
  'auth.password_required': ['Please enter your password', '请输入密码', 'パスワードを入力してください'],
  'auth.password_too_short': ['Password must be at least 8 characters', '密码长度不能少于 8 位', 'パスワードは8文字以上で入力してください'],
  'auth.pin': ['PIN code', 'PIN 码', 'PIN コード'],
  'auth.pin_incorrect': ['Incorrect PIN', 'PIN 码错误', 'PIN コードが正しくありません'],
  'auth.pin_locked': ['Locked', '已锁定', 'ロック中'],
  'auth.pin_placeholder': ['Enter LAN unlock PIN', '输入局域网解锁 PIN', 'LAN ロック解除用 PIN を入力'],
  'auth.pin_remaining_attempts': ['Remaining attempts', '剩余尝试次数', '残り試行回数'],
  'auth.pin_required': ['Please enter your PIN', '请输入 PIN 码', 'PIN コードを入力してください'],
  'auth.pin_retry_after': ['Try again in', '重试倒计时', '再試行まで'],
  'auth.pin_subtitle': ['Trusted LAN quick access (valid for 2 hours, excludes account settings)', '受信任局域网快捷访问（有效期 2 小时，不含账户管理权限）', '信頼された LAN からの簡易アクセス（2時間有効・アカウント設定を除く）'],
  'auth.pin_title': ['Quick PIN Unlock', 'PIN 快捷解锁', 'PIN クイックロック解除'],
  'auth.pin_too_many_attempts': ['Too many attempts, global cooldown active', '尝试次数过多，服务处于全局冷却中', '試行回数が上限を超えました。しばらくしてから再試行してください'],
  'auth.pin_unavailable': ['PIN unlock is unavailable', '无法使用 PIN 解锁', 'PIN ロック解除は利用できません'],
  'auth.pin_unlocked': ['Unlocked', '解锁成功', 'ロックを解除しました'],
  'auth.setup_failed': ['Initialization failed', '初始化失败', '初期化に失敗しました'],
  'auth.setup_submit': ['Create administrator account', '创建管理员账户', '管理者アカウントを作成'],
  'auth.setup_subtitle': ['First-time setup: create the administrator account', '首次使用 Scrmux，请创建唯一管理员账号', '初回セットアップとして管理者アカウントを作成します'],
  'auth.setup_success': ['Initialized successfully, please sign in', '初始化成功，请登录', '初期化が完了しました。ログインしてください'],
  'auth.setup_title': ['Initialize Administrator', '初始化管理员账户', '管理者アカウントの初期設定'],
  'auth.use_admin_or_passkey': ['Sign in with administrator account / Passkey', '使用管理员账号 / Passkey 登录', '管理者アカウント / パスキーでログイン'],
  'auth.username': ['Username', '用户名', 'ユーザー名'],
  'auth.username_required': ['Please enter your username', '请输入用户名', 'ユーザー名を入力してください'],

  // === devices (44) ===
  'devices.adb_unauthorized': ['ADB Unauthorized', 'ADB 未授权', 'ADB 未承認'],
  'devices.add_android_desc': ['Wireless pairing with automatic connection flow', '无线配对并自动衔接连接', 'ワイヤレスペアリングから接続まで連続実行'],
  'devices.add_android_title': ['Android Device', 'Android 设备', 'Android デバイス'],
  'devices.add_btn': ['Add Device', '添加设备', 'デバイスを追加'],
  'devices.add_gamestream_desc': ['Discover and pair streaming hosts', '发现并配对串流主机', '配信ホストを検出してペアリング'],
  'devices.add_gamestream_title': ['GameStream / Sunshine', 'GameStream / Sunshine', 'GameStream / Sunshine'],
  'devices.add_vnc_desc': ['Manually add a remote VNC desktop', '手动添加远程 VNC 桌面', 'リモート VNC デスクトップを手動追加'],
  'devices.add_vnc_title': ['VNC Device', 'VNC 设备', 'VNC デバイス'],
  'devices.config_driver_readonly': ['Driver Parameters (Read-only)', '驱动参数（只读）', 'ドライバーパラメータ（読み取り専用）'],
  'devices.config_driver_title': ['Driver Parameters', '驱动参数', 'ドライバーパラメータ'],
  'devices.config_empty': ['No configurable parameters', '当前没有可配置的参数', '設定可能なパラメータはありません'],
  'devices.config_follow_global': ['Follow Global', '跟随全局', 'グローバルに従う'],
  'devices.config_loading': ['Loading parameter definitions...', '正在加载参数定义...', 'パラメータ定義を読み込み中...'],
  'devices.config_overridden': ['Overridden', '已覆盖', '上書き済み'],
  'devices.config_reset': ['Restored to global defaults', '已恢复为全局默认配置', 'グローバルの既定設定に戻しました'],
  'devices.config_runtime_title': ['Runtime Parameters', '运行时参数', 'ランタイムパラメータ'],
  'devices.config_saved': ['Device configuration saved', '设备配置已保存', 'デバイス設定を保存しました'],
  'devices.config_universal_readonly': ['Universal Streaming Parameters (Read-only)', '通用串流参数（只读）', '共通配信パラメータ（読み取り専用）'],
  'devices.config_universal_title': ['Universal Parameters (blank inherits global)', '通用参数（留空继承全局）', '共通パラメータ（空欄はグローバル設定を継承）'],
  'devices.configure': ['Configure device', '配置设备', 'デバイス設定'],
  'devices.default_config': ['Default stream settings', '默认串流配置', 'デフォルト配信設定'],
  'devices.empty': ['No devices match the current filter', '当前筛选条件下没有可显示的设备', '現在のフィルターに一致するデバイスがありません'],
  'devices.filter_all': ['All', '全部', 'すべて'],
  'devices.filter_streaming': ['Streaming', '串流中', '配信中'],
  'devices.ignore': ['Ignore device', '忽略设备', 'デバイスを非表示'],
  'devices.ignored': ['Device ignored', '已忽略设备', 'デバイスを非表示にしました'],
  'devices.join_stream': ['Join Stream', '加入串流', '配信に参加'],
  'devices.list_failed': ['Failed to fetch device list', '获取设备列表失败', 'デバイスリストの取得に失敗しました'],
  'devices.more_actions': ['More actions', '更多操作', 'その他の操作'],
  'devices.refresh_btn': ['Refresh devices', '刷新设备列表', 'デバイスリストを更新'],
  'devices.remote_config': ['Show Remote Config', '显示远端配置', 'リモート設定表を表示'],
  'devices.remove': ['Remove from list', '从列表移除', 'リストから削除'],
  'devices.remove_confirm': ['Remove this device from the list?', '确定从设备列表移除此设备？', 'このデバイスをリストから削除しますか？'],
  'devices.remove_hint': ['If the device is still discoverable, it will reappear on refresh.', '如果设备仍可被发现，刷新时会再次出现。', '検出可能な場合、更新時に再表示されます。'],
  'devices.removed': ['Removed from list', '已从列表移除', 'リストから削除しました'],
  'devices.rename': ['Rename display name', '修改显示名称', '表示名を変更'],
  'devices.rename_updated': ['Display name updated', '显示名称已更新', '表示名を更新しました'],
  'devices.scanning': ['Scanning devices...', '正在扫描设备...', 'デバイスをスキャン中...'],
  'devices.show_all': ['Show all devices', '查看全部设备', 'すべてのデバイスを表示'],
  'devices.start_stream': ['Start Stream', '开始串流', '配信を開始'],
  'devices.status_streaming': ['Streaming', '串流中', '配信中'],
  'devices.subtitle': ['Manage and stream your devices', '管理和串流您的设备', 'デバイスの管理と画面配信を行います'],
  'devices.title': ['Connected Devices', '已连接设备', '接続済みデバイス'],
  'devices.unignored': ['Device unignored', '已取消忽略', '非表示を解除しました'],

  // === wizard (60) ===
  'wizard.already_paired': ['Already paired', '已配对', 'ペアリング済み'],
  'wizard.android_back_to_pair': ['← Back to pairing', '← 返回配对步骤', '← ペアリング手順に戻る'],
  'wizard.android_connect_failed': ['Failed to connect Android device', '连接 Android 设备失败', 'Android デバイスへの接続に失敗しました'],
  'wizard.android_connect_hint': ['Select a paired device with wireless debugging enabled, or enter IP and port manually.', '选择局域网中已开启无线调试的已配对设备，或手动输入 IP 与端口连接。', 'ワイヤレスデバッグが有効なペアリング済みデバイスを選択するか、IP とポートを手動入力してください。'],
  'wizard.android_connected': ['Android device connected', 'Android 设备已连接', 'Android デバイスに接続しました'],
  'wizard.android_debug_port_hint': ['Debug port (default 5555)', '调试端口（默认 5555）', 'デバッグポート（既定 5555）'],
  'wizard.android_manual_connect': ['Manual connect', '手动连接', '手動接続'],
  'wizard.android_no_connect_service': ['No connection services found. Refresh or connect manually below.', '未自动发现连接服务，请刷新或使用下方手动连接。', '接続サービスが見つかりませんでした。更新するか下で手動接続してください。'],
  'wizard.android_no_pair_service': ['No pairing services found. Open pairing screen on your phone and refresh, or use QR code / manual entry below.', '未发现配对服务。请在手机打开配对码页面后刷新，或使用下方二维码/手动输入。', 'ペアリングサービスが見つかりません。端末でペアリング画面を開いて更新するか、下の QR コード／手動入力を使ってください。'],
  'wizard.android_pair_code': ['6-digit pairing code', '6 位配对码', '6桁のペアリングコード'],
  'wizard.android_pair_code_invalid': ['Enter a 6-digit pairing code', '请输入 6 位数字配对码', '6桁の数字のペアリングコードを入力してください'],
  'wizard.android_pair_hint': ['Open "Wireless debugging → Pair device with pairing code" on your phone, select a discovered service and enter the 6-digit code, or scan the QR code.', '在手机「无线调试 → 使用配对码配对」打开配对页，选择发现的服务输入 6 位码，或使用二维码。', '端末で「ワイヤレスデバッグ → ペアリングコードによるデバイスのペアリング」を開き、検出されたサービスに6桁のコードを入力するか QR コードでペアリングしてください。'],
  'wizard.android_pair_port': ['Pairing port', '配对端口', 'ペアリングポート'],
  'wizard.android_pair_success': ['Paired successfully, continue connecting wireless debugging', '配对成功，请继续连接无线调试', 'ペアリングに成功しました。続けてワイヤレスデバッグへ接続してください'],
  'wizard.android_paired_status': ['Pairing completed. Select a wireless debugging port below or enter it manually.', '配对已完成，请选择下方无线调试端口一键连接，或手动填入 IP 与端口。', 'ペアリング完了。下のワイヤレスデバッグポートを選択するか、手動で入力してください。'],
  'wizard.android_qr_failed': ['Failed to generate pairing QR code', '生成配对二维码失败', 'ペアリング用 QR コードの生成に失敗しました'],
  'wizard.android_qr_found': ['Device found, completing pairing...', '已发现设备，正在完成配对...', 'デバイスを検出しました。ペアリングを完了しています...'],
  'wizard.android_qr_generating': ['Generating pairing QR code...', '正在生成配对二维码...', 'ペアリング用 QR コードを生成中...'],
  'wizard.android_qr_pair_failed': ['QR pairing failed', '二维码配对失败', 'QR ペアリングに失敗しました'],
  'wizard.android_qr_scan_hint': ['Scan with "Wireless debugging → Pair device with QR code" on your phone', '请用手机「无线调试 → 使用二维码配对」扫描', '端末の「ワイヤレスデバッグ → QR コードによるペアリング」でスキャンしてください'],
  'wizard.android_ready_hint': ['Device list refreshed automatically. You can start streaming now.', '设备列表已自动刷新，现在可以直接开始串流。', 'デバイスリストを更新しました。今すぐ配信を開始できます。'],
  'wizard.android_ready_title': ['Android device is ready', 'Android 设备已就绪', 'Android デバイスの準備が整いました'],
  'wizard.android_scan_failed': ['Failed to scan Android devices', '扫描 Android 设备失败', 'Android デバイスのスキャンに失敗しました'],
  'wizard.android_scanning_connect': ['Scanning wireless debugging ports...', '正在扫描无线调试连接端口...', 'ワイヤレスデバッグの接続ポートをスキャン中...'],
  'wizard.android_scanning_pair': ['Scanning LAN pairing services...', '正在扫描局域网配对服务...', 'LAN 内のペアリングサービスをスキャン中...'],
  'wizard.android_skip_to_connect': ['Already paired? Skip to connect →', '设备已配对？跳过此步直接连接 →', 'ペアリング済みですか？接続へスキップ →'],
  'wizard.android_stream_now': ['Start Streaming Now', '立即开始串流', '今すぐ配信を開始'],
  'wizard.android_title': ['Add Android Device', '添加 Android 设备', 'Android デバイスを追加'],
  'wizard.connect_btn': ['Connect', '连接', '接続'],
  'wizard.connection_failed': ['Connection failed', '连接失败', '接続に失敗しました'],
  'wizard.device_ip': ['Device IP', '设备 IP', 'デバイス IP'],
  'wizard.device_ip_example': ['Device IP, e.g. 192.168.1.10', '设备 IP，如 192.168.1.10', 'デバイス IP（例: 192.168.1.10）'],
  'wizard.gamestream_credentials_present': ['Credentials present', '已有凭据', '認証情報あり'],
  'wizard.gamestream_credentials_saved': ['Local pairing credentials saved', '本地配对凭据已保存', 'ローカルペアリング認証情報を保存しました'],
  'wizard.gamestream_hint': ['Select a discovered Sunshine / Wolf / GameStream host or enter an IP manually, then enter the PIN on the host.', '选择发现的 Sunshine / Wolf / GameStream 主机或手动输入 IP，点击配对后在主机端输入下方 PIN。', '検出された Sunshine / Wolf / GameStream ホストを選択するか IP を手動入力し、ホスト側で下の PIN を入力してください。'],
  'wizard.gamestream_host_required': ['Please select or enter a host IP', '请先选择或填写主机 IP', 'ホスト IP を選択または入力してください'],
  'wizard.gamestream_no_host': ['No hosts found. Enter an IP address manually below.', '未发现主机，可在下方手动输入 IP 地址。', 'ホストが見つかりません。下で IP アドレスを手動入力してください。'],
  'wizard.gamestream_pair_failed': ['GameStream pairing failed', 'GameStream 配对失败', 'GameStream のペアリングに失敗しました'],
  'wizard.gamestream_pair_success': ['GameStream host paired successfully', 'GameStream 主机配对成功', 'GameStream ホストのペアリングに成功しました'],
  'wizard.gamestream_pin_invalid': ['PIN must be 4 digits', 'PIN 必须为 4 位数字', 'PIN は4桁の数字で入力してください'],
  'wizard.gamestream_pin_label': ['Pairing PIN (enter in Sunshine / Wolf UI)', '配对 PIN 码（在 Sunshine / Wolf 界面输入）', 'ペアリング PIN（Sunshine / Wolf 画面で入力）'],
  'wizard.gamestream_pin_new': ['Generate new', '换一个', '再生成'],
  'wizard.gamestream_scan_failed': ['Failed to scan GameStream hosts', '扫描 GameStream 主机失败', 'GameStream ホストのスキャンに失敗しました'],
  'wizard.gamestream_scanning': ['Scanning LAN hosts...', '正在扫描局域网主机...', 'LAN 内のホストをスキャン中...'],
  'wizard.gamestream_title': ['Pair GameStream Host', '配对 GameStream 主机', 'GameStream ホストをペアリング'],
  'wizard.gamestream_waiting_pin': ['Waiting for host PIN confirmation...', '等待主机确认 PIN...', 'ホストでの PIN 確認を待機中...'],
  'wizard.host_ip': ['Host IP', '主机 IP', 'ホスト IP'],
  'wizard.invalid_ip_port': ['Enter a valid IP address and port', '请填写有效的 IP 与端口', '有効な IP アドレスとポートを入力してください'],
  'wizard.pair_btn': ['Pair', '配对', 'ペアリング'],
  'wizard.pair_failed': ['Pairing failed', '配对失败', 'ペアリングに失敗しました'],
  'wizard.pair_start': ['Start pairing', '开始配对', 'ペアリングを開始'],
  'wizard.pairing': ['Pairing...', '配对中...', 'ペアリング中...'],
  'wizard.scan_failed': ['Scan failed', '扫描失败', 'スキャンに失敗しました'],
  'wizard.vnc_create_btn': ['Create device', '创建设备', 'デバイスを作成'],
  'wizard.vnc_create_failed': ['Failed to create VNC device', '创建 VNC 设备失败', 'VNC デバイスの作成に失敗しました'],
  'wizard.vnc_created': ['VNC device created', 'VNC 设备已创建', 'VNC デバイスを作成しました'],
  'wizard.vnc_ip_required': ['Please enter a VNC host IP address', '请输入 VNC 主机 IP 地址', 'VNC ホストの IP アドレスを入力してください'],
  'wizard.vnc_password_optional': ['VNC password (optional)', 'VNC 密码（可选）', 'VNC パスワード（任意）'],
  'wizard.vnc_password_placeholder': ['Leave empty if no password', '无密码可留空', 'パスワードなしの場合は空欄'],
  'wizard.vnc_title': ['Create VNC Device', '创建 VNC 设备', 'VNC デバイスを作成'],

  // === settings (18) ===
  'settings.clear_storage': ['Clear Local Storage', '清空本地存储', 'ローカルストレージを消去'],
  'settings.clear_storage_btn': ['Clear Local Data', '清空本地数据', 'ローカルデータを消去'],
  'settings.clear_storage_confirm': ['Clear all locally saved global and device settings? The page will reload afterward.', '确定要清空所有本地保存的全局与设备配置吗？清空后页面将重新加载。', 'ローカルに保存されたすべてのグローバル設定とデバイス設定を消去しますか？消去後にページが再読み込みされます。'],
  'settings.clear_storage_desc': ['Reset all saved global parameters, per-device overrides, ignored devices, and theme preferences', '重置所有保存在浏览器的全局参数、设备独立配置、忽略列表与主题偏好', 'ブラウザに保存されたグローバル設定、デバイス個別設定、非表示リスト、テーマ設定をすべて初期化します'],
  'settings.clear_storage_failed': ['Failed to clear local storage', '清空本地存储失败', 'ローカルストレージの消去に失敗しました'],
  'settings.general_subtitle': ['Manage interface language, appearance theme, and local cache', '管理界面语言、主题外观与本地缓存数据', '表示言語、外観テーマ、ローカルキャッシュを管理します'],
  'settings.language': ['Language', '界面语言', '表示言語'],
  'settings.language_desc': ['Shared across Console and streaming sessions', '控制台与串流页共享此语言设置', 'コンソールと配信画面で共通の言語設定を使用します'],
  'settings.maintenance_title': ['Data & Maintenance', '数据与维护', 'データとメンテナンス'],
  'settings.stream_restored': ['Default streaming parameters restored', '已恢复默认串流参数', '既定の配信パラメータに戻しました'],
  'settings.stream_saved': ['Default streaming parameters saved', '默认串流参数已保存', '既定の配信パラメータを保存しました'],
  'settings.stream_subtitle': ['Universal defaults for all new and unconfigured devices', '作为所有新设备和未单独配置设备的通用默认参数', '新規デバイスや個別未設定の項目に適用される既定の配信パラメータ'],
  'settings.stream_title': ['Default Streaming Parameters', '默认串流参数', 'デフォルト配信設定'],
  'settings.theme': ['Appearance Theme', '界面主题', '外観テーマ'],
  'settings.theme_dark': ['Dark', '暗色', 'ダーク'],
  'settings.theme_desc': ['Switch between dark, light, or system appearance', '切换暗色、浅色或跟随系统外观', 'ダーク、ライト、またはシステム設定に追従します'],
  'settings.theme_light': ['Light', '浅色', 'ライト'],
  'settings.theme_system': ['System', '跟随系统', 'システムに合わせる'],

  // === account (29) ===
  'account.admin_label': ['Administrator Account', '管理员账号', '管理者アカウント'],
  'account.passkey_delete_btn': ['Confirm Delete', '确认删除', '削除する'],
  'account.passkey_delete_confirm': ['Delete this Passkey? You will no longer be able to sign in with it.', '确定删除此 Passkey？删除后将无法再使用该验证器登录。', 'このパスキーを削除しますか？削除するとこの認証器ではログインできなくなります。'],
  'account.passkey_delete_title': ['Delete Passkey', '删除 Passkey', 'パスキーを削除'],
  'account.passkey_deleted': ['Passkey deleted', 'Passkey 已删除', 'パスキーを削除しました'],
  'account.passkey_empty': ['No Passkeys registered yet.', '尚未绑定任何 Passkey。', '登録済みのパスキーはまだありません。'],
  'account.passkey_name_label': ['Device / key name', '设备 / 密钥名称', 'デバイス／キー名'],
  'account.passkey_name_placeholder': ['e.g. MacBook Touch ID / Phone fingerprint', '例如：MacBook Touch ID / 手机指纹', '例: MacBook Touch ID／スマホ生体認証'],
  'account.passkey_name_required': ['Enter a Passkey name (up to 100 bytes)', '请输入 Passkey 名称（不超过 100 字节）', 'パスキー名を入力してください（100バイト以内）'],
  'account.passkey_register_btn': ['Start Binding', '开始绑定', '登録を開始'],
  'account.passkey_register_failed': ['Passkey binding failed', 'Passkey 绑定失败', 'パスキーの登録に失敗しました'],
  'account.passkey_register_first': ['Register a Passkey on this HTTPS domain first', '请先通过 HTTPS 域名为当前域名注册至少一个 Passkey', '先にこの HTTPS ドメインでパスキーを登録してください'],
  'account.passkey_register_hint': ['Your browser will prompt the system authenticator after submission.', '提交后浏览器将唤起系统验证器完成绑定。', '送信後、ブラウザがシステムの認証器を呼び出します。'],
  'account.passkey_registered': ['Passkey registered', 'Passkey 绑定成功', 'パスキーを登録しました'],
  'account.passkey_section_desc': ['Sign in using Touch ID, Windows Hello, mobile biometrics, or security keys', '使用 Touch ID、Windows Hello、手机生物识别或硬件安全密钥登录', 'Touch ID、Windows Hello、生体認証、セキュリティキーでログインします'],
  'account.passkey_section_title': ['Passkeys (Passwordless Authenticators)', 'Passkey（无密码验证器）', 'パスキー（パスワードレス認証器）'],
  'account.password_change_title': ['Change Password', '修改密码', 'パスワードを変更'],
  'account.password_current_label': ['Current password', '当前密码', '現在のパスワード'],
  'account.password_current_required': ['Please enter your current password', '请输入当前密码', '現在のパスワードを入力してください'],
  'account.password_login_disabled': ['Password sign-in disabled (Passkey only)', '已禁用密码登录（仅限 Passkey 登录）', 'パスワードログインを無効にしました（パスキー専用）'],
  'account.password_login_enabled': ['Password sign-in enabled', '已启用密码登录', 'パスワードログインを有効にしました'],
  'account.password_login_toggle': ['Allow Password Sign-in', '允许密码登录', 'パスワードログインを許可'],
  'account.password_new_confirm': ['Confirm new password', '确认新密码', '新しいパスワードの確認'],
  'account.password_new_label': ['New password (8–72 bytes)', '新密码（8–72 字节）', '新しいパスワード（8〜72バイト）'],
  'account.password_new_length_error': ['New password must be 8–72 bytes', '新密码长度需在 8 到 72 字节之间', '新しいパスワードは 8〜72 バイトで入力してください'],
  'account.password_update_btn': ['Update Password', '更新密码', 'パスワードを更新'],
  'account.password_updated': ['Administrator password updated', '管理员密码已更新', '管理者パスワードを更新しました'],
  'account.subtitle': ['Manage administrator password, sign-in methods, and WebAuthn Passkeys', '管理管理员密码、登录方式与 WebAuthn Passkey', '管理者パスワード、ログイン方式、WebAuthn パスキーを管理します'],
  'account.title': ['Account & Security', '账户与安全', 'アカウントとセキュリティ'],

  // === store (54) ===
  'store.browse_btn': ['Browse Plugin Store', '浏览插件商店', 'プラグインストアを見る'],
  'store.builtin_desc': ['Built-in system plugin', '内置系统插件', '組み込みシステムプラグイン'],
  'store.configure_btn': ['Configure', '配置', '設定'],
  'store.configure_params_btn': ['Configure parameters', '配置参数', 'パラメータ設定'],
  'store.detail_title': ['Plugin Details', '插件详情', 'プラグイン詳細'],
  'store.details_btn': ['Details', '详情', '詳細'],
  'store.dev_current_registry': ['Current registry', '当前插件源', '現在のレジストリ'],
  'store.dev_entry_hint': ['Enter local or remote ESM entry URL', '输入本地或远程 ESM 入口地址', 'ローカルまたはリモートの ESM エントリ URL を入力'],
  'store.dev_entry_url': ['Plugin entry JS URL', '插件入口 JS URL', 'プラグインエントリ JS URL'],
  'store.dev_install_btn': ['Install Dev Plugin', '安装开发插件', '開発プラグインをインストール'],
  'store.dev_install_failed': ['Failed to install development plugin', '安装开发插件失败', '開発プラグインのインストールに失敗しました'],
  'store.dev_installing': ['Probing & installing...', '探测并安装中...', '検出・インストール中...'],
  'store.dev_plugin_id': ['Plugin ID (optional, auto-detected)', '插件 ID（可选，默认自动探测）', 'プラグイン ID（任意・自動検出）'],
  'store.dev_registry_desc': ['Custom remote plugin index JSON URL. Leave empty to use the official registry.', '自定义远端插件索引 JSON 地址，留空将回退到官方源。', 'カスタムのリモートプラグイン索引 JSON URL。空欄の場合は公式ソースを使用します。'],
  'store.dev_registry_save': ['Save & Refresh', '保存并刷新', '保存して更新'],
  'store.dev_registry_title': ['Registry URL', '插件源地址（Registry URL）', 'レジストリ URL'],
  'store.dev_runtime_title': ['Host Runtime Info', '宿主运行时信息', 'ホストランタイム情報'],
  'store.dev_sdk_version': ['Host SDK version', '宿主 SDK 版本', 'ホスト SDK バージョン'],
  'store.dev_sideload_desc': ['Install from a local or remote ESM URL in dev mode (skips remote store updates).', '输入本地或远程 ESM 入口地址以开发模式安装（自动跳过远端商店覆盖更新）。', 'ローカルまたはリモートの ESM URL から開発モードでインストールします（ストア自動更新をスキップ）。'],
  'store.dev_sideload_title': ['Sideload Dev Plugin (Dev URL)', '侧载开发插件（Dev URL）', '開発プラグインのサイドロード（Dev URL）'],
  'store.disable_tooltip': ['Disable plugin', '禁用插件', 'プラグインを無効化'],
  'store.empty_external': ['No external plugins installed yet', '尚未安装任何外部插件', '外部プラグインはまだインストールされていません'],
  'store.empty_search': ['No matching plugins found', '没有匹配的插件', '一致するプラグインが見つかりませんでした'],
  'store.enable_tooltip': ['Enable plugin', '启用插件', 'プラグインを有効化'],
  'store.filter_all_categories': ['All Categories', '全部分类', 'すべてのカテゴリ'],
  'store.filter_all_platforms': ['All Platforms', '所有平台', 'すべてのプラットフォーム'],
  'store.group_builtin': ['Built-in System Plugins', '内置系统插件', '組み込みシステムプラグイン'],
  'store.group_external': ['Community & External Plugins', '社区与外部插件', 'コミュニティ・外部プラグイン'],
  'store.homepage': ['Homepage', '项目主页', 'ホームページ'],
  'store.install_btn': ['Install', '安装', 'インストール'],
  'store.installed_badge': ['Installed', '已安装', 'インストール済み'],
  'store.load_failed': ['Failed to load plugin catalog', '加载插件目录失败', 'プラグインカタログの読み込みに失敗しました'],
  'store.loading_catalog': ['Loading plugin catalog...', '正在加载插件目录...', 'プラグインカタログを読み込み中...'],
  'store.no_description': ['No description', '暂无简介', '説明なし'],
  'store.no_permissions': ['This plugin does not declare any sensitive permissions.', '此插件未声明任何敏感权限。', 'このプラグインは機密権限を要求しません。'],
  'store.no_settings': ['This plugin has no configurable settings.', '该插件没有可配置项。', 'このプラグインに設定項目はありません。'],
  'store.repository': ['Repository', '源码仓库', 'リポジトリ'],
  'store.risk_high': ['High risk', '高权限', '高リスク'],
  'store.risk_low': ['Basic', '基础权限', '基本権限'],
  'store.risk_medium': ['Standard', '常规权限', '通常権限'],
  'store.search_placeholder': ['Search plugins by name, ID, author, or tag...', '按名称、ID、作者或标签搜索插件...', '名前・ID・作者・タグでプラグインを検索...'],
  'store.subtitle': ['Browse, install, and manage Scrmux extensions and MCP Agent skills', '浏览、安装与管理 Scrmux 扩展插件与 MCP Agent 技能', 'Scrmux 拡張プラグインや MCP Agent スキルを検索・管理します'],
  'store.sync_note': ['Plugin settings sync in real time via browser storage. Refresh open streaming tabs after installing, uninstalling, or toggling plugins.', '提示：插件配置数据通过浏览器存储实时同步至串流页；安装、卸载或启停插件后，刷新已打开的串流标签页即可生效。', 'ヒント：プラグイン設定はブラウザストレージ経由で配信画面へリアルタイム同期されます。インストール・削除・有効化切替後は、開いている配信タブを再読み込みしてください。'],
  'store.tab_developer': ['Developer', '开发者', '開発者'],
  'store.tab_discover': ['Discover', '探索商店', 'ストアを探す'],
  'store.tab_installed': ['Installed', '已安装', 'インストール済み'],
  'store.title': ['Plugin Store', '插件商店', 'プラグインストア'],
  'store.uninstall_btn': ['Uninstall', '卸载', 'アンインストール'],
  'store.uninstall_clear_data': ['Also clear saved plugin settings and data', '同时清空该插件在本地保存的配置与数据', '保存された設定とデータも一緒に削除する'],
  'store.uninstall_confirm': ['Uninstall this plugin?', '确定卸载此插件？', 'このプラグインをアンインストールしますか？'],
  'store.uninstall_confirm_btn': ['Confirm Uninstall', '确认卸载', 'アンインストールする'],
  'store.uninstall_title': ['Uninstall Plugin', '卸载插件', 'プラグインのアンインストール'],
  'store.update_all': ['Update All', '全部更新', 'すべて更新'],
  'store.update_to': ['Update to', '更新至', '更新先'],
  'store.updates_available': ['New versions available for installed plugins', '已安装插件有新版本可用', 'インストール済みプラグインに新しいバージョンがあります'],

  // === 动态保留：store-client.js getPermissionDisplayInfo (15) ===
  store_perm_custom_desc: ['Custom permission declared by the plugin.', '插件声明的自定义权限。', 'プラグインが宣言したカスタム権限。'],
  store_perm_input_label: ['Input Control', '输入控制', '入力制御'],
  store_perm_input_desc: ['Send keyboard, mouse, touch, or pen input to the remote device.', '向远端设备发送键盘、鼠标、触控或手写笔输入。', 'リモートデバイスへキーボード・マウス・タッチ・ペン入力を送信します。'],
  store_perm_clipboard_label: ['Clipboard', '剪贴板读写', 'クリップボード'],
  store_perm_clipboard_desc: ['Read from or write to the local and remote clipboard.', '读取或写入本地与远端剪贴板内容。', 'ローカルおよびリモートのクリップボードを読み書きします。'],
  store_perm_screen_label: ['Screen Access', '画面帧读取', '画面アクセス'],
  store_perm_screen_desc: ['Capture video frames or pixel data from the active stream.', '从当前串流中捕获画面帧或像素数据。', '現在の配信ストリームからフレームやピクセルデータを取得します。'],
  store_perm_ui_label: ['UI Extension', '界面扩展', 'UI 拡張'],
  store_perm_ui_desc: ['Add toolbar buttons, panels, overlays, or custom styles.', '注册工具栏按钮、面板、悬浮层或自定义样式。', 'ツールバーボタン、パネル、オーバーレイ、カスタムスタイルを追加します。'],
  store_perm_network_label: ['Network', '网络访问', 'ネットワーク'],
  store_perm_network_desc: ['Make outbound HTTP/WebSocket requests to external endpoints.', '向外部地址发起 HTTP/WebSocket 网络请求。', '外部エンドポイントへ HTTP/WebSocket リクエストを送信します。'],
  store_perm_storage_label: ['Local Storage', '本地存储', 'ローカルストレージ'],
  store_perm_storage_desc: ['Persist isolated plugin settings and data in the browser.', '在浏览器中持久化插件独立隔离的配置与数据。', 'ブラウザ内にプラグイン専用の設定とデータを保存します。'],
  store_perm_system_label: ['System / Device', '系统与设备', 'システム／デバイス'],
  store_perm_system_desc: ['Access device actions, files, shell/API endpoints, or session controls.', '调用设备操作、文件、终端接口或会话控制能力。', 'デバイス操作、ファイル、端末 API、セッション制御機能を利用します。'],

  // === 动态保留：SchemaForm.svelte nexus.ConfigDescription (5) ===
  protocol_transport: ['Transport Protocol', '传输协议', 'トランスポートプロトコル'],
  video_codec: ['Video Codec', '视频编码', '映像コーデック'],
  audio_codec: ['Audio Codec', '音频编码', '音声コーデック'],
  av_sync: ['A/V Sync', '音画同步', '音声・映像の同期'],
  dont_trust_remote_timestamp: ['Ignore Remote Timestamp', '忽略远端时间戳', 'リモートタイムスタンプを無視'],
};

/**
 * 旧 key -> 标准化新 key（完整映射 291 个静态 key）
 */
const RENAME_MAP = {
  // common
  cancel: 'common.cancel',
  close: 'common.close',
  connecting: 'common.connecting',
  creating: 'common.creating',
  creation_failed: 'common.create_failed',
  default: 'common.default',
  delete_failed: 'common.delete_failed',
  deleting: 'common.deleting',
  disabled: 'common.disabled',
  display_name: 'common.display_name',
  display_name_optional: 'common.display_name_optional',
  done: 'common.done',
  enabled: 'common.enabled',
  example_display_name: 'common.display_name_example',
  example_ip: 'common.ip_example',
  network_request_failed: 'common.network_error',
  or: 'common.or',
  port: 'common.port',
  port_must_be_between_1_and_65535: 'common.port_range_error',
  question_mark: 'common.question_mark',
  refresh: 'common.refresh',
  remove: 'common.remove',
  rescan: 'common.rescan',
  reset_to_default: 'common.reset_defaults',
  restore_default: 'common.reset_defaults',
  restore_defaults: 'common.reset_defaults',
  retry: 'common.retry',
  save: 'common.save',
  save_changes: 'common.save',
  save_config: 'common.save',
  saved: 'common.saved',
  saving: 'common.saving',
  toggle_theme: 'common.toggle_theme',
  updating: 'common.updating',

  // nav
  nav_devices: 'nav.devices',
  nav_logout: 'nav.logout',
  nav_settings: 'nav.settings',
  nav_settings_account: 'nav.settings_account',
  nav_settings_general: 'nav.settings_general',
  nav_settings_stream: 'nav.settings_stream',
  nav_store: 'nav.store',

  // auth
  already_initialized: 'auth.already_initialized',
  cannot_unlock_with_pin: 'auth.pin_unavailable',
  confirm_password: 'auth.confirm_password',
  create_admin_account: 'auth.setup_submit',
  enter_lan_unlock_pin: 'auth.pin_placeholder',
  fill_username_before_passkey: 'auth.passkey_username_required',
  first_time_setup: 'auth.setup_subtitle',
  locked: 'auth.pin_locked',
  logging_in: 'auth.logging_in',
  login: 'auth.login_btn',
  login_failed: 'auth.login_failed',
  login_scrmux: 'auth.login_title',
  login_success: 'auth.login_success',
  login_with_admin_or_passkey: 'auth.login_subtitle',
  login_with_passkey: 'auth.passkey_login_btn',
  passkey_login_failed: 'auth.passkey_login_failed',
  passkey_login_success: 'auth.passkey_login_success',
  passkey_not_supported: 'auth.passkey_unsupported',
  password: 'auth.password',
  password_min_8: 'auth.password_min_8',
  password_too_short: 'auth.password_too_short',
  passwords_do_not_match: 'auth.password_mismatch',
  pin: 'auth.pin',
  pin_incorrect: 'auth.pin_incorrect',
  pin_quick_unlock: 'auth.pin_title',
  please_enter_password: 'auth.password_required',
  please_enter_pin: 'auth.pin_required',
  please_enter_username: 'auth.username_required',
  remaining_attempts: 'auth.pin_remaining_attempts',
  setup_admin_account: 'auth.setup_title',
  setup_failed: 'auth.setup_failed',
  setup_success: 'auth.setup_success',
  too_many_attempts: 'auth.pin_too_many_attempts',
  trusted_lan_access: 'auth.pin_subtitle',
  try_again_after: 'auth.pin_retry_after',
  unlock_success: 'auth.pin_unlocked',
  use_admin_or_passkey: 'auth.use_admin_or_passkey',
  username: 'auth.username',
  waiting_for_authenticator: 'auth.passkey_waiting',

  // devices
  adb_unauthorized: 'devices.adb_unauthorized',
  add_device: 'devices.add_btn',
  android_device: 'devices.add_android_title',
  common_params_inherit: 'devices.config_universal_title',
  common_stream_params_readonly: 'devices.config_universal_readonly',
  configure_device: 'devices.configure',
  confirm_remove_from_device_list: 'devices.remove_confirm',
  connected_devices: 'devices.title',
  default_stream_config: 'devices.default_config',
  dev_filter_all: 'devices.filter_all',
  dev_filter_streaming: 'devices.filter_streaming',
  device_config_reset: 'devices.config_reset',
  device_config_saved: 'devices.config_saved',
  device_ignored: 'devices.ignored',
  discover_and_pair_streaming_hosts: 'devices.add_gamestream_desc',
  display_name_updated: 'devices.rename_updated',
  driver_params: 'devices.config_driver_title',
  driver_params_readonly: 'devices.config_driver_readonly',
  failed_to_get_device_list: 'devices.list_failed',
  follow_global: 'devices.config_follow_global',
  gamestream_sunshine: 'devices.add_gamestream_title',
  if_device_still_discoverable: 'devices.remove_hint',
  ignore_device: 'devices.ignore',
  join_stream: 'devices.join_stream',
  loading_parameter_definitions: 'devices.config_loading',
  manage_and_stream_your_devices: 'devices.subtitle',
  manually_add_remote_vnc_desktop: 'devices.add_vnc_desc',
  modify_display_name: 'devices.rename',
  more_actions: 'devices.more_actions',
  no_configurable_params: 'devices.config_empty',
  no_devices_to_display: 'devices.empty',
  overridden: 'devices.config_overridden',
  refresh_devices: 'devices.refresh_btn',
  remote_config: 'devices.remote_config',
  remove_from_list: 'devices.remove',
  removed_from_list: 'devices.removed',
  rename_display_name: 'devices.rename',
  runtime_params: 'devices.config_runtime_title',
  scanning_devices: 'devices.scanning',
  start_stream: 'devices.start_stream',
  streaming: 'devices.status_streaming',
  unignored: 'devices.unignored',
  view_all_devices: 'devices.show_all',
  vnc_device: 'devices.add_vnc_title',
  wireless_pairing_and_auto_connect: 'devices.add_android_desc',

  // wizard
  '6_digit_pair_code': 'wizard.android_pair_code',
  add_android_device: 'wizard.android_title',
  already_paired: 'wizard.already_paired',
  android_device_connected: 'wizard.android_connected',
  android_device_ready: 'wizard.android_ready_title',
  android_pair_failed: 'wizard.pair_failed',
  back_to_pairing_step: 'wizard.android_back_to_pair',
  connect: 'wizard.connect_btn',
  connect_android_failed: 'wizard.android_connect_failed',
  connection_failed: 'wizard.connection_failed',
  create_device: 'wizard.vnc_create_btn',
  create_vnc_device: 'wizard.vnc_title',
  create_vnc_device_failed: 'wizard.vnc_create_failed',
  debug_port_default: 'wizard.android_debug_port_hint',
  device_ip: 'wizard.device_ip',
  device_ip_example: 'wizard.device_ip_example',
  device_list_auto_refreshed: 'wizard.android_ready_hint',
  device_paired_skip: 'wizard.android_skip_to_connect',
  enter_6_digit_pair_code: 'wizard.android_pair_code_invalid',
  enter_valid_device_ip_port: 'wizard.invalid_ip_port',
  enter_valid_ip_port: 'wizard.invalid_ip_port',
  found_device_pairing: 'wizard.android_qr_found',
  gamestream_host_pair_success: 'wizard.gamestream_pair_success',
  gamestream_pair_failed: 'wizard.gamestream_pair_failed',
  generate_new: 'wizard.gamestream_pin_new',
  generate_qr_failed: 'wizard.android_qr_failed',
  generating_pairing_qr: 'wizard.android_qr_generating',
  host_ip: 'wizard.host_ip',
  leave_empty_if_no_password: 'wizard.vnc_password_placeholder',
  local_pairing_credentials: 'wizard.gamestream_credentials_present',
  local_pairing_credentials_saved: 'wizard.gamestream_credentials_saved',
  manual_connect: 'wizard.android_manual_connect',
  no_connection_services_found: 'wizard.android_no_connect_service',
  no_hosts_found_manual_ip: 'wizard.gamestream_no_host',
  no_pairing_services_found: 'wizard.android_no_pair_service',
  pair: 'wizard.pair_btn',
  pair_failed: 'wizard.pair_failed',
  pair_gamestream_host: 'wizard.gamestream_title',
  pair_port: 'wizard.android_pair_port',
  pair_success_continue_debug: 'wizard.android_pair_success',
  pairing: 'wizard.pairing',
  pairing_completed: 'wizard.android_paired_status',
  pairing_hint: 'wizard.android_pair_hint',
  pairing_pin: 'wizard.gamestream_pin_label',
  pin_must_be_4_digits: 'wizard.gamestream_pin_invalid',
  please_enter_vnc_host_ip: 'wizard.vnc_ip_required',
  please_select_or_enter_host_ip: 'wizard.gamestream_host_required',
  qr_generation_failed: 'wizard.android_qr_failed',
  qr_pair_failed: 'wizard.android_qr_pair_failed',
  scan_android_device_failed: 'wizard.android_scan_failed',
  scan_failed: 'wizard.scan_failed',
  scan_gamestream_host_failed: 'wizard.gamestream_scan_failed',
  scan_qr_with_phone: 'wizard.android_qr_scan_hint',
  scanning_lan_hosts: 'wizard.gamestream_scanning',
  scanning_lan_pairing_services: 'wizard.android_scanning_pair',
  scanning_wireless_debug_ports: 'wizard.android_scanning_connect',
  select_gamestream_host_or_manual: 'wizard.gamestream_hint',
  select_paired_device: 'wizard.android_connect_hint',
  start_pair: 'wizard.pair_start',
  start_pairing: 'wizard.pair_start',
  start_streaming_now: 'wizard.android_stream_now',
  vnc_device_created: 'wizard.vnc_created',
  vnc_password_optional: 'wizard.vnc_password_optional',
  waiting_for_host_pin: 'wizard.gamestream_waiting_pin',

  // settings
  as_universal_defaults_for_all_new_and_unconfigured_devices: 'settings.stream_subtitle',
  clear_local_storage: 'settings.clear_storage',
  clear_local_storage_failed: 'settings.clear_storage_failed',
  confirm_clear_local_storage: 'settings.clear_storage_confirm',
  default_streaming_parameters: 'settings.stream_title',
  default_streaming_parameters_restored: 'settings.stream_restored',
  default_streaming_parameters_saved: 'settings.stream_saved',
  settings_clear_btn: 'settings.clear_storage_btn',
  settings_clear_desc: 'settings.clear_storage_desc',
  settings_data_maintenance: 'settings.maintenance_title',
  settings_general_subtitle: 'settings.general_subtitle',
  settings_language: 'settings.language',
  settings_language_desc: 'settings.language_desc',
  settings_theme: 'settings.theme',
  settings_theme_dark: 'settings.theme_dark',
  settings_theme_desc: 'settings.theme_desc',
  settings_theme_light: 'settings.theme_light',
  settings_theme_system: 'settings.theme_system',

  // account
  account_and_security: 'account.title',
  admin_account: 'account.admin_label',
  admin_password_updated: 'account.password_updated',
  after_submission_browser_will_invoke_system_authenticator: 'account.passkey_register_hint',
  allow_password_login: 'account.password_login_toggle',
  change_password: 'account.password_change_title',
  confirm_delete: 'account.passkey_delete_btn',
  confirm_delete_passkey: 'account.passkey_delete_confirm',
  confirm_new_password: 'account.password_new_confirm',
  current_password: 'account.password_current_label',
  delete_passkey: 'account.passkey_delete_title',
  device_or_key_name: 'account.passkey_name_label',
  enter_current_password: 'account.password_current_required',
  enter_passkey_name: 'account.passkey_name_required',
  example_macbook_touch_id_or_phone_fingerprint: 'account.passkey_name_placeholder',
  manage_admin_password_and_webauthn: 'account.subtitle',
  new_password: 'account.password_new_label',
  new_password_length_error: 'account.password_new_length_error',
  no_passkey_bound: 'account.passkey_empty',
  passkey_deleted: 'account.passkey_deleted',
  passkey_login_methods: 'account.passkey_section_desc',
  passkey_no_password: 'account.passkey_section_title',
  passkey_register_failed: 'account.passkey_register_failed',
  passkey_registered: 'account.passkey_registered',
  password_login_disabled: 'account.password_login_disabled',
  password_login_enabled: 'account.password_login_enabled',
  register_passkey_first: 'account.passkey_register_first',
  start_binding: 'account.passkey_register_btn',
  update_password: 'account.password_update_btn',

  // store
  all_categories: 'store.filter_all_categories',
  all_platforms: 'store.filter_all_platforms',
  browse_install_manage_plugins: 'store.subtitle',
  browse_plugin_store: 'store.browse_btn',
  builtin_system_plugin: 'store.builtin_desc',
  builtin_system_plugins: 'store.group_builtin',
  clear_local_data_on_uninstall: 'store.uninstall_clear_data',
  configure: 'store.configure_btn',
  configure_params: 'store.configure_params_btn',
  confirm_uninstall: 'store.uninstall_confirm_btn',
  confirm_uninstall_plugin: 'store.uninstall_confirm',
  current_plugin_source: 'store.dev_current_registry',
  custom_remote_plugin_index: 'store.dev_registry_desc',
  details: 'store.details_btn',
  detecting_and_installing: 'store.dev_installing',
  developer: 'store.tab_developer',
  disable_plugin: 'store.disable_tooltip',
  discover_store: 'store.tab_discover',
  enable_plugin: 'store.enable_tooltip',
  enter_local_or_remote_esm: 'store.dev_entry_hint',
  entry_url_for_dev_mode: 'store.dev_sideload_desc',
  failed_to_install_development_plugin: 'store.dev_install_failed',
  failed_to_load_plugin_catalog: 'store.load_failed',
  found_new_versions_for_installed_plugins: 'store.updates_available',
  high_risk: 'store.risk_high',
  host_runtime_info: 'store.dev_runtime_title',
  host_sdk_version: 'store.dev_sdk_version',
  install: 'store.install_btn',
  install_dev_plugin: 'store.dev_install_btn',
  install_plugin: 'store.install_btn',
  installed: 'store.installed_badge',
  installed_external_plugins: 'store.group_external',
  loading_plugin_catalog: 'store.loading_catalog',
  low_risk: 'store.risk_low',
  medium_risk: 'store.risk_medium',
  no_configurable_items: 'store.no_settings',
  no_description: 'store.no_description',
  no_external_plugins_installed: 'store.empty_external',
  no_matching_plugins: 'store.empty_search',
  no_sensitive_permissions: 'store.no_permissions',
  plugin_config_sync_note: 'store.sync_note',
  plugin_detail: 'store.detail_title',
  plugin_entry_js_url: 'store.dev_entry_url',
  plugin_id_optional: 'store.dev_plugin_id',
  plugin_registry_url: 'store.dev_registry_title',
  plugin_store: 'store.title',
  project_homepage: 'store.homepage',
  save_and_refresh: 'store.dev_registry_save',
  search_plugins_by_name_id_author_or_tag: 'store.search_placeholder',
  sideload_dev_plugin: 'store.dev_sideload_title',
  source_repository: 'store.repository',
  uninstall: 'store.uninstall_btn',
  uninstall_plugin: 'store.uninstall_title',
  update_all: 'store.update_all',
  update_to: 'store.update_to',
};

// 启动前自检：确保每个映射目标都存在于词典中
for (const [oldKey, newKey] of Object.entries(RENAME_MAP)) {
  if (!Object.hasOwn(CONSOLE_DICT, newKey)) {
    throw new Error(`Mapping error: "${oldKey}" -> missing key "${newKey}" in CONSOLE_DICT`);
  }
}

// 1. 输出隔离后的 Console 词典 JSON
const locales = [
  { code: 'en', label: 'English', idx: 0 },
  { code: 'zh', label: '简体中文', idx: 1 },
  { code: 'ja', label: '日本語', idx: 2 },
];

if (!dryRun) {
  fs.mkdirSync(outDir, { recursive: true });
  for (const { code, idx } of locales) {
    const obj = {};
    for (const key of Object.keys(CONSOLE_DICT).sort((a, b) => a.localeCompare(b))) {
      obj[key] = CONSOLE_DICT[key][idx];
    }
    fs.writeFileSync(path.join(outDir, `${code}.json`), JSON.stringify(obj, null, 2) + '\n', 'utf-8');
  }
  fs.writeFileSync(
    path.join(outDir, 'index.json'),
    JSON.stringify(locales.map(({ code, label }) => ({ code, label })), null, 2) + '\n',
    'utf-8'
  );
  console.log(`Generated ${Object.keys(CONSOLE_DICT).length} standardized keys in ${outDir}`);
} else {
  console.log(`[dry-run] Would write ${Object.keys(CONSOLE_DICT).length} keys to ${outDir}`);
}

if (dictOnly) process.exit(0);

// 2. 词法扫描替换 ./web 下 i18n.t('old_key') -> i18n.t('new.key')
const SKIP_DIRS = new Set(['node_modules', 'dist', '.svelte-kit', 'build', '.git']);
const TARGET_EXTS = new Set(['.svelte', '.ts', '.js', '.mts', '.mjs', '.tsx', '.jsx']);
const REGEX_KEYWORDS = new Set([
  'return', 'case', 'throw', 'typeof', 'void', 'delete',
  'in', 'instanceof', 'new', 'of', 'await', 'yield', 'else', 'do',
]);

function skipString(src, i, quote) {
  i++;
  while (i < src.length) {
    if (src[i] === '\\') { i += 2; continue; }
    if (src[i] === quote) return i + 1;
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
    if (src[i] === '\\') { i += 2; continue; }
    if (src[i] === '`') return i + 1;
    if (src[i] === '$' && src[i + 1] === '{') { i = skipBraceBlock(src, i + 1); continue; }
    i++;
  }
  return i;
}
function skipBraceBlock(src, i) {
  let depth = 0;
  while (i < src.length) {
    const ch = src[i];
    if (ch === "'" || ch === '"') { i = skipString(src, i, ch); continue; }
    if (ch === '`') { i = skipTemplateLiteral(src, i); continue; }
    if (ch === '/' && src[i + 1] === '/') { i = skipLineComment(src, i); continue; }
    if (ch === '/' && src[i + 1] === '*') { i = skipBlockComment(src, i); continue; }
    if (ch === '{') depth++;
    else if (ch === '}') { depth--; if (depth === 0) return i + 1; }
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
  let inClass = false;
  while (i < src.length) {
    const ch = src[i];
    if (ch === '\n' || ch === '\r') return null;
    if (ch === '\\') { i += 2; continue; }
    if (ch === '[') inClass = true;
    else if (ch === ']') inClass = false;
    else if (ch === '/' && !inClass) {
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
  if (/[a-zA-Z0-9_$]/.test(i > 0 ? src[i - 1] : '')) return -1;
  let j = i + 4;
  while (j < src.length && /\s/.test(src[j])) j++;
  if (src[j] !== '.') return -1;
  j++;
  while (j < src.length && /\s/.test(src[j])) j++;
  if (src[j] !== 't' || /[a-zA-Z0-9_$]/.test(src[j + 1] || '')) return -1;
  j++;
  while (j < src.length && /\s/.test(src[j])) j++;
  return src[j] === '(' ? j : -1;
}
function parseFirstArg(src, openParenIdx) {
  let i = openParenIdx + 1;
  while (i < src.length && /\s/.test(src[i])) i++;
  const argStart = i;
  let parenDepth = 0, braceDepth = 0, bracketDepth = 0;
  while (i < src.length) {
    const ch = src[i];
    if (ch === "'" || ch === '"') { i = skipString(src, i, ch); continue; }
    if (ch === '`') { i = skipTemplateLiteral(src, i); continue; }
    if (ch === '/' && src[i + 1] === '/') { i = skipLineComment(src, i); continue; }
    if (ch === '/' && src[i + 1] === '*') { i = skipBlockComment(src, i); continue; }
    if (ch === '(') parenDepth++;
    else if (ch === ')') {
      if (parenDepth === 0 && braceDepth === 0 && bracketDepth === 0) {
        let end = i;
        while (end > argStart && /\s/.test(src[end - 1])) end--;
        return { start: argStart, end, raw: src.slice(argStart, end), nextIdx: i + 1 };
      }
      if (parenDepth > 0) parenDepth--;
    } else if (ch === '{') braceDepth++;
    else if (ch === '}') { if (braceDepth > 0) braceDepth--; }
    else if (ch === '[') bracketDepth++;
    else if (ch === ']') { if (bracketDepth > 0) bracketDepth--; }
    else if (ch === ',' && parenDepth === 0 && braceDepth === 0 && bracketDepth === 0) {
      let end = i;
      while (end > argStart && /\s/.test(src[end - 1])) end--;
      return { start: argStart, end, raw: src.slice(argStart, end), nextIdx: i + 1 };
    }
    i++;
  }
  return null;
}
function extractLiteral(expr) {
  if (expr.length < 2) return null;
  const q = expr[0];
  if ((q === "'" || q === '"' || q === '`') && expr[expr.length - 1] === q) {
    const end = q === '`' ? skipTemplateLiteral(expr, 0) : skipString(expr, 0, q);
    if (end === expr.length) {
      const body = expr.slice(1, -1);
      if (q === '`' && body.includes('${')) return null;
      return { quote: q, key: body };
    }
  }
  return null;
}
function scanJs(src, start, end, ctx, stopAtCloseBrace) {
  let i = start;
  let braceDepth = 0;
  while (i < end) {
    const ch = src[i];
    if (ch === "'" || ch === '"') { i = skipString(src, i, ch); continue; }
    if (ch === '`') {
      i++;
      while (i < end) {
        if (src[i] === '\\') { i += 2; continue; }
        if (src[i] === '`') { i++; break; }
        if (src[i] === '$' && src[i + 1] === '{') { i = scanJs(src, i + 2, end, ctx, true); continue; }
        i++;
      }
      continue;
    }
    if (ch === '/' && src[i + 1] === '/') { i = skipLineComment(src, i); continue; }
    if (ch === '/' && src[i + 1] === '*') { i = skipBlockComment(src, i); continue; }
    if (ch === '/' && isRegexStart(src, i)) {
      const next = skipRegexLiteral(src, i);
      if (next !== null && next <= end) { i = next; continue; }
    }
    if (ch === '{') { braceDepth++; i++; continue; }
    if (ch === '}') {
      if (stopAtCloseBrace && braceDepth === 0) return i + 1;
      if (braceDepth > 0) braceDepth--;
      i++;
      continue;
    }
    const parenIdx = matchI18nCall(src, i);
    if (parenIdx !== -1 && parenIdx < end) {
      const arg = parseFirstArg(src, parenIdx);
      if (arg && arg.end <= end) {
        const lit = extractLiteral(arg.raw);
        if (lit) {
          if (Object.hasOwn(RENAME_MAP, lit.key)) {
            const newKey = RENAME_MAP[lit.key];
            ctx.replacements.push({
              start: arg.start,
              end: arg.end,
              replacement: `${lit.quote}${newKey}${lit.quote}`,
            });
          } else if (!Object.hasOwn(CONSOLE_DICT, lit.key)) {
            ctx.unmapped.add(`${ctx.relPath}: "${lit.key}"`);
          }
        }
        i = arg.nextIdx;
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
    if (src[i] === "'" || src[i] === '"') { i = skipString(src, i, src[i]); continue; }
    if (src[i] === '>') return i;
    i++;
  }
  return -1;
}
function scanSvelte(src, ctx) {
  let i = 0;
  while (i < src.length) {
    if (src.startsWith('<!--', i)) {
      const end = src.indexOf('-->', i + 4);
      i = end === -1 ? src.length : end + 3;
      continue;
    }
    if (src.startsWith('<script', i) && /[\s>]/.test(src[i + 7] || '')) {
      const openEnd = findTagClose(src, i + 7);
      if (openEnd !== -1 && src[openEnd - 1] !== '/') {
        const closeRe = /<\/script\s*>/gi;
        closeRe.lastIndex = openEnd + 1;
        const m = closeRe.exec(src);
        if (m) { scanJs(src, openEnd + 1, m.index, ctx, false); i = m.index + m[0].length; continue; }
      }
    }
    if (src.startsWith('<style', i) && /[\s>]/.test(src[i + 6] || '')) {
      const openEnd = findTagClose(src, i + 6);
      if (openEnd !== -1 && src[openEnd - 1] !== '/') {
        const closeRe = /<\/style\s*>/gi;
        closeRe.lastIndex = openEnd + 1;
        const m = closeRe.exec(src);
        if (m) { i = m.index + m[0].length; continue; }
      }
    }
    if (src[i] === '{') { i = scanJs(src, i + 1, src.length, ctx, true); continue; }
    i++;
  }
}
function walkFiles(dir, result = []) {
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    if (entry.isDirectory()) {
      if (SKIP_DIRS.has(entry.name)) continue;
      walkFiles(path.join(dir, entry.name), result);
    } else if (entry.isFile() && !entry.name.endsWith('.d.ts') && TARGET_EXTS.has(path.extname(entry.name))) {
      result.push(path.join(dir, entry.name));
    }
  }
  return result;
}

const unmapped = new Set();
let changedFiles = 0;
let totalReplaced = 0;

for (const filePath of walkFiles(targetDir)) {
  const src = fs.readFileSync(filePath, 'utf-8');
  const relPath = path.relative(process.cwd(), filePath).replaceAll('\\', '/');
  const ctx = { relPath, replacements: [], unmapped };
  if (filePath.endsWith('.svelte')) scanSvelte(src, ctx);
  else scanJs(src, 0, src.length, ctx, false);

  if (ctx.replacements.length > 0) {
    changedFiles++;
    totalReplaced += ctx.replacements.length;
    console.log(`${dryRun ? '[dry-run] ' : ''}${relPath}: ${ctx.replacements.length} key(s) renamed`);
    if (!dryRun) {
      let next = src;
      for (const r of [...ctx.replacements].sort((a, b) => b.start - a.start)) {
        next = next.slice(0, r.start) + r.replacement + next.slice(r.end);
      }
      fs.writeFileSync(filePath, next, 'utf-8');
    }
  }
}

console.log(`\n${dryRun ? 'Would rename' : 'Renamed'} ${totalReplaced} call(s) across ${changedFiles} file(s).`);
if (unmapped.size > 0) {
  console.log('\nUnmapped keys (check manually):');
  for (const item of unmapped) console.log(' ', item);
}