# AGENT.md — PocketPlay 开发指南（面向 AI 编码助手）

PocketPlay 是一个自托管（家庭 NAS 场景）的 Android APK 应用商店：管理员上传 APK，服务端自动解析包名/版本/权限/图标并做多版本管理，普通用户通过网页（或安装为 PWA）浏览下载。单体仓库，前后端分离开发、合并部署为一个 Go 二进制。

## 1. 仓库结构

```
pocketplay/
├── pocketplay-server/     Go 后端（module 名 pocketplay-server，Go 1.26，Gin + GORM + SQLite）
│   ├── main.go            入口：加载配置 → 建目录 → 初始化 DB → 解析 JWT 密钥 → 种子管理员 → 注册路由
│   ├── config/            从环境变量读取 Config（无配置文件）
│   ├── database/          gorm 初始化、AutoMigrate、Setting 读写、JWT 密钥解析
│   ├── models/            App / AppVersion / User / Setting
│   ├── handlers/          apps.go（应用/版本/上传）、auth.go（登录、用户、下载、图标、设置、SeedAdmin）
│   ├── middleware/        access.go（CORS + 访问模式）、auth.go（AuthRequired / AdminRequired）
│   ├── routes/            routes.go 集中注册所有路由 + SPA 静态文件回退
│   ├── services/          apk_parser.go：自研 AXML 解析器 + apkparser 读 resources.arsc（约 1400 行，改动需谨慎）
│   ├── utils/             constants.go、jwt.go、response.go（统一响应）、path.go（路径安全）
│   └── data/              运行时数据（DB、uploads/apk、uploads/icons），已 gitignore
├── pocketplay-web/        React 19 + TypeScript 6 + Vite 8 + Tailwind 4 + Jotai + TanStack Query + axios + react-router 7 + vite-plugin-pwa
│   └── src/
│       ├── routes.tsx     所有路由（页面全部 lazy），/admin/* 用 <AuthGuard requireAdmin> 包裹
│       ├── pages/         HomePage、AppDetailPage、LoginPage、OfflinePage、NotFoundPage、admin/*
│       ├── layouts/       MainLayout（前台）、AdminLayout（后台）
│       ├── components/    AppHeader、AppCard、AppGrid、AppIcon、Spinner、Toast、ConfirmDialog、MobileSidebar、AuthGuard、InstallPrompt、AdminTabs
│       ├── services/      api.ts（axios 实例 + 拦截器）及 apps/auth/users/settings 各模块 API 封装
│       ├── atoms/         Jotai 全局状态：apps（搜索/分类）、settings（accessMode）、ui（主题、侧栏）
│       ├── contexts/      AuthContext（token/user 存 localStorage）
│       ├── hooks/         useDebounce、useOffline、useInstallPwa、useToast、useConfirm
│       ├── types/         与后端 JSON 字段一一对应的 TS 类型（snake_case）
│       └── utils/         constants、format、helpers、responsive
├── docs/                  DEVELOPMENT_PLAN.md（完整设计方案）、ui/UI_DESIGN_README.md（设计系统与页面说明）
├── Dockerfile             三阶段：node:22 构建前端 → golang:1.26 编译后端 → alpine 运行
├── docker-compose.yml     单服务，数据卷挂到 /app/data
├── Makefile               dev-server / dev-web / build / docker-* / clean
└── .github/               workflow_dispatch 手动触发的 Build 工作流（lint + 构建 + 可选 Docker）
```

## 2. 常用命令

后端（在 `pocketplay-server/` 下执行）：

```bash
go run .                              # 开发运行，监听 :8080
go build ./... && go vet ./...        # 改动后至少保证编译和 vet 通过
CGO_ENABLED=0 go build -o pocketplay-server .   # 生产构建（sqlite 驱动为纯 Go，无需 CGO）
```

前端（在 `pocketplay-web/` 下执行）：

```bash
npm install
npm run dev        # Vite :5173，/api 自动代理到 :8080（见 vite.config.ts）
npm run build      # tsc -b && vite build，产物在 dist/
npm run lint       # oxlint（不是 eslint）
```

整体：

```bash
make build         # 构建前端 → 拷贝 dist 到 pocketplay-server/dist → 编译后端
docker compose up -d
```

本地联调时前后端分开跑：先 `go run .`，再 `npm run dev`，浏览器访问 5173。后端启动时会按 `../pocketplay-web/dist` → `dist` → `./dist` 顺序探测前端产物；没找到时非 `/api/` 路径返回 404 JSON，这是正常的开发态行为。

后端已有少量 Go 单元测试（`go test ./...`），前端暂无测试。验证改动请以 `go build ./...`、`go vet ./...`、`go test ./...`、`npm run build`、`npm run lint` 以及手动请求接口为准。

## 3. 关键运行机制（改动前必须理解）

### 3.1 统一响应格式

所有接口都用 `utils.Success` / `utils.Error` 系列返回：

```json
{ "code": 0, "message": "success", "data": ... }     // 成功，code 恒为 0
{ "code": 400, "message": "错误描述" }                 // 失败，code = HTTP 状态码，同时也作为 HTTP 状态返回
```

前端 `services/api.ts` 的响应拦截器依赖 `code !== 0` 判定失败，并在 HTTP 401 时清除 localStorage 中的 `token`/`user` 并跳转 `/login`。新增接口不要绕开这个封装。错误提示文案使用中文。

### 3.2 认证与权限

- 登录 `POST /api/auth/login` 返回 JWT（`golang-jwt/v5`），默认 72 小时（`TOKEN_EXPIRE_HOURS`）。
- 前端把 token 放在 `Authorization: Bearer <token>`；对 `<img src>` 和下载链接这类无法带请求头的场景，通过 `?token=` 查询参数携带（见 `services/apps.ts` 的 `withToken` 和 `middleware/access.go`）。
- 角色只有 `admin` 和 `user`（`utils.RoleAdmin` / `utils.RoleUser`）。写操作路由全部挂在 `admin` 组下，由 `AuthRequired` + `AdminRequired` 保护。
- 首次启动 `handlers.SeedAdmin` 创建 `admin / admin123`。
- JWT 密钥解析顺序：环境变量 `JWT_SECRET` → settings 表 `jwt_secret` → 首次随机生成 32 字节并持久化到 settings 表。代码里没有也不应再出现硬编码默认密钥。

### 3.3 访问模式（核心设计）

`Setting` 表的 `access_mode` 有两个取值，常量在 `utils/constants.go`：

- `public`：GET 无需登录；写操作交给后续 `AuthRequired` 处理。
- `login_required`：非 `/api/` 请求（前端静态资源/页面）始终放行；`/api/` 请求除白名单（`/api/auth/login`、`/api/settings/public`、OPTIONS）外都必须带有效 JWT。

值存在数据库中、由管理后台实时修改，`AccessModeMiddleware` 每次请求都从 DB 读取，`config.AccessMode` 只是首次种子值。前端 `atoms/settings.ts`、`types/app.ts` 同样使用字面量 `'public' | 'login_required'`。

### 3.4 APK 上传流程（`handlers/apps.go` → `UploadApk`）

1. 校验扩展名 `.apk` 与大小上限。上限优先取 settings 表 `upload_max_size`，缺失时回退 `MAX_UPLOAD_SIZE` 环境变量（默认 1 GiB）。
2. 先落盘到 `uploads/tmp/upload_*.apk` 临时文件，调用 `services.ParseApk`。
3. 包名经 `utils.ValidatePackageName` 做业务校验，版本名经 `utils.NormalizeVersionName` 归一化（去控制字符/路径分隔符、压缩空白，`1.0.0 (build 42)` 这类版本名会被保留而不是拒收）；两者都不再参与路径拼接。落盘路径只由数据库主键与 versionCode 决定：APK 为 `apk/<app_id>/<version_code>.apk`、图标为 `icons/<app_id>/<version_code>.<ext>`，由 `utils.ApkRelPath` / `utils.IconRelPath` 生成。**数据库只存相对 `UPLOAD_DIR` 的路径**，读取/删除前一律用 `utils.ResolveStoragePath` 还原绝对路径（内部已做 `EnsureInside` 越界校验）。旧库启动时由 `database.migrateStorageLayout` 自动迁移（含物理移动文件），完成后在 settings 表写 `storage_layout=2`。
4. 计算 SHA-256 存入 `file_hash`；`permissions` 以逗号拼接字符串保存。
5. App / AppVersion / 默认版本的写入放在一个 GORM 事务里，失败时回滚并删除已落盘文件。
6. 同一 `app_id + version_code` 有唯一索引，重复上传同版本会失败。

### 3.5 数据模型要点

- `App.PackageName` 唯一索引；`App.Versions` 对 `AppVersion` 级联删除。
- `AppVersion.FilePath` 的 JSON tag 是 `-`，绝不能把磁盘路径暴露给前端；它存的是相对 `UPLOAD_DIR` 的路径（如 `apk/3/10500.apk`），不是绝对路径。
- `Setting` 是 `key/value` 表，读写统一走 `database.GetSetting` / `SetSetting`；新增配置项时在 `utils/constants.go` 增加 `Setting*` 键名和默认值，并在 `database.seedDefaultSettings` 里补种子。
- 表结构靠 `AutoMigrate`，没有迁移脚本；新增字段要给 `not null;default:''` 之类的默认值，避免旧库升级失败。

### 3.6 前端 SPA 托管

`routes.serveFrontend` 处理所有非 `/api/` 请求：文件存在则直出，否则回退 `index.html`（`Cache-Control: no-cache`）。新增前端路由无需改后端；新增后端路由务必放在 `/api/` 下。

## 4. 编码约定

### Go 后端

- 包名和目录一致：`config`、`database`、`handlers`、`middleware`、`models`、`routes`、`services`、`utils`。不要新建平行的"controller"/"repo"层。
- Handler 有两种写法且都在用：需要 `cfg` 的走结构体方法（`AppsHandler`、`AuthHandler`），无状态的用包级函数并在需要时从 `c.MustGet("config")` 取配置。新增时沿用同文件的风格。
- 路由只在 `routes/routes.go` 注册，公开/需登录/管理员三组分明。
- 直接使用全局 `database.DB`，多步写入用 `DB.Transaction`。
- 参数错误返回 `utils.BadRequest`，找不到用 `utils.NotFound`，其余 `utils.InternalError`；不要直接 `c.JSON`（中间件里的 401 是例外）。
- 注释用中文，文件内用 `// ====` 分隔线划分区块；只写解释意图和安全考量的注释。
- `services/apk_parser.go` 是手写二进制解析器，包含大量对混淆 APK 的启发式回退。修改前务必用真实 APK 验证，可用 `DEBUG_APK=true` 打开解析日志。

### React 前端

- 路径别名 `@/` 指向 `src/`（vite.config.ts 与 tsconfig.app.json 均已配置）。
- 所有 HTTP 调用放在 `services/` 里，页面/组件不直接 import axios。service 通过 `services/api.ts` 的 `http.get/post/put/delete` 发请求，已经解包统一响应，返回类型化的 `Promise<T>`——调用处不要再写 `res.data.data`。
- 服务端数据用 TanStack Query（`useQuery` / `useMutation`）管理，查询键统一取自 `services/queryKeys.ts`；写操作成功后用 `queryClient.invalidateQueries` 让相关列表重新拉取，不要手工同步本地数组。`QueryClientProvider` 在 `App.tsx` 顶层。
- 全局状态用 Jotai atom（`atoms/`），认证状态用 `useAuth()`（`contexts/AuthContext.tsx`）。不要引入 Redux/Zustand。
- 页面组件用 `export default`，在 `routes.tsx` 中 `lazy()` 引入；通用组件用命名导出。管理员页面必须包在 `<AuthGuard requireAdmin>` 里，并使用 `AdminLayout`。
- 样式只用 Tailwind 4 工具类，颜色使用 `index.css` 中 `@theme` 定义的语义令牌（`bg-primary`、`text-text-secondary`、`border-border`、`bg-card`、`bg-surface` 等），不要写死十六进制色值。暗色模式是 class 策略（`<html class="dark">`），令牌在 `.dark` 里覆盖，因此大部分组件不需要写 `dark:` 前缀。
- 图标统一用 `lucide-react`。
- 提示与确认统一用 `useToast()`（`hooks/useToast.ts`）和 `useConfirm()`（`hooks/useConfirm.ts`），渲染由 `App.tsx` 挂载的 `<Toaster />` 和 `<ConfirmDialog />` 负责；不要再用原生 `alert()` / `confirm()`。捕获到的异常用 `utils/helpers.ts` 的 `getErrorMessage(err, fallback)` 取文案，不要写 `catch (err: any)`。
- 响应式一律用 Tailwind 断点（主断点 `md:` = 768px）做「一套 DOM + 纯 CSS」，不要再用 JS 判断窗口宽度渲染两套结构（`useResponsive` 已删除）；触控目标在移动端最小 44px。
- TS 开启 `noUnusedLocals` / `noUnusedParameters` / `verbatimModuleSyntax`，类型导入要写 `import type`。
- 类型定义与后端 JSON 字段严格对齐（snake_case），修改后端返回结构时同步更新 `src/types/`。
- 界面文案为中文。
- `api-cache` 的 Workbox 运行时缓存对 `/api/*` 使用 NetworkFirst、5 分钟过期；调试接口时留意 Service Worker 缓存的影响。

## 5. 环境变量

| 变量 | 默认值 | 说明 |
|------|--------|------|
| `PORT` | `8080` | 监听端口 |
| `DB_PATH` | `data/pocketplay.db` | SQLite 路径 |
| `UPLOAD_DIR` | `data/uploads` | APK 与图标目录（子目录 `apk/`、`icons/`） |
| `JWT_SECRET` | 空 | 为空时按 3.2 节规则从 DB 读取或自动生成 |
| `SITE_NAME` | `PocketPlay` | 仅首次种子，运行时以 DB 为准 |
| `ACCESS_MODE` | `public` | 仅首次种子，运行时以 DB 为准 |
| `TOKEN_EXPIRE_HOURS` | `72` | JWT 有效期 |
| `MAX_UPLOAD_SIZE` | `1073741824` | 上传上限字节数，DB 中 `upload_max_size` 优先 |
| `DEBUG_APK` | `false` | APK 解析调试日志 |

## 6. 常见陷阱

- `pocketplay-server/data/` 整个目录被 gitignore，不要提交数据库或上传文件；也不要在代码中假设它已存在（`main.go` 会 `MkdirAll`）。
- Go 版本以 `go.mod` 与 Dockerfile 为准（1.26），文档已同步。
- `pocketplay-web/` 同时存在 `package-lock.json` 和 `yarn.lock`，Dockerfile 和 Makefile 使用 npm；不要新增第三种包管理器的锁文件。
- CORS 目前是 `*`，middleware 里有 TODO，生产环境收紧需在 `middleware/access.go` 改。
- 后端 SPA 回退与前端 `BrowserRouter` 配套，切换成 hash 路由或改路径前缀都需要两端同时改。
- 分页参数是 `page` / `page_size`（后端默认 1 / 20，上限 100），列表返回 `{ apps, total, page, page_size }`。列表里的 app 是精简结构（前端 `AppSummary`）：只有 `version_count` 和 `display_version`，没有 `versions`；完整版本列表只在 `GET /api/apps/:id`（前端 `AppInfo`）里返回。

## 7. 参考文档

- `docs/DEVELOPMENT_PLAN.md`：需求、数据库、API、部署的完整设计（v2.2）。个别细节（如配置文件方案）已与实现不一致，实现以代码为准。
- `docs/ui/UI_DESIGN_README.md`：设计系统、颜色令牌、各页面布局说明。`docs/ui/selfappstore.pen` 为原型源文件。
- `pocketplay-server/README.md`：后端 API 总览与 curl 示例（注意访问模式取值以代码为准）。
