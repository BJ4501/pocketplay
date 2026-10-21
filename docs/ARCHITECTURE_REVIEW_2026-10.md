# PocketPlay 架构评估与修改方案（2026-10）

- 评估日期：2026-10-21
- 评估对象：`main` 分支 `722cb43`（`pocketplay-server` 4.6k 行 Go、`pocketplay-web` 3.6k 行 TS/TSX、构建与部署配置）
- 评估方式：通读全部源码；本地执行 `go vet ./...`、`go test ./...`、`tsc -b`、`oxlint`；对关键疑点编写一次性探针测试实测（探针已删除，仓库无残留）
- 上一轮审查：`docs/CODE_REVIEW.md`（2026-09-08），其 P0/P1 与 `docs/todo.md` 中 10 项均已落实，本报告不再重复这些内容

---

## 0. 结论摘要

| 维度 | 结论 |
|------|------|
| 整体架构 | **合理**。单进程单二进制 + SQLite + 本地磁盘，与"家庭 NAS 自托管"场景匹配；前后端分层清晰，核心不变量（相对路径存储、落盘路径与 APK 字段解耦）执行到位 |
| 代码质量 | 中上。注释充分、安全意识强；但 **后端缺少 service 层**，`UploadApk` 一个函数 233 行；两套依赖注入方式并存；`utils` 是杂物包 |
| 逻辑漏洞 | 发现 **1 个 P0**（已实测复现）、**4 个 P1**、十余个 P2/P3 |
| 冗余代码 | 约 15 处可直接删除或合并的死代码/重复代码 |
| 测试 | 后端 `services`/`database`/`utils` 有测试；`handlers`/`middleware` **零测试**；前端无测试框架；CI 仅手动触发 |

本地验证结果：`go vet` 通过；`go test ./...` 全部通过（3 个包）；`tsc -b` 零错误；`oxlint` 1 个警告。

**最需要立刻处理的一件事**：`app_versions` 表的唯一索引实际上只建在 `version_code` 单列上（见 §2.1），导致**两个不同应用只要 versionCode 相同就无法同时存在**。这在真实使用中几乎必然触发（大量应用的首个版本 versionCode 都是 1）。

### 修复进度（2026-10-21 更新）

| 阶段 | 状态 | 说明 |
|------|------|------|
| 阶段 0 止血 | ✅ 完成 | 0.1 复合索引 + 历史库修正（`schema_fix_test.go`）；0.2 `MobileSidebar` 全局挂载；0.3 `DeleteVersion` 事务化 + 图标重指，`SetDefaultVersion` 同步应用图标；0.4 `AppIcon` 加载失败兜底，详情页/上传页改用 `AppIcon` |
| 阶段 1 加固 | ✅ 完成（1.9 部分） | 1.1 鉴权查库 + `TokenVersion`（改密码吊销旧 token 并返回新 token）；1.2 `?token=` 仅限图标/下载 GET；1.3 `TRUSTED_PROXIES` + 限流条目回收；1.4 上传错误脱敏、残留文件 409；1.5 `ApiError.status`，仅 401/403 登出；1.6 `useLogout` + `queryClient.clear()`，去掉整页刷新；1.7 详情页默认版本回退；1.8 `useConfirm` 并发保护；1.9 已做站点名校验、空分类过滤、`.apk` 大小写、分页回退、包名不符提醒；1.10 CI push/PR 触发 |
| 阶段 1 遗留 | ⬜ | §2.13 中 `CreateUser` 并发撞唯一索引返回 500、Range 请求重复计数下载量、回退扫描全量解压图片、PNG 签名校验、`SettingsPage` 字符串嗅探、PWA manifest 名称、首屏主题闪烁 |
| 阶段 2 重构 | ⬜ | 详细任务卡见 [`PHASE2_REFACTOR_PLAN.md`](./PHASE2_REFACTOR_PLAN.md)（以该文为准，§5 阶段 2 仅为概要） |
| 阶段 3 测试 | 🔄 | 已新增 `middleware/authenticate_test.go`（鉴权矩阵）、`handlers/versions_test.go`（版本删除/默认版本）；其余未开始 |

端到端验证（真实服务进程 + `curl`）：两个不同应用共用 versionCode 上传均 200、同应用重复 400；`login_required` 下 `POST /users?token=` 401、图标 `?token=` 200；改密码后旧 token 401、新 token 200；伪造随机 XFF 连续错误登录第 6 次起 429。

---

## 1. 架构评估

### 1.1 后端分层现状

```
main.go            启动编排（配置 → 目录 → DB → JWT 密钥 → 种子管理员 → Gin → 优雅关闭）
config/            环境变量加载（非法值直接 Fatal，正确）
routes/            路由注册 + SPA 静态托管
middleware/        CORS / AccessMode / AuthRequired / AdminRequired
handlers/          apps.go（应用+版本+上传）  auth.go（登录+文件下发+设置+用户+种子）
services/          APK 解析（AXML 自研解析器 + arsc）、图标落盘
database/          GORM 初始化、settings 缓存、JWT 密钥解析、存储布局迁移
models/            App / AppVersion / User / Setting
utils/             常量、JWT、Bearer 提取、路径安全、统一响应
```

**做得好的地方**

- 核心不变量清晰且有测试保护：数据库只存相对 `UPLOAD_DIR` 的路径；落盘路径只由 `appID + versionCode` 构成；所有文件操作前过 `ResolveStoragePath` 越界校验。
- 上传流程的安全处理完整：`MaxBytesReader` 提前截断、边写边算 SHA-256、临时目录与正式目录同文件系统保证 `os.Rename` 原子、按包名串行化、事务失败回滚并清理落盘文件。
- APK 解析器只打开一次 ZIP、只解析一次 AXML，按资源 ID 优先匹配属性以兼容混淆包，有基于合成 AXML 的回归测试。
- 启动期配置/密钥/种子管理员的"无硬编码默认值"设计正确。

**结构性问题**

| 编号 | 问题 | 影响 |
|------|------|------|
| A1 | **没有 service 层，业务编排全在 handler**。`UploadApk` 233 行，内含表单解析、落盘、APK 解析、业务校验、事务、文件清理七件事；`DeleteApp`/`DeleteVersion` 的"先删库后删文件"编排也在 handler 里 | 无法对上传/删除流程做单元测试（必须起完整 HTTP 栈）；违反项目编码规范"函数不超过 30 行" |
| A2 | **两套依赖注入并存**：`AppsHandler`/`AuthHandler` 是带 `cfg` 的结构体方法；而 `ServeFile`/`ServeAppIcon`/`GetPublicSettings`/`ListUsers` 等是包级函数，靠 `routes.go:34-37` 把 `cfg` 塞进 `gin.Context`、再 `c.MustGet("config")` 取出 | 阅读者需要记两种模式；`MustGet` 在测试里漏注入会直接 panic |
| A3 | **`handlers/auth.go` 名不副实**：598 行里包含认证、文件下发、系统设置、用户管理、种子数据五类功能 | 定位代码困难；合并冲突概率高 |
| A4 | **`utils` 是杂物包**：`constants.go` 放的是领域常量（角色、设置键名、存储子目录），`jwt.go`/`token.go` 是认证逻辑，`response.go` 是 HTTP 层 | 包依赖方向混乱：`database`、`middleware`、`handlers`、`services` 都依赖 `utils`，任何改动都触发全量重编 |
| A5 | **`database.DB` 全局变量**被 handlers 直接使用 | handler 测试必须真的初始化 SQLite；无法 mock |
| A6 | `AccessModeMiddleware` 与 `AuthRequired` 各自实现一遍"取 token → ParseToken → 写 context"，且前者多接受 `?token=` | 两处逻辑漂移风险（已经漂移：见 §2.4） |

### 1.2 前端分层现状

```
main.tsx / App.tsx      Provider 组装（Query → Jotai → Auth）+ SettingsLoader + 全局 Toast/Confirm
routes.tsx              懒加载路由 + AccessGuard / AuthGuard
contexts/AuthContext    登录态（localStorage 乐观渲染 + /auth/me 校验 + 401 事件）
services/               axios 封装 http<T>、各资源 service、集中 queryKeys
atoms/                  访问模式/站点名（持久化）、主题、搜索、反馈队列
hooks/                  useToast / useConfirm / useDebounce / useOffline / useInstallPwa
layouts/                MainLayout（公开页）/ AdminLayout（后台）
components/ pages/      UI
```

**做得好的地方**

- 服务端状态统一走 TanStack Query，`queryKeys` 集中管理，失效范围明确；客户端状态用 Jotai，边界清楚。
- `http<T>` 把统一响应解包成类型化 Promise，页面里没有 `res.data.data`。
- 一套 DOM + CSS 断点做响应式，没有 JS 判宽度渲染两套结构。
- 反馈统一（Toast/ConfirmDialog），无原生 alert/confirm。

**结构性问题**

| 编号 | 问题 | 影响 |
|------|------|------|
| A7 | **没有 UI 原语组件**。按钮/输入框/卡片的 Tailwind 类名在页面间大段复制（如 `px-4 h-9 text-sm border border-border rounded-lg hover:bg-surface transition-colors` 出现 6+ 次；`flex items-center justify-center min-h-[60vh]` 包裹 Spinner 出现 6 次） | 改一处视觉需要全局搜索替换；风格漂移 |
| A8 | **登出逻辑重复且用整页刷新**：`MainLayout.tsx:25-28` 与 `AppHeader.tsx:35-39` 各写一遍 `logout(); window.location.href = '/'` | 整页刷新丢 SPA 状态；且掩盖了"登出未清 Query 缓存"的问题（见 §2.9） |
| A9 | **后台布局缺少 `MobileSidebar`**：`AppHeader` 的移动端头像按钮会 `setMobileMenuOpen(true)`，但 `AdminLayout` 不渲染 `MobileSidebar` | 后台移动端点头像无反应；之后回到首页侧栏会"莫名其妙"地处于打开状态（见 §2.6） |
| A10 | 无 Prettier/格式化配置：`AppListPage.tsx` 用双引号 + 分号，其余文件单引号无分号 | 风格不一致 |
| A11 | 无任何前端测试 | Guard/AuthContext 这类状态机逻辑无回归保护 |

### 1.3 构建与部署

- Dockerfile 多阶段、非 root、健康检查、`-trimpath -ldflags="-s -w"`，没有问题。
- **CI 只有 `workflow_dispatch`**（`.github/workflows/build.yml:3-4`），push / PR 不触发 lint、vet、test。测试存在但不会自动跑，等于没有门禁。
- `routes.go:121-135` 的 `init()` 按 `../pocketplay-web/dist` → `dist` → `./dist` 探测前端目录：在 `pocketplay-server/` 目录下 `go run .` 会优先命中兄弟目录里**可能过期的** dist，且不可通过环境变量覆盖。

---

## 2. 逻辑漏洞

严重度定义沿用 `CODE_REVIEW.md`：P0 功能不可用/严重安全；P1 数据不一致或明显缺陷；P2 健壮性/可维护性；P3 风格与冗余。

### 2.1 [P0] 版本唯一索引只建在 `version_code` 单列上（已实测）

**位置**：`models/app.go:22-24`

```go
AppID       uint  `json:"app_id" gorm:"index;not null"`
VersionCode int64 `json:"version_code" gorm:"uniqueIndex:idx_app_id_version_code;not null"`
```

GORM 的复合索引要求**每个参与列**都带同名 `uniqueIndex:` 标签。这里只有 `VersionCode` 带，`AppID` 只是普通 `index`，于是 AutoMigrate 生成的实际 DDL 为：

```
CREATE UNIQUE INDEX `idx_app_id_version_code` ON `app_versions`(`version_code`)
CREATE INDEX        `idx_app_versions_app_id`  ON `app_versions`(`app_id`)
```

**实测**：建两个应用 `com.a`、`com.b`，各插入 `versionCode=1` 的版本，第二条失败：

```
UNIQUE constraint failed: app_versions.version_code (2067)
```

**后果**：管理员上传第二个应用时，只要它的 versionCode 与库中任何一个版本相同，就收到 500 "保存失败: 创建版本失败: constraint failed: UNIQUE constraint failed: app_versions.version_code"。versionCode 为 1、2、3 的应用极多，这是**上线即撞**的问题。`UploadApk` 里 `app_id = ? AND version_code = ?` 的业务查重是对的，但被错误的数据库约束兜底打断。

**修复**（两步，缺一不可）：

1. 修正模型标签：

```go
// AppID 与 VersionCode 共同构成复合唯一索引：同一应用内 versionCode 唯一，不同应用可重复
AppID       uint  `json:"app_id" gorm:"uniqueIndex:idx_app_id_version_code,priority:1;not null"`
VersionCode int64 `json:"version_code" gorm:"uniqueIndex:idx_app_id_version_code,priority:2;not null"`
```

2. AutoMigrate **只按名字判断索引是否存在**，不会修正定义错误的已有索引，因此历史库必须显式重建。在 `database.Init` 的 `AutoMigrate` 之前加：

```go
// fixVersionCodeIndex 修正历史库中只覆盖 version_code 单列的错误唯一索引。
// 若索引存在且定义里不含 app_id，则先删除，随后 AutoMigrate 会按新标签重建为复合索引。
func fixVersionCodeIndex() error {
	var indexSQL string
	err := DB.Raw(
		"SELECT sql FROM sqlite_master WHERE type = 'index' AND name = ?",
		"idx_app_id_version_code",
	).Scan(&indexSQL).Error
	if err != nil {
		return err
	}

	if indexSQL == "" || strings.Contains(indexSQL, "app_id") {
		return nil
	}

	log.Println("Dropping legacy single-column unique index idx_app_id_version_code")
	return DB.Migrator().DropIndex(&models.AppVersion{}, "idx_app_id_version_code")
}
```

3. 补测试：`database` 包里加一条"两个应用同 versionCode 可共存、同应用同 versionCode 被拒"的测试，防止回归。

### 2.2 [P1] 删除版本后应用图标悬空

**位置**：`handlers/apps.go:631-676`（`DeleteVersion`），对照 `apps.go:417-422`（上传时把首个带图标版本的 `icon_path` 提升为 `App.IconPath`）

`App.IconPath` 与某个 `AppVersion.IconPath` 指向**同一个文件**。`DeleteVersion` 删除该版本及其图标文件时，没有检查 `app.IconPath == version.IconPath`，之后：

- `ServeAppIcon` 对不存在的文件 `c.File()` → 404；
- 前端 `app.icon_path` 非空 → 渲染 `<img>` → 浏览器显示破图标（`AppIcon` 无 `onError` 兜底）。

**触发路径**：上传 v1（带图标）→ 上传 v2 → 把 v2 设为默认 → 删除 v1。列表页、详情页、后台列表的应用图标全部破损。

**修复**：

```go
// repointAppIconIfNeeded 在删除版本后，若应用图标正指向被删版本的图标，
// 则改指向剩余版本中 versionCode 最大且有图标的版本；没有则清空。
func repointAppIconIfNeeded(tx *gorm.DB, appID uint, deletedIconPath string) error {
	if deletedIconPath == "" {
		return nil
	}

	var app models.App
	if err := tx.First(&app, appID).Error; err != nil {
		return err
	}
	if app.IconPath != deletedIconPath {
		return nil
	}

	var fallback models.AppVersion
	err := tx.Where("app_id = ? AND icon_path <> ''", appID).
		Order("version_code desc").First(&fallback).Error
	newIcon := ""
	if err == nil {
		newIcon = fallback.IconPath
	}
	return tx.Model(&app).Update("icon_path", newIcon).Error
}
```

同时把 `DeleteVersion` 的"查默认版本 → 查数量 → 删除 → 重指图标"放进一个事务（现在是四条独立语句，并发删除两个版本可能把最后一个也删掉）。

顺带建议：`SetDefaultVersion` 时同步把 `App.IconPath` 更新为默认版本的图标，让"应用图标 = 默认版本图标"成为显式规则，而不是"第一个有图标的版本"。

### 2.3 [P1] 删除/降级用户后旧 token 仍然有效

**位置**：`middleware/auth.go:10-35`、`middleware/access.go:82-95`

两处中间件只验签、不查库。`DeleteUser`、`UpdateUserRole`、`ChangePassword` 都不会让已签发的 token 失效，默认有效期 72 小时。后果：

- 被删除的管理员账号，持有的 token 仍能上传/删除应用、创建用户，直到过期；
- 被降级为 `user` 的账号仍以 `admin` 身份通过 `AdminRequired`（它只看 claims 里的 `role`）；
- 修改密码（怀疑泄露时的标准动作）不能踢掉已泄露的会话。

`GetCurrentUser` 查库返回真实状态，但那只影响前端 UI，不影响 API 鉴权。

**修复**（择一，推荐 a）：

a. 在鉴权中间件里按 `claims.UserID` 查一次用户，以**数据库中的角色**覆盖 claims 并在用户不存在时返回 401。SQLite 主键查询开销可忽略；如介意可仿照 `settingsCache` 做一个带 TTL 的用户缓存，在 `DeleteUser`/`UpdateUserRole`/`ChangePassword` 时主动失效。

b. `User` 增加 `TokenVersion int` 字段写进 claims，删除/改角色/改密码时 `+1`，中间件比对不一致即拒绝。

### 2.4 [P1] `?token=` 查询参数被接受用于所有方法的所有 API

**位置**：`middleware/access.go:70-73`

```go
token := utils.ExtractBearerToken(c)
if token == "" {
	token = c.Query("token")
}
```

设计意图是给 `<img>` 和 `<a download>` 这类无法设请求头的 GET 用。但它作用于 `login_required` 模式下**全部** `/api/*` 路由，并把 `user_id/role` 写入 context；`AuthRequired` 看到 context 已有 `user_id` 就直接放行（`auth.go:13-16`）。因此 `POST /api/apps/upload?token=...`、`DELETE /api/users/1?token=...` 全部可行。

风险：URL 里的凭证会进入浏览器历史、Referer、反向代理日志（本项目自身访问日志已剥离 query，但上游代理不一定）。写操作走 URL 凭证没有任何正当需求。

**修复**：只对 `GET` 且路径匹配 `/api/download/`、`/api/apps/:id/icon`、`/api/apps/:id/versions/:vid/icon` 时接受 `?token=`；其余一律只认 `Authorization` 头。

### 2.5 [P1] 登录限流可被 `X-Forwarded-For` 绕过

**位置**：`handlers/auth.go:78`（`c.ClientIP()`）、`main.go:65`（未调用 `SetTrustedProxies`）

Gin 默认信任所有代理（`0.0.0.0/0`），`ClientIP()` 会优先采用 `X-Forwarded-For`。攻击者每次请求随机填一个 XFF，`loginLimiter` 对它就是全新 IP，令牌桶形同虚设，只剩 1 秒固定延迟（对并发爆破无效，代码注释自己也承认这点）。

**修复**：`main.go` 里 `r.SetTrustedProxies(nil)`；若用户确实在反向代理后面，提供 `TRUSTED_PROXIES` 环境变量（逗号分隔 CIDR）。同时 `ipRateLimiter.limiters` map 永不清理，长期运行下随来源 IP 数线性增长，需加定时淘汰（记录 `lastSeen`，每 10 分钟清一次超过 1 小时未活动的条目）。

### 2.6 [P1] 后台移动端：头像按钮打开一个不存在的侧栏

**位置**：`components/AppHeader.tsx:142-160`、`layouts/AdminLayout.tsx`

`AppHeader` 移动端按钮在已登录时 `setMobileMenuOpen(true)`；`MobileSidebar` 只在 `MainLayout` 渲染。在 `/admin/*` 下点击：无任何反馈。随后导航回 `/`，`mobileMenuOpenAtom` 仍为 `true`，侧栏突然弹出。

**修复**：把 `MobileSidebar` 的渲染上移到 `App.tsx`（它本来就是全局覆盖层，和 `Toaster`/`ConfirmDialog` 同级），从 `MainLayout` 移除；或在 `AdminLayout` 也渲染一份。前者更干净。

### 2.7 [P2] 网络抖动会把用户登出

**位置**：`contexts/AuthContext.tsx:56-61`

```ts
.catch(() => {
  localStorage.removeItem('token')
  localStorage.removeItem('user')
  setUser(null)
})
```

`/auth/me` 任何失败（含离线、超时、502）都清除凭证。这是一个 PWA，离线打开是明确支持的场景（有 `useOffline`、`OfflinePage`），结果是：地铁里打开应用 → 被登出 → 恢复网络后要重新输密码。

**修复**：只在 HTTP 401/403 时清除；网络错误保留本地缓存的用户信息，并在 `online` 事件后重试 `/auth/me`。需要 `api.ts` 的拦截器把 `status` 挂到抛出的 Error 上（现在只剩 message 字符串）。

### 2.8 [P2] 详情页与列表页对"无默认版本"的处理不一致

**位置**：`handlers/apps.go:162-175`（列表：默认版本缺失时回退到最大 versionCode）、`pages/AppDetailPage.tsx:60`（详情：`find` 不到就 `undefined`）

列表卡片能显示版本号和下载按钮，点进详情页却没有下载按钮、没有权限列表。`default_version_id` 为 `null` 的情况虽然当前流程下很难出现（首个版本自动设默认、默认版本不可删），但历史数据或直接操作数据库都会造成，且修法很便宜。

**修复**：详情页 `defaultVersion = versions.find(默认) ?? versions[0]`（后端已按 versionCode 倒序返回）。

### 2.9 [P2] 登出不清理 TanStack Query 缓存

**位置**：`contexts/AuthContext.tsx:86-90`、`services/api.ts:28-36`

`logout()` 与 401 处理都只清 localStorage。缓存里的 `/users`、`/apps`（login_required 模式下是受保护数据）仍在内存。当前靠 `window.location.href = '/'` 整页刷新"顺便"清掉；一旦按 A8 去掉整页刷新，这个问题会立刻暴露：换账号登录后短暂看到上一个账号的数据。

**修复**：`logout` 和 `auth:unauthorized` 处理里调用 `queryClient.clear()`（把 `queryClient` 提到模块级导出，或在 `AuthProvider` 内 `useQueryClient()`）。

### 2.10 [P2] 上传失败把内部错误原文返回给客户端

**位置**：`handlers/apps.go:433-434`

```go
utils.InternalError(c, "保存失败: "+txErr.Error())
```

会把 SQL 错误、`os.Rename` 的完整磁盘路径（`文件落盘失败: rename /app/data/uploads/tmp/upload_123.apk ...`）返回给前端。虽然仅管理员可见，仍不应暴露部署路径。`"目标文件已存在"` 这种可操作的业务错误应单独识别返回 409 并给出明确提示，其余返回通用 500，详情只进日志（日志已经打了）。

### 2.11 [P2] `AppIcon` 无加载失败兜底

**位置**：`components/AppIcon.tsx`

任何原因（§2.2、文件被手动删除、磁盘迁移遗漏）导致图标 404，用户都看到浏览器默认破图标。加 `onError` 切换到首字母兜底，是 5 行代码。

### 2.12 [P2] `ConfirmDialog` 并发请求会吞掉前一个 Promise

**位置**：`hooks/useConfirm.ts`、`components/ConfirmDialog.tsx`

第二个 `confirm()` 直接覆盖 `confirmRequestAtom`，第一个请求的 `resolve` 永远不会被调用，`await` 它的调用方永久挂起（对应按钮的 loading 状态不会恢复）。双击"删除"即可触发。

**修复**：写入前若已有 request，先以 `false` resolve 旧的；或 `useConfirm` 返回时若已有打开的对话框直接 resolve(false)。

### 2.13 [P3] 其他小问题

| 位置 | 问题 |
|------|------|
| `handlers/apps.go:702-707` `GetCategories` | 可能返回空字符串分类（`UpdateApp` 允许把分类清空），首页会渲染一个无文字的分类按钮 |
| `handlers/auth.go:375` `UpdateSettings` | `site_name` 未 trim、未限长、允许空串 |
| `handlers/auth.go:439-443` `CreateUser` | 先查后插非原子，并发下撞唯一索引返回 500 而非 400 |
| `handlers/auth.go:251-254` `ServeFile` | 任何 GET（含 Range 分段续传）都 +1 下载量，Android 下载器多段请求会让计数虚高 |
| `services/apk_parser.go:430-437` | 回退扫描对 `res/` 下**每个**图片 `readZipFile` 全量解压到内存只为读宽高；大 APK（上千张图）既慢又吃内存。只需读前 32 字节 |
| `services/apk_parser.go:632` | PNG 宽高读取不校验签名与 IHDR，错名文件读到垃圾值 |
| `components/Pagination.tsx` / `AppListPage.tsx` | 删除最后一页唯一条目后 `page` 不回退，显示"第 3 / 2 页"空列表 |
| `pages/admin/UploadPage.tsx:106-111` | `expectedPackage` 只做提示不做校验；上传完成后包名不符也无任何提醒 |
| `pages/admin/UploadPage.tsx:45` + `handlers/apps.go:231` | 前后端都按大小写敏感判断 `.apk`，`.APK` 被拒 |
| `pages/admin/SettingsPage.tsx:73` | 用 `message.includes('失败')` 判断样式，字符串嗅探；且成功时 `message` 与 toast 双重反馈 |
| `vite.config.ts:15-16` | PWA manifest 的 `name` 硬编码 `PocketPlay`，站点名可配置但安装到桌面的名字不跟随 |
| `atoms/ui.ts:38` | 模块加载时 `applyTheme`，但 `index.html` 没有内联脚本提前设置 `dark` class，首屏仍可能闪白 |

---

## 3. 冗余与死代码清单

以下均已逐项 grep 确认无引用，可直接删除；删除后请跑 `tsc -b` / `go vet` 复核。

### 3.1 后端

| 位置 | 内容 | 处理 |
|------|------|------|
| `handlers/auth.go:597-598` | `var _ = http.StatusOK`（`http` 包已被 `http.StatusTooManyRequests` 真实使用） | 删除 |
| `services/axml.go:199-205` | `manifest()` 的 `if` 两个分支都返回 `d.root`，注释说"不是 manifest 时返回 nil"与实现不符 | 二选一：要么真的返回 `nil`（并检查调用方的 nil 处理），要么删掉 `if` 并改注释 |
| `services/axml.go:331,349` | `styleCount` 读出后 `_ = styleCount` | 删除变量，保留注释说明布局 |
| `services/apk_parser.go:276` | `isTypeMatch` 只用于 debug 日志，不参与匹配决策 | 要么纳入排序优先级（type 匹配者优先），要么删除 |
| `services/apk_parser.go:161` | 注释"阶段 4"，但函数内只有阶段 1、2 | 修正注释 |
| `config/config.go:14-15` | `SiteName`、`AccessMode` 仅在首次建库时作种子，之后永远不被读取；注释已说明但容易被误用 | 保留，但在字段注释中加"**只用于种子，运行时请读 `database.GetSetting`**" |
| `models/app.go:22` | 修复 §2.1 后，`AppID` 单列索引 `idx_app_versions_app_id` 被复合索引前缀覆盖 | 可去掉 `index` 标签（可选） |

### 3.2 前端

| 位置 | 内容 | 处理 |
|------|------|------|
| `src/assets/hero.png`、`react.svg`、`vite.svg`（26 KB） | Vite 模板残留，无引用 | 删除整个 `assets/` 目录 |
| `atoms/ui.ts:3` | `sidebarOpenAtom` 无引用 | 删除 |
| `utils/constants.ts:2-4` | `API_BASE`、`TOUCH_TARGET_MIN` 无引用；`PAGE_SIZE` 有定义但 `HomePage.tsx:13`、`AppListPage.tsx:16` 各自重新定义了本地 `PAGE_SIZE = 20` | 删除前两个；后两处改为 `import { PAGE_SIZE }` |
| `services/api.ts:63` | `export default api` 无引用（各 service 只用 `http`） | 删除 default export |
| `routes.tsx:54` + `pages/OfflinePage.tsx` | `/offline` 路由没有任何入口（Workbox 未配置 `navigateFallback` 到它，代码里无 `navigate('/offline')`） | 要么在 SW 的离线导航回退里真正用上，要么删除页面与路由 |
| `layouts/AdminLayout.tsx:39-51` | `if (!isAdmin)` 无权限分支；所有 `/admin/*` 已被 `routes.tsx:66-69` 的 `<AuthGuard requireAdmin>` 守住，此分支不可达，且与 `AuthGuard.tsx:27-36` 的 UI 完全重复 | 删除 |
| `pages/admin/SettingsPage.tsx:12` | 本地 `type AccessMode` 与 `atoms/settings.ts:4` 重复 | 改为 import |
| `services/apps.ts:9` | 字面量 `'pp-access-mode'` 与 `atoms/settings.ts:6` 的 `STORAGE_KEY` 重复，跨文件靠字符串耦合 | 从 atoms 导出 `readCachedAccessMode()` 供 service 调用 |
| `MainLayout.tsx:25-28`、`AppHeader.tsx:35-39` | 两份相同的 `handleLogout` | 合并进 `AuthContext.logout`（含 `queryClient.clear()` 与 `navigate('/')`） |
| `pages/ChangePasswordPage.tsx:40`、`LoginPage.tsx:22,36` | 手写 `err instanceof Error ? ... : ...`、`(location.state as any)`，而其余页面统一用 `getErrorMessage` 与 `useMutation` | 统一 |
| `types/api.ts:1` | `ApiResponse<T = any>` | 改为 `unknown` |
| 6 处 `<div className="flex items-center justify-center min-h-[60vh]"><Spinner /></div>` | 重复的页面级 loading | 抽 `PageSpinner` 组件 |

---

## 4. 对照项目编码规范

项目规范要求：函数不超过 30 行、所有函数有功能性注释、`try/except` 含错误处理、无 TODO/占位符。

| 项 | 现状 |
|----|------|
| 函数 ≤ 30 行 | 后端**20 个**函数超标（非测试文件），最严重：`UploadApk` 233 行、`extractIconFromZipFallback` 121 行、`resolveIconByKeyMatch` 85 行、`migrateStorageLayout` 73 行、`ParseApk` 71 行、`parseAXMLDoc` 67 行、`main` 65 行。前端页面组件普遍 100-270 行（JSX 组件按惯例可放宽，但 `UploadPage` 275 行应拆 `DropZone` / `UploadResultCard` / `UploadForm`） |
| 函数注释 | 后端大部分有；缺注释的：`config.Load`/`getEnv*`、`NewAppsHandler`/`NewAuthHandler`、`AuthRequired`/`AdminRequired`、`CORSMiddleware` 之外的中间件工厂、`utils/response.go` 全部、`models` 全部结构体。前端 hooks/components 约一半有 |
| TODO/占位符 | 无（好） |
| 错误处理 | 后端几处忽略返回值：`apps.go:110` `query.Count` 未查错、`apps.go:409` `tx.Count` 未查错、`apps.go:572` `Find(&versions)` 未查错、`apps.go:651` `DB.First(&app, appID)` 未查错（若 app 不存在后面会用零值继续）、`apps.go:705` `Pluck` 未查错、`main.go:46-47` `os.MkdirAll` 未查错、`database.go:93` `DB.Create` 未查错 |

---

## 5. 修改方案

按"先止血、再加固、再重构、最后补测试"排序。每阶段末尾给出验收标准。

### 阶段 0：止血（1 天内）

| # | 任务 | 涉及文件 |
|---|------|----------|
| 0.1 | §2.1 复合唯一索引：改标签 + `fixVersionCodeIndex` 迁移 + 测试 | `models/app.go`、`database/database.go`、新增 `database/schema_fix_test.go` |
| 0.2 | §2.6 `MobileSidebar` 上移到 `App.tsx` | `App.tsx`、`MainLayout.tsx` |
| 0.3 | §2.2 `DeleteVersion` 事务化 + 图标重指 | `handlers/apps.go` |
| 0.4 | §2.11 `AppIcon` 加 `onError` 兜底 | `components/AppIcon.tsx` |

验收：两个 versionCode 相同的不同 APK 能先后上传成功；旧库启动后 `sqlite_master` 中索引 DDL 含 `app_id, version_code`；删除默认图标来源版本后应用图标仍正常显示；后台移动端点头像能打开侧栏。

### 阶段 1：安全与一致性加固（1 周）

| # | 任务 | 要点 |
|---|------|------|
| 1.1 | §2.3 鉴权查库 | 在统一的 `authenticate()` 里按 `UserID` 查用户，以库中角色为准；用户不存在 → 401 |
| 1.2 | §2.4 `?token=` 限定 GET 文件路由 | `AccessModeMiddleware` 内按方法 + 路径白名单判断 |
| 1.3 | §2.5 `SetTrustedProxies(nil)` + `TRUSTED_PROXIES` 配置 + 限流 map 淘汰 | `main.go`、`config.go`、`handlers/auth.go` |
| 1.4 | §2.10 上传错误脱敏；`目标文件已存在` 返回 409 | `handlers/apps.go` |
| 1.5 | §2.7 `AuthContext` 区分 401 与网络错误；`api.ts` 的 Error 带 `status` | `api.ts`、`AuthContext.tsx` |
| 1.6 | §2.9 登出/401 时 `queryClient.clear()`；合并两份 `handleLogout`；去掉整页刷新 | `App.tsx`、`AuthContext.tsx`、`MainLayout.tsx`、`AppHeader.tsx` |
| 1.7 | §2.8 详情页默认版本回退 | `AppDetailPage.tsx` |
| 1.8 | §2.12 `ConfirmDialog` 并发保护 | `hooks/useConfirm.ts` |
| 1.9 | §2.13 中 `site_name` 校验、空分类过滤、`.apk` 大小写、分页回退 | 各对应文件 |
| 1.10 | CI 增加 `on: [push, pull_request]` 触发 | `.github/workflows/build.yml` |

验收：删除管理员后其旧 token 调 `POST /api/users` 返回 401；`DELETE /api/users/1?token=xxx` 返回 401；伪造 XFF 连续 10 次错误登录第 6 次起收到 429；断网刷新页面不丢登录态；每次 push 自动跑 lint/vet/test。

### 阶段 2：结构重构（2 周，不改外部行为）

**后端**

1. **拆 `handlers/auth.go`** 为 `auth.go`（登录/me/改密）、`files.go`（下载/图标）、`settings.go`、`users.go`、`seed.go`。
2. **统一依赖注入**：引入一个 `Handlers` 结构体持有 `cfg *config.Config` 与 `db *gorm.DB`，所有 handler 改为其方法；删除 `c.Set("config")` / `c.MustGet("config")`。这同时解决 A2 和 A5（`db` 可在测试中换成临时库）。
3. **抽 service 层**，让 handler 只做"解析请求 → 调 service → 写响应"：
   - `services/upload_service.go`：`ReceiveToTemp(file) (tmpPath, hash, err)` → `ValidateApk(info) error` → `Persist(ctx, UploadInput) (*App, *AppVersion, error)`（含事务、落盘、图标、清理）。`UploadApk` 缩到 30 行以内。
   - `services/app_service.go`：`DeleteApp`、`DeleteVersion`（含图标重指）、`SetDefaultVersion`（含图标同步）。
   - `services/user_service.go`：创建/改角色/删除及"最后一个管理员"规则。
4. **拆 `utils`**：`utils/constants.go` → `models/constants.go`（角色、设置键）+ `storage/layout.go`（子目录、`ApkRelPath`、`ResolveStoragePath`）；`utils/jwt.go` + `token.go` → `auth/` 包；`utils/response.go` → `httpx/response.go`。
5. **中间件去重**：`middleware/authenticate.go` 提供 `authenticate(c, cfg, allowQueryToken bool) (*Claims, error)`，`AccessModeMiddleware` 与 `AuthRequired` 都调它。
6. **长函数拆分**：`extractIconFromZipFallback` 拆为 `collectIconCandidates` + `pickBestCandidate`；`resolveIconByKeyMatch` 拆为 `matchIconFiles` + `pickLargest`；`parseAXMLDoc` 把 `switch` 各分支拆成方法；`main` 拆 `buildServer()` / `runWithGracefulShutdown()`。
7. 前端目录探测改为 `FRONTEND_DIR` 环境变量优先，探测列表作为回退并打日志。

**前端**

1. 新建 `components/ui/`：`Button`（variant: primary/secondary/danger/ghost；size: sm/md/lg）、`Input`、`Textarea`、`Card`、`PageSpinner`、`EmptyState`。替换现有重复类名。
2. `UploadPage` 拆 `DropZone`、`UploadResultCard`、`UploadForm`；`SettingsPage` 用 `useForm` 风格的局部 reducer 替代 4 个 `useState` + `message` 字符串嗅探。
3. 加 Prettier（或 `oxfmt`）配置并一次性格式化；CI 加 `--check`。
4. `AuthContext.tsx` 把 `useAuth` 移到 `hooks/useAuth.ts`，消除 oxlint 的 fast-refresh 警告。
5. 执行 §3.2 全部删除项。

验收：`go test ./...`、`tsc -b`、`oxlint` 零警告；`handlers` 下无函数超过 40 行、`services` 下无函数超过 50 行（给解析器留余量）；`grep -r "MustGet(\"config\")"` 为空。

### 阶段 3：测试补齐（1 周）

| 层 | 目标 |
|----|------|
| 后端 middleware | `httptest` 覆盖：public/login_required × 有无 token × header/query × GET/POST 的矩阵；非 `/api/` 路径放行 |
| 后端 handlers | 用临时 SQLite + `httptest`：上传（合法、重复 versionCode、不同应用同 versionCode、超限、非 APK）、删除版本（默认/最后一个/图标重指）、用户管理（最后一个管理员、删自己） |
| 后端 services | 新增 `upload_service_test.go`，覆盖事务失败后文件清理 |
| 前端 | 引入 Vitest + Testing Library，优先覆盖 `AuthContext`（401 vs 网络错误）、`AccessGuard`/`AuthGuard`、`parsePermissions`、`formatFileSize` |

---

## 6. 不建议做的事

为避免过度设计，以下在当前规模下**不**建议：

- 引入 PostgreSQL / Redis / 消息队列。SQLite WAL + 进程内缓存完全够用，且"零外部依赖、可离线"是产品卖点。
- 把 `services` 再拆成微服务或 gRPC。
- 前端引入状态机库或 Redux。Jotai + TanStack Query 已经足够。
- 为 APK 解析引入 CGO 依赖（如 aapt2）。自研解析器有测试、能处理混淆包，继续维护即可。

---

## 附录 A：验证命令

```bash
# 后端
cd pocketplay-server && go vet ./... && go test ./...

# 前端
cd pocketplay-web && npx tsc -b --noEmit && npx oxlint

# 复现 §2.1（修复前）：在 database 包临时放一个测试，建两个 App 各插 versionCode=1 的版本，
# 第二条 INSERT 报 "UNIQUE constraint failed: app_versions.version_code"
```

## 附录 B：问题索引（按文件）

| 文件 | 条目 |
|------|------|
| `models/app.go` | §2.1 |
| `handlers/apps.go` | §2.2、§2.10、§2.13、§4 错误处理、A1 |
| `handlers/auth.go` | §2.5、§2.13、§3.1、A3 |
| `middleware/access.go`、`middleware/auth.go` | §2.3、§2.4、A6 |
| `main.go` | §2.5、§4 |
| `routes/routes.go` | A2、§1.3 |
| `services/apk_parser.go`、`services/axml.go` | §2.13、§3.1 |
| `utils/*` | A4 |
| `App.tsx`、`layouts/*`、`components/AppHeader.tsx` | §2.6、§2.9、A8、A9 |
| `contexts/AuthContext.tsx` | §2.7、§2.9 |
| `components/AppIcon.tsx` | §2.11 |
| `hooks/useConfirm.ts` | §2.12 |
| `pages/AppDetailPage.tsx` | §2.8 |
| `atoms/*`、`utils/constants.ts`、`services/api.ts`、`src/assets/*` | §3.2 |
| `.github/workflows/build.yml` | §1.3 |
