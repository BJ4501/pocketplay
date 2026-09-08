# PocketPlay 代码架构审查报告

- 审查日期：2026-09-08
- 审查对象：`main` 分支 `e8b373b`（含 `pocketplay-server`、`pocketplay-web`、构建与部署配置）
- 审查方式：通读全部源码；对可疑点在本地编译并启动后端实测（标注"已实测"的条目均经过验证）

## 总体评价

项目整体结构清晰、分层合理，代码注释充分，安全意识明显高于同类个人项目：APK 内不可信字段的路径校验、`EnsureInside` 防目录穿越、JWT 算法白名单、登录失败固定延迟、上传事务回滚、最后一个管理员保护等都做得到位。前端使用了当前主流且轻量的技术栈，语义化颜色令牌和暗色模式设计也很规范。

但存在几个会直接影响可用性或安全性的缺陷，其中有两个属于"上线即出问题"级别：**登录模式下前端根本无法加载**，以及 **Docker 部署默认使用公开的 JWT 密钥**。此外存在若干数据一致性缺陷（同名版本文件互相覆盖、级联删除未生效）、一处会把整个上传文件放入内存的配置错误，以及一批前后端功能对不上的地方（站点名称、上传上限、修改密码）。

严重度定义：

| 级别 | 含义 |
|------|------|
| P0 | 功能不可用或严重安全问题，应立即修复 |
| P1 | 数据不一致、资源风险或明显功能缺陷，近期修复 |
| P2 | 代码质量、健壮性、可维护性问题，排期修复 |
| P3 | 风格、冗余、文档等，顺手修 |

---

## 一、P0 级问题汇总

### P0-1 登录模式下内嵌前端无法访问（已实测）

`middleware/access.go` 的 `AccessModeMiddleware` 以 `r.Use` 注册为全局中间件，在 `login_required` 模式下除三个白名单路径外，对**所有**请求要求 JWT，没有区分 `/api/` 与静态资源：

```go
// middleware/access.go:41
if path == "/api/auth/login" || path == "/api/settings/public" || c.Request.Method == "OPTIONS" {
```

实测切换到 `login_required` 后：

```
GET /              -> 401 {"code":401,"message":"login_required"}
GET /assets/x.js   -> 401 {"code":401,"message":"login_required"}
```

浏览器首次打开站点时不可能携带 Authorization 头，所以 `index.html`、JS、CSS、manifest 全部 401，用户连登录页都看不到。开发时前端由 Vite 单独托管所以没有暴露出来，但 Docker/单二进制部署下登录模式完全不可用。

修复：中间件开头加 `if !strings.HasPrefix(path, "/api/") { c.Next(); return }`；或者把中间件只挂到 `api` 路由组上而不是 `r.Use`。

### P0-2 Docker 部署默认使用公开的 JWT 密钥

`database.ResolveJWTSecret` 的设计是"环境变量为空则随机生成并持久化"，代码里也删掉了硬编码默认值。但 `Dockerfile:33` 和 `docker-compose.yml:17` 又把它填回去了：

```
ENV JWT_SECRET=change-this-secret-in-production
```

由于环境变量非空时优先采用，所有按 README `docker compose up -d` 部署的实例都在用这个写在公开仓库里的密钥。任何人都可以用它伪造 `role=admin` 的 token，直接获得上传/删除/建用户权限。这比"忘记改密钥"更糟，因为随机生成机制被完全绕过了。

修复：从 Dockerfile 和 compose 中删除 `JWT_SECRET` 行，让它走随机生成；在 README 中说明"如需多实例共享 token 才需要显式设置"。

### P0-3 同一 versionName 不同 versionCode 的 APK 互相覆盖文件

落盘路径只用了 `versionName`：

```go
// handlers/apps.go:171
finalPath := filepath.Join(apkDir, fmt.Sprintf("%s.apk", safeVersionName))
// services/apk_parser.go:1395
iconPath := filepath.Join(iconDir, versionName+".png")
```

而版本唯一性约束是 `app_id + version_code`。Android 应用发布中 versionName 不变、versionCode 递增（比如热修复、渠道包）非常常见。上传第二个包时 `os.Rename` 直接覆盖第一个版本的 APK 文件，数据库里两条记录指向同一个文件，旧版本的下载得到的是新包，且 `file_hash`/`file_size` 与实际文件不一致。

修复：路径改用 `versionCode` 或 `versionName-versionCode`，落盘前用 `os.O_EXCL` 或 `os.Stat` 检查是否已存在。

### P0-4 上传上限被设成了内存阈值，1 GiB 文件会整个进内存

```go
// routes/routes.go:33
r.MaxMultipartMemory = cfg.MaxUploadSize   // 默认 1 GiB
```

`MaxMultipartMemory` 不是"允许上传的最大体积"，而是 multipart 表单**在内存中缓存的上限**，超过部分才落到临时文件。设成 1 GiB 意味着单次上传最多占用 1 GiB 内存，两个管理员同时上传 NAS 就可能 OOM。真正的体积限制（`file.Size > maxSize`）发生在整个请求体已经接收完之后，所以超限文件也是先完整传完再被拒。

修复：`MaxMultipartMemory` 设回 32 MiB 左右；在上传 handler 里用 `http.MaxBytesReader(c.Writer, c.Request.Body, maxSize)` 包装请求体，超限时提前中断连接。

---

## 二、后端逐模块审查（`pocketplay-server`）

### 2.1 `main.go` / `config`

| 级别 | 问题 | 位置 |
|------|------|------|
| P1 | `SITE_NAME` 和 `ACCESS_MODE` 环境变量完全无效。`config.Load` 读了它们，但 `database.seedDefaultSettings` 种子用的是 `utils.Default*` 常量，`cfg.SiteName`/`cfg.AccessMode` 在整个代码库中没有任何读取者。README 和 Dockerfile 都在宣传这两个变量。 | `config.go:28-29`, `database.go:47-51` |
| P2 | 使用 `gin.Default()` 且未设置 `GIN_MODE=release`，生产容器一直跑在 debug 模式，每次启动打印路由表和警告。 | `main.go:39` |
| P2 | `r.Run()` 没有 `ReadHeaderTimeout`/`IdleTimeout`，也没有优雅关闭。容器 `docker stop` 时正在进行的上传会被直接掐断且临时文件不会清理。 | `main.go:47` |
| P2 | `getEnvInt` 等在解析失败时静默回退默认值，配置写错（如 `MAX_UPLOAD_SIZE=1G`）不会有任何提示。 | `config.go:43-77` |
| P3 | README 写默认上传上限 100 MB，代码是 1 GiB。 | `README.md:158` |

建议：把 `SiteName`/`AccessMode` 从 `Config` 里删掉（它们是运行时设置不是启动配置），或者让 `seedDefaultSettings(cfg)` 真正用它们做首次种子；配置解析失败改为 `log.Fatalf`。

### 2.2 `database`

| 级别 | 问题 | 位置 |
|------|------|------|
| P1 | **外键级联未生效**。模型上声明了 `constraint:OnDelete:CASCADE`，但 SQLite 的外键约束默认每个连接都是关闭的，glebarez/sqlite 驱动只在迁移期间临时切换 `PRAGMA foreign_keys`，正常查询连接上并未开启。`DeleteApp` 只 `Delete(&app)` 并依赖级联，结果是 `app_versions` 表留下孤儿记录，`ListApps` 不受影响但 `/api/download/:id` 仍能下载"已删除"应用的版本（文件已删所以 404，但计数器照样 +1）。 | `database.go:24`, `handlers/apps.go:419-420` |
| P2 | `AccessModeMiddleware` 每个请求都执行一次 `SELECT * FROM settings WHERE key = ?`，`currentMaxUploadSize`、`GetPublicSettings` 也各查一次。SQLite 在 NAS 机械盘上不算免费，且完全可以缓存。 | `database.go:61` |
| P2 | `SetSetting` 忽略错误返回；`Init` 用 `log.Fatalf` 而不是返回 error，不利于测试。 | `database.go:70` |
| P2 | 没有 WAL 模式和 `busy_timeout`，多个请求同时写（下载计数 + 上传）时可能碰到 `database is locked`。 | `database.go:24` |
| P3 | `Setting` 没有 `CreatedAt`，其他模型都有；无关紧要但不一致。 | `models/setting.go` |

建议：DSN 改为 `dbPath + "?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"`，并且不要依赖级联——在事务里显式删除版本再删应用。给 settings 加一个进程内缓存（`sync.RWMutex` + map），`SetSetting` 时失效即可，这样访问模式切换仍然是即时的。

### 2.3 `models`

| 级别 | 问题 | 位置 |
|------|------|------|
| P2 | `AppVersion.Permissions` 的默认值是 `'[]'`（JSON 数组），但实际写入的是逗号分隔字符串，前端按逗号切分。两种格式并存，一旦有人按注释理解写成 JSON 就会出 bug。 | `models/app.go:31`, `handlers/apps.go:511` |
| P2 | `FilePath`/`IconPath` 存的是**含 `UPLOAD_DIR` 前缀的路径**（如 `data/uploads/apk/...`），而且是相对当前工作目录的。一旦迁移数据目录、修改 `UPLOAD_DIR`、或换个目录启动二进制，所有历史记录的文件全部找不到。 | `handlers/apps.go:171,260` |
| P2 | `size:2000`、`size:64` 等长度约束在 SQLite 上不生效（SQLite 忽略 varchar 长度），而 handler 层也没有校验，`UpdateApp` 可以把 `name` 更新为空字符串或 10 MB 文本。 | `handlers/apps.go:371-384` |
| P3 | `App.DefaultVerID` 没有外键约束，删除版本时也没有把它置空的保护（当前靠"不能删除默认版本"的业务规则挡住）。 | `models/app.go:14` |

建议：数据库只存相对于 `UPLOAD_DIR` 的路径（`apk/<pkg>/<code>.apk`），读取时再拼接；`Permissions` 统一为 JSON 数组（`[]string` 序列化），前端 `JSON.parse`；在 handler 层对 `name`/`description`/`category` 做长度和非空校验。

### 2.4 `middleware`

| 级别 | 问题 | 位置 |
|------|------|------|
| P0 | 登录模式拦截静态资源（见 P0-1）。 | `access.go:36-95` |
| P1 | `?token=` 查询参数会被 `gin.Default()` 的 Logger 原样打进日志（实测日志行包含完整 query string），也会进入 Referer 和浏览器历史。图标 URL 更是在每个 `<img>` 上都带 token。 | `access.go:69-71` |
| P2 | `public` 模式分支里两个 `if` 都是 `c.Next(); return`，注释说"写操作需要认证"但代码没有任何区别，是死代码。写操作实际靠路由组上的 `AuthRequired` 保护，逻辑是对的但注释误导。 | `access.go:49-58` |
| P2 | CORS 是 `*` 且允许 `Authorization` 头。对内网 NAS 影响有限，但结合 `?token=` 就允许任意网页用泄漏的 token 跨域读数据。 | `access.go:17` |
| P2 | `AuthRequired` 与 `AccessModeMiddleware` 各自实现了一遍 Bearer 解析，且错误提示不一致（"login_required" vs "请先登录"）。 | `auth.go:20-37` |
| P2 | 没有任何速率限制。登录失败的 1 秒延迟是 `time.Sleep`，并发请求互不阻塞，对爆破几乎没有减速效果。 | `handlers/auth.go:52,58` |

建议：把 token 提取抽成 `utils.ExtractToken(c)`；下载/图标改用短时效的一次性签名 URL（或单独的 `/api/download/:id?sig=...`），不要复用长效登录 token；给 `/api/auth/login` 加基于 IP 的令牌桶限流（一个 `golang.org/x/time/rate` map 就够）；Gin Logger 换成自定义格式去掉 query。

### 2.5 `routes`

| 级别 | 问题 | 位置 |
|------|------|------|
| P0 | `MaxMultipartMemory` 误用（见 P0-4）。 | `routes.go:33` |
| P1 | `frontendDistPath` 在包 `init()` 里按相对路径探测，二进制放在别的目录启动就找不到前端。同时"单二进制部署"名不副实——Dockerfile 需要单独 `COPY dist`，`make build` 需要手动拷贝 `dist`。设计文档第十一章明确规划的是 `go:embed`，实现没有跟上。 | `routes.go:125-139` |
| P2 | `serveFrontend` 对每个静态请求都 `os.Stat`，且不设缓存头（`index.html` 设了 `no-cache`，但 `/assets/*.js` 这些带 hash 的文件应设 `immutable`）。 | `routes.go:150-172` |
| P3 | `c.Set("config", cfg)` 把配置塞进 context 供包级函数 handler 用，而另一半 handler 用结构体持有 `cfg`。两套注入方式并存。 | `routes.go:30-33` |

建议：新建 `pocketplay-server/web/embed.go`，`//go:embed dist` + `http.FS`，Dockerfile 的第二阶段直接 `COPY --from=frontend-builder dist ./web/dist` 再 `go build`。所有 handler 统一为结构体方法。

### 2.6 `handlers/apps.go`

| 级别 | 问题 | 位置 |
|------|------|------|
| P0 | 同 versionName 覆盖（见 P0-3）。 | `:171` |
| P1 | `DeleteApp`/`DeleteVersion` 都是**先删文件再删数据库记录**，且不在事务内。DB 删除失败时文件已丢，记录还在。顺序应该反过来：事务内删记录，提交成功后再删文件（文件删失败只是泄漏磁盘空间，可以后台清理）。 | `:403-424`, `:487-499` |
| P1 | 分页参数无校验（已实测 `page=0&page_size=-5` 返回 200）。`page=0` 产生负 offset，`page_size=100000` 会把所有 App 连同全部版本一次性拉出来。 | `:40-41` |
| P1 | 上传流程没有并发保护。两个管理员同时上传同一包名，`First(&app)` 都查不到 → 都 `Create` → 第二个撞 `package_name` 唯一索引失败 → 回滚并 `cleanupFiles()`，**把第一个已成功落盘的同路径文件也删了**（路径相同）。 | `:229-247`, `:191-202` |
| P2 | `ListApps` 对列表也 `Preload("Versions")`，每个应用把全部版本（含 permissions 长文本、change_log）都返回。列表页只需要默认版本的 `version_name`/`file_size`。 | `:44-47` |
| P2 | 版本排序按 `created_at desc`，前端把 `versions[0]` 当"最新版"。补传旧版本时它会排在最前面。应按 `version_code desc`。 | `:45-47, 83-85` |
| P2 | `search` 直接拼进 `LIKE '%...%'`，未转义 `%`/`_`（GORM 参数化了所以没有注入，但搜 `100%` 会匹配所有）。 | `:49-52` |
| P2 | 临时文件写在最终目录 `uploads/apk/upload_<ts>.apk` 里，进程崩溃后会残留在正式目录并混在包名目录旁边。 | `:127-129` |
| P2 | SHA-256 在文件落盘后重新读一遍计算。可以在 `SaveUploadedFile` 时用 `io.TeeReader` 顺带算出来，1 GiB 文件少读一次。 | `:205` |
| P2 | `UpdateApp`、`SetDefaultVersion`、`DeleteVersion` 的最终 DB 写入忽略了 error。 | `:383, 448, 499` |
| P2 | `UpdateApp` 更新后返回的 `app` 是更新前的快照（视 GORM 对 map 更新是否回填而定，行为不明确）。应重新查询或直接组装返回。 | `:382-386` |
| P3 | `joinPermissions` 手写字符串拼接，等价于 `strings.Join`。 | `:511-520` |
| P3 | 空分类默认写死中文 `"其他"`，应放到 `utils` 常量并与前端 `PRESET_CATEGORIES` 保持一致。 | `:242` |

建议：把 `UploadApk` 里从"解析 → 校验 → 落盘 → 事务"的一大段抽到 `services/app_service.go` 的 `CreateVersion(ctx, file, meta)`，handler 只做参数绑定和响应，这样才有可能给核心逻辑写单元测试；用包名级别的 `sync.Map` 互斥锁或数据库 `INSERT ... ON CONFLICT` 处理并发；分页限制 `1 <= page`, `1 <= page_size <= 100`。

### 2.7 `handlers/auth.go`

| 级别 | 问题 | 位置 |
|------|------|------|
| P1 | 默认图标 `<UPLOAD_DIR>/default-icon.svg` 在仓库里不存在，Dockerfile 也不创建，所以没有图标的应用请求 `/api/apps/:id/icon` 恒为 404。前端靠 `icon_path` 为空时显示首字母兜底才没暴露。 | `:200, 233` |
| P1 | `GetCurrentUser` 直接回显 JWT claims，不查库。用户被删除或降级后，其 token 在 72 小时内依然有效且仍是 admin。没有任何吊销机制（改密码也不使旧 token 失效）。 | `:77-87` |
| P2 | `SeedAdmin` 密码硬编码 `admin123`。建议支持 `ADMIN_PASSWORD` 环境变量，未设置时随机生成并只在首次启动日志打印一次。 | `:466` |
| P2 | `ChangePassword` 的 `Save` 忽略错误。 | `:121` |
| P2 | `sanitizeFilename` 只删了几个字符，中文文件名没有走 RFC 5987 `filename*=UTF-8''...`，部分浏览器会显示乱码。 | `:131-138, 177` |
| P2 | `UpdateSettings` 的三个字段是"部分成功"语义：`site_name` 已写入后 `access_mode` 校验失败返回 400，但 site_name 已经改了。应先校验全部字段再写。 | `:280-296` |
| P3 | 文件末尾 `var _ = http.StatusOK` 是为了压住未使用 import，直接删掉 import 即可。 | `:477` |
| P3 | 这个文件混装了认证、用户管理、文件服务、系统设置四类 handler，与文件名不符。 | 整个文件 |

建议：拆成 `auth.go`、`users.go`、`files.go`、`settings.go`；JWT 加 `token_version` claim 与用户表字段比对，改密码/改角色/删用户时 +1，即可实现廉价吊销；把 `default-icon.svg` 放进前端 `public/` 由前端处理，后端图标接口在无图标时返回 404 即可。

### 2.8 `services/apk_parser.go`

这是项目技术含量最高的部分，自研 AXML 解析 + 资源表图标解析，多级回退策略合理。问题主要在健壮性和效率：

| 级别 | 问题 | 位置 |
|------|------|------|
| P1 | **用假默认值填充无法解析的字段**：`versionCode` 默认 1、`versionName` 默认 "1.0"、`minSdk` 默认 21、`targetSdk` 默认 33。解析失败的 APK 会以这些伪造值入库，两个解析失败的包会因 versionCode 都是 1 而被判"版本已存在"，用户看到的 SDK 信息也是编的。 | `:1307-1358` |
| P1 | 按属性**名**匹配（`"versionCode"`、`"package"`），但 Android 系统自己是按资源 ID（如 `0x0101021b`）读的。经过资源混淆（AndResGuard、部分加固）的 APK 属性名字符串池可能为空或被改名，此时全部字段解析失败并落到上面的假默认值。AXML 里有 `RES_XML_RESOURCE_MAP` chunk 可以拿到属性资源 ID。 | `:1148-1225` |
| P2 | `parseAXML` 被 `extractPackageName`、`extractVersionCode`、`extractVersionName`、`extractMinSDK`、`extractTargetSDK`、`extractPermissions` 各调一次，字符串池被解析 6 遍；`extractManifestAttribute` 每次又从头扫一遍全部 chunk。`resources.arsc` 在 `ParseApk` 和 `extractIconFromZip` 里各解析一次，ZIP 也被打开两次。 | `:75-150, 159-190` |
| P2 | `debugfAlways` 用 `fmt.Printf` 无条件输出到 stdout，绕过了 `DEBUG_APK` 开关，也绕过了标准 `log`。每次上传都会打 4-5 行到容器日志。 | `:48-50` |
| P2 | `readZipFile` 用 `io.ReadAll` 无上限读取 ZIP 条目。恶意 APK 可以放一个压缩率极高的 `AndroidManifest.xml` 或 `resources.arsc`（zip bomb），解压后几 GB 直接 OOM。 | `:873-880` |
| P2 | `extractPermissions` 扫描字符串池里所有 `android.permission.*` 前缀，无法区分 `<uses-permission>` 与 `<permission>` 声明或 `maxSdkVersion` 限制的权限，也拿不到自定义权限（如 `com.xxx.permission.C2D_MESSAGE`）。 | `:1362-1375` |
| P2 | `SaveIcon` 不管实际格式一律存为 `.png`，但阶段 B/回退阶段允许 `.webp`。浏览器基本会嗅探所以能显示，但 `Content-Type` 是错的。 | `:1395` |
| P3 | `SaveIcon` 是文件系统操作，放在解析器文件里不合适；`IconData` 整块放在 `ApkInfo` 里随处传递。 | `:1385` |

建议：解析一次 AXML 得到结构化的元素树（或至少缓存 `parsedAXML` 和资源 ID → 属性映射），所有字段从同一份结果读取；解析失败的字段用零值并在 handler 层拒绝 `versionCode == 0` 的上传（给出明确错误）；`readZipFile` 用 `io.LimitReader(rc, 64<<20)`；调试输出全部走 `log` 并受 `DEBUG_APK` 控制；用 Go 官方 `testdata/` 放几个真实小体积 APK（含混淆包、webp 图标包、adaptive icon 包）建立回归测试——这是整个后端最值得写测试的模块。

### 2.9 `utils`

| 级别 | 问题 | 位置 |
|------|------|------|
| P2 | `SanitizePathSegment` 限制版本名 ≤ 64 且只允许 `A-Za-z0-9._-`。真实世界 versionName 常见 `1.0.0 (build 123)`、`v2.1-beta+42`、中文等，这些 APK 会被直接拒绝上传（"版本名不合法"）。安全目标是对的，但手段过严——应该把版本名**转义/归一化**成安全文件名，而不是拒绝。 | `path.go:40-54` |
| P2 | `ValidatePackageName` 要求每段以字母开头，但 Java 包名允许下划线开头、允许 `$` 出现在合法 APK 里（少见）。同样建议宽松校验 + 路径用 hash 或 ID。 | `path.go:18` |
| P3 | `response.go` 缺少 `Forbidden`，`AdminRequired` 里直接写 `utils.Error(c, 403, ...)`。 | `response.go`, `middleware/auth.go:49` |

建议：文件路径根本不需要依赖 APK 内字段。用 `apk/<app_id>/<version_id>.apk` 或 `apk/<sha256 前 2 位>/<sha256>.apk`（顺带天然去重），`ValidatePackageName` 只用于业务校验而不用于路径安全，就能同时解决 P0-3、2.3 的路径可移植性、以及此处过严校验三个问题。

---

## 三、前端逐模块审查（`pocketplay-web`）

### 3.1 应用骨架与状态管理（`App.tsx`、`contexts`、`atoms`）

| 级别 | 问题 | 位置 |
|------|------|------|
| P1 | **站点名称设置无效**。后台 `SettingsPage` 可以修改 `site_name`，后端也存了，但前端所有展示位置（`AppHeader`、`MainLayout` footer、`LoginPage`、`InstallPrompt`、`index.html` title、PWA manifest）都用的是硬编码常量 `SITE_NAME = 'PocketPlay'`。`App.tsx` 的 `SettingsLoader` 已经拉取了 `/settings/public`，却只取了 `access_mode`。 | `utils/constants.ts:1`, `App.tsx:14-16` |
| P1 | 登录状态完全信任 `localStorage` 里的 `user` JSON，启动时不调用 `/api/auth/me` 校验。token 过期、用户被删、角色被改，前端都会继续显示登录态和"管理"入口，直到某个请求 401 才被强制跳转。`authService.getMe()` 定义了但从未使用。 | `AuthContext.tsx:25-38`, `services/auth.ts:9` |
| P2 | 状态分散在三处：`AuthContext`（React Context）、Jotai atoms、以及直接读写 `localStorage`（`api.ts`、`apps.ts` 的 `withToken`、`AuthContext`）。token 的读取点有 3 个，登出清理点有 2 个。 | 多处 |
| P2 | `currentPageAtom` 定义了无人使用；`utils/responsive.ts` 整个文件与 `hooks/useResponsive.ts` 功能重复且无人引用。 | `atoms/apps.ts:5`, `utils/responsive.ts` |
| P3 | `AuthContext` 和 Jotai 二选一即可。项目规模下全用 Jotai（`atomWithStorage` 天然支持 localStorage 持久化）最省事。 | — |

建议：`SettingsLoader` 把 `site_name` 写入 atom，`SITE_NAME` 只作为加载前的占位；`AuthProvider` 挂载时若有 token 则调 `/auth/me` 刷新 user，失败则清除；token 读写收敛到一个 `authStorage` 模块。

### 3.2 API 层（`services/`）

| 级别 | 问题 | 位置 |
|------|------|------|
| P1 | 401 处理用 `window.location.href = '/login'` 整页跳转，丢失 SPA 状态和 `from` 位置。且**任何** 401 都触发，包括登录模式下未登录用户访问首页时的正常 401——导致公开→登录模式切换后，首页会先渲染、再请求、再整页刷新到登录页，出现明显闪烁。 | `api.ts:28-35` |
| P2 | 泛型使用不一致：`api.ts` 定义了 `ApiResponse<T>`，但各 service 都手写 `{ code: number; data: T }`，`update`/`delete`/`create` 等则完全没有类型。调用方到处 `res.data.data?.xxx`。 | `services/*.ts` |
| P2 | `withToken` 在 public 模式下也把 token 拼进图标和下载 URL，导致每个 `<img>` 请求都带长效凭证，浏览器缓存 key 也因 token 变化而失效（换个 token 全部图标重新下载）。 | `apps.ts:6-9` |
| P2 | 下载用 `window.open(url, '_blank')`。在 PWA standalone 模式下会跳出到系统浏览器；iOS Safari 弹窗拦截会静默失败。 | `AppCard.tsx:20`, `AppDetailPage.tsx:33` |
| P2 | 30 秒超时对 1 GiB 上传是不够的——axios `timeout` 是整个请求的时限，不是空闲时限。在 NAS 局域网内 1 GiB 大约 10-90 秒，超过 30 秒会报"timeout of 30000ms exceeded"。 | `api.ts:6` |

建议：在 axios 实例上包一层返回 `Promise<T>`（直接 unwrap `data.data`），service 签名变成 `list(): Promise<PaginatedResponse<AppInfo>>`；401 时只清凭证并通过事件/atom 通知 `AuthGuard` 做路由跳转；上传请求单独设置 `timeout: 0`；下载改用 `<a href download>`。

### 3.3 路由与鉴权（`routes.tsx`、`AuthGuard`、`LoginPage`）

| 级别 | 问题 | 位置 |
|------|------|------|
| P2 | `LoginPage` 在**渲染期间**调用 `navigate()`，这是 React 反模式（StrictMode 下会有 "Cannot update a component while rendering a different component" 警告），应改为 `return <Navigate to=... replace />`。 | `LoginPage.tsx:18-22` |
| P2 | 登录模式下没有前端级别的路由守卫：未登录访问 `/` 或 `/app/1` 会先渲染页面、发请求、收 401、再整页跳转。`accessModeAtom` 已经有这个信息，可以在 `AuthGuard`/路由层直接判断。 | `routes.tsx:34-35` |
| P2 | 6 条 admin 路由每条重复写 `<AuthGuard requireAdmin>`，可以用一个带 `<Outlet>` 的布局路由包住。`AdminLayout` 内部又检查了一遍 `isAdmin` 并渲染另一版"无权限"页面（与 `AuthGuard` 的文案略有不同）。 | `routes.tsx:40-87`, `AdminLayout.tsx:41-53` |
| P3 | `catch (err: any)` 出现 10 次；`(location.state as any)` 2 次。可定义 `getErrorMessage(err: unknown)` 工具。 | 多处 |

### 3.4 页面（`pages/`）

| 级别 | 问题 | 位置 |
|------|------|------|
| P1 | **搜索无防抖**。`AppHeader` 每次按键都写 `searchQueryAtom`，`HomePage` 的 `useEffect` 依赖它，于是每个字符都触发一次 `/api/apps` 请求。项目里有 `debounce` 工具但只用在了 resize。 | `HomePage.tsx:20-22`, `AppHeader.tsx:61` |
| P1 | 后台应用列表 `page_size: 100` 硬编码，超过 100 个应用后台就看不到了，且没有任何提示。首页则不传分页参数，只显示后端默认的 20 条，"共 N 个应用"显示的是当前页数量而非 `total`。 | `AppListPage.tsx:21`, `HomePage.tsx:85-86` |
| P1 | 请求失败被 `console.error` 吞掉，界面显示"暂无应用"/"应用不存在"，用户无法区分是真没有还是后端挂了。 | `HomePage.tsx:31-33`, `AppDetailPage.tsx:25-27` 等 |
| P1 | 没有修改密码的界面。README 反复强调"首次登录后请立即修改默认密码"，但前端任何地方都没有入口，`authService.changePassword` 从未被调用。用户只能用 curl。 | `services/auth.ts:13` |
| P2 | 系统设置页只暴露了 `site_name` 和 `access_mode`，后端已支持的 `upload_max_size` 没有 UI；上传页文案写死"最大 1 GB"。 | `SettingsPage.tsx`, `UploadPage.tsx:178` |
| P2 | `SettingsPage` 里 `const [, setSettings] = useState<Settings>(...)` 是只写不读的死状态。 | `SettingsPage.tsx:12` |
| P2 | 所有确认和错误提示用原生 `alert`/`confirm`，与整体 UI 风格割裂，在 PWA standalone 下 iOS 的 alert 标题会显示域名。 | `UploadPage`, `AppListPage`, `UserPage`, `VersionPage`, `EditPage` |
| P2 | 详情页版本列表每一行都显示应用图标而不是版本图标，后端专门做的 `/apps/:id/versions/:vid/icon` 接口前端从未调用。 | `AppDetailPage.tsx:171-176` |
| P2 | `UploadPage` 通过 `document.createElement('input')` 动态创建文件选择器，每次点击都新建一个游离 DOM，且无法用键盘/屏幕阅读器触发。用隐藏的 `<input type="file">` + `<label>` 即可。 | `UploadPage.tsx:163-172` |
| P2 | `VersionPage` 的"上传新版本"跳到通用上传页，没有带上应用信息，用户要自己保证选的 APK 包名一致。 | `VersionPage.tsx:118-123` |
| P2 | `EditPage` 加载失败直接 `navigate('/admin')`，用户不知道发生了什么。 | `EditPage.tsx:29-32` |
| P3 | `AppListPage.tsx` 用双引号加分号，其余文件单引号无分号——没有 Prettier 配置。 | `AppListPage.tsx` |

### 3.5 组件与布局（`components/`、`layouts/`）

| 级别 | 问题 | 位置 |
|------|------|------|
| P2 | 同一段加载 spinner 标记复制了 8 次（`routes.tsx`、`AuthGuard`、`AppGrid`、`AppDetailPage`、`AppListPage`×2、`UserPage`、`VersionPage`）。"应用图标或首字母"兜底逻辑复制了 7 次。应抽 `<Spinner>`、`<AppIcon app size>`。 | 多处 |
| P2 | `AppCard` 是一个 `<Link>`，内部又放了一个 `<button>`，用 `stopPropagation` 阻止冒泡。交互元素嵌套不符合 HTML 规范，键盘导航时 Tab 焦点顺序也会混乱。`AppListItem` 更进一步——右侧"下载"是一个纯装饰 `<div>`，点击整行只会进详情页，移动端用户会以为点了下载。 | `AppCard.tsx:25-74`, `AppListItem.tsx:53-55` |
| P2 | 布局切换靠 JS `isMobile` 三元渲染两套 DOM（`AppGrid`、`AppHeader`、`AppListPage`、`UserPage`），同时又用 Tailwind 的 `md:` 断点。两套机制并存，首帧 SSR 不可能一致（虽然目前无 SSR）。`useResponsive` 在 8 个组件里各自注册 resize 监听。 | 多处 |
| P2 | `animate-slide-in`、`animate-slide-up`、`scrollbar-hide` 三个 class 在 Tailwind 4 核心和 `index.css` 里都没有定义，实际没有任何效果——侧栏和安装提示是瞬间出现的。 | `MobileSidebar.tsx:27`, `InstallPrompt.tsx:13`, `HomePage.tsx:53` |
| P2 | `MobileSidebar` 打开时没有锁定 body 滚动、没有 Escape 关闭、没有焦点陷阱；`AppHeader` 的下拉菜单同样。 | `MobileSidebar.tsx`, `AppHeader.tsx:92-114` |
| P2 | `useInstallPwa` 注册的 `appinstalled` 监听器在 cleanup 中没有移除。 | `useInstallPwa.ts:21-24` |
| P3 | `AdminLayout` 顶部"返回应用商店"条与 `AppHeader` 的 logo 链接功能重复；`AdminLayout` 与 `MainLayout` 各自渲染 `AppHeader` 但只有 `MainLayout` 有离线横幅和 `MobileSidebar`，后台页面在移动端点头像没有反应。 | `AdminLayout.tsx:60-69` |

### 3.6 样式、PWA 与 HTML（`index.css`、`vite.config.ts`、`index.html`）

| 级别 | 问题 | 位置 |
|------|------|------|
| P1 | **PWA 图标不存在**。manifest 声明了 `pwa-192x192.png` 和 `pwa-512x512.png`，`includeAssets` 也列了它们，但 `public/` 里只有 `favicon.svg`、`icons.svg`、`logo.svg`。Chrome 的可安装性检查要求至少一个 192px 和一个 512px 的 PNG 图标，缺失意味着 `beforeinstallprompt` 永远不触发，`InstallPrompt` 组件永远不显示，安装到主屏幕后是默认图标。 | `vite.config.ts:14,23-34`, `public/` |
| P1 | `index.html` 从 Google Fonts CDN 加载 Inter 字体。这是一个 NAS 内网自托管应用，很多部署环境没有外网或访问 Google 很慢；字体请求会阻塞首屏渲染直到超时（`display=swap` 只是让文字先用回退字体显示，`<link rel=stylesheet>` 本身仍是阻塞资源）。PWA 离线模式下也会失败。 | `index.html:7-12` |
| P2 | Workbox 运行时缓存规则 `/^https?:\/\/.*\/api\/.*/` 匹配**所有** API，包括 `/api/download/:id`。默认 `cacheableResponse` 接受 200，所以 Service Worker 会把几百 MB 的 APK 响应塞进 Cache Storage（上限 50 条）。同时 `?token=` 使图标 URL 不同用户各缓存一份。 | `vite.config.ts:38-50` |
| P2 | `index.html` 的 `lang="en"`，而界面全是中文。影响屏幕阅读器发音、浏览器翻译提示、字体回退选择。 | `index.html:2` |
| P2 | 没有 `<meta name="theme-color">`、`apple-touch-icon`、`apple-mobile-web-app-*` 标签，iOS 添加到主屏幕体验差。 | `index.html` |

建议：补齐 PNG 图标（可从 `pocketplay-logo.svg` 导出）；Inter 字体改为自托管（`@fontsource/inter`）或直接用系统字体栈；Workbox 规则改为只匹配 `GET /api/apps*` 和 `/api/settings/public`，并给下载路径显式 `NetworkOnly`。

---

## 四、构建、部署与 CI

| 级别 | 问题 | 位置 |
|------|------|------|
| P0 | Dockerfile / compose 固定 `JWT_SECRET`（见 P0-2）。 | `Dockerfile:33`, `docker-compose.yml:17` |
| P1 | 容器以 root 运行。上传目录、数据库都是 root 拥有，宿主机挂载卷时权限混乱，且存在容器逃逸放大面。应 `adduser -D app && USER app`。 | `Dockerfile:20-40` |
| P2 | CI 只有 `workflow_dispatch` 手动触发，push/PR 不会跑；只做了前端 lint，没有 `go vet`、`go test`、`gofmt` 检查；构建出的 Docker 镜像不推送到任何 registry。这个流水线目前只能证明"能编译"。 | `.github/workflows/build.yml:3` |
| P2 | `pocketplay-web/` 同时存在 `package-lock.json`（248 KB）和 `yarn.lock`（175 KB），CI 用 `npm ci`，本地某人用 yarn。两个锁文件会漂移。 | `pocketplay-web/` |
| P2 | `Makefile` 的 `dev` 目标是 `dev-server dev-web`，两个都是前台阻塞命令，`make dev` 只会启动后端。`build-server` 每次都重新 `npm install`。`.PHONY` 列表也不全。 | `Makefile:12,16-21` |
| P2 | Dockerfile 每次都 `npm install` 而不是 `npm ci`；Go 阶段没有 `-ldflags="-s -w"` 和 `-trimpath`，镜像里带完整调试信息和绝对路径。 | `Dockerfile:6,17` |
| P3 | Dockerfile 用 `golang:1.26-alpine`，`.github` 默认 `1.26`，`go.mod` 是 `1.26.0`，但根 README 写 Go 1.25。 | `README.md:16` |
| P3 | `.dockerignore` 排除了 `docs/` 但没排除 `*.md`、`.github/`、`Makefile`。 | `.dockerignore` |

---

## 五、文档一致性

| 问题 | 位置 |
|------|------|
| 访问模式取值：代码是 `login_required`，根 README 和 server README 写 `login`。 | `README.md:87`, `pocketplay-server/README.md:108-109` |
| server README 多处写"Vue 前端"、"Vue Router History Mode"，实际是 React。 | `pocketplay-server/README.md:112,321` |
| server README 项目结构里写了 `data/default-icon.svg`，实际不存在。 | `pocketplay-server/README.md:43` |
| server README 环境变量表 `JWT_SECRET` 默认值写的是旧的硬编码字符串，`MAX_UPLOAD_SIZE` 写 100MB。 | `pocketplay-server/README.md:152,158` |
| server README 路由表缺 `PUT /api/users/:id/role`。 | `pocketplay-server/README.md:140-142` |
| `pocketplay-web/README.md` 还是 Vite 模板原文。 | `pocketplay-web/README.md` |
| DEVELOPMENT_PLAN 第十一章描述的是 `go:embed` 单二进制和配置文件方案，实现均未采用。 | `docs/DEVELOPMENT_PLAN.md:760-940` |

---

## 六、架构层面的优化建议

以下是超出单点修复、值得作为下一阶段重构目标的方向，按投入产出比排序。

### 6.1 存储路径与 APK 字段解耦（解决 P0-3、2.3、2.9 三组问题）

文件路径改为 `apk/<app_id>/<version_id>.apk`（或按内容哈希 `apk/ab/abcdef....apk`），图标同理。数据库只存相对 `UPLOAD_DIR` 的路径。好处：路径与用户可控字段彻底无关，`ValidatePackageName`/`SanitizePathSegment` 退化为纯业务校验可以放宽；数据目录可以整体迁移；同 versionName 不再冲突；按哈希存储还能天然去重。

### 6.2 `go:embed` 真正实现单二进制

设计文档原本就是这么规划的。`web/embed.go` 里 `//go:embed all:dist`，`routes.serveFrontend` 改用 `http.FS`。Dockerfile 第二阶段 `COPY --from=frontend-builder dist ./web/dist` 后再 `go build`，运行阶段只需要一个文件。`init()` 里的目录探测、Makefile 的 `cp -r dist` 都可以删掉。开发时通过 build tag 或环境变量切回磁盘目录。

### 6.3 抽出 service 层并补测试

目前 handler 直接操作 `database.DB`，业务逻辑（上传流程、删除流程、默认版本规则）与 HTTP 绑定，无法单元测试。建议：

- `services/app_service.go`：`CreateVersion`、`DeleteApp`、`DeleteVersion`、`SetDefaultVersion`
- `services/user_service.go`：用户 CRUD 与"最后一个管理员"规则
- `services/settings.go`：带缓存的设置读写

service 接收 `*gorm.DB`（便于测试时传内存 SQLite `file::memory:`）。第一批测试目标：APK 解析器（用 `testdata/` 真实 APK）、上传并发与冲突、访问模式中间件、删除时的文件与记录一致性。

### 6.4 认证模型补齐

- JWT 加 `ver` claim 对应 `users.token_version`，改密码/改角色/删用户时 +1，中间件比对即可吊销
- 下载和图标不再复用登录 token，改用 `HMAC(secret, version_id + exp)` 的短期签名参数，避免长效凭证进日志和 Referer
- 登录接口加 IP 级令牌桶限流
- 初始管理员密码支持环境变量或随机生成

### 6.5 前端数据层统一

引入 TanStack Query（或至少 SWR）替代各页面手写 `useState + useEffect + try/catch`：自动处理 loading/error/缓存/重试/去重，搜索防抖变成一行 `useDebounce`，上传成功后 `invalidateQueries(['apps'])` 即可刷新列表。配合 axios 包装层返回类型化的 `Promise<T>`，可以删掉所有 `res.data.data?.` 和 `catch (err: any)`。

### 6.6 统一反馈组件

一个 `<Toast>`（或用 `sonner` 这类 2 KB 库）+ 一个 `<ConfirmDialog>` 替换全部 `alert`/`confirm`，一个 `<Spinner>` 和 `<AppIcon>` 替换 8 处和 7 处重复标记，一个 `<EmptyState error?>` 区分"没有数据"与"加载失败"。

---

## 七、修复优先级建议

**第一批（发布前必须）**

1. `AccessModeMiddleware` 放行非 `/api/` 路径（P0-1）
2. 删除 Dockerfile / compose 中的 `JWT_SECRET` 默认值（P0-2）
3. 文件路径改用 versionCode 或 ID，落盘前检查存在性（P0-3）
4. `MaxMultipartMemory` 改为 32 MiB，上传用 `MaxBytesReader`（P0-4）
5. DSN 开启 `foreign_keys`，删除应用改为事务内显式删版本（2.2）
6. 补齐 PWA PNG 图标，Google Fonts 改自托管或系统字体（3.6）

**第二批（近期）**

7. 站点名称接到前端；启动时调用 `/auth/me` 校验登录态（3.1）
8. 搜索防抖；分页参数校验；后台列表分页（3.4、2.6）
9. 补修改密码页面；设置页暴露上传上限（3.4）
10. 删除流程改为先删记录再删文件；补默认图标（2.6、2.7）
11. 解析器去掉伪造默认值，`versionCode` 解析失败拒绝上传；`readZipFile` 限长（2.8）
12. `?token=` 改短期签名；Gin Logger 去掉 query（2.4）
13. 修正全部文档不一致（第五节）

**第三批（重构）**

14. 存储路径与 APK 字段解耦（6.1）
15. `go:embed`（6.2）
16. service 层 + 测试（6.3）
17. 前端数据层与反馈组件统一（6.5、6.6）
18. CI 补 push 触发、`go vet`/`go test`、镜像推送；容器非 root 运行（第四节）
