以下内容可以直接保存为仓库里的 `docs/ARCHITECTURE.md`（或精简后放进 `AGENTS.md` / `CLAUDE.md`），作为后续开发者与 AI 协作的统一设计说明。

---

# Scrmux 架构与维护指南

> **开源协议**：AGPL-3.0
> **主仓库**：`[https://github.com/scrmux/scrmux](https://github.com/scrmux/scrmux)`
> **官方插件仓库**：`[https://github.com/scrmux/scrmux-plugins](https://github.com/scrmux/scrmux-plugins)`

Scrmux 是面向人工控制与 AI Agent 的一体化远端屏幕多路复用控制台，底层通过 Go + Gin + Pion WebRTC 桥接多类远端设备（Android、GameStream、VNC、Linux/Xvfb 等）与 MCP 服务，前端分为 **Svelte 5 控制台 SPA** 与**独立原生 ESM 串流页**两部分，最终通过 Go 的 `//go:embed public` 打包为单二进制发布。

---

## 1. 技术栈与目录边界

| 层次 | 技术栈 | 主要目录 / 入口 | 说明 |
| --- | --- | --- | --- |
| 后端服务 | Go、Gin、SQLite (`scrmux.db`) | `main.go`、`config/`、`consts/`、`auth/`、`database/`、`nexus/`、`webservice/` | 服务入口、路由、鉴权、媒体会话与配置存储 |
| 媒体与信令 | Pion WebRTC、WebSocket、MCP | `nexus/`、`webservice/mcp/`、`webservice/screen*.go` | `webservice/mcp/` 仅依赖 `*nexus.Nexus`，保持独立子包 |
| 控制台 SPA | Svelte 5（Runes）、Vite 8、TypeScript | `web/`（输出至 `public/console/`） | 管理界面：设备、插件商店、设置、关于与认证页 |
| 独立串流页 | 原生 ESM、OffscreenCanvas、Web Worker | `public/screen.html`、`public/shared.html`、`public/static/` | 通过 `importmap` 暴露 `@scrmux/sdk`（`/static/sdk/index.js`）供插件加载 |
| 多语言字典 | JSON（`en` / `zh` / `ja`） | `public/static/locales/`（含 `console/` 隔离目录方案） | 随 `public` 一并嵌入二进制 |
| 部署构建 | GitHub Actions 分阶段构建 | Web → 二进制 → 多架构 Docker | 先生成 `public/console`，再编译 Go 并打包镜像 |

---

## 2. 核心设计约束（改动前必读）

后续开发或 AI 修改代码时，请优先遵守以下既有边界：

1. **不要将 `/screen` 或 `/shared/screen` 合并进 Svelte Console SPA**
`screen.html` 依赖 `canvas.transferControlToOffscreen()`（单次不可逆转移）、独立标签页级 `WebSocket` / `RTCPeerConnection` / `AudioContext` / `Worker` 隔离，以及固定路径的 `importmap`（`@scrmux/sdk`）插件生态，同时需与免登录分享页 `/shared/screen` 共用 `connection.js`。
2. **`/mcp` 与 `/api/mcp` 是有意区分的两套鉴权通道**
* `/mcp`：面向第三方 MCP 客户端，走 `mcpAuthMiddleware()`（Bearer Token，受 `disable_mcp` 与 `mcp_secret` 控制）。
* `/api/mcp`：面向控制台会话，走 `HybridAuthMiddleware()`（JWT）+ `MasterAdvancedMiddleware(wm.Nexus)`，**不经过** `mcpAuthMiddleware()`。


3. **动态配置禁止在闭包或结构体构造时捕获副本**
中间件与媒体建连路径必须在**每次请求 / 每次建连时**调用一次 `configStore.Get()` 获取深拷贝快照，并在该函数内复用同一个局部变量（避免并发热更新时发生数据竞争或字段错位，例如 `UDPRangeStart` 与 `UDPRangeEnd` 不匹配）。
4. **`webservice/` 保持平铺单包，按域前缀命名**
挂在 `*WebMaster` 上的 HTTP handler 不强行拆分子包，避免循环依赖与大范围依赖注入改造；只有像 `webservice/mcp/` 这类不反向依赖 `*WebMaster` 的模块才独立成子包。
5. **控制台 i18n 坚持单参数无占位符约定**
`web/` 侧统一调用 `i18n.t('namespace.key')`（不依赖 `{name}` 插值），需要动态数值时直接做标签拼接，以降低多文件维护和静态扫描复杂度。
6. **修改 `public/` 下任何静态文件或 JSON 后需重启/重编 Go**
生产与 `go run .` 模式下前端资源由 `//go:embed public` 内嵌，仅更新磁盘文件不会立刻对运行中的进程生效。

---

## 3. 后端架构要点

### 3.1 配置管理：`config.Store` 与 `consts` 分工

可变运行期配置已从 `consts` 全局变量迁出，统一收口到叶子包 `scrmux/config`（仅依赖标准库与 `[github.com/goccy/go-yaml](https://github.com/goccy/go-yaml)`，可被 `main`、`webservice`、`nexus` 安全导入）。

| 分类 | 包含字段 | 归属 | 前端可改 / 生效方式 |
| --- | --- | --- | --- |
| 构建元数据 | `VERSION`、`COMMIT`、`BUILD_TIME` | `consts` | 只读（编译期注入） |
| 进程句柄与状态 | `DATA_DIR`、`DEMO_MODE`、`DB` | `consts` | 否 |
| Bootstrap 配置 | `listen`、`tls`、`domain`、`trusted_proxies`、`jwt_secret` | `config.Store` | 前端只读展示（`jwt_secret` 不下发），修改需改文件并重启 |
| Runtime 配置 | `mcp_secret`、`disable_mcp`、`trusted_ips`、`pin`、`mtu`、`udp_range_start`、`udp_range_end`、`ice_servers` | `config.Store` | 支持 `/api/config` 热更新并原子落盘（`CreateTemp` → `0600` → `Sync` → `Rename`） |

**关键实现细节：**

* `main.go` 中的命令行/环境变量覆盖（`-listen` / `LISTEN`、`-domain` / `DOMAIN`、`-tls` / `TLS`、`-demo` / `DEMO`、`-D` / `DATA_DIR`）应只作用于启动期局部变量，不写回 `config.yml`，防止用户在前端点一次保存就把临时启动参数固化进文件。
* `config.Store.Get()` 返回 `Clone()` 后的深拷贝；`Update()` 在 `mutate` → `ValidateRuntime()` → 原子写盘全部成功后才切换内存快照。
* `nexus.createPeerConnection` 应只调用一次 `rtCfg := n.configStore.Get()`；`UDPRangeStart == 0 && UDPRangeEnd == 0` 时跳过 `SetEphemeralUDPPortRange`（交由系统分配）；`len(rtCfg.ICEServers) == 0` 时不填入空的 `webrtc.ICEServer`。
* `config.yml` 保存时通过 `yaml.Marshal` 覆写，原有 `#` 注释会被移除，说明文案统一维护在前端界面中。
* 忘记管理员密码时可用 CLI：`-reset-password <username>`（生成随机 24 字节 base64url 密码并输出到 stdout）。

### 3.2 `webservice/` 文件命名规范

统一使用 `<domain>_<role>.go`（`snake_case`），与路由分组对应：

```text
account.go                  account_storage.go          account_test.go
android.go                  android_apps.go             android_file.go
android_file_test.go        android_shell.go            android_test.go
auth.go                     auth_jwt.go                 auth_jwt_test.go
auth_login.go               auth_setup.go               auth_unlock.go
auth_unlock_test.go         config.go                   config_api.go
console.go                  device.go                   device_streaming_status.go
device_test.go              gamestream.go               mcp/
mcp_auth.go                 mcp_auth_test.go            middleware_session_auth.go
screen.go                   screen_share_manager.go     screen_shared.go
screen_shared_test.go       tls.go                      trusted_proxy.go
vnc.go                      webmaster.go                (routes.go 可选拆出)

```

### 3.3 路由分组与鉴权层级

路由不再使用全局 `r.Use(wm.HybridAuthMiddleware())` 靠注册顺序切分鉴权，而是显式拆分为 `registerStaticRoutes`、`registerPublicRoutes`、`registerAuthedRoutes`、`registerAPIRoutes`（所有 URL 路径保持不变）：

```text
[无鉴权：静态资源与健康检查]
  GET  /ping, /, /static/*, /site.webmanifest, /favicon.ico
  GET  /assets/*filepath          (Vite 带 hash 产物，Cache-Control: immutable，供登录/初始化/控制台共用)

[无 HybridAuthMiddleware：公开页面、外部 MCP 与认证入口]
  GET  /setup, /unlock, /login
  GET  /shared/screen, /shared/screen/ws
  ANY  /mcp                       (始终注册；mcpAuthMiddleware 每次请求动态读 configStore)
  POST /api/unlock, /api/login, /api/setup
  POST /api/passkey/login/begin, /api/passkey/login/finish

[authed group: HybridAuthMiddleware]
  GET  /console, /console/*filepath
  GET  /screen/:remoteuuid, /screen/ws
  POST /screen/generate-share     (MasterAdvancedMiddleware)
  /api:
    [Demo 模式可用]
      GET  /console/bootstrap
      POST /logout
      ANY  /mcp                   (JWT + MasterAdvancedMiddleware)
      GET  /device/list, /device/configDescription, /device/streaming/status
      (预留: GET /device/events   WebSocket 串流开始/结束通知)
    [Demo 模式下截断不注册]
      GET  /auth/status
      POST /device/remove, /device/updateDisplayName
      /account/*                  (denyPINLogin()：密码、开关、Passkey 注册/删除)
      ANY  /account/storage       (刻意放在 denyPINLogin() 之外，PIN 会话独立存储)
      /config                     (denyPINLogin()：GET, POST, POST /mcp-secret/rotate)
      POST /vnc/create
      GET/POST /gamestream/{discover,pair}
      /android/*                  (discover/pair/qr/connect；高级子组挂 MasterAdvancedMiddleware：
                                   pushfile, shell, listapps, listfiles, downloadfile)

```

### 3.4 鉴权、Passkey 与数据库 Schema

SQLite 核心表（`scrmux.db`）：`users`、`share_links`、`user_security`（`user_id`, `user_handle BLOB UNIQUE`, `password_enabled`）、`auth_token_versions`、`passkeys`（`id BLOB PK`, `user_id`, `rp_id`, `name`, `credential BLOB`, `created_at`）、`webauthn_sessions`（`id TEXT PK`, `user_id INTEGER NOT NULL REFERENCES users(id)`, `kind`, `origin`, `data BLOB`, `expires_at`）。

* **PIN 登录隔离**：受 `trusted_ips`（IP/CIDR）与失败限流（`globalUnlockFailures`、`UnlockAttemptRecords`）保护，JWT 中携带 `login_method = "pin"`。`denyPINLogin()` 会拦截 `/api/account/*`（`/api/account/storage` 除外）和 `/api/config/*`。
* **同源校验**：所有敏感写操作（账户、Passkey、配置修改/轮换）调用 `requireSameOrigin(c)` / `sameOrigin(c)` 校验 `Origin` 与 `Host`。
* **免用户名 Passkey（Discoverable Login）**：
* `passkeyRP()` 强制要求 HTTPS + 合法域名（拒绝 IP 与 `localhost`），并在 `AuthenticatorSelection` 中启用 `ResidentKeyRequirementRequired` + `ResidentKeyRequired()` + `VerificationRequired`。
* `POST /api/passkey/login/begin` 允许空 body 或不传 `username`，走 `BeginDiscoverableLogin`；由于 `webauthn_sessions.user_id` 带 `NOT NULL` 外键约束，此处借用 `adminUserID()` 占位，下发的 challenge 不含用户信息，`finish` 阶段亦不依赖该占位 `user_id`。显式传入 `username` 时保留 `BeginLogin` 兼容旧的非可发现凭据。
* `POST /api/passkey/login/finish` 对 discoverable 会话调用 `FinishPasskeyLogin`，通过 `accountUserByHandle(rawID, userHandle, w.Config.RPID)` 反查管理员，并将返回的 `webauthn.User` 断言为 `*accountUser`；校验证书 `CloneWarning` 后回写更新 `credential` JSON。
* `webauthn_session` Cookie 为 `MaxAge: 300`、`HttpOnly`、`Secure`、`SameSiteStrictMode`、`Path: /api/`。
* 防锁死约束：无对应 `rp_id` 的 Passkey 时禁止关闭密码登录；密码登录已关闭时禁止删除最后一枚 Passkey。
* `auth_token` Cookie 差异：`handleLogin` 设置 `Secure: false`（兼容本地/内网 HTTP 调试），`handlePasskeyLoginFinish` 设置 `Secure: true`（Passkey 本身要求 HTTPS）。


* **MCP Bearer 校验 (`webservice/mcp_auth.go`)**：
* 校验放在 `return func(c *gin.Context)` **内部**；仅允许单个 `Authorization` 头且格式为 `Bearer <token>`；先做 `sha256.Sum256` 再使用 `subtle.ConstantTimeCompare` 防止时序/长度泄露；失败时附带 `WWW-Authenticate: Bearer realm="mcp"`。


* **配置 API (`webservice/config_api.go`)**：
* `GET /api/config` 设置 `Cache-Control: no-store`，**不返回 `jwt_secret`**，`pin` 只返回 `has_pin: bool`（只写不回传）。
* `POST /api/config` 采用指针字段做局部更新（`pin` 省略不变、`""` 禁用、6 位数字更新）。
* `POST /api/config/mcp-secret/rotate` 后端生成新随机密钥并落盘返回。



---

## 4. 前端架构要点

### 4.1 控制台 SPA (`web/`)

* **页面路由**：`Devices`、`Store`（发现 / 已安装 / 开发者 3 个标签页）、`Settings`（General / Stream Defaults / Account & Security / Server Config `/settings/server`）、`About`（`/about`，展示 `/static/favicon/favicon.svg` Logo、构建元数据及一键复制、GitHub/插件仓库/Releases/Issues/可选 Discord 链接、AGPL-3.0 协议与技术栈标签），以及认证页 `Login`、`Setup`、`Unlock`。
* **权限显隐**：`/settings/server` 与侧边栏入口跟随 `app.canManageAccount` 控制，Demo 模式与 PIN 登录态自动隐藏；`/about` 对所有会话可见，侧边栏底部仅保留 `Log out`。
* **Server Config (`/settings/server`) 行为**：
* 4 张卡片独立提交（启动参数只读、PIN 与受信任 IP、MCP 开关/密钥/轮换 + `mcp.json` 生成器、WebRTC MTU/UDP/ICE），避免保存某项时覆盖其他未提交草稿。
* 纯前端 `mcp.json` 生成器支持通用 `mcpServers` 与 VS Code `servers`（`"type": "http"`）两种格式，默认 Endpoint 取 `${window.location.origin}/mcp`；**严格基于已保存的 `config.mcp_secret` 生成**（草稿未保存时给警告），预览区随 `showMcpSecret` 开关自动脱敏，支持占位符模式及复制/下载。


* **卡片组件与统一动效规范**：
* 共享缓动曲线 `cubic-bezier(0.22, 1, 0.36, 1)`，所有动画与过渡需包含 `@media (prefers-reduced-motion: reduce)` 降级。
* **`DeviceCard.svelte`**：`in:fly` 入场、悬停上浮 `2px` + 柔和阴影 + 头像 `scale(1.06)`、设置齿轮悬停旋转 `45deg`、串流态 `.status-dot.live::after` 脉冲环、自定义 `popover` 下拉动画。**关键细节**：卡片在 hover 产生 `transform` 层叠上下文，展开菜单时必须绑定 `.menu-open` 提升 `z-index: 30`，防止下拉菜单被相邻卡片遮挡。
* **`PluginCard.svelte`**：从 `Store.svelte` 抽离，支持 `mode: 'discover' | 'external' | 'builtin'`，错峰入场延迟 `Math.min(index, 10) * 24ms`，禁用态灰化降透明、可更新态绿色描边；所有派生值在 `<script lang="ts">` 用 `$derived` 计算（禁止在 `{#each}` 模板中写无效的 `{const x = $derived(...)}`）。
* **`Store.svelte`**：网格项包裹 `<div class="grid-item" animate:flip={{ duration: 240, easing: cubicOut }}>` 实现筛选/卸载平滑重排，标签页切入用 `in:fade`，更新横幅用 `in:fly`。



### 4.2 独立串流页 (`public/screen.html` & `connection.js`)

* `StartSession()`（登录态 `/screen/ws`）与 `StartSharedSession()`（公开分享 `/shared/screen/ws`）共用一套 Worker（`/static/connection-worker.js`）、音频管线与 `pluginManager`。
* `pluginManager` 管理内置插件（`BUILTIN_PLUGIN_URLS`）与已安装插件状态机（`loading` → `streaming` → `no-signal`）。

---

## 5. 国际化（i18n）规范

* **初始化优先级**（`web/src/lib/stores/i18n.svelte.ts` 与 `public/static/i18n.js` 保持一致）：
1. `localStorage.getItem('scrmux_lang')`（仅在用户手动切换语言时写入，不在 `init()` 自动写入，确保清除本地缓存后恢复自动检测）。
2. `navigator.languages`（回退 `navigator.language`），做小写与 `_` → `-` 规范化后先精确匹配、再按主语言前缀匹配（如 `zh-CN` → `zh`、`ja-JP` → `ja`）。
3. 默认回退 `'en'`。


* **防重复请求**：初始语种为 `'en'` 时复用同一个 `en` fetch promise，避免并发拉取两次 `en.json`。
* **路径一致性提醒**：部分新增词条脚本写入 `public/static/locales/console/{en,zh,ja}.json`，而早期代码片段中 `init()` 与 `i18n.js` 仍请求 `/static/locales/index.json` 与 `/static/locales/${code}.json`。改动词条或新增语种前，请先核对仓库当前 `i18n.svelte.ts` 的 `fetchLocale` 与 `index.json` 实际路径，确保两者指向同一目录体系。

---

## 6. 常见坑点与开发环境注意

* **TypeScript 7 + Svelte 5 类型检查冲突**：在 `vite: ^8.0.0`、`svelte@5.63.0`、`typescript: ^7.1.0` 环境下，`vite build` 会剥离类型直接通过，但 `web/tsconfig.json` 中若添加 `"contentMappers": [{ "package": "@sveltejs/ts-content-mapper" }]` 且配置/扩展版本不匹配，可能触发 `TS2306: svelte/types/index.d.ts is not a module`。出现红线时优先对比 `npm --prefix web exec tsc -- --noEmit` 与 `npm --prefix web run check`；最稳妥的做法是移除 `contentMappers` 或将 `typescript` 固定回 `5.x` 并重启 TS Server / Svelte Language Server。
* **Passkey 迁移**：改用 `ResidentKeyRequirementRequired` 之前绑定的旧 Passkey 未必存储为可发现凭据；免用户名登录若提示找不到凭据，用密码登录后删掉旧记录重新绑定即可。
* **第三方 MCP 客户端证书**：使用 Scrmux 自签 HTTPS 时，外部 MCP 客户端默认通常不信任该证书，一般需走受信任证书/反向代理或手动配置 CA。
* **并发验证**：涉及 `config.Store`、`WebMaster` 或 `nexus` 读写改动时，建议执行 `go test -race ./...` 与 `npm --prefix web run check && npm --prefix web run build`。

---

## 7. 已知待办与待确认项

以下条目尚未完全收尾（改动前请结合当前代码实际状态核对）：

* **实时事件通知**：在 `device` 路由组预留 `GET /api/device/events`（WebSocket），推送串流开始/结束事件以替代前端轮询。
* **`Devices.svelte` 动效对齐**：参照 `Store.svelte` 为设备网格项包裹 `<div class="grid-item" animate:flip>` 并给 `DeviceCard.svelte` 的 `.card` 补充 `height: 100%`。


* **`About.svelte` 收尾**：确认 `buildInfo` 已接入真实构建元数据来源、清理侧边栏底部旧构建文本，并在确定社区地址后填入 `DISCORD_INVITE_URL`。
* **代码与字典清理**：
* 核对 `webservice/webmaster.go` 中是否仍有重复的 `scrmux/auth` 导入（`appauth`）以及已被 `configStore` 替代的冗余字段（如 `pinMu`、`jwtSecret`）。
* 确认 `/api/mcp` 在 Demo 模式下是否需要保留暴露（当前仅 `/mcp` 受 `DisableMCP` 与 `DEMO_MODE` 约束）。
* 清理不再使用的 `auth.passkey_username_required`、残余硬编码文案（如部分 `Store.svelte` / `PluginCard.svelte` 占位符与提示），以及 `public/static/locales/` 中 `/screen` 用不到的旧控制台词条。
* 按需将 `webservice/webmaster.go` 中的路由注册拆出为 `routes.go`；后续若文件继续增多，可优先考虑将不依赖 `*WebMaster` 的 `tls.go`、`trusted_proxy.go`、`auth_jwt.go` 拆为独立包。