# PocketPlay Server

自建 Android 应用商店的后端服务，基于 Go + Gin + SQLite 构建，提供 APK 上传、解析、分发与后台管理能力。

## 技术栈

- **语言**: Go 1.26
- **Web 框架**: Gin
- **数据库**: SQLite（通过 GORM + glebarez/sqlite 驱动）
- **认证**: JWT（golang-jwt/jwt/v5）+ bcrypt 密码加密
- **APK 解析**: 自研二进制 AXML 解析器 + avast/apkparser（资源表解析）

## 项目结构

```
pocketplay-server/
├── main.go              # 程序入口，加载配置、初始化数据库、注册路由、启动服务
├── config/              # 配置管理
│   └── config.go        # 从环境变量加载配置（端口、数据库路径、JWT密钥等）
├── database/            # 数据库层
│   └── database.go      # SQLite 初始化、自动迁移、系统配置读写
├── models/              # 数据模型（GORM）
│   ├── app.go           # App / AppVersion 模型
│   ├── user.go          # User 模型（管理员/普通用户）
│   └── setting.go       # Setting 模型（键值对系统配置）
├── handlers/            # HTTP 请求处理器
│   ├── apps.go          # 应用浏览与管理（列表、详情、上传、更新、删除、版本管理）
│   ├── auth.go          # 认证、用户管理、文件下载、系统设置
├── services/            # 业务逻辑
│   └ apk_parser.go      # APK 解析引擎（自研 AXML 解析 + 资源表图标提取）
├── middleware/           # Gin 中间件
│   ├── access.go        # CORS + 访问模式控制（公开/登录模式）
│   ├── auth.go          # JWT 认证 + 管理员权限校验
├── routes/              # 路由注册
│   └ routes.go          # 集中注册所有 API 路由与 SPA 回退
├── utils/               # 工具函数
│   ├── constants.go     # 常量定义（角色、配置键名、默认值）
│   ├── jwt.go           # JWT token 生成与解析
│   ├── response.go      # 统一 JSON 响应封装
├── data/                # 运行时数据
│   ├── pocketplay.db  # SQLite 数据库文件
│   └── uploads/         # APK 与图标文件存储
├── go.mod / go.sum      # Go 模块依赖
```

## 功能模块

### 1. 认证与用户管理

| 功能 | 说明 |
|------|------|
| 用户登录 | POST `/api/auth/login`，bcrypt 密码验证 + JWT token 签发 |
| 当前用户 | GET `/api/auth/me`，返回登录用户信息 |
| 修改密码 | PUT `/api/auth/password`，验证旧密码后更新 |
| 用户列表 | GET `/api/users`（管理员） |
| 创建用户 | POST `/api/users`（管理员），支持指定角色 |
| 修改角色 | PUT `/api/users/:id/role`（管理员），禁止降级自己或最后一个管理员 |
| 删除用户 | DELETE `/api/users/:id`（管理员），禁止删除自己或最后一个管理员 |
| 默认账号 | 首次启动自动创建 `admin`（密码取自 `ADMIN_PASSWORD` 或随机生成） |

### 2. 应用浏览与下载

| 功能 | 说明 |
|------|------|
| 应用列表 | GET `/api/apps`，支持搜索（search）、分类过滤（category）、分页；每个应用只返回 `version_count` 与展示用的 `display_version`（id/version_name/version_code/file_size），不返回完整版本列表 |
| 应用详情 | GET `/api/apps/:id`，返回应用及所有版本信息 |
| 分类列表 | GET `/api/apps/categories`，返回所有已有分类 |
| APK 下载 | GET `/api/download/:id`，按版本 ID 下载 APK，自动计数 |
| 应用图标 | GET `/api/apps/:id/icon`，版本图标 `/apps/:id/versions/:versionId/icon` |

### 3. 应用管理（管理员）

| 功能 | 说明 |
|------|------|
| APK 上传 | POST `/api/apps/upload`，上传 APK → 自动解析元信息 → 创建应用/版本 |
| 更新应用 | PUT `/api/apps/:id`，修改名称、描述、分类 |
| 删除应用 | DELETE `/api/apps/:id`，事务内删除所有版本记录后再清理文件 |
| 设置默认版本 | PUT `/api/apps/:id/default-version/:versionId` |
| 删除版本 | DELETE `/api/apps/:id/versions/:versionId`，禁止删除默认版/最后一版 |

### 4. 系统设置

| 功能 | 说明 |
|------|------|
| 公开设置 | GET `/api/settings/public`，返回站点名称、访问模式、上传大小上限 |
| 更新设置 | PUT `/api/settings`（管理员），修改站点名称、访问模式、上传大小上限 |

### 5. APK 解析引擎

核心亮点——自研二进制 AXML 解析器，从 APK 中提取完整元信息：

- **包名提取**: 解析 `AndroidManifest.xml` 的 `package` 属性，支持回退到字符串池启发式匹配
- **版本信息**: 提取 `versionCode`（整数）和 `versionName`（字符串）
- **SDK 版本**: 提取 `minSdkVersion` 和 `targetSdkVersion`
- **权限列表**: 从字符串池提取所有 `android.permission.*` 声明
- **应用名称**: 通过 `resources.arsc` 资源表解析 `android:label` 引用
- **图标提取**: 多策略图标解析，支持混淆 APK：
  1. 通过 `resources.arsc` 解析图标资源 ID → 定位 ZIP 内实际文件
  2. 启发式回退：按文件名 + 标准尺寸 + 正方形优先级匹配
  3. 支持 `.9.png`（Nine-Patch）自动裁剪边框

### 6. 访问控制

两种访问模式，可通过管理后台实时切换：

| 模式 | 行为 |
|------|------|
| `public` | GET 请求无需认证，写操作需要登录 |
| `login_required` | 所有 `/api/` 请求必须携带有效 JWT（登录接口和公开设置除外）；前端静态资源始终放行 |

### 7. 前端 SPA 服务

内置前端静态文件服务，支持前端路由 History 模式（React Router）：
- 自动探测 `dist` 目录（`../pocketplay-web/dist` → `dist` → `./dist`）
- 非 `/api/` 请求找不到对应文件时回退到 `index.html`

## API 路由总览

```
公开路由（无需认证）
  GET    /api/apps                    应用列表
  GET    /api/apps/:id                应用详情
  GET    /api/apps/categories         分类列表
  GET    /api/settings/public         公开设置
  GET    /api/download/:id            APK 下载
  GET    /api/apps/:id/icon           应用图标
  GET    /api/apps/:id/versions/:versionId/icon  版本图标
  POST   /api/auth/login             用户登录

认证路由（需要 JWT）
  GET    /api/auth/me                 当前用户
  PUT    /api/auth/password           修改密码

管理员路由（JWT + admin 角色）
  POST   /api/apps/upload             APK 上传
  PUT    /api/apps/:id                更新应用
  DELETE /api/apps/:id                删除应用
  PUT    /api/apps/:id/default-version/:versionId  设置默认版本
  DELETE /api/apps/:id/versions/:versionId  删除版本
  GET    /api/users                   用户列表
  POST   /api/users                   创建用户
  PUT    /api/users/:id/role          修改用户角色
  DELETE /api/users/:id               删除用户
  PUT    /api/settings                更新系统设置
```

## 环境变量配置

| 变量 | 默认值 | 说明 |
|------|--------|------|
| `PORT` | `8080` | 服务端口 |
| `DB_PATH` | `data/pocketplay.db` | SQLite 数据库路径 |
| `JWT_SECRET` | （留空自动生成） | JWT 签名密钥；留空时按 env → 数据库 settings → 随机生成并持久化 的顺序解析，仅多实例共享 token 时才需显式设置 |
| `UPLOAD_DIR` | `data/uploads` | APK 与图标存储目录 |
| `SITE_NAME` | `PocketPlay` | 站点名称（仅首次启动作为初始值，之后以数据库设置为准） |
| `ACCESS_MODE` | `public` | 访问模式（仅首次启动作为初始值，之后以数据库设置为准） |
| `TOKEN_EXPIRE_HOURS` | `72` | JWT token 过期时间（小时） |
| `DEBUG_APK` | `false` | APK 解析调试日志开关 |
| `MAX_UPLOAD_SIZE` | `1073741824` | APK 上传大小上限（字节，默认 1 GiB；仅首次启动作为初始值，之后以数据库设置为准） |
| `ADMIN_PASSWORD` | （留空随机生成） | 首次启动自动创建 `admin` 账号时的初始密码；未设置时随机生成并仅在启动日志打印一次 |

## 快速启动

```bash
# 直接运行
go run main.go

# 或编译后运行
go build -o pocketplay-server && ./pocketplay-server
```

首次启动会自动：
1. 创建数据库并迁移表结构
2. 初始化默认系统配置（以启动环境变量为初始值）
3. 若未设置 `JWT_SECRET`，随机生成一个并持久化到数据库
4. 创建默认管理员账号 `admin`（密码取自 `ADMIN_PASSWORD`，未设置则随机生成并在启动日志中打印一次）

> **安全提醒**: 请在首次登录后立即修改管理员密码（前端「修改密码」入口或 `PUT /api/auth/password`）。`JWT_SECRET` 留空即可自动生成强随机密钥，无需手动设置；仅在多实例需要共享 token 时才显式配置。

## 数据模型

### App（应用）

| 字段 | 类型 | 说明 |
|------|------|------|
| id | uint | 主键 |
| package_name | string | APK 包名（唯一索引） |
| name | string | 应用显示名称 |
| description | string | 应用描述 |
| category | string | 分类 |
| icon_path | string | 图标文件路径 |
| default_version_id | uint? | 默认版本 ID |
| versions | AppVersion[] | 版本列表（级联删除） |

### AppVersion（应用版本）

| 字段 | 类型 | 说明 |
|------|------|------|
| id | uint | 主键 |
| app_id | uint | 所属应用 ID |
| version_name | string | 版本名称（如 1.0.0） |
| version_code | int64 | 版本号（唯一约束：app_id + version_code） |
| file_size | int64 | APK 文件大小 |
| file_path | string | APK 存储路径 |
| file_hash | string | SHA-256 文件哈希 |
| icon_path | string | 版本图标路径 |
| min_sdk / target_sdk | int | SDK 版本 |
| permissions | string | 权限列表（逗号分隔） |
| change_log | string | 更新日志 |
| downloads | int64 | 下载计数 |

### User（用户）

| 字段 | 类型 | 说明 |
|------|------|------|
| id | uint | 主键 |
| username | string | 用户名（唯一索引） |
| password | string | bcrypt 加密密码 |
| role | string | 角色：`admin` 或 `user` |

### Setting（系统配置）

| 字段 | 类型 | 说明 |
|------|------|------|
| key | string | 配置键名（主键） |
| value | string | 配置值 |

## 统一响应格式

所有 API 返回统一 JSON 结构：

```json
// 成功响应
{
  "code": 0,
  "message": "success",
  "data": { ... }
}

// 错误响应
{
  "code": 400,   // HTTP 状态码
  "message": "错误描述"
}
```

## API 请求示例

### 登录获取 Token

```bash
curl -X POST http://localhost:8080/api/auth/login \
  -H "Content-Type: application/json" \
  -d '{"username": "admin", "password": "<your-password>"}'
```

响应：
```json
{
  "code": 0,
  "message": "success",
  "data": {
    "token": "eyJhbGci...",
    "user_id": 1,
    "username": "admin",
    "role": "admin"
  }
}
```

### 获取应用列表

```bash
# 基本列表
curl http://localhost:8080/api/apps

# 搜索 + 分类过滤 + 分页
curl "http://localhost:8080/api/apps?search=微信&category=社交&page=1&page_size=10"
```

### 上传 APK（管理员）

```bash
curl -X POST http://localhost:8080/api/apps/upload \
  -H "Authorization: Bearer <token>" \
  -F "file=@/path/to/app.apk" \
  -F "category=工具" \
  -F "change_log=修复已知问题"
```

### 下载 APK

```bash
curl -O http://localhost:8080/api/download/1
```

### 更新系统设置（管理员）

```bash
curl -X PUT http://localhost:8080/api/settings \
  -H "Authorization: Bearer <token>" \
  -H "Content-Type: application/json" \
  -d '{"site_name": "我的应用商店", "access_mode": "login_required"}'
```

## 部署方式

### 方式一：Docker Compose（推荐）

项目根目录提供了完整的 Docker 配置，支持前端构建 + 后端编译的一体化部署：

```bash
# 构建并启动
docker compose up -d

# 查看日志
docker compose logs -f

# 停止服务
docker compose down
```

Docker 构建流程（多阶段构建）：
1. **Stage 1**: Node 22 构建 React 前端 → 生成 `dist`
2. **Stage 2**: Go 1.26 编译后端，并将前端 `dist` 复制进构建目录
3. **Stage 3**: Alpine 3.21 运行（非 root 用户）→ 可执行文件 + `dist` 静态资源

数据持久化：Docker Volume `pocketplay_data` 映射到 `/app/data`，包含数据库和上传文件。

健康检查：自动每 30 秒探测 `/api/settings/public` 接口。

### 方式二：Makefile 快捷命令

```bash
# 开发模式（前后端分别运行）
make dev-server    # 启动后端
make dev-web       # 启动前端开发服务器

# 生产构建
make build         # 构建前端 + 后端

# Docker 操作
make docker-build  # 构建镜像
make docker-run    # 启动容器
make docker-stop   # 停止容器

# 清理
make clean
```

### 方式三：手动编译

```bash
# 1. 构建前端
cd pocketplay-web && npm install && npm run build

# 2. 将前端产物复制到后端目录
cp -r pocketplay-web/dist pocketplay-server/dist

# 3. 编译后端
cd pocketplay-server && CGO_ENABLED=0 go build -o pocketplay-server .

# 4. 运行
./pocketplay-server
```

## 安全注意事项

- **JWT_SECRET**: 留空时自动随机生成并持久化，无需手动配置；仅多实例共享 token 时才显式设置为强随机字符串（切勿使用示例值）
- **默认密码**: 首次启动创建的 `admin` 账号密码由 `ADMIN_PASSWORD` 指定或随机生成，请查看首次启动日志并在登录后立即修改
- **CORS**: 当前为全源放行 (`*`)，生产环境应限制为前端实际域名白名单
- **文件路径安全**: 图标服务内置路径检查，防止目录遍历攻击；下载文件名经过特殊字符清理
- **访问模式**: `login_required` 模式下所有 `/api/` 请求强制 JWT 认证，适合内部应用商店场景
