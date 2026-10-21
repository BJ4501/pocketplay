# 阶段 2 结构重构实施手册

- 编写日期：2026-10-21
- 基线提交：`ff56b00`（阶段 0/1 已完成，见 `docs/ARCHITECTURE_REVIEW_2026-10.md` 顶部进度表）
- 读者：执行重构的 Agent。本文自包含，按任务卡逐张执行即可；动手前请先通读 §0 与 §1
- 背景问题编号（A1–A11、§2.x、§3.x）指向 `ARCHITECTURE_REVIEW_2026-10.md`

---

## 0. 执行须知（每张任务卡都适用）

### 0.1 头号原则：行为不变

阶段 2 是**纯结构重构**。除任务卡里明确标注「行为变更」的条目外，必须保证：

1. **HTTP 契约不变**：路由路径与方法、请求字段、响应 JSON 字段名与结构、HTTP 状态码、**错误文案逐字不变**（§1.3 列出了全部现有文案）。前端 `src/types/` 不应因后端重构而改动。
2. **数据库结构不变**：不新增/删除列，不改索引。`AutoMigrate` 的输入模型字段不动。
3. **磁盘布局不变**：`apk/<appID>/<versionCode>.apk`、`icons/<appID>/<versionCode><ext>`、`tmp/upload_*.apk`。
4. **前端可见行为不变**：页面结构、文案、交互、路由不变；只换实现方式。

如果在重构中发现 bug，**不要顺手修**：记到 `ARCHITECTURE_REVIEW_2026-10.md` 的进度表「阶段 1 遗留」行，另开任务处理。重构提交和修复提交混在一起，回归时无法二分定位。

### 0.2 项目约定（摘自 `agents.md` 与用户规则，违反会被打回）

- 代码（标识符、字符串常量以外的一切）用英文；**注释用中文**；错误提示文案用中文。
- **每个函数不超过 30 行**（函数签名行到右花括号行，含空行与注释）。阶段 2 的验收以此为准，APK 解析器例外见 B7。
- 每个函数必须有功能性注释，说明输入、输出与作用；新建的包/文件要有包级或文件级注释。
- Go：提交前 `gofmt -w .`（CI 卡口）；文件内用 `// ====` 分隔线划分区块。
- 前端：只用 `yarn`（**严禁** `npm install`，会破坏 `yarn.lock` 冻结安装）；类型导入写 `import type`；不引入 Redux/Zustand；样式只用 Tailwind 语义令牌。
- 所有响应仍走 `utils.Success` / `utils.Error` 系列（迁移后的新位置见 B3），不直接 `c.JSON`（中间件 401 例外）。
- 不要新建 `AGENT.md`（与 `agents.md` 在大小写不敏感文件系统上冲突）。

### 0.3 每张卡的通用验收命令

```bash
# 后端（在 pocketplay-server/ 下）
gofmt -l .            # 必须无输出
go vet ./...
go test -count=1 ./...

# 前端（在 pocketplay-web/ 下）
yarn build            # 含 tsc -b
yarn lint             # oxlint
```

涉及上传/下载/鉴权的卡，额外执行 §1.4 的端到端冒烟脚本。

### 0.4 提交规范

- 一张任务卡 = 一个提交（大卡可拆，但每个提交都必须独立通过 §0.3）。
- 提交信息格式沿用仓库历史：`[REFACTOR] <中文摘要>`，正文列要点。纯删除用 `[CLEAN]`，文档用 `[DOC]`。
- **纯移动的提交里不要夹带逻辑改动**：例如 B1 只移动函数、不改函数体，这样 `git diff --color-moved` 能一眼看出是搬家。

### 0.5 任务依赖与推荐顺序

```mermaid
flowchart LR
  B1["B1 拆 handlers/auth.go"] --> B2["B2 统一依赖注入"]
  B3["B3 拆 utils 包"] --> B2
  B2 --> B4["B4 service 层：用户"]
  B2 --> B5["B5 service 层：应用/版本"]
  B5 --> B6["B6 service 层：上传"]
  B2 --> B7["B7 长函数拆分"]
  B2 --> B8["B8 中间件与路由整理"]

  F1["F1 删除死代码"] --> F2["F2 引入格式化"]
  F2 --> F3["F3 UI 原语组件"]
  F3 --> F4["F4 页面替换原语"]
  F4 --> F5["F5 页面拆分与整理"]
  F2 --> F6["F6 认证模块文件拆分"]

  D1["D1 文档同步"]
```

- 后端链路与前端链路**互不依赖**，可以由两个 Agent 并行。
- 后端顺序：**B1 → B3 → B2 → (B4、B5 可并行) → B6 → B7、B8**。B3 放在 B2 之前，是为了让 B2 的大量签名改动一次到位，避免引用路径改两遍。
- 前端顺序：**F1 → F2 → F6 → F3 → F4 → F5**。
- D1 在全部完成后执行，也可以每张卡顺手更新 `agents.md` 对应段落。

---

## 1. 基线快照（重构前必读）

### 1.1 后端文件规模

| 文件 | 行数 | 说明 |
|------|------|------|
| `handlers/apps.go` | 824 | 应用列表/详情/上传/编辑/删除/版本管理/分类 |
| `handlers/auth.go` | 672 | 登录限流、登录、me、改密码、文件下发、设置、用户管理、种子管理员 |
| `services/apk_parser.go` | 811 | APK 解析编排、图标多级回退 |
| `services/axml.go` | 456 | 自研 AXML 解析器 |
| `database/database.go` | 180 | 初始化、索引修正、settings 缓存 |
| `routes/routes.go` | 171 | 路由注册 + SPA 托管 |
| `database/storage_migrate.go` | 155 | v1 → v2 存储布局迁移 |
| `utils/path.go` | 141 | 包名/版本名校验、存储路径、越界校验 |
| `main.go` | 116 | 启动编排 |

### 1.2 超过 30 行的函数（非测试代码，共 28 个）

| 行数 | 位置 | 处理任务卡 |
|------|------|-----------|
| 229 | `handlers/apps.go` `UploadApk` | B6 |
| 121 | `services/apk_parser.go` `extractIconFromZipFallback` | B7 |
| 85 | `services/apk_parser.go` `resolveIconByKeyMatch` | B7 |
| 73 | `database/storage_migrate.go` `migrateStorageLayout` | B7 |
| 71 | `services/apk_parser.go` `ParseApk` | B7 |
| 68 | `main.go` `main` | B8 |
| 67 | `services/axml.go` `parseAXMLDoc` | B7 |
| 62 | `handlers/apps.go` `UpdateApp` | B5 |
| 55 | `handlers/apps.go` `ListApps` | B5 |
| 51 | `services/apk_parser.go` `resolveIconFromArsc` | B7 |
| 50 | `handlers/apps.go` `DeleteApp` | B5 |
| 46 | `handlers/auth.go` `UpdateUserRole` | B4 |
| 45 | `services/apk_parser.go` `getImageDimensions` | B7 |
| 43 | `handlers/apps.go` `summarizeApps` | B5 |
| 41 | `services/apk_parser.go` `stripNinePatchBorder` | B7 |
| 41 | `handlers/auth.go` `ChangePassword` | B4 |
| 40 | `handlers/auth.go` `UpdateSettings` | B2（顺带） |
| 39 | `services/axml.go` `parseStringPool` | B7 |
| 39 | `middleware/access.go` `AccessModeMiddleware` | B8 |
| 39 | `handlers/auth.go` `CreateUser` | B4 |
| 39 | `database/storage_migrate.go` `relocate` | B7 |
| 38 | `handlers/auth.go` `Login` | B4 |
| 37 | `handlers/auth.go` `ServeFile` | B2（顺带） |
| 35 | `handlers/auth.go` `SeedAdmin` | B4 |
| 34 | `services/axml.go` `parseStartElement` | B7 |
| 34 | `handlers/auth.go` `DeleteUser` | B4 |
| 31 | `routes/routes.go` `Setup` | B8 |
| 31 | `routes/routes.go` `serveFrontend` | B8 |

统计脚本（重构后复跑，验收用）：

```bash
cd pocketplay-server
for f in $(find . -name '*.go' -not -name '*_test.go'); do
  awk -v F="$f" '/^func /{n=$0;s=NR} /^}/{if(n!=""){if(NR-s>30)printf "%4d %s:%d %s\n",NR-s,F,s,n;n=""}}' "$f"
done | sort -rn
```

> 该脚本只识别顶格 `func` 与顶格 `}`，闭包与方法内的匿名函数不单独计数。闭包同样需要遵守 30 行上限（如事务回调），人工检查。

### 1.3 现有错误文案（必须逐字保留）

服务层重构后，以下"错误 → 状态码 + 文案"的对应关系必须保持。B4/B5/B6 的错误映射表据此编写。

**应用与版本**（`handlers/apps.go`）

| 场景 | 状态 | 文案 |
|------|------|------|
| 列表查询/计数失败 | 500 | 获取应用列表失败 |
| 列表补版本信息失败 | 500 | 获取版本信息失败 |
| `:id` 非数字 | 400 | 无效的应用ID |
| `:versionId` 非数字 | 400 | 无效的版本ID |
| 应用不存在 | 404 | 应用不存在 |
| 版本不存在 | 404 | 版本不存在 |
| 编辑：请求体非法 | 400 | 无效的请求参数 |
| 编辑：名称为空 | 400 | 应用名称不能为空 |
| 编辑：名称超长 | 400 | 应用名称过长（最多 255 字符） |
| 编辑：描述超长 | 400 | 应用描述过长（最多 2000 字符） |
| 编辑：分类超长 | 400 | 分类过长（最多 64 字符） |
| 编辑：写库失败 | 500 | 更新应用失败 |
| 编辑：回读失败 | 500 | 读取更新结果失败 |
| 删除应用：读版本失败 | 500 | 读取版本列表失败 |
| 删除应用：事务失败 | 500 | 删除应用失败 |
| 删除默认版本 | 400 | 不能删除默认版本，请先设置其他版本为默认 |
| 删除最后一个版本 | 400 | 不能删除最后一个版本 |
| 设置默认版本失败 | 500 | 设置默认版本失败 |
| 删除版本失败 | 500 | 删除版本失败 |
| 分类查询失败 | 500 | 获取分类失败 |

**上传**（`UploadApk`）

| 场景 | 状态 | 文案 |
|------|------|------|
| 请求体超过上限 / 文件超过上限 | 400 | `文件大小超过限制（最大%dMB）` |
| 未选文件 | 400 | 请选择APK文件 |
| 扩展名不是 .apk（大小写不敏感） | 400 | 只支持.apk文件 |
| 创建 tmp 目录失败 | 500 | 创建上传目录失败 |
| 创建临时文件失败 | 500 | 创建临时文件失败 |
| 写临时文件失败 | 500 | 文件保存失败 |
| 解析失败 | 400 | `APK解析失败: %v` |
| 无包名 | 400 | 无法提取APK包名，文件可能不是合法的APK |
| versionCode ≤ 0 | 400 | 无法解析APK版本号（versionCode），文件可能已加固或损坏 |
| versionName 为空 | 400 | 无法解析APK版本名（versionName），文件可能已加固或损坏 |
| 包名非法 | 400 | `包名不合法: <ValidatePackageName 的错误文案>` |
| 版本名非法 | 400 | `版本名不合法: <NormalizeVersionName 的错误文案>` |
| 同应用 versionCode 重复 | 400 | `该版本已存在（versionCode=%d）` |
| 目标位置有残留文件 | 409 | 存储目录中已有同名残留文件，请清理服务器上的残留文件后重试 |
| 其他事务错误 | 500 | 保存失败，请查看服务端日志 |

**认证、用户、设置、文件**（`handlers/auth.go`）

| 场景 | 状态 | 文案 |
|------|------|------|
| 登录限流 | 429 | 登录尝试过于频繁，请稍后再试 |
| 登录请求体非法 | 400 | 请输入用户名和密码 |
| 用户不存在 / 密码错误（均延迟 1 秒） | 401 | 用户名或密码错误 |
| 签发 token 失败 | 500 | 生成Token失败 |
| `/auth/me` 用户不存在 | 401 | 用户不存在或已被删除 |
| 改密码请求体非法 | 400 | 新密码至少6位 |
| 改密码用户不存在 | 404 | 用户不存在 |
| 旧密码错误 | 400 | 旧密码错误 |
| bcrypt 失败 | 500 | 密码加密失败 |
| 保存新密码失败 | 500 | 保存新密码失败 |
| 下载：文件路径越界 | 400 | 非法文件路径 |
| 下载：磁盘文件缺失 | 404 | 文件不存在 |
| 图标：无图标 | 404 | 无图标 |
| 图标：路径越界 | 400 | 非法图标路径 |
| 设置：请求体非法 | 400 | 无效的请求参数 |
| 设置：校验失败 | 400 | `normalizeSettingsRequest` 返回的文案（站点名称不能为空 / 站点名称过长（最多 64 个字符） / 访问模式只能是 public 或 login_required / 上传上限必须在 1 字节 ~ 10 GiB 之间） |
| 设置：写入失败 | 500 | 保存站点名称失败 / 保存访问模式失败 / 保存上传上限失败 |
| 用户列表失败 | 500 | 获取用户列表失败 |
| 建用户请求体非法 | 400 | 用户名至少3位，密码至少6位 |
| 角色非法 | 400 | 角色只能是 admin 或 user |
| 用户名已存在 | 400 | 用户名已存在 |
| 建用户写库失败 | 500 | 创建用户失败 |
| `:id` 非数字 | 400 | 无效的用户ID |
| 改角色请求体非法 | 400 | 请提供角色 |
| 目标用户不存在 | 404 | 用户不存在 |
| 降级自己 | 400 | 不能修改自己的管理员角色 |
| 降级最后一个管理员 | 400 | 不能降级最后一个管理员 |
| 改角色写库失败 | 500 | 修改角色失败 |
| 删除自己 | 400 | 不能删除自己 |
| 删除最后一个管理员 | 400 | 不能删除最后一个管理员 |
| 删除用户写库失败 | 500 | 删除用户失败 |

**中间件**：`AccessModeMiddleware` 401 文案固定为 `login_required`；`AuthRequired` 401 文案由 `authErrorMessage` 决定（请先登录 / 登录状态已失效，请重新登录 / 登录已过期，请重新登录）；`AdminRequired` 403 文案「需要管理员权限」。

### 1.4 端到端冒烟脚本

后端没有覆盖完整上传链路的自动化测试，涉及 B2/B4/B5/B6/B8 的卡必须跑一次以下脚本，结果与注释一致才算通过。

```bash
cd pocketplay-server
E2E=/tmp/pp-e2e && rm -rf $E2E && mkdir -p $E2E
GEN_FIXTURE_APK=$E2E/a.apk GEN_FIXTURE_PACKAGE=com.alpha.app go test ./services/ -run TestGenerateFixtureAPK -count=1
GEN_FIXTURE_APK=$E2E/b.apk GEN_FIXTURE_PACKAGE=com.beta.app  go test ./services/ -run TestGenerateFixtureAPK -count=1
go build -o $E2E/server . && cd $E2E
PORT=18080 ADMIN_PASSWORD=admin12345 ./server > server.log 2>&1 &
sleep 2; B=http://localhost:18080/api
T=$(curl -s -X POST $B/auth/login -H 'Content-Type: application/json' \
  -d '{"username":"admin","password":"admin12345"}' | python3 -c 'import sys,json;print(json.load(sys.stdin)["data"]["token"])')
H="Authorization: Bearer $T"
curl -s -o /dev/null -w "upload a        %{http_code}  (200)\n" -H "$H" -F file=@a.apk $B/apps/upload
curl -s -o /dev/null -w "upload b        %{http_code}  (200)\n" -H "$H" -F file=@b.apk $B/apps/upload
curl -s              -w "  dup a %{http_code} (400 该版本已存在)\n" -H "$H" -F file=@a.apk $B/apps/upload
curl -s -o /dev/null -w "list            %{http_code}  (200)\n" "$B/apps?page=1&page_size=20"
curl -s -o /dev/null -w "detail          %{http_code}  (200)\n" $B/apps/1
curl -s -o /dev/null -w "icon            %{http_code}  (200)\n" $B/apps/1/icon
curl -s -o /dev/null -w "download        %{http_code}  (200)\n" $B/download/1
curl -s -o /dev/null -w "categories      %{http_code}  (200)\n" $B/apps/categories
curl -s -o /dev/null -w "edit            %{http_code}  (200)\n" -X PUT -H "$H" -H 'Content-Type: application/json' -d '{"name":"改名"}' $B/apps/1
curl -s              -w "  del last ver %{http_code} (400 不能删除默认版本)\n" -X DELETE -H "$H" $B/apps/1/versions/1
curl -s -o /dev/null -w "create user     %{http_code}  (200)\n" -X POST -H "$H" -H 'Content-Type: application/json' -d '{"username":"bob","password":"123456"}' $B/users
curl -s              -w "  del self %{http_code} (400 不能删除自己)\n" -X DELETE -H "$H" $B/users/1
curl -s -o /dev/null -w "settings        %{http_code}  (200)\n" -X PUT -H "$H" -H 'Content-Type: application/json' -d '{"access_mode":"login_required"}' $B/settings
curl -s -o /dev/null -w "anon list       %{http_code}  (401)\n" $B/apps
curl -s -o /dev/null -w "query-token POST %{http_code} (401)\n" -X POST "$B/users?token=$T" -H 'Content-Type: application/json' -d '{"username":"x","password":"123456"}'
curl -s -o /dev/null -w "query-token icon %{http_code} (200)\n" "$B/apps/1/icon?token=$T"
curl -s -o /dev/null -w "delete app      %{http_code}  (200)\n" -X DELETE -H "$H" $B/apps/2
kill %1; cd - >/dev/null; rm -rf $E2E
```

---

## 2. 后端任务卡

### B1 拆分 `handlers/auth.go`（纯移动）

**目标**：解决 A3。按职责把 672 行的 `auth.go` 拆成 5 个文件，函数体一个字不改。

**目标文件布局**

| 新文件 | 移入内容 |
|--------|----------|
| `handlers/auth.go`（保留） | `loginFailureDelay`、`limiterEntry`、`ipRateLimiter` 及其方法、`loginLimiter`、`AuthHandler`、`NewAuthHandler`、`LoginRequest`、`Login`、`issueToken`、`GetCurrentUser`、`ChangePasswordRequest`、`ChangePassword` |
| `handlers/files.go` | `sanitizeFilename`、`contentDisposition`、`downloadFileName`、`ServeFile`、`ServeAppIcon`、`ServeVersionIcon` |
| `handlers/settings.go` | `GetPublicSettings`、`UpdateSettingsRequest`、`uploadMaxSizeUpperBound`、`maxSiteNameLen`、`normalizeSettingsRequest`、`UpdateSettings` |
| `handlers/users.go` | `ListUsers`、`CreateUserRequest`、`CreateUser`、`UpdateUserRoleRequest`、`UpdateUserRole`、`DeleteUser` |
| `handlers/seed.go` | `SeedAdmin` |

同理把 `handlers/apps.go` 中版本管理相关的部分移到 `handlers/versions.go`：`errVersionNotFound` 等三个错误变量、`parseAppVersionIDs`、`findAppVersion`、`writeVersionError`、`SetDefaultVersion`、`DeleteVersion`、`deleteVersionTx`、`repointAppIcon`。上传相关移到 `handlers/upload.go`：`packageUploadLocks`、`lockPackageUpload`、`UploadApk`、`errVersionExists`、`errStaleFileExists`、`writeUploadError`、`currentMaxUploadSize`、`saveAndHash`、`encodePermissions`。

**步骤**

1. 新建文件，每个文件顶部写一行文件级中文注释说明职责。
2. 剪切粘贴函数，调整各文件的 `import`（`goimports` 或手工）。
3. `gofmt -w . && go build ./... && go test ./...`。
4. 用 `git diff --color-moved=zebra --stat` 自查：除 import 与文件头注释外不应有新增行。

**验收**：§0.3 通过；`handlers/` 下无文件超过 350 行；`git diff --color-moved` 显示几乎全部是移动。

**风险**：无。

---

### B3 拆分 `utils` 包

**目标**：解决 A4。`utils` 里混着领域常量、存储布局、认证、HTTP 响应四类东西，按归属拆开。

**目标结构**

| 现位置 | 迁往 | 新标识符 | 理由 |
|--------|------|----------|------|
| `utils/constants.go` 的 `RoleAdmin`、`RoleUser` | `models/user.go` | `models.RoleAdmin`、`models.RoleUser` | 是 `User.Role` 字段的取值域 |
| `utils/constants.go` 的 `AccessModePublic`、`AccessModeLoginRequired` | `models/setting.go` | `models.AccessModePublic`、`models.AccessModeLoginRequired` | 是 `access_mode` 设置的取值域 |
| `utils/constants.go` 的 `Setting*` 键名、`Default*` 默认值 | `database/settings_keys.go`（新文件） | `database.SettingAccessMode` 等，名字不变只换包 | settings 的读写（`GetSetting`/`SetSetting`/种子）都在 `database` 包 |
| `utils/constants.go` 的 `ApkSubDir`、`IconSubDir`、`TmpSubDir` | 新包 `storage`，文件 `storage/layout.go` | `storage.ApkSubDir` 等 | 存储布局独立成包 |
| `utils/path.go` 的 `ApkRelPath`、`IconRelPath`、`ResolveStoragePath`、`EnsureInside` | `storage/layout.go` | 名字不变 | 同上；`agents.md` §4.1 已指出 `utils/path.go` 名不副实 |
| `utils/path.go` 的 `ValidatePackageName`、`NormalizeVersionName`、`pkgSegmentRegex`、`maxVersionNameLen` | `storage/names.go` | 名字不变 | 校验不可信 APK 字段，与存储安全同源 |
| `utils/path_test.go` | `storage/layout_test.go` | — | 随代码迁移 |
| `utils/jwt.go`、`utils/token.go` | **保留在 `utils`** | — | 规模小，单独成包收益不大 |
| `utils/response.go` | **保留在 `utils`** | — | 全项目统一入口，改名代价大 |

迁移后 `utils` 只剩 `jwt.go`、`token.go`、`response.go`，在包注释里写明「只放与 HTTP/认证相关的通用工具」。

**依赖方向约束**（迁移后必须满足，可用 `go list -deps` 检查）

- `models` 不依赖任何项目内包。
- `storage` 只依赖标准库。
- `database` 依赖 `config`、`models`、`storage`。
- `services` 依赖 `models`、`storage`、`database`（仅 B4–B6 后），**不依赖** `handlers`、`middleware`、`gin`。
- `handlers` 依赖以上全部 + `utils` + `gin`。

**步骤**

1. 建 `storage` 包，移动代码与测试，包注释写明「数据目录布局与路径安全；所有磁盘路径必须经由本包生成与解析」。
2. 移动常量到 `models` 与 `database`。
3. 全局替换引用（`rg -l 'utils\.(Role|AccessMode|Setting|Default|ApkSubDir|IconSubDir|TmpSubDir|ApkRelPath|IconRelPath|ResolveStoragePath|EnsureInside|ValidatePackageName|NormalizeVersionName)'`），注意测试文件也要改。
4. 删除 `utils/constants.go`、`utils/path.go`。

**验收**：§0.3 通过；`rg 'utils\.(Role|AccessMode|Setting|Default|.*SubDir|.*RelPath|ResolveStoragePath|EnsureInside|ValidatePackageName|NormalizeVersionName)'` 无结果；`go list -deps ./storage | grep pocketplay-server` 只有 `pocketplay-server/storage` 自己。

**风险**：低。纯重命名，编译器会找出所有遗漏。

---

### B2 统一依赖注入

**目标**：解决 A2、A5。去掉 `c.Set("config")` / `c.MustGet("config")` 与 handler 对全局 `database.DB` 的直接引用，所有 handler 统一成一个结构体的方法。

**设计**

```go
// handlers/handler.go

// Handler 持有全部 HTTP handler 共享的依赖；各业务文件中的 handler 都是它的方法。
// 依赖显式注入而非读全局变量，测试时可以换成临时数据库。
type Handler struct {
	cfg *config.Config
	db  *gorm.DB
}

// New 创建 Handler。cfg 与 db 都不能为 nil。
func New(cfg *config.Config, db *gorm.DB) *Handler {
	return &Handler{cfg: cfg, db: db}
}
```

- 删除 `AppsHandler`、`AuthHandler`、`NewAppsHandler`、`NewAuthHandler`；把所有包级 handler 函数（`ServeFile`、`ServeAppIcon`、`ServeVersionIcon`、`GetPublicSettings`、`UpdateSettings`、`ListUsers`、`CreateUser`、`UpdateUserRole`、`DeleteUser`）改为 `(h *Handler)` 方法。
- handler 内 `database.DB` → `h.db`；`c.MustGet("config").(*config.Config)` → `h.cfg`。
- **例外**：`database.GetSetting` / `database.SetSetting` 继续用全局（它们带进程内缓存，属于 `database` 包的内部状态），不在本卡改造。
- 登录限流器 `loginLimiter` 从包级变量改为 `Handler` 字段 `loginLimiter *ipRateLimiter`，在 `New` 中初始化，便于测试隔离。
- `downloadFileName(version)` 内部查库改为接收 `db *gorm.DB` 参数，或改为 `(h *Handler)` 方法。
- 中间件签名改为显式接收 db：`AuthRequired(cfg *config.Config, db *gorm.DB)`、`AccessModeMiddleware(cfg *config.Config, db *gorm.DB)`，`authenticate(c, db, secret, allowQueryToken)`。
- `routes.Setup(r, cfg)` → `routes.Setup(r, cfg, db)`；删除注入 config 的匿名中间件；`main.go` 传入 `database.DB`。
- `SeedAdmin(cfg)` → `SeedAdmin(db *gorm.DB, adminPassword string)`；`config.Config` 新增 `AdminPassword string`，由 `config.Load` 读 `ADMIN_PASSWORD`（目前 `SeedAdmin` 里直接 `os.Getenv`，是全项目唯一绕过 `config` 的环境变量读取）。
- 顺带把超长的 `UpdateSettings`（40 行）拆出 `saveSettings(req) (string, error)`（返回失败时的文案），`ServeFile`（37 行）拆出 `resolveVersionFile(version) (path string, status int, msg string)`。

**测试改造**

- `handlers/versions_test.go`、`middleware/authenticate_test.go` 改为构造 `handlers.New(cfg, database.DB)` / `AuthRequired(cfg, database.DB)`。
- 新增 `handlers/handler_test.go` 的公共 helper：`newTestHandler(t) (*Handler, *gin.Engine)`，在临时目录 `database.Init` 后用 `routes.Setup` 组装**生产同款路由**。后续卡的 handler 测试都用它。

**验收**：§0.3 + §1.4 通过；`rg 'MustGet\("config"\)|c\.Set\("config"'` 无结果；`rg 'database\.DB' handlers/ middleware/ routes/` 只剩测试文件；`handlers` 包中不再有包级 handler 函数（`rg '^func [A-Z]\w*\(c \*gin\.Context\)' handlers/` 无结果）。

**风险**：中。签名改动面大，但编译器兜底。注意 `AuthRequired` 被 `routes.go` 调用了一处、测试调用多处。

---

### B4 service 层：用户与认证

**目标**：解决 A1 的用户部分。把"最后一个管理员""不能操作自己""旧密码校验 + TokenVersion 自增"这类规则从 handler 移到 `services`，handler 只负责参数解析与错误映射。

**新文件 `services/users.go`**

```go
// UserService 实现用户账号的业务规则：创建、改角色、删除、改密码、登录校验。
// 不依赖 gin，可直接单元测试。
type UserService struct{ db *gorm.DB }

func NewUserService(db *gorm.DB) *UserService

func (s *UserService) List() ([]models.User, error)
func (s *UserService) Create(username, password, role string) (*models.User, error)
func (s *UserService) UpdateRole(actorID, targetID uint, role string) (*models.User, error)
func (s *UserService) Delete(actorID, targetID uint) error
// Authenticate 校验用户名密码；失败统一返回 ErrBadCredentials（调用方负责固定延迟）
func (s *UserService) Authenticate(username, password string) (*models.User, error)
// ChangePassword 校验旧密码、写入新哈希并自增 TokenVersion，返回更新后的用户供调用方签发新 token
func (s *UserService) ChangePassword(userID uint, oldPassword, newPassword string) (*models.User, error)
func (s *UserService) Get(userID uint) (*models.User, error)
// SeedAdmin 用户表为空时创建 admin；password 为空则随机生成并通过返回值告知调用方打印
func (s *UserService) SeedAdmin(password string) (created bool, generatedPassword string, err error)
```

**新文件 `services/errors.go`**（B4 建立，B5/B6 追加）

```go
// ValidationError 表示请求内容不合法，Message 是可直接展示给用户的中文文案（映射为 400）。
type ValidationError struct{ Message string }

func (e *ValidationError) Error() string { return e.Message }

// 业务规则错误：由 handlers 层的映射表转换为状态码与文案（见 handlers/errors.go）
var (
	ErrUserNotFound    = errors.New("user not found")
	ErrUsernameTaken   = errors.New("username taken")
	ErrInvalidRole     = errors.New("invalid role")
	ErrSelfDemote      = errors.New("cannot demote self")
	ErrSelfDelete      = errors.New("cannot delete self")
	ErrLastAdmin       = errors.New("last admin")        // 降级与删除共用，handler 按场景选文案
	ErrBadCredentials  = errors.New("bad credentials")
	ErrWrongPassword   = errors.New("wrong old password")
)
```

**新文件 `handlers/errors.go`**

```go
// errorResponse 描述一个业务错误对应的 HTTP 状态码与中文文案
type errorResponse struct {
	status  int
	message string
}

// writeServiceError 把 services 返回的错误写成统一响应：
//   - *services.ValidationError → 400 + 其 Message
//   - mapping 中登记的哨兵错误 → 对应状态码与文案
//   - 其余 → 500 + fallback，并把原始错误写日志（不回传给客户端）
func writeServiceError(c *gin.Context, err error, mapping map[error]errorResponse, fallback string)
```

每个 handler 在调用处传入自己的 `mapping`（因为同一个 `ErrLastAdmin` 在降级时是「不能降级最后一个管理员」、删除时是「不能删除最后一个管理员」），文案严格按 §1.3。

**规则细节（保持现行为）**

- `Create`：`role` 为空默认 `user`；非 `admin`/`user` → `ErrInvalidRole`；用户名已存在 → `ErrUsernameTaken`。**本卡顺带修复**并发下撞唯一索引返回 500 的问题（行为变更，单独一个提交）：`Create` 失败时若是唯一约束冲突也返回 `ErrUsernameTaken`。判断方法：`errors.Is(err, gorm.ErrDuplicatedKey)`，前提是 `database.openDB` 里的 `gorm.Config` 加上 `TranslateError: true`（`glebarez/sqlite` v1.11.0 已实现该翻译，见其 `sqlite.go`）。开启后所有唯一约束冲突都会变成 `gorm.ErrDuplicatedKey`，需复查 `UploadApk` 等处是否有依赖原始错误字符串的逻辑（目前没有）。
- `UpdateRole`：顺序必须是「角色合法 → 目标存在 → 是否降级自己 → 是否降级最后一个管理员 → 保存」，与现状一致，否则同一请求返回的错误会变。把"统计管理员数 + 保存"放进一个事务。
- `Delete`：顺序「是否删自己 → 目标存在 → 是否最后一个管理员 → 删除」，同样事务化。
- `Authenticate`：用户不存在与密码错误都返回 `ErrBadCredentials`；**1 秒延迟留在 handler**（它是对 HTTP 的防护，不是业务规则）。
- `SeedAdmin`：打印日志留在调用方（`main.go` 或 `handlers.SeedAdmin` 包装），service 只返回 `generatedPassword`。

**handler 侧**：`Login`、`ChangePassword`、`CreateUser`、`UpdateUserRole`、`DeleteUser`、`ListUsers` 各自缩到 30 行以内：解析请求 → 调 service → `writeServiceError` 或 `utils.Success`。`Handler` 结构体新增字段 `users *services.UserService`，在 `handlers.New` 里构造。

**测试**：新增 `services/users_test.go`，至少覆盖：

| 用例 | 期望 |
|------|------|
| 创建重复用户名 | `ErrUsernameTaken` |
| 创建非法角色 | `ErrInvalidRole` |
| 降级自己 | `ErrSelfDemote` |
| 只有一个管理员时降级他（操作者是另一个用户） | `ErrLastAdmin` |
| 删除自己 | `ErrSelfDelete` |
| 删除唯一管理员 | `ErrLastAdmin` |
| 改密码旧密码错 | `ErrWrongPassword`，TokenVersion 不变 |
| 改密码成功 | TokenVersion +1，新密码可通过 `Authenticate` |
| `Authenticate` 用户不存在 / 密码错 | 都是 `ErrBadCredentials` |
| `SeedAdmin` 非空表 | `created=false`，不改动数据 |

**验收**：§0.3 + §1.4；`handlers/users.go`、`handlers/auth.go` 无超过 30 行的函数；`rg 'bcrypt' handlers/` 无结果。

---

### B5 service 层：应用与版本

**目标**：解决 A1 的应用/版本部分。

**新文件 `services/apps.go`**

```go
// AppService 实现应用与版本的查询、编辑、删除与默认版本规则。
type AppService struct {
	db        *gorm.DB
	uploadDir string
}

func NewAppService(db *gorm.DB, uploadDir string) *AppService

// ListParams / ListResult 对应 GET /api/apps 的查询参数与返回（字段与现有 JSON 一致）
type ListParams struct {
	Search, Category string
	Page, PageSize   int // 调用方已做默认值与上限裁剪
}
type ListResult struct {
	Apps     []AppSummary
	Total    int64
	Page     int
	PageSize int
}

func (s *AppService) List(p ListParams) (*ListResult, error)
func (s *AppService) Get(appID uint) (*models.App, error)            // 含按 version_code 倒序的 Versions
func (s *AppService) Categories() ([]string, error)
func (s *AppService) Update(appID uint, patch AppPatch) (*models.App, error)
func (s *AppService) Delete(appID uint) error                        // 事务删库，提交后 best-effort 删文件
func (s *AppService) SetDefaultVersion(appID, versionID uint) error
func (s *AppService) DeleteVersion(appID, versionID uint) error      // 事务 + 图标重指，提交后删文件
```

- `appSummary` / `versionBrief` 两个类型移入 `services` 并导出为 `AppSummary` / `VersionBrief`。**JSON tag 原样保留**，`AppSummary` 仍然内嵌 `models.App`，否则列表响应结构会变。
- `escapeLike`、`summarizeApps`、`deleteVersionTx`、`repointAppIcon`、`findAppVersion`、`removeStoredFile`、`removeEmptyAppDirs` 一并迁入，`summarizeApps` 拆成 `loadVersionBriefs(ids)` + `attachBriefs(summaries, briefs)` 两个函数以满足 30 行。
- 文件删除工具 `removeStoredFile` 建议放到 `storage` 包：`storage.RemoveFile(uploadDir, subDir, relPath)`，它只做"解析 + 越界校验 + 删除 + 日志"，B6 的失败清理也要用。
- `AppPatch` 使用指针字段表示"是否修改"，与 `UpdateAppRequest` 同构；校验（非空、长度）在 `Update` 内完成，失败返回 `*ValidationError`，文案按 §1.3。
- 追加错误：`ErrAppNotFound`、`ErrVersionNotFound`、`ErrDeleteDefaultVersion`、`ErrDeleteLastVersion`（替换 `handlers` 里现有的三个同名小写变量）。

**handler 侧**：`ListApps`（分页参数裁剪留在 handler，属于 HTTP 参数处理）、`GetApp`、`GetCategories`、`UpdateApp`、`DeleteApp`、`SetDefaultVersion`、`DeleteVersion` 每个 ≤ 30 行。`parseAppVersionIDs` 留在 handler。

**一处需要注意的行为细节**：`UpdateApp` 现在是「先查应用是否存在 → 再解析请求体」，所以对不存在的应用发非法 JSON 返回 404 而不是 400。重构时保持这个顺序（service 的 `Update` 只接收已解析的 patch，handler 先调 `s.Get` 判断存在性也可以，或者让 `Update` 先查存在性、handler 在调用前不解析——任选其一，但最终状态码顺序必须与现在一致）。

**测试**：把 `handlers/versions_test.go` 的三个用例平移为 `services/apps_test.go` 的 service 级测试（handler 级的保留一个冒烟即可），并新增：

| 用例 | 期望 |
|------|------|
| `List` 搜索词含 `%` | 不匹配所有记录（`escapeLike` 生效） |
| `List` 默认版本缺失 | `DisplayVersion` 为 versionCode 最大的版本 |
| `Update` 名称全空白 | `*ValidationError`「应用名称不能为空」 |
| `Delete` | 版本与应用记录都删掉，磁盘文件与 `apk/<id>`、`icons/<id>` 目录被清理 |
| `Categories` | 不含空串，有序 |

**验收**：§0.3 + §1.4；`rg 'database\.DB|h\.db' handlers/apps.go handlers/versions.go` 无结果（handler 不再直接操作数据库）。

---

### B6 service 层：上传

**目标**：把 229 行的 `UploadApk` 拆成 HTTP 层 + 上传服务。这是阶段 2 风险最高的一张卡，务必小步提交。

**职责划分**

| 留在 handler（HTTP 关注点） | 移入 `services/upload.go` |
|-----------------------------|---------------------------|
| `currentMaxUploadSize` 读设置 | 落临时文件 + 边写边算 SHA-256 |
| `http.MaxBytesReader` 包装请求体 | 调 `ParseApk` 并校验解析结果 |
| `c.FormFile` 及 MaxBytesError 识别 | 包名校验、版本名归一化 |
| 扩展名、`file.Size` 二次校验 | 按包名加锁 |
| 读取 `category`、`change_log` 表单字段 | 事务：查/建 App、查重、落盘、存图标、建版本、首版设默认、提升图标 |
| 把 service 错误映射成响应 | 失败时删除临时文件与已落盘文件 |

**接口**

```go
// Uploader 负责把一个上传的 APK 校验、解析并入库。
type Uploader struct {
	db        *gorm.DB
	uploadDir string
}

func NewUploader(db *gorm.DB, uploadDir string) *Uploader

// UploadInput 是一次上传的输入。Open 返回文件内容流（handler 传 file.Open），Size 为文件字节数。
type UploadInput struct {
	Open      func() (io.ReadCloser, error)
	Size      int64
	Category  string
	ChangeLog string
}

type UploadResult struct {
	App     models.App
	Version models.AppVersion
}

// Upload 执行完整上传流程；任何失败都会清理已产生的临时文件与正式文件。
func (u *Uploader) Upload(in UploadInput) (*UploadResult, error)
```

用 `Open func()` 而不是直接传 `*multipart.FileHeader`，是为了让 service 不依赖 `mime/multipart` 并且测试时能直接传 `os.Open` 的结果。

**内部拆分建议**（每个 ≤ 30 行）

| 函数 | 职责 |
|------|------|
| `receiveToTemp(in) (tmpPath, hash string, err error)` | 建 `tmp/`、`CreateTemp`、`Chmod 0644`、拷贝并算哈希 |
| `parseAndValidate(tmpPath) (*ApkInfo, versionName string, err error)` | `ParseApk` + 包名/versionCode/versionName 校验 + `ValidatePackageName` + `NormalizeVersionName` |
| `persist(info, versionName, tmpPath, hash, in) (*UploadResult, error)` | 加锁 + 开事务 + 失败清理 |
| `findOrCreateApp(tx, info, category) (*models.App, error)` | 事务内查/建应用 |
| `placeApkFile(appID, versionCode, tmpPath) (relPath, absPath string, err error)` | 解析目标路径、建目录、残留检测、`os.Rename` |
| `createVersionRecord(tx, ...)` | 建版本记录 + 首版设默认 + 提升应用图标 |

`packageUploadLocks` / `lockPackageUpload` 随之迁入 `services`。

**错误**（追加到 `services/errors.go`）

```go
// ApkRejectedError 表示 APK 内容不合格，Message 为 §1.3 中对应的中文文案（映射为 400）
type ApkRejectedError struct{ Message string }

// VersionExistsError 同一应用下 versionCode 已存在（映射为 400「该版本已存在（versionCode=%d）」）
type VersionExistsError struct{ VersionCode int64 }

var ErrStaleFileExists = errors.New("stale file already exists at target path") // 映射为 409

// 临时文件阶段的三种失败需要不同文案，用哨兵区分：
var (
	ErrCreateTmpDir  = errors.New("create tmp dir failed")   // 500 创建上传目录失败
	ErrCreateTmpFile = errors.New("create tmp file failed")  // 500 创建临时文件失败
	ErrSaveTmpFile   = errors.New("save tmp file failed")    // 500 文件保存失败
)
```

handler 的 `writeUploadError` 改为基于这些类型映射，文案严格按 §1.3。

**测试**：新增 `services/upload_test.go`，复用同包测试 helper `buildAPK` / `buildAXML` / `standardManifest` 生成 APK：

| 用例 | 期望 |
|------|------|
| 正常上传 | 返回 App 与 Version；`apk/<id>/<code>.apk` 存在；首个版本是默认版本；应用图标已设置；`tmp/` 为空 |
| 同包同 versionCode 再传 | `*VersionExistsError`；`tmp/` 为空 |
| 不同包同 versionCode | 都成功（防 P0 回归） |
| 非 ZIP 文件 | `*ApkRejectedError`，文案以 `APK解析失败:` 开头；`tmp/` 为空 |
| 预先放一个残留文件在目标路径 | `ErrStaleFileExists`；事务回滚（数据库无该版本）；残留文件**未被删除** |
| 并发上传同包不同版本（两个 goroutine） | 两个都成功，应用只有一条记录 |

**验收**：§0.3 + §1.4；`UploadApk` ≤ 30 行；`services/upload.go` 无函数超过 30 行（事务闭包也算）；`handlers` 包不再 import `crypto/sha256`、`mime/multipart`。

---

### B7 长函数拆分（解析器与迁移）

**目标**：处理 §1.2 中 `services/apk_parser.go`、`services/axml.go`、`database/storage_migrate.go` 的超长函数。**不改任何算法与优先级**。

**特别约束**

- 这三个文件是 `agents.md` 标注的最高风险区。每拆一个函数就跑一次 `go test ./services/ ./database/`。
- 若手头有真实 APK（尤其是混淆包、加固包），用 `DEBUG_APK=true` 对比拆分前后的解析日志与结果字段，应完全一致。
- 解析器函数的行数上限放宽到 **40 行**（二进制格式解析的分支天然多），但 `extractIconFromZipFallback` 与 `resolveIconByKeyMatch` 仍需拆到 40 行以内。

**拆分方案**

| 函数 | 拆为 |
|------|------|
| `extractIconFromZipFallback`（121） | `collectIconCandidates(reader, hint) []iconCandidate` + `pickFallbackIcon(candidates) *iconCandidate`（内部按四个阶段各一个小函数：`firstNamedIcon`、`largestStandardIcon`、`largestSquareIcon`、`largestFile`）。`iconCandidate` 类型提到包级。**顺带**：`collectIconCandidates` 目前对每个文件全量解压只为读宽高，可改为只读前 64 字节（`io.LimitReader`）。这属于性能改动、行为不变，但要确认 `getImageDimensions` 对 VP8X/VP8L 需要的最大偏移（当前最大读到 `data[29]`）小于 64 |
| `resolveIconByKeyMatch`（85） | `matchIconFiles(reader, resType, resKey) (normal, ninePatch []iconMatch)` + `largestMatch(matches) *iconMatch` + `readMatchedIcon(m) []byte`。`iconMatch` 提到包级。注意 `isTypeMatch` 目前只用于日志，不参与选择——保持不变 |
| `ParseApk`（71） | `loadResourceTable(reader) *apkparser.ResourceTable` + `resolveAppName(doc, rt) string`，主函数只剩编排 |
| `resolveIconFromArsc`（51） | `iconPathFromArsc(reader, rt, resID) []byte`（阶段 A）+ 现有阶段 B 保留 |
| `getImageDimensions`（45） | `pngDimensions(data)` + `webpDimensions(data)` |
| `stripNinePatchBorder`（41） | 抽出 `cropOnePixel(img) (image.Image, bool)` |
| `parseAXMLDoc`（67） | 引入解析器状态结构 `axmlParser{doc, resMap, stack}`，`switch` 每个分支一个方法：`onStringPool`、`onResourceMap`、`onStartElement`、`onEndElement` |
| `parseStringPool`（39） | 抽出 `readStringOffsets(data, count) []int` |
| `parseStartElement`（34） | 抽出 `parseAttr(data, attrPos, resMap) axmlAttr` |
| `migrateStorageLayout`（73） | `migrateVersionPaths(cfg, versions) (iconRemap map[string]string, migrated, failed int)` + `migrateAppIcons(iconRemap)` |
| `relocate`（39） | 抽出 `alreadyMigrated(uploadDir, subDir, oldPath) bool` |

同时清理阶段 1 报告 §3.1 中这几个文件里的死代码：

- `axml.go` `manifest()`：两个分支都返回 `d.root`，删掉 `if`，注释改为「返回根元素（正常 APK 即 `<manifest>`）」。**不要**改成返回 `nil`，调用方没有处理 nil 的全部路径。
- `axml.go` `parseStringPool`：删除 `styleCount` 变量与 `_ = styleCount`，保留布局注释。
- `apk_parser.go` `extractIcon`：注释「阶段 4」改为「阶段 3」。

**验收**：§0.3；`services/` 下无函数超过 40 行、`database/` 下无函数超过 30 行；`go test ./services/ -count=1 -v` 的用例集合与结果与拆分前一致。

---

### B8 中间件、路由与启动整理

**目标**：处理 `main`、`routes.Setup`、`serveFrontend`、`AccessModeMiddleware` 四个超长函数，并让前端目录可配置。

**步骤**

1. `middleware/access.go` 拆为 `middleware/cors.go`（`CORSMiddleware`）与 `middleware/access.go`；`AccessModeMiddleware` 抽出 `isAlwaysAllowed(c) bool`（非 `/api/`、登录、公开设置、OPTIONS 四种情况）。
2. `main.go`：抽出 `buildEngine(cfg, db) *gin.Engine`（GIN_MODE、SetTrustedProxies、日志、Recovery、routes.Setup）与 `runServer(srv *http.Server)`（监听 + 优雅关闭），`main` 只剩编排。
3. `routes.go`：
   - `Setup` 拆出 `registerMiddleware(r, cfg, db)`。
   - **行为变更（单独提交）**：删除 `init()` 中的目录探测，改为 `config.Config.FrontendDir`（环境变量 `FRONTEND_DIR`）。为空时按原顺序 `../pocketplay-web/dist` → `dist` → `./dist` 探测，并 `log.Printf` 打印最终使用的目录或"未找到前端产物"。`serveFrontend(dir string)` 改为接收目录参数。Dockerfile 无需改动（镜像内 `./dist` 仍会被探测到），但 `agents.md` §7.1/§8 要补 `FRONTEND_DIR`。
   - `serveFrontend` 抽出 `serveStaticFile(c, dir, fileServer) bool`。
4. 中间件测试 `middleware/authenticate_test.go` 增加：非 `/api/` 路径在 `login_required` 下放行；`/api/settings/public`、`/api/auth/login`、`OPTIONS` 放行。

**验收**：§0.3 + §1.4；§1.2 统计脚本输出中不再出现 `main.go`、`routes/`、`middleware/`；`FRONTEND_DIR=/nonexistent ./server` 启动日志打印未找到前端产物且 API 正常。

---

## 3. 前端任务卡

### F1 删除死代码

逐项删除，删除前再 `rg` 确认一次无引用：

| 位置 | 操作 |
|------|------|
| `src/assets/hero.png`、`react.svg`、`vite.svg` | 删除整个 `src/assets/` 目录 |
| `src/atoms/ui.ts` `sidebarOpenAtom` | 删除 |
| `src/utils/constants.ts` `API_BASE`、`TOUCH_TARGET_MIN` | 删除（`agents.md` §5.5 提到 `TOUCH_TARGET_MIN`，同步改为直接写「最小 44px」） |
| `src/pages/HomePage.tsx`、`src/pages/admin/AppListPage.tsx` 的本地 `const PAGE_SIZE = 20` | 删除，改为 `import { PAGE_SIZE } from '@/utils/constants'` |
| `src/pages/admin/SettingsPage.tsx` 本地 `type AccessMode` | 改为 `import type { AccessMode } from '@/atoms/settings'` |
| `src/services/apps.ts` 字面量 `'pp-access-mode'` | `atoms/settings.ts` 导出 `export function readCachedAccessMode(): AccessMode \| null`（复用现有 `getInitial`，改名导出），`withToken` 调用它 |
| `src/layouts/AdminLayout.tsx` 的 `if (!isAdmin) { ... }` 分支与 `useAuth`、`Link` 中仅它使用的部分 | 删除（`routes.tsx` 的 `<AuthGuard requireAdmin>` 已保证不可达） |
| `src/types/api.ts` `ApiResponse<T = any>` | 改为 `<T = unknown>`，修复由此产生的类型错误（预计只有 `api.ts` 一处） |
| `/offline` 路由与 `OfflinePage` | **先不删**。它目前没有入口，但删除属于产品决策。在 `ARCHITECTURE_REVIEW_2026-10.md` 遗留项中登记「`/offline` 无入口：接入 Workbox `navigateFallback` 或删除」，交由用户决定 |

**验收**：§0.3；`rg "sidebarOpenAtom|API_BASE|TOUCH_TARGET_MIN|'pp-access-mode'|const PAGE_SIZE" src` 只剩 `constants.ts` 的 `PAGE_SIZE` 定义与 `atoms/settings.ts` 的 `STORAGE_KEY`。

---

### F2 引入代码格式化

**目标**：解决 A10（`AppListPage.tsx` 是双引号 + 分号，其余单引号无分号）。

**步骤**

1. `cd pocketplay-web && yarn add -D prettier`（**必须用 yarn**）。
2. 新建 `.prettierrc.json`，取值贴合现有主流风格：

```json
{
  "semi": false,
  "singleQuote": true,
  "printWidth": 120,
  "trailingComma": "es5"
}
```

3. 新建 `.prettierignore`：`dist`、`node_modules`、`yarn.lock`。
4. `package.json` 增加脚本 `"format": "prettier --write src"`、`"format:check": "prettier --check src"`。
5. 执行 `yarn format`，**单独一个提交**，提交信息 `[STYLE] 引入 Prettier 并统一格式`，不含任何其他改动。
6. `.github/actions/build/action.yml` 在 `Lint frontend` 之后加一步 `yarn format:check`（同样受 `run-lint` 控制）。
7. 如有 `.git-blame-ignore-revs` 习惯，可把格式化提交加进去（可选）。

**验收**：§0.3；`yarn format:check` 通过。

---

### F6 认证模块文件拆分

**目标**：消除 oxlint 唯一的警告 `react(only-export-components)`（`AuthContext.tsx` 同时导出组件与 hook，破坏 Fast Refresh）。

**步骤**

1. 新建 `src/contexts/authContext.ts`：只放 `AuthUser`、`AuthContextType` 类型与 `export const AuthContext = createContext<AuthContextType | null>(null)`。
2. 新建 `src/hooks/useAuth.ts`：`export function useAuth()`（从原文件移出）。
3. `src/contexts/AuthContext.tsx` 只保留 `AuthProvider` 及其私有 helper（`clearStoredCredentials`、`readStoredUser`、`isCredentialRejected`、`useSessionValidation`）。
4. 全局替换 `import { useAuth } from '@/contexts/AuthContext'` → `import { useAuth } from '@/hooks/useAuth'`（当前 10 个文件，`rg -l "useAuth.*from '@/contexts/AuthContext'"`）。

**验收**：§0.3；`yarn lint` **零警告**。

---

### F3 UI 原语组件

**目标**：解决 A7。新建 `src/components/ui/`，只提取基线中已重复 ≥ 3 次的样式，不新增设计。

**组件清单与 API**

```tsx
// Button：variant 对应现有四种按钮外观，size 对应 h-9 / h-10 / h-11
type ButtonVariant = 'primary' | 'secondary' | 'danger' | 'ghost'
type ButtonSize = 'sm' | 'md' | 'lg'
interface ButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  variant?: ButtonVariant   // 默认 primary
  size?: ButtonSize         // 默认 md
  loading?: boolean         // true 时 disabled 并显示 loadingText
  loadingText?: string
}

// Input / Textarea：统一 bg-surface border-border rounded-lg focus:border-primary
interface InputProps extends InputHTMLAttributes<HTMLInputElement> {
  icon?: LucideIcon         // 左侧图标（登录页、改密码页用），有图标时自动 pl-9
  inputSize?: 'md' | 'lg'   // h-10 / h-11
}

// Field：label + 控件 + 可选提示，替代 9 处 "block text-sm font-medium mb-1.5"
interface FieldProps { label: string; hint?: string; children: ReactNode }

// Card：替代 "bg-card border border-border rounded-xl p-*"
interface CardProps extends HTMLAttributes<HTMLDivElement> { padding?: 'sm' | 'md' | 'lg' }

// PageSpinner：替代 6 处 "flex items-center justify-center min-h-[60vh]" + Spinner
// 与 3 处 "flex justify-center py-10" + Spinner（variant="inline"）
interface PageSpinnerProps { variant?: 'page' | 'inline' }

// Alert：替代登录页、改密码页、设置页、编辑页的错误/成功提示块
interface AlertProps { tone: 'error' | 'success'; children: ReactNode; action?: ReactNode }
```

**基线样式对照**（实现时从这些位置原样复制类名，保证视觉不变）

| 原语 | 参考现有代码 |
|------|-------------|
| `Button primary` | `LoginPage.tsx` 提交按钮、`AppListPage.tsx`「上传 APK」 |
| `Button secondary` | `AppGrid.tsx`「重试」、`ConfirmDialog.tsx` 取消按钮 |
| `Button danger` | `ConfirmDialog.tsx` 危险确认按钮 |
| `Button ghost` | `AppListPage.tsx` 行内图标按钮（`w-11 h-11 md:w-9 md:h-9`，注意 44px 触控目标） |
| `Input` 带图标 | `LoginPage.tsx` 用户名输入框 |
| `Input` 无图标 | `EditPage.tsx` 名称输入框 |
| `Alert error` | `LoginPage.tsx` 错误块 |
| `Alert success` | `ChangePasswordPage.tsx` 成功块 |

**约束**

- 用命名导出，放 `src/components/ui/<Name>.tsx`，另建 `src/components/ui/index.ts` 统一导出。
- 类名拼接用简单的数组 `filter(Boolean).join(' ')`，**不要**为此引入 `clsx`/`tailwind-merge` 依赖。
- 允许调用方传 `className` 追加样式。
- 本卡只建组件、不替换页面（替换是 F4），因此本卡提交后页面视觉零变化。

**验收**：§0.3；组件文件每个 ≤ 60 行。

---

### F4 页面替换原语

**目标**：把 F3 的原语应用到页面。按页面分提交，便于逐页目测回归。

**替换顺序与范围**

| 提交 | 文件 |
|------|------|
| 1 | `routes.tsx`、`AuthGuard.tsx`、`AccessGuard.tsx`、`AppDetailPage.tsx`、`AppListPage.tsx`、`UserPage.tsx`、`VersionPage.tsx`：loading 块 → `PageSpinner` |
| 2 | `LoginPage.tsx`、`ChangePasswordPage.tsx`：输入框、按钮、提示块 |
| 3 | `EditPage.tsx`、`SettingsPage.tsx`：表单 |
| 4 | `UserPage.tsx`、`AppListPage.tsx`、`VersionPage.tsx`：按钮与列表容器 |
| 5 | `AppGrid.tsx`、`AppDetailPage.tsx`、`NotFoundPage.tsx`、`OfflinePage.tsx`、`ConfirmDialog.tsx` |

**回归方法**：每个提交前后各在浏览器的亮色/暗色、375px/1280px 宽度截图对比（`yarn dev` + 后端 `go run .`）。可用 `browser-use` 子代理批量截图。允许 1px 级别差异，不允许颜色、间距、触控尺寸的可见变化。

**验收**：§0.3；`rg -c "focus:outline-none focus:border-primary" src/pages` 总数降到 0（全部走 `Input`/`Textarea`）；`rg "min-h-\[60vh\]" src` 只剩 `PageSpinner.tsx` 与 `AuthGuard.tsx` 的无权限提示块。

---

### F5 页面拆分与整理

**目标**：拆分超大页面组件，清理遗留写法。

| 文件（当前行数） | 操作 |
|------------------|------|
| `pages/admin/UploadPage.tsx`（284） | 拆出 `pages/admin/upload/DropZone.tsx`（拖拽区 + 隐藏 input）、`UploadResultCard.tsx`（解析结果卡片）、`UploadForm.tsx`（分类标签 + 输入框 + 更新日志 + 提交按钮）、`UploadProgress.tsx`。页面本体只保留状态与 mutation，目标 ≤ 120 行 |
| `pages/admin/UserPage.tsx`（222） | 拆出 `CreateUserForm.tsx` 与 `UserRow.tsx`，目标 ≤ 120 行 |
| `pages/AppDetailPage.tsx`（206） | 拆出 `AppHero.tsx`（图标 + 名称 + 元信息 + 下载按钮）与 `VersionList.tsx`，目标 ≤ 100 行 |
| `pages/admin/SettingsPage.tsx`（181） | 用 `useReducer` 管理表单 `{siteName, accessMode, uploadMaxMB}`；删除 `message` 状态与 `message.includes('失败')` 字符串嗅探，校验错误改为 `useState<string \| null>` 的 `formError` 配合 `Alert`，成功只用 toast（**行为变更**：成功时页面顶部不再显示绿色提示条，只有 toast——这消除了现在的双重提示，单独提交并在提交信息说明） |
| `pages/LoginPage.tsx` | `(location.state as any)?.from?.pathname` 两处 → 定义 `interface RedirectState { from?: { pathname: string } }`，抽 `getRedirectPath(state: unknown): string` 放 `utils/helpers.ts`，`AuthGuard`/`AccessGuard` 写入 state 的地方加类型 |
| `layouts/AdminLayout.tsx` | `navItems` 与 `mobileTabs` 合并为一份配置（`{ path, icon, label, shortLabel, showInMobileTabs }`），避免两处路径不同步 |

子组件放在页面同名目录（如 `pages/admin/upload/`），用命名导出，不在 `routes.tsx` 注册。

**验收**：§0.3；`find src -name '*.tsx' | xargs wc -l | sort -n | tail -5` 最大文件 ≤ 170 行（`AppHeader.tsx` 165 行可暂留）；`rg "as any" src` 无结果。

---

## 4. 文档同步（D1）

阶段 2 会让 `agents.md` 中下列段落失效，执行对应任务卡时**同一提交内**更新：

| 任务卡 | `agents.md` 需更新的位置 |
|--------|------------------------|
| B1 | §2 仓库结构中 `handlers/` 的文件说明 |
| B2 | §9.1「Handler 有两种写法且都在用」→ 改为「所有 handler 都是 `*handlers.Handler` 的方法，依赖经 `handlers.New(cfg, db)` 注入」；§8 增加 `ADMIN_PASSWORD` 由 `config` 读取的说明 |
| B3 | §2 增加 `storage/`、删除 `utils/path.go` 与 `utils/constants.go`；§1.3、§4.1、§4.8、§4.10 中 `utils/path.go`、`utils.ResolveStoragePath`、`utils/constants.go` 的引用全部改为新位置；§4.7「新增配置项时在 `utils/constants.go` 增加」改为 `database/settings_keys.go` |
| B4–B6 | §4.1「没有 repository / usecase / controller 这类平行分层」段落改写：说明 `services` 现在承载业务规则（用户规则、应用/版本规则、上传流程），`handlers` 只做参数解析与错误映射；§6.2 上传时序图把参与者 `H as UploadApk` 拆为 handler 与 `services.Uploader` |
| B8 | §7.1 前端目录探测说明、§8 增加 `FRONTEND_DIR` |
| F2 | §7.1 前端命令增加 `yarn format` / `yarn format:check`；§9.2 增加「提交前 `yarn format`」 |
| F3 | §9.2 增加「按钮、输入框、卡片、加载态优先使用 `components/ui/` 原语」 |
| F6 | §2、§9.2 中 `useAuth()（contexts/AuthContext.tsx）` 改为 `hooks/useAuth.ts` |

全部完成后，在 `ARCHITECTURE_REVIEW_2026-10.md` 顶部进度表把「阶段 2 重构」改为 ✅，并附上 §1.2 统计脚本的新输出。

---

## 5. 阶段 2 完成定义

全部满足才算阶段 2 完成：

- [ ] §0.3 全部命令通过，`yarn lint` 零警告，`yarn format:check` 通过
- [ ] §1.4 冒烟脚本全部符合预期
- [ ] §1.2 统计脚本：`handlers/`、`middleware/`、`routes/`、`database/`、`main.go` 无超过 30 行的函数；`services/` 中 APK 解析相关函数 ≤ 40 行，其余 ≤ 30 行
- [ ] `rg 'MustGet\("config"\)'` 无结果；`rg 'database\.DB' handlers/ middleware/ routes/ services/` 只出现在测试文件
- [ ] `utils/` 只剩 `jwt.go`、`token.go`、`response.go`
- [ ] 新增 service 测试：`users_test.go`、`apps_test.go`、`upload_test.go`
- [ ] 前端最大页面文件 ≤ 170 行，无 `as any`
- [ ] `agents.md` 已按 §4 同步，前端 `src/types/` 未因后端重构改动
- [ ] 所有「行为变更」条目（B4 用户名并发冲突、B8 `FRONTEND_DIR`、F5 设置页提示）各自独立提交，并在提交信息中标注「行为变更」
