# PocketPlay 架构与开发指南

PocketPlay 是一个**自托管（家庭 NAS 场景）的 Android APK 应用商店**：管理员上传 APK，服务端自动解析包名 / 版本 / 权限 / 图标并做多版本管理，普通用户通过网页（或安装为 PWA）浏览与下载。单体仓库，前后端分离开发、合并部署为一个 Go 二进制。

本文是项目**唯一的权威文档**，覆盖两件事：

- **架构**（§1–§8）：系统长什么样、分了几层、数据怎么流、为什么这么设计
- **开发约定**（§9–§12）：在这里该怎么写代码、有哪些坑

> **以代码为准。** 本文所有事实均直接核对过代码；`docs/DEVELOPMENT_PLAN.md` 是早期设计稿，部分细节已与实现不一致。代码与本文冲突时以代码为准，并请顺手更新本文。

---

## 1. 系统总览

### 1.1 架构形态

| 维度 | 形态 |
|------|------|
| 部署单元 | **单进程单二进制**：Go 服务同时提供 REST API 与前端静态资源，无反向代理、无独立前端托管 |
| 存储 | **单文件 SQLite**（数据库）+ **本地目录**（APK 与图标），无外部中间件 |
| 开发形态 | 前后端分离（Vite dev server + `go run`），部署时合并 |
| 对外依赖 | 运行时**零外部依赖**，可完全离线；不访问公网（含不引 Google Fonts） |
| 扩展性假设 | 单实例、单节点、低并发（家庭内网数百应用量级），**不为水平扩展设计** |

### 1.2 运行时拓扑

```mermaid
flowchart LR
    subgraph Client["浏览器 / PWA"]
        UI["React SPA<br/>构建产物 dist/"]
    end

    subgraph Proc["Go 单进程 pocketplay-server"]
        MW["中间件链<br/>CORS → AccessMode → Auth"]
        API["/api/* 业务路由"]
        SPA["SPA 静态托管<br/>文件直出 / index.html 回退"]
        SVC["services<br/>APK 解析 · 图标落盘"]
    end

    DB[("SQLite<br/>data/pocketplay.db")]
    FS[("本地磁盘<br/>data/uploads/")]

    UI -->|"XHR  /api/*"| MW
    UI -->|"页面导航 /app/:id"| SPA
    MW --> API
    API --> SVC
    API --> DB
    SVC --> FS
    SVC --> DB
```

一个进程同时扮演三个角色：API 网关、静态站点服务器、业务逻辑执行体。这是这套架构最重要的约束，也是它足够简单的原因。

### 1.3 核心架构不变量

以下几条贯穿全部代码，改动时若违反会引发系统性风险：

1. **数据库只存相对 `UPLOAD_DIR` 的路径**，绝不存绝对路径 —— 数据目录因此可以整体搬迁。
2. **落盘路径只由数据库主键与 `versionCode` 构成**，不拼接 APK 内的任何字符串 —— 不可信输入与文件系统彻底解耦。
3. **所有响应走统一信封** `{code, message, data}`，`code === 0` 才算成功 —— 前端拦截器依赖此约定。
4. **`settings` 表是运行时配置的唯一权威**，环境变量只在首次种子时生效。
5. **写操作先写数据库、提交成功后再删文件** —— 文件残留只是磁盘泄漏，反过来会造成数据不一致。

---

## 2. 仓库结构

```
pocketplay/
├── pocketplay-server/          Go 后端（module: pocketplay-server，Go 1.26）
│   ├── main.go                 入口：配置 → 建目录 → 初始化 DB → JWT 密钥 → 种子管理员
│   │                           → 注册路由 → http.Server → 优雅关闭
│   ├── config/config.go        从环境变量读取 Config（无配置文件）
│   ├── database/
│   │   ├── database.go         GORM 初始化、AutoMigrate、Setting 读写（带进程内缓存）
│   │   ├── jwt_secret.go       JWT 密钥三级解析
│   │   └── storage_migrate.go  存储布局 v1 → v2 迁移
│   ├── models/                 App / AppVersion / User / Setting
│   ├── handlers/
│   │   ├── apps.go             应用与版本：列表、详情、上传、编辑、删除、默认版本
│   │   └── auth.go             认证、用户管理、下载、图标、系统设置、SeedAdmin
│   ├── middleware/
│   │   ├── access.go           CORS + 访问模式
│   │   └── auth.go             AuthRequired / AdminRequired
│   ├── routes/routes.go        路由集中注册 + SPA 静态托管
│   ├── services/
│   │   ├── apk_parser.go       APK 解析编排：字段提取、图标多级回退（811 行）
│   │   ├── axml.go             自研二进制 AXML 解析器：字符串池 + 资源映射 + 元素树（456 行）
│   │   └── icon_store.go       图标落盘 + 魔数判扩展名
│   ├── utils/                  constants · response · path（路径安全）· jwt · token
│   └── data/                   运行时数据（DB、uploads/apk、uploads/icons），已 gitignore
├── pocketplay-web/             React 19 + TS 6 + Vite 8 + Tailwind 4 + Jotai + TanStack Query
│   ├── vite.config.ts          别名 @/ · /api 代理 :8080 · VitePWA 配置
│   └── src/
│       ├── App.tsx             Provider 装配：QueryClientProvider → JotaiProvider → AuthProvider
│       ├── routes.tsx          全部路由（页面 lazy），/admin/* 用 AuthGuard requireAdmin 包裹
│       ├── pages/              HomePage · AppDetailPage · LoginPage · ChangePasswordPage
│       │                       OfflinePage · NotFoundPage · admin/{AppListPage, UploadPage,
│       │                       EditPage, VersionPage, UserPage, SettingsPage}
│       ├── layouts/            MainLayout（前台）· AdminLayout（后台）
│       ├── components/         AppHeader · AppCard · AppGrid · AppIcon · Spinner · Toast
│       │                       ConfirmDialog · MobileSidebar · AdminTabs · Pagination
│       │                       AuthGuard · AccessGuard · InstallPrompt
│       ├── services/           api.ts（axios + 拦截器）· queryKeys.ts · apps · auth · users · settings
│       ├── atoms/              Jotai：apps（搜索/分类）· settings（accessMode/siteName）
│       │                       ui（主题/侧栏）· feedback（Toast/Confirm 队列）
│       ├── contexts/           AuthContext（token/user，localStorage 持久化）
│       ├── hooks/              useDebounce · useOffline · useInstallPwa · useToast · useConfirm
│       ├── types/              app.ts · api.ts（与后端 JSON 字段严格对齐，snake_case）
│       └── utils/              constants · format · helpers · download
├── docs/                       DEVELOPMENT_PLAN.md · CODE_REVIEW.md · todo.md · ui/（设计系统与 .pen 原型）
├── .github/
│   ├── workflows/build.yml     CI & GHCR 发布工作流（push master / PR 跑门禁，推送 master 上的 v* tag 构建多架构镜像并推 GHCR）
│   └── actions/build/action.yml  复合 Action：yarn lint / build → gofmt / vet / test → 后端编译
├── agents.md                   本文（架构 + 开发约定）
├── Dockerfile                  三阶段：node:22 构建前端 → golang:1.26 编译后端 → alpine 运行
├── docker-compose.yml          单服务，数据卷 pocketplay_data → /app/data
└── Makefile                    dev-server / dev-web / dev / build / docker-* / clean
```

---

## 3. 技术栈与选型

| 层级 | 技术 | 版本 | 选型理由 |
|------|------|------|----------|
| 后端语言 | Go | 1.26 | 编译为单二进制，交叉编译在 NAS / ARM 上无负担 |
| Web 框架 | Gin | v1.12.0 | 中间件链清晰，静态文件托管开箱可用 |
| ORM | GORM | v1.30.0 | `AutoMigrate` 免去迁移脚本，契合自托管场景 |
| 数据库驱动 | `glebarez/sqlite` | v1.11.0 | **纯 Go 实现，无需 CGO** —— 这是能用 `CGO_ENABLED=0` 静态编译的前提 |
| 认证 | `golang-jwt/jwt/v5` | v5.3.0 | HS256 签名 + 显式算法校验 |
| 密码 | `golang.org/x/crypto/bcrypt` | v0.48.0 | 自带盐值与 cost 因子 |
| 限流 | `golang.org/x/time/rate` | v0.16.0 | 令牌桶，仅用于登录接口 |
| 资源表解析 | `avast/apkparser` | 2026-04-23 | **仅用于 `resources.arsc`**；AXML 为自研解析器 |
| 前端框架 | React + TypeScript | 19.2.7 / 6.0.2 | — |
| 构建 | Vite（Rolldown） | 8.1.0 | 构建产物按路由代码分割 |
| 样式 | Tailwind CSS | 4.3.1 | `@theme` 语义令牌，暗色模式为 class 策略 |
| 服务端状态 | TanStack Query | 5.102.8 | 缓存 / 去重 / 失效通知 |
| 客户端状态 | Jotai | 2.20.1 | 原子化，无 Redux 样板 |
| 路由 | react-router-dom | 7.18.0 | `BrowserRouter`，与后端 SPA 回退配套 |
| HTTP | axios | 1.18.1 | 拦截器承载鉴权与错误归一化 |
| 图标 | lucide-react | 1.21.0 | — |
| PWA | vite-plugin-pwa (Workbox) | 1.3.0 | 预缓存 + 运行时缓存 |
| Lint | oxlint | 1.69.0 | 快速；项目**不使用 eslint** |
| 包管理 | yarn | — | `yarn.lock` 是唯一锁文件，全链路冻结安装 |
| 运行时镜像 | Alpine 3.21 | — | 非 root 用户运行 |

---

## 4. 后端架构

### 4.1 目录分层

**没有 repository / usecase / controller 这类平行分层。** 分层只有两级语义：

- **handlers** = 传输层（解析入参 → 调用 → 统一响应）
- **services** = 业务能力（APK 解析、图标落盘）
- **database / models** = 持久化

业务逻辑薄，因此刻意不做过度分层。`utils/path.go` 承担了本可以独立成层的**路径安全**职责，是唯一一个「名不副实」的模块——它的重要性远超 `utils` 这个名字给人的印象。

### 4.2 启动序列

```mermaid
flowchart TD
    A["config.Load()<br/>读环境变量；非法数值直接 Fatal 退出"] --> B["services.SetDebugMode()"]
    B --> C["MkdirAll uploads/apk · uploads/icons"]
    C --> D["database.Init()<br/>开 SQLite → AutoMigrate → 种子设置 → 存储布局迁移"]
    D --> E["ResolveJWTSecret()<br/>env → settings 表 → 随机 32 字节并持久化"]
    E --> F["SeedAdmin()<br/>用户表为空时创建 admin"]
    F --> G["gin.New()<br/>自定义访问日志（剥离 query）+ Recovery"]
    G --> H["routes.Setup()<br/>注册全局中间件与三组路由"]
    H --> I["http.Server 监听 :8080"]
    I --> J["等待 SIGINT / SIGTERM<br/>30s 优雅关闭"]
```

两个容易被忽略的细节：

- **自定义访问日志格式**（`main.go:28`）会把 query string 整段剥掉。因为图标与下载链接用 `?token=` 传凭证，默认格式会把长效 JWT 原样写进日志文件。
- **不设置 `ReadTimeout` / `WriteTimeout`**，只设 `ReadHeaderTimeout: 10s` 与 `IdleTimeout: 120s`。这是刻意的：1 GiB 的 APK 上传/下载会被整体超时中断。
- `GIN_MODE` 未显式设置时默认走 `release`，避免生产容器一直跑 debug（打印路由表与调试告警）。需要调试时设 `GIN_MODE=debug`。

### 4.3 配置模型

配置有三个来源，优先级从高到低：

| 优先级 | 来源 | 生效时机 | 说明 |
|--------|------|----------|------|
| 1 | `settings` 表 | **每次请求实时**（进程内缓存） | 运行时权威，管理后台可热改 |
| 2 | 环境变量 | 仅首次启动 | 首次启动时作为种子写入 `settings` |
| 3 | 代码常量 | 兜底 | `utils/constants.go` 中的 `Default*` |

环境变量的值若**格式非法**（如 `MAX_UPLOAD_SIZE=1G`），启动直接 `log.Fatalf` 退出而不静默回退默认值——配置写错必须立刻暴露。

`database.go:22` 维护了一个 `settingsCache`（`map` + `RWMutex`）：`AccessModeMiddleware`、`GetPublicSettings` 这类每请求都要读配置的地方命中内存，`SetSetting` 时同步刷新，因此仍然是**即时生效**的。查询不存在的 key 不会被缓存，避免污染。注意它是**进程内状态**，多实例部署会不一致。

### 4.4 请求管道

```mermaid
flowchart LR
    R["HTTP 请求"] --> L["gin.LoggerWithFormatter<br/>剥离 query"]
    L --> RE["gin.Recovery"]
    RE --> C["CORSMiddleware<br/>CORS_ALLOW_ORIGIN"]
    C --> AM["AccessModeMiddleware"]
    AM --> CI["注入 config 到 gin.Context"]
    CI --> P{"路径以 /api/ 开头?"}
    P -- 否 --> SPA["NoRoute → serveFrontend<br/>文件直出 / index.html 回退"]
    P -- 是 --> W{"白名单?<br/>login · settings/public · OPTIONS"}
    W -- 是 --> H["业务 Handler"]
    W -- 否 --> M{"access_mode"}
    M -- public --> H
    M -- login_required --> T{"JWT 有效且用户仍存在?<br/>Authorization（图标/下载 GET 可用 ?token=）"}
    T -- 是 --> H
    T -- 否 --> E["401 login_required"]
```

访问模式（`access_mode`）是整个鉴权模型的核心，两个取值定义在 `utils/constants.go`：

- **`public`** —— 读取全开放；写操作由路由组上的 `AuthRequired` + `AdminRequired` 兜底。
- **`login_required`** —— 所有 `/api/` 请求都要有效 JWT；**非 `/api/` 请求始终放行**，否则登录页自身的 JS/CSS 都会 401，形成死锁。

两个中间件共用 `middleware/authenticate.go` 的 `authenticate()`：验签后**按 `UserID` 查库**，用户不存在或 `TokenVersion` 与 claims 不一致即 401，并以**数据库中的角色**写入 context（降级即时生效）。`?token=` 只对 `GET /api/download/:id` 与两个图标接口生效，写操作一律只认 `Authorization` 头。`AuthRequired` 会先检查 `gin.Context` 中是否已有 `user_id`（由 `AccessModeMiddleware` 写入），有则直接放行，避免重复验签。

### 4.5 路由清单

**公开（无需认证）**

| 方法 | 路径 | 说明 |
|------|------|------|
| GET | `/api/apps` | 应用列表，支持 `search` / `category` / `page` / `page_size` |
| GET | `/api/apps/:id` | 应用详情，含**全部版本** |
| GET | `/api/apps/categories` | 分类列表 |
| GET | `/api/settings/public` | 公开设置（站点名、访问模式、上传上限） |
| GET | `/api/download/:id` | 下载 APK，`:id` 是**版本 ID** |
| GET | `/api/apps/:id/icon` | 应用图标 |
| GET | `/api/apps/:id/versions/:versionId/icon` | 指定版本图标 |
| POST | `/api/auth/login` | 登录，返回 JWT |

**已登录用户**

| 方法 | 路径 | 说明 |
|------|------|------|
| GET | `/api/auth/me` | 当前用户（查库返回最新状态） |
| PUT | `/api/auth/password` | 修改自己的密码；吊销全部旧 token 并返回新 `token`，前端需替换 |

**管理员专属**

| 方法 | 路径 | 说明 |
|------|------|------|
| POST | `/api/apps/upload` | 上传 APK（multipart） |
| PUT | `/api/apps/:id` | 修改名称 / 描述 / 分类 |
| DELETE | `/api/apps/:id` | 删除应用及其全部版本与文件 |
| PUT | `/api/apps/:id/default-version/:versionId` | 设置默认版本 |
| DELETE | `/api/apps/:id/versions/:versionId` | 删除版本（不可删默认版本 / 最后一个版本） |
| GET / POST | `/api/users` | 用户列表 / 创建用户 |
| PUT | `/api/users/:id/role` | 修改角色 |
| DELETE | `/api/users/:id` | 删除用户 |
| PUT | `/api/settings` | 修改系统设置 |

**分页约定**：`page` 默认 1，`page_size` 默认 20、上限 100；列表响应形如 `{ apps, total, page, page_size }`。列表返回的是**精简结构**（`version_count` + `display_version`），完整版本数组只在详情接口返回——避免列表页把每个版本的 `permissions`、`change_log` 一起拉出来。

### 4.6 统一响应格式

所有接口都通过 `utils.Success` / `utils.Error` 系列返回：

```json
{ "code": 0, "message": "success", "data": ... }     // 成功，code 恒为 0
{ "code": 400, "message": "错误描述" }                // 失败，code = HTTP 状态码，同时也作为 HTTP 状态返回
```

前端 `services/api.ts` 的响应拦截器依赖 `code !== 0` 判定失败，并在 HTTP 401 时清除 localStorage 中的 `token`/`user` 并派发 `auth:unauthorized` 事件。**新增接口不要绕开这个封装。** 错误提示文案使用中文。

### 4.7 数据模型

```mermaid
erDiagram
    App ||--o{ AppVersion : "1:N 级联删除"
    App {
        uint id PK
        string package_name UK
        string name
        string description
        string category
        string icon_path
        uint default_version_id
        datetime created_at
        datetime updated_at
    }
    AppVersion {
        uint id PK
        uint app_id FK
        string version_name
        int version_code
        int file_size
        string file_path
        string file_hash
        string icon_path
        int min_sdk
        int target_sdk
        string permissions
        string change_log
        int downloads
        datetime created_at
    }
    User {
        uint id PK
        string username UK
        string password
        string role
    }
    Setting {
        string key PK
        string value
    }
```

| 模型 | 要点 |
|------|------|
| `App` | `package_name` 唯一索引；`default_version_id` 是**软外键**（无约束，指向 `AppVersion.id`），删除应用时先置空再删版本 |
| `AppVersion` | `(app_id, version_code)` 复合唯一索引；`file_path` 的 JSON tag 是 `-`，**磁盘路径永不外泄** |
| `User` | `username` 唯一索引；`password` 的 JSON tag 是 `-`；`role` 只有 `admin` / `user`；`token_version` 写进 JWT，改密码时自增以吊销旧 token |
| `Setting` | 纯 `key/value`，读写统一走 `database.GetSetting` / `SetSetting` |

**`permissions` 字段的存储格式**：新写入统一为 **JSON 数组字符串**（`encodePermissions`，默认 `'[]'`）。前端 `utils/format.ts` 的 `parsePermissions` **同时兼容 JSON 数组与历史逗号分隔格式**，因此旧库数据无需迁移；但新代码一律按 JSON 处理。

表结构由 `AutoMigrate` 维护，**没有迁移脚本**。新增字段必须给默认值（`not null;default:''` 之类），否则旧库升级会失败。新增配置项时在 `utils/constants.go` 增加 `Setting*` 键名与默认值，并在 `database.seedDefaultSettings` 里补种子。

### 4.8 存储布局与迁移

**当前布局（v2）**：

```
<UPLOAD_DIR>/
├── apk/<appID>/<versionCode>.apk
├── icons/<appID>/<versionCode>.<ext>
└── tmp/upload_*.apk          上传中转，与正式目录隔离
```

数据库只存相对 `UPLOAD_DIR` 的路径（如 `apk/3/10500.apk`）。读取 / 删除前一律用 `utils.ResolveStoragePath` 还原为绝对路径，内部通过 `EnsureInside` 做越界校验。

**历史布局（v1）** 是 `<UPLOAD_DIR>/apk/<包名>/<版本名>-<versionCode>.apk`，带 `UPLOAD_DIR` 前缀且相对当前工作目录——换个目录启动就全部失效，且文件名来自 APK 内的不可信字符串。`database.migrateStorageLayout` 在启动时把 v1 记录**物理移动**到 v2 并改写数据库，完成后在 `settings` 写入 `storage_layout=2` 作为幂等标记。单个条目失败不影响其余条目。

### 4.9 APK 解析子系统

这是后端唯一有真正算法复杂度的部分，也是改动风险最高的区域。

```mermaid
flowchart TD
    ZIP["打开 APK（ZIP，全程只开一次）"] --> MF["读 AndroidManifest.xml"]
    MF --> AXML["parseAXMLDoc<br/>字符串池 + 资源映射 + 元素树"]
    AXML --> FILL["fillManifestInfo<br/>包名 / versionCode / versionName / minSDK / targetSDK / 权限"]
    ZIP --> ARSC["resources.arsc<br/>交给 avast/apkparser"]
    AXML --> LBL{"label 是直接字符串?"}
    LBL -- 是 --> NAME["直接用"]
    LBL -- 否 --> R1["按资源 ID 查 arsc<br/>支持嵌套引用递归"]
    AXML --> ICON{"icon 是资源引用?"}
    ICON -- 是 --> R2["GetIconPng → arsc 中的真实路径"]
    R2 --> R3["按资源类型 + 键名在 ZIP 内匹配"]
    R3 --> R4["启发式回退：ic_launcher / 标准尺寸 / 最大正方形 / 最大文件"]
    ICON -- 否 --> R4
    R4 --> N9{"是 .9.png?"}
    N9 -- 是 --> CROP["裁掉 1 像素边框后重新编码"]
```

关键设计：

- **AXML 为自研解析器**（`axml.go`）。整份文档**只解析一次**成字符串池 + 元素树，所有字段从同一份结果读取，而不是每个字段重新扫一遍 chunk。
- **属性优先按 Android 框架资源 ID 匹配**（`0x01010001` = `label`、`0x0101021B` = `versionCode` 等），属性名只作回退。资源混淆（AndResGuard、部分加固）会把属性名字符串抹掉或改名，此时只有按 ID 匹配才有效。
- **图标有多级回退**，因为真实世界的 APK 形态过于杂乱：`resources.arsc` 中的真实路径对混淆包有效（因为存的是实际文件路径），全部失败才退到启发式扫描。
- **`resources.arsc` 才用第三方库**——这块格式过于复杂，不值得自研，且用不上它的 AXML 能力。
- **权限按 manifest 元素结构提取**：只取 `<manifest>` 下的 `<uses-permission>` 与 `<uses-permission-sdk-23>`，因此不会把应用自定义的 `<permission>` 声明混进来；`maxSdkVersion < minSdkVersion` 的权限会被忽略；`android.permission.` 前缀会被去掉只留短名。
- **Zip bomb 防护**：单个 ZIP 条目解压后超过 64 MiB 直接拒绝（`maxZipEntrySize`）。
- **解析失败不伪造默认值**。`versionCode` 解析不出来就是 0，由调用方拒绝入库，而不是塞个假值污染唯一性判断。

调试开关：`DEBUG_APK=true` 打开解析日志。

### 4.10 安全设计

| 风险 | 对策 | 位置 |
|------|------|------|
| 目录穿越（路径来自 APK 内容） | 落盘路径只由 `ID` + `versionCode` 生成；`EnsureInside` 强制校验前缀 | `utils/path.go` |
| 包名 / 版本名恶意构造 | `ValidatePackageName` 按 Java 标识符规则校验；`NormalizeVersionName` 去控制字符与路径分隔符 | `utils/path.go` |
| JWT 算法混淆（`alg:none`） | 显式断言签名方法必须是 HMAC | `utils/jwt.go` |
| 硬编码默认密钥 | 无默认密钥：`env → settings 表 → 随机 32 字节并持久化` | `database/jwt_secret.go` |
| 弱默认管理员密码 | 无固定默认密码：取 `ADMIN_PASSWORD`，未设置则随机生成 18 位 hex 并**仅打印一次** | `handlers/auth.go` |
| 在线密码爆破 | 按 IP 令牌桶限流（1 个 / 3 秒，突发 5，闲置 1 小时的条目自动回收）+ 失败统一延迟 1 秒（消除时序差异） | `handlers/auth.go` |
| 伪造 `X-Forwarded-For` 绕过限流 | `SetTrustedProxies` 只信任 `TRUSTED_PROXIES` 配置的代理，默认一个都不信任 | `main.go` |
| 删除 / 降级 / 改密码后旧 token 仍可用 | 鉴权查库：用户不存在或 `TokenVersion` 不一致即 401，角色以库中值为准 | `middleware/authenticate.go` |
| 上传体积耗尽磁盘 | `http.MaxBytesReader` 提前中断；上限优先取 DB 配置，硬上限 10 GiB | `handlers/apps.go` |
| 大文件整体进内存 | `MaxMultipartMemory` 32 MiB，超出自动落临时文件 | `routes/routes.go` |
| Zip bomb | 单条目解压上限 64 MiB | `services/apk_parser.go` |
| 长效凭证泄漏进日志 | 自定义访问日志格式剥离 query string | `main.go` |
| SQL 通配符注入搜索 | `escapeLike` 转义 `%` `_` `\`，配合 `ESCAPE '\'` | `handlers/apps.go` |
| 下载计数并发丢失更新 | `UpdateColumn("downloads", gorm.Expr("downloads + 1"))` 原子自增 | `handlers/auth.go` |
| 响应头注入 | 文件名清洗 + RFC 5987 `filename*`（中文名正确显示） | `handlers/auth.go` |
| 容器逃逸放大面 | Alpine 镜像以非 root 用户 `app` 运行 | `Dockerfile` |
| 系统失管 | 不能删除 / 降级自己，也不能删除 / 降级最后一个管理员 | `handlers/auth.go` |
| SQLite 并发写锁 | `foreign_keys(1)` + `journal_mode(WAL)` + `busy_timeout(5000)` | `database/database.go` |
| 同包名并发上传竞态 | 按包名的 `sync.Map` 互斥锁串行化落盘与事务 | `handlers/apps.go` |

**已知的取舍**：`login_required` 模式下，`<img>` 与下载链接无法设置请求头，因此**仅这三个 GET 资源接口**允许用 `?token=` 携带 JWT。这会让长效凭证进入浏览器历史、Referer 与访问日志——缓冲区由日志剥离 + 前端仅在非公开模式下附加 token 来缩小（`services/apps.ts` 的 `withToken`）。更彻底的方案是签发短期资源票据，属未做的改进。

---

## 5. 前端架构

### 5.1 分层

```mermaid
flowchart TD
    subgraph L1["路由层"]
        RT["routes.tsx<br/>BrowserRouter + lazy 页面"]
    end
    subgraph L2["守卫层"]
        AG["AccessGuard<br/>按 access_mode 拦截公开页"]
        AU["AuthGuard<br/>登录 / requireAdmin"]
    end
    subgraph L3["页面层"]
        PG["pages/ 6 个公开页 + pages/admin/ 6 个管理页"]
    end
    subgraph L4["布局与组件层"]
        LY["layouts/ MainLayout · AdminLayout"]
        CP["components/ 13 个通用组件"]
    end
    subgraph L5["状态层"]
        J["Jotai atoms<br/>apps · settings · ui · feedback"]
        Q["TanStack Query<br/>服务端数据 + queryKeys"]
        CTX["AuthContext<br/>token / user"]
    end
    subgraph L6["数据访问层"]
        SV["services/ 6 个模块"]
        AX["api.ts<br/>axios 实例 + http 解包"]
    end

    RT --> L2
    L2 --> L3
    L3 --> L4
    L3 --> L5
    L5 --> SV
    L3 --> SV
    SV --> AX
    AX -->|"/api/*"| BE["Go 后端"]
```

### 5.2 路由与守卫

`routes.tsx` 中所有页面都是 `lazy()` 加载（按路由代码分割），并用 `Suspense` 统一兜底。守卫有两种：

| 守卫 | 适用页面 | 行为 |
|------|----------|------|
| `AccessGuard` | `/`、`/app/:id` | 当 `access_mode === 'login_required'` 且未登录时直接 `<Navigate to="/login">`。目的是**避免"先渲染页面 → 请求收 401 → 再跳转"造成的闪烁**。访问模式未知时不拦截，交由接口层处理 |
| `AuthGuard` | `/account/password`（可选 `requireAdmin`） | 局部路由包裹。管理后台用一个带 `<Outlet />` 的布局路由**统一守卫**，而不是逐页包裹 |

`AuthProvider` 会在启动时做一次**乐观渲染 + 后台校验**：先用 `localStorage` 里的用户信息渲染，再调 `/auth/me` 核对 token 与角色是否仍然有效。

401 的处理方式值得注意：`api.ts` 拦截器**不清路由、不做整页跳转**，只清除凭证并派发 `auth:unauthorized` 事件，由 `AuthProvider` 清状态、`AuthGuard` 走 SPA 路由跳转——避免 `window.location` 造成的状态丢失与明显闪烁。

### 5.3 状态管理三分法

这是前端最需要理解的约定：**按状态的性质选工具，不用一个方案包打天下**。

| 状态类型 | 工具 | 例子 | 为什么 |
|----------|------|------|--------|
| 服务端数据 | TanStack Query | 应用列表、应用详情、用户列表、公开设置 | 需要缓存 / 去重 / 失效通知 / loading 态 |
| 客户端 UI 状态 | Jotai atom | 主题、侧栏开合、Toast/Confirm 队列、搜索词、分类 | 纯本地，无需网络语义 |
| 认证状态 | React Context | `token`、`user`、`isAdmin` | 需要与 localStorage 和路由守卫联动，单一来源 |

查询键统一集中在 `services/queryKeys.ts`，避免各页面手写字符串导致失效范围对不上。写操作成功后用 `queryClient.invalidateQueries` 重新拉取，**不手工同步本地数组**。

`QueryClient` 的默认参数针对内网场景调过：`staleTime: 30s`、`retry: 1`、`refetchOnWindowFocus: false`。

### 5.4 数据访问层契约

三层职责**严格单向**：`页面 → service → http`。

```
services/api.ts       axios 实例 + 请求/响应拦截器 + http.get/post/put/delete
      ↓  解包统一信封，返回 Promise<T>
services/apps.ts      业务 API 封装（appService.list / upload / getDownloadUrl ...）
      ↓  useQuery / useMutation
pages/ · components/
```

- 拦截器自动附加 `Authorization: Bearer <token>`；`code !== 0` 时抛带中文消息的 `Error`。
- `http.*` 已经在内部解包 `res.data.data`，调用处**不要再写 `res.data.data`**。
- 上传接口单独设 `timeout: 0`（大文件会超过默认 30s），并通过 `onUploadProgress` 回调上报进度。
- 无法设置请求头的原生请求（`<img src>`、下载链接）由 `withToken()` 统一附加 `?token=`，且**仅在非 public 模式下**才附加。
- 下载用 `utils/download.ts` 的 `triggerDownload`（隐藏 `<a download>`），而不是 `window.open`——后者在 PWA standalone 下会跳出系统浏览器，且会被 iOS Safari 弹窗拦截。

### 5.5 样式与主题

- 全部使用 Tailwind 4 工具类，颜色取 `index.css` 中 `@theme` 定义的**语义令牌**（`bg-primary`、`text-text-secondary`、`border-border`、`bg-card`、`bg-surface`），**不写死十六进制色值**。
- 暗色模式是 **class 策略**（`<html class="dark">`，`@custom-variant dark`），令牌在 `.dark` 选择器下覆盖，因此绝大多数组件**不需要写 `dark:` 前缀**。
- 响应式为「一套 DOM + 纯 CSS」，主断点 `md:`（768px）。同一份 DOM 用断点切换形态（如后台侧栏 ↔ 底部 Tab），而不是用 JS 判断窗口宽度渲染两套结构（`useResponsive` 已删除）。
- 移动端触控目标最小 44px（`TOUCH_TARGET_MIN`）。
- 字体使用**系统字体栈**，刻意不引 Google Fonts —— 内网 / 离线场景会阻塞首屏。
- 主色 `#3b82f6`，与 PWA `theme_color`、`index.html` 的 `meta[theme-color]` 保持一致。

### 5.6 PWA

| 能力 | 实现 |
|------|------|
| 安装 | `vite-plugin-pwa` 生成 manifest，`display: standalone`；`InstallPrompt` 组件引导安装 |
| 自动更新 | `registerType: 'autoUpdate'` |
| 预缓存 | `**/*.{js,css,html,svg,png,ico,json}` |
| APK 下载 | `/api/download/*` → **`NetworkOnly`**。单个包可达数百 MB，缓存会瞬间塞满 Cache Storage |
| 接口缓存 | `/api/(apps\|settings/public)` → `NetworkFirst`，缓存名 `api-cache`，最多 50 条、5 分钟过期 |
| 离线提示 | `useOffline` 监听 online/offline，跳 `/offline` 页面 |

调试接口时务必留意 Service Worker 缓存对 `NetworkFirst` 结果的影响。

---

## 6. 关键流程

### 6.1 首次启动

1. `config.Load()` 读环境变量 → 2. 建 `uploads/apk`、`uploads/icons` → 3. `AutoMigrate` 建表 → 4. 用环境变量做种子写入 `settings`（`access_mode` / `site_name` / `upload_max_size`）→ 5. 解析 JWT 密钥 → 6. 用户表为空则创建 `admin`（密码取 `ADMIN_PASSWORD`，未设置则随机生成并**仅打印一次**）。

日志里会输出站点名与当前访问模式，便于确认种子的值是否符合预期。

> **首次启动后请立即查看日志拿到管理员密码并登录修改。** 若未设置 `ADMIN_PASSWORD`，密码是随机生成的，不会持久保存在任何地方（数据库里只有 bcrypt 哈希）。

### 6.2 APK 上传

```mermaid
sequenceDiagram
    participant A as 管理员浏览器
    participant H as UploadApk
    participant T as uploads/tmp
    participant P as services.ParseApk
    participant DB as SQLite 事务
    participant F as apk/ · icons/

    A->>H: POST /api/apps/upload (multipart)
    H->>H: MaxBytesReader 限制体积 → 校验 .apk 扩展名与大小
    H->>T: 流式落盘，TeeReader 同步算 SHA-256
    H->>P: ParseApk(tmpPath)
    P-->>H: 包名 / 版本 / SDK / 权限 / 图标
    H->>H: ValidatePackageName + NormalizeVersionName
    H->>H: 按包名加互斥锁（串行化同包上传）
    H->>DB: BEGIN
    DB->>DB: 查找或创建 App（首个版本自动设为默认）
    DB->>DB: 校验 (app_id, version_code) 唯一
    DB->>F: os.Rename(tmp → apk/appID/versionCode.apk) + 写图标
    DB->>DB: 创建 AppVersion → 首版设默认 → 提升应用图标
    DB-->>H: COMMIT
    H-->>A: { app, version }
    Note over H,F: 任一步失败 → 回滚事务 + 删除已落盘文件 + 删除临时文件
```

设计要点：

- **边落盘边算哈希**（`io.TeeReader`），避免 1 GiB 的包落盘后再整读一遍。
- **临时文件与正式目录分离**（`uploads/tmp/`），崩溃残留不会混进包名目录；仍在 `UPLOAD_DIR` 下以保证 `os.Rename` 是同文件系统内的原子操作。
- **目标文件已存在直接报错**，不覆盖——DB 里没有该版本却已有同名文件，说明有残留，交由管理员判断后再处理。
- **落盘在事务内进行**（因为路径依赖 `app.ID`），失败时 `cleanupFiles()` 统一清理。
- 事务内的业务错误通过自定义 `errVersionExists` 类型向上传递，便于返回精确提示。
- 同一个 `(app_id, version_code)` 重复上传会失败并提示具体 versionCode。

### 6.3 下载与图标鉴权

```
浏览器 → GET /api/download/:id  (?token=<JWT> 于 login_required 模式)
       → AccessModeMiddleware 校验 token（若需要）
       → ServeFile：查版本 → ResolveStoragePath（越界则 400）
                    → 原子自增 downloads
                    → Content-Disposition: 包名-版本名.apk（RFC 5987）
                    → c.File(safePath)
```

磁盘上的文件名只是 `<versionCode>.apk`，对用户没有意义，下载名由 `downloadFileName()` 按「包名-版本名」重新组装。无图标时返回 404，由前端用应用名首字母兜底。

### 6.4 访问模式热切换

```
管理员后台 ──PUT /api/settings──▶ settings.access_mode
                                        │
        ┌───────────────────────────────┴───────────────────────────────┐
        ▼                                                               ▼
后端：AccessModeMiddleware 每请求读缓存 → 立即改变放行策略        前端：invalidate settings.public
                                                                    → 写入 accessModeAtom + localStorage
                                                                    → AccessGuard 立即开始拦截公开页
```

切换无需重启、无需重新登录。前端把 access_mode 缓存到 `localStorage`（`pp-access-mode`），避免刷新时顶栏与守卫闪烁。

### 6.5 前端 SPA 托管

`routes.serveFrontend` 处理所有非 `/api/` 请求：文件存在则直出，否则回退 `index.html`。缓存策略：

- `/assets/*`（内容哈希稳定）→ `Cache-Control: public, max-age=31536000, immutable`
- `index.html` → `no-cache`

**新增前端路由无需改后端；新增后端路由务必放在 `/api/` 下。**

---

## 7. 构建与发布

### 7.1 常用命令

后端（在 `pocketplay-server/` 下执行）：

```bash
go run .                                        # 开发运行，监听 :8080
go build ./...                                  # 编译
go vet ./...                                    # 静态检查
go test ./...                                   # 单元测试
CGO_ENABLED=0 go build -o pocketplay-server .   # 生产构建（sqlite 驱动为纯 Go，无需 CGO）
```

前端（在 `pocketplay-web/` 下执行）：

```bash
yarn install --frozen-lockfile   # 包管理器统一用 yarn（Dockerfile / Makefile / CI 都是）
yarn dev                         # Vite :5173，/api 自动代理到 :8080
yarn build                       # tsc -b && vite build，产物在 dist/
yarn lint                        # oxlint（不是 eslint）
```

整体：

```bash
make build          # 构建前端 → 拷 dist 到 pocketplay-server/dist → 编译后端
make dev            # 后端(后台) + 前端(前台) 一起起
docker compose up -d
```

本地联调时前后端分开跑：先 `go run .`，再 `yarn dev`，浏览器访问 5173。后端启动时会按 `../pocketplay-web/dist` → `dist` → `./dist` 顺序探测前端产物；都没找到时，非 `/api/` 路径返回 404 JSON，这是**正常的开发态行为**。

**验证改动的最低标准**：`go build ./...` + `go vet ./...` + `go test ./...` + `yarn build` + `yarn lint`，以及手动请求相关接口。后端有单元测试（`path_test.go` / `storage_migrate_test.go` / `schema_fix_test.go` / `apk_parser_test.go` / `axml_builder_test.go`，以及 `middleware/authenticate_test.go`、`handlers/versions_test.go` 两组 httptest），前端暂无测试。需要可上传的测试 APK 时：`GEN_FIXTURE_APK=/tmp/x.apk GEN_FIXTURE_PACKAGE=com.foo.bar go test ./services/ -run TestGenerateFixtureAPK`。

### 7.2 三条构建路径

| 场景 | 命令 | 产物 |
|------|------|------|
| 本地开发 | `make dev` 或分别 `go run .` + `yarn dev` | 后端 `:8080`、前端 `:5173`（`/api` 自动代理到 8080） |
| 本地完整构建 | `make build` | 前端 `dist` → 拷到 `pocketplay-server/dist` → `CGO_ENABLED=0` 静态编译 |
| 容器部署 | `docker compose up -d` | Alpine 镜像，数据卷 `pocketplay_data:/app/data` |

### 7.3 Docker 三阶段

```mermaid
flowchart LR
    S1["阶段 1 · node:22-alpine<br/>yarn install --frozen-lockfile<br/>yarn build → dist/"] --> S2["阶段 2 · golang:1.26-alpine<br/>go mod download<br/>拷入 dist/ → CGO_ENABLED=0 静态编译"]
    S2 --> S3["阶段 3 · alpine:3.21<br/>ca-certificates · tzdata · wget<br/>非 root 用户 app<br/>VOLUME /app/data<br/>HEALTHCHECK → /api/settings/public"]
```

要点：

- **前端产物是拷进镜像的，不是 `go:embed` 的**。运行时按 `../pocketplay-web/dist` → `dist` → `./dist` 顺序探测。
- `-trimpath -ldflags="-s -w"` 去掉构建机绝对路径与调试符号，减小体积。
- 健康检查依赖 `/api/settings/public`（白名单接口，`login_required` 模式下也可访问）。
- 镜像**不设置 `JWT_SECRET`**：留空时后端随机生成并持久化到数据卷。仅多实例共享 token 时才需显式注入。

### 7.4 CI

`.github/workflows/build.yml` 在 push 到 `master`、向 `master` 提 PR、或推送 `v*` 标签时自动触发（也支持 `workflow_dispatch` 手动触发并可选推镜像）：

1. **`build` 任务**：复用 `.github/actions/build` 复合 Action，串行执行 `yarn install --frozen-lockfile` → `yarn lint`（oxlint）→ `yarn build` → `gofmt -l` 检查 → `go vet ./...` → `go test ./...` → 拷贝 dist → 后端编译。
2. **`publish` 任务**（仅在推送 `v*` 标签或手动勾选 `push_image` 时运行，依赖 `build` 通过）：校验该 tag 提交位于 `master` 分支后，使用 Docker Buildx 构建 `linux/amd64,linux/arm64` 多架构镜像并推送至 GHCR（`ghcr.io/<owner>/<repo>`），自动按 semver 生成版本标签与 `latest`（预发布标签不覆盖 `latest`）。
3. **`release` 任务**（仅在 `push` `v*` 标签且 `publish` 成功后运行，手动触发不执行）：使用 `gh release create` 自动创建 GitHub Release，附带该版本镜像拉取命令与自动生成的变更日志（含 `-` 的预发布标签自动标记为 Pre-release）。

**注意**：CI 里的 `gofmt` 检查是**卡口**，格式不规范会直接失败。提交前先跑 `gofmt -w .`。

---

## 8. 环境变量

| 变量 | 默认值 | 说明 |
|------|--------|------|
| `PORT` | `8080` | 监听端口 |
| `DB_PATH` | `data/pocketplay.db` | SQLite 路径 |
| `UPLOAD_DIR` | `data/uploads` | APK 与图标目录（子目录 `apk/`、`icons/`、`tmp/`） |
| `JWT_SECRET` | 空 | 为空时按 §4.10 规则从 DB 读取或自动生成并持久化 |
| `ADMIN_PASSWORD` | 空 | 种子管理员的密码。为空时**随机生成 18 位 hex 并仅打印一次** |
| `SITE_NAME` | `PocketPlay` | 仅首次种子，运行时以 DB 为准 |
| `ACCESS_MODE` | `public` | 仅首次种子，运行时以 DB 为准 |
| `MAX_UPLOAD_SIZE` | `1073741824` | 上传上限字节数（1 GiB），DB 中 `upload_max_size` 优先 |
| `TOKEN_EXPIRE_HOURS` | `72` | JWT 有效期 |
| `CORS_ALLOW_ORIGIN` | `*` | CORS 允许的源，生产环境建议设为前端实际域名 |
| `TRUSTED_PROXIES` | 空 | 逗号分隔的反向代理 IP/CIDR，只有它们发来的 `X-Forwarded-For` 才被采信。为空时一律取 TCP 对端地址；部署在反向代理之后时需设置，否则所有请求共享代理 IP 的登录限流 |
| `DEBUG_APK` | `false` | APK 解析调试日志 |
| `GIN_MODE` | 未设置时视为 `release` | 设 `debug` 可打印路由表与调试告警 |

`SITE_NAME` / `ACCESS_MODE` / `MAX_UPLOAD_SIZE` 三者只影响**首次启动**的种子值；`ACCESS_MODE` 若填成非法值会在种子时回退到 `public`。数值 / 布尔类变量填了非法格式会**直接启动失败**（见 §4.3）。

---

## 9. 编码约定

### 9.1 Go 后端

- 包名和目录一致：`config`、`database`、`handlers`、`middleware`、`models`、`routes`、`services`、`utils`。**不要新建平行的 controller / repo 层。**
- Handler 有两种写法且都在用：需要 `cfg` 的走结构体方法（`AppsHandler`、`AuthHandler`），无状态的用包级函数并在需要时从 `c.MustGet("config")` 取配置。新增时沿用同文件的风格。
- 路由只在 `routes/routes.go` 注册，公开 / 需登录 / 管理员三组分明。
- 直接使用全局 `database.DB`，多步写入用 `DB.Transaction`。
- 错误响应：参数错误 `utils.BadRequest`、找不到 `utils.NotFound`、其余 `utils.InternalError`；**不要直接 `c.JSON`**（中间件里的 401 是例外）。
- 注释用中文，文件内用 `// ====` 分隔线划分区块；只写解释意图和安全考量的注释。
- 提交前跑 `gofmt -w .`（CI 有卡口）。
- **`services/axml.go` 与 `apk_parser.go` 是手写二进制解析器**，包含大量对混淆 APK 的启发式回退。修改前务必用真实 APK 验证，可用 `DEBUG_APK=true` 打开解析日志。
- 涉及路径的地方一律走 `utils.ResolveStoragePath` / `EnsureInside`，不要自己拼绝对路径。

### 9.2 React 前端

- 路径别名 `@/` 指向 `src/`（`vite.config.ts` 与 `tsconfig.app.json` 均已配置）。
- **所有 HTTP 调用放在 `services/` 里，页面 / 组件不直接 import axios。** service 通过 `services/api.ts` 的 `http.get/post/put/delete` 发请求，已经解包统一响应，返回类型化的 `Promise<T>`——调用处不要再写 `res.data.data`。
- 服务端数据用 TanStack Query（`useQuery` / `useMutation`）管理，查询键统一取自 `services/queryKeys.ts`；写操作成功后用 `queryClient.invalidateQueries` 让相关列表重新拉取，不要手工同步本地数组。`QueryClientProvider` 在 `App.tsx` 顶层。
- 全局状态用 Jotai atom（`atoms/`），认证状态用 `useAuth()`（`contexts/AuthContext.tsx`）。**不要引入 Redux / Zustand。**
- 页面组件用 `export default`，在 `routes.tsx` 中 `lazy()` 引入；通用组件用命名导出。管理员页面必须包在 `<AuthGuard requireAdmin>` 里，并使用 `AdminLayout`。
- 样式只用 Tailwind 4 工具类，颜色使用 `index.css` 中 `@theme` 定义的语义令牌，不要写死十六进制色值。暗色模式是 class 策略，因此大部分组件不需要写 `dark:` 前缀。
- 图标统一用 `lucide-react`。
- 提示与确认统一用 `useToast()` 和 `useConfirm()`，渲染由 `App.tsx` 挂载的 `<Toaster />` 和 `<ConfirmDialog />` 负责；**不要再用原生 `alert()` / `confirm()`**。捕获到的异常用 `utils/helpers.ts` 的 `getErrorMessage(err, fallback)` 取文案，不要写 `catch (err: any)`。
- 响应式一律用 Tailwind 断点（主断点 `md:` = 768px）做「一套 DOM + 纯 CSS」，不要用 JS 判断窗口宽度渲染两套结构；触控目标在移动端最小 44px。
- TS 开启 `verbatimModuleSyntax` / `noUnusedLocals` / `noUnusedParameters` / `erasableSyntaxOnly`，类型导入要写 `import type`。
- 类型定义与后端 JSON 字段严格对齐（snake_case），修改后端返回结构时同步更新 `src/types/`。
- 界面文案为中文。
- 调试接口时留意 `api-cache` 的 Workbox 运行时缓存（`NetworkFirst`，5 分钟过期）对结果的影响。

---

## 10. 常见陷阱

- `pocketplay-server/data/` 整个目录被 gitignore，**不要提交数据库或上传文件**；也不要在代码中假设它已存在（`main.go` 会 `MkdirAll`）。
- Go 版本以 `go.mod` 与 `Dockerfile` 为准（1.26）。
- 前端包管理器**只用 yarn**（`yarn.lock` 是唯一锁文件）。**加依赖必须用 `yarn add`**：用 `npm install` 会生成 `package-lock.json` 且不更新 `yarn.lock`，冻结安装会直接失败。
- CORS 默认 `*`（可用 `CORS_ALLOW_ORIGIN` 收紧），生产环境应显式配置。
- 后端 SPA 回退与前端 `BrowserRouter` 配套，切换成 hash 路由或改路径前缀都需要两端同时改。
- 分页参数是 `page` / `page_size`，列表返回精简结构（`AppSummary`：只有 `version_count` 与 `display_version`，**没有 `versions`**）；完整版本列表只在 `GET /api/apps/:id`（`AppInfo`）里返回。
- **没有默认的 `admin / admin123` 账号**。首次启动的密码见日志或 `ADMIN_PASSWORD`。
- `settings` 的读写有**进程内缓存**，多实例部署会不一致（`JWT_SECRET` 是唯一已为多实例考虑的部分）。
- `permissions` 新写入是 JSON 数组字符串，前端 `parsePermissions` 同时兼容旧的逗号分隔格式——但新代码不要再写逗号格式。
- **不要再新建 `AGENT.md`**：大小写不敏感的文件系统（Windows、多数 macOS 检出、部分 CI）会把 `AGENT.md` 与 `agents.md` 视为**同一个文件**，两者会互相覆盖。本项目只保留 `agents.md` 一个文档入口。
- `AutoMigrate` 只能加列不能删列 / 改类型，这类变更需手工 SQL。

---

## 11. 架构决策与取舍

| 决策 | 理由 | 付出的代价 |
|------|------|------------|
| 单二进制 + SQLite，不引外部依赖 | NAS 场景讲究「一个容器跑起来就走」，运维成本优先 | 无法水平扩展；SQLite 写并发受限 |
| 路径与 APK 内字段解耦 | 彻底消灭目录穿越类风险，且数据目录可搬迁 | 磁盘文件名不可读，需额外逻辑还原下载名 |
| `settings` 表作为运行时权威 | 管理后台热改配置，无需重启容器 | 三处配置来源，需要清晰的心智模型 |
| AXML 自研解析 + 多级回退 | 混淆 / 加固 APK 形态太杂，通用库覆盖不到 | 约 1270 行高风险代码，改动必须用真实 APK 验证 |
| 认证用 JWT 而非 session | 免服务端会话存储 | 每次鉴权需按主键查一次用户表以支持吊销（SQLite 主键查询开销可忽略） |
| 允许 `?token=` 传凭证（仅图标/下载 GET） | `<img>` 与下载链接无法设请求头，是最小改动的解法 | 长效凭证进入 URL，属已知妥协 |
| 不过度分层（无 repo / usecase 层） | 业务逻辑薄，分层收益小于阅读成本 | 复杂逻辑一旦增长，handlers 会变重 |
| 前端状态三分法 | 按状态性质选工具，各取所长 | 需要团队理解三者边界 |
| 一套 DOM + 纯 CSS 响应式 | 避免两套结构导致的 bug 与维护分裂 | 极端布局差异场景下 CSS 会复杂 |
| 无默认管理员密码 | 杜绝 `admin123` 这类弱口令长期存活 | 首次启动必须查看日志，否则拿不到密码 |

---

## 12. 已知技术债与演进方向

代码本身尚未实现、但架构层面值得留意的点：

1. **未使用 `go:embed`** —— 前端产物仍是外部目录，所以「单二进制」还不是真正的单文件。这是最容易摘的果子。
2. **只能整体吊销** —— 删除用户、改密码可让该用户的全部 token 失效，但没有"踢掉某一台设备"的单会话吊销。
3. **资源鉴权用长期 token** —— 更彻底的做法是签发短期资源票据（见 §4.10 的取舍）。
4. **`services/axml.go` + `apk_parser.go` 是改动风险最高的文件** —— 手写二进制解析 + 大量启发式回退。
5. **前端无测试** —— 后端有少量 Go 单元测试，前端目前没有。
6. **无数据库迁移脚本** —— 依赖 `AutoMigrate`，删列 / 改类型这类变更无法自动完成。
7. **单实例假设** —— `settingsCache` 与 `packageUploadLocks` 都是进程内状态，多实例部署会不一致。

---

## 13. 文档索引

| 文档 | 内容 |
|------|------|
| **`agents.md`（本文）** | 架构 + 开发约定的唯一权威文档 |
| [`README.md`](./README.md) | 项目介绍与快速开始 |
| [`docs/DEVELOPMENT_PLAN.md`](./docs/DEVELOPMENT_PLAN.md) | 需求、数据库、API、部署的完整设计方案（v2.2）。部分细节已与实现不一致，**以代码为准** |
| [`docs/CODE_REVIEW.md`](./docs/CODE_REVIEW.md) | 架构审查报告：P0 问题清单与逐模块分析 |
| [`docs/todo.md`](./docs/todo.md) | 推迟的 P2 项与关联重构（多数已完成） |
| [`docs/ui/UI_DESIGN_README.md`](./docs/ui/UI_DESIGN_README.md) | 设计系统、颜色令牌、各页面布局；原型源文件为 `docs/ui/selfappstore.pen` |
| [`pocketplay-server/README.md`](./pocketplay-server/README.md) | 后端 API 总览与 curl 示例（访问模式取值以代码为准） |
| [`pocketplay-web/README.md`](./pocketplay-web/README.md) | 前端说明 |
