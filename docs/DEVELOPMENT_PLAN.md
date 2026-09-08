# PocketPlay - 自托管 APK 应用商店开发方案（修订版 v2.2）

> 版本: v2.2  
> 日期: 2025-06-25  
> 状态: **已确认，可执行**

---

## 修订说明

| 变更项 | v1.0 | v2.0 | v2.1 | v2.2 | 原因 |
|--------|------|------|------|------|------|
| Go 版本 | 1.21+ | 1.26+ | 1.26+ | 1.26+ | 落后主流版本 |
| Gin 版本 | v1.9+ | v1.12+ | v1.12+ | v1.12+ | 落后主流版本 |
| GORM 版本 | v1.25+ | v1.26+ | v1.26+ | v1.26+ | 版本更新 |
| React 版本 | 18+ | 19+ | 19+ | 19+ | 落后主流版本 |
| React Router | v6 | **v8** | **v7** | v7 | 评审确认使用 v7（稳定成熟） |
| UI 组件库 | Ant Design 5 | Tailwind v4 + shadcn/ui | 同 v2.0 | 同 v2.0 | 评审要求轻量方案 |
| 状态管理 | Zustand | Jotai / React Context | 同 v2.0 | 同 v2.0 | 评审要求轻量 |
| Vite 版本 | v5+ | v8+ | v8+ | v8+ | 落后主流版本 |
| 用户系统 | 无多用户 | 多用户 + 访问模式 | 同 v2.0 | 同 v2.0 | 评审新增要求 |
| APK 版本管理 | 单版本 | 多版本共存 | 同 v2.0 | 同 v2.0 | 评审新增要求 |
| 图标策略 | - | 每版本独立 | **明确每版本独立** | 同 v2.1 | 评审确认 |
| 部署方式 | 单二进制 | 单二进制 | **单二进制 + Docker** | 同 v2.1 | 评审新增要求 |
| PWA 支持 | - | - | - | **vite-plugin-pwa** | 用户要求移动端适配 + PWA |
| 移动端适配 | - | - | - | **响应式布局 + PWA** | 用户要求手机端优先 |

---

## 一、项目背景与目标

### 1.1 背景

市面上有许多小型工具 APK 不在 Google Play 等主流应用商店上架（如开源工具、内部工具、实验性应用等）。用户需要一个轻量级、自托管的 APK 管理平台，通过浏览器即可上传、管理和下载 APK。

### 1.2 参考项目分析

**Selfdroid** (`vitlabuda/selfdroid-web-app`) 已归档停更。其核心功能为 APK 上传、元数据自动提取、权限分离、Web 浏览下载、JSON API。技术栈为 Python/Flask + Jinja2 SSR，部署依赖 uWSGI + Nginx，较重。

### 1.3 目标

构建一个**轻量级、现代化的、前后端分离的** APK 自托管应用商店 **PocketPlay**。

---

## 二、技术选型（修订版）

### 2.1 总体架构

```
┌─────────────────────────────────────────────────┐
│             单二进制部署 (Go embed)                │
│  ┌──────────────────────┬──────────────────────┐ │
│  │   前端 (React SPA)    │     后端 (Go Gin)     │ │
│  │   静态资源内嵌         │     RESTful API      │ │
│  │                      │                      │ │
│  │   用户界面            │   - APK 上传/管理     │ │
│  │   - 应用列表          │   - 用户认证          │ │
│  │   - 应用详情          │   - 元数据提取        │ │
│  │   - 管理后台          │   - 多版本管理        │ │
│  └──────────────────────┴──────────────────────┘ │
│               SQLite (嵌入式)                      │
│          (users, apps, app_versions)               │
│                                                    │
│              本地目录存储                            │
│     (APK 文件 + 图标，可配置路径)                    │
└─────────────────────────────────────────────────┘
```

### 2.2 技术栈明细（修订版）

| 层级 | 技术 | 最新版本 | 说明 |
|------|------|---------|------|
| **后端语言** | Go | 1.26.4 | Green Tea GC 默认启用，`new(expr)` 语法糖等新特性 |
| **后端框架** | Gin | v1.12.0 | 新增 Protobuf 支持、性能优化 |
| **ORM** | GORM | v1.26.x | Go 最主流 ORM |
| **数据库** | SQLite | pure-go 驱动 (`glebarez/sqlite`) | 零配置嵌入式，无 CGO 依赖 |
| **APK 解析** | 自研 Go 模块 + `androidbinary` | - | 解析 AndroidManifest.xml、提取图标 |
| **认证** | JWT | `golang-jwt/jwt/v5` | 无状态 Token |
| **密码哈希** | bcrypt | `golang.org/x/crypto` | 安全密码存储 |
| **前端框架** | React | 19.2.x | useActionState、优化并发渲染等新特性 |
| **UI 方案** | Tailwind CSS v4 + shadcn/ui | v4.3 / CLI v4 | 轻量级原子化 CSS + 可复用组件 |
| **状态管理** | Jotai / React Context | v2.20.0 | 极简原子化状态，简单场景可用 Context |
| **HTTP 客户端** | Axios | v1.x | API 请求封装 |
| **路由** | React Router | v7.17.x | 稳定成熟版，兼容 React 19 |
| **构建工具** | Vite | v8.0.x (Rolldown) | Rust 驱动构建，速度飞跃 |
| **PWA 支持** | vite-plugin-pwa | v0.21.x | Service Worker + manifest 自动生成 |
| **TypeScript** | TypeScript | v5.x | 类型安全 |

### 2.3 前端轻量化说明

**为什么从 Ant Design 切换到 Tailwind + shadcn/ui：**

- Ant Design 是完整的组件库（Table、Form、Upload 等），打包体积 ~2MB+，自带设计语言不可定制
- shadcn/ui **不是组件库**，是可复制粘贴的组件代码，只引入你需要的部分，打包体积可控
- Tailwind CSS v4 使用 Rust 引擎 Oxide，构建速度极快
- 自由度更高，可完全自定义样式，适合做类 Google Play 的卡片式布局

**为什么从 Zustand 切换到 Jotai / Context：**

- 当前页面结构简单，全局状态极少（主要是认证状态 + 应用列表）
- Jotai 原子化模型，按需使用，比 Zustand 更轻
- 认证状态用 React Context 即可，无需引入额外库
- 结论：**认证用 React Context，复杂异步状态用 Jotai atom**

### 2.4 PWA 支持说明

**为什么选择 vite-plugin-pwa：**

- vite-plugin-pwa 是 Vite 官方推荐的 PWA 插件，自动生成 Service Worker 和 manifest.json
- 基于 Workbox（Google 维护的 SW 库），提供成熟的缓存策略
- 零配置即可实现"添加到主屏幕"功能，配置灵活可定制
- 支持 `generateSW`（自动模式）和 `injectManifest`（自定义模式）

**PWA 缓存策略：**

| 资源类型 | 策略 | 说明 |
|----------|------|------|
| 静态资源（HTML/CSS/JS） | CacheFirst | 优先缓存，构建时自动更新 |
| API 数据 | NetworkFirst | 优先网络，保证数据时效性 |
| 图标/图片 | CacheFirst + 7天过期 | 缓存优先，定期更新 |
| 离线回退 | 简单离线页面 | 无网络时提示"当前离线" |

**PWA manifest 配置要点：**

- `display: standalone` — 隐藏浏览器地址栏，像原生应用一样运行
- `theme_color: #3b82f6` — 与设计系统 `color.primary` 保持一致
- `background_color: #ffffff` — 启动画面背景色
- 图标尺寸：192×192 和 512×512（由 SVG Logo 自动生成多尺寸 PNG）

**响应式断点规划（与 Tailwind 默认断点一致）：**

| 断点 | 宽度范围 | 适用场景 | 布局策略 |
|------|---------|---------|---------|
| 默认 (< 640px) | < 640px | 手机竖屏 | 单列列表、Tab 导航 |
| `sm` (640px) | 640px+ | 大手机横屏 | 单列列表、Tab 导航 |
| `md` (768px) | 768px+ | 平板 | 2列卡片、折叠侧边栏 |
| `lg` (1024px) | 1024px+ | 小桌面 | 3列卡片、侧边栏 |
| `xl` (1280px) | 1280px+ | 大桌面 | 4列卡片、固定侧边栏 |

### 2.5 Go 1.26 新特性利用

- **Green Tea GC**：默认启用，减少 GC 延迟，对长时间运行的服务端程序友好
- **`new(expr)` 语法糖**：简化指针创建，如 `new(User)` → `new(User{Name: "admin"})`
- **heap base address randomization**：64位平台内存安全增强
- **改进的 `go` 工具链**：更好的依赖管理和构建速度

---

## 三、功能规划（修订版）

### 3.1 用户系统（新增）

#### 3.1.1 用户角色

| 角色 | 权限 |
|------|------|
| **管理员** | 上传/编辑/删除 APK、管理用户、修改系统设置 |
| **普通用户** | 浏览/下载应用、查看应用详情 |

#### 3.1.2 访问模式配置（新增核心功能）

管理员可配置站点的访问模式，适配不同场景：

| 模式 | 说明 | 适用场景 |
|------|------|---------|
| **公开模式** | 未登录用户可浏览和下载所有应用 | 开源社区、工具分享 |
| **登录模式** | 未登录用户只能看到登录页，登录后才能浏览/下载 | 内部工具、私密分发 |

配置存储在数据库 `settings` 表中，管理员可在后台随时切换。

### 3.2 应用管理功能

#### 3.2.1 用户端功能

| 功能 | 优先级 | 说明 |
|------|--------|------|
| 应用列表浏览 | P0 | 卡片式展示，支持搜索和分类筛选 |
| 应用详情查看 | P0 | 版本列表、权限、描述等 |
| APK 下载 | P0 | 选择版本下载对应 APK |
| 应用搜索 | P1 | 按名称/包名搜索 |
| 分类筛选 | P2 | 按分类标签筛选 |

#### 3.2.2 管理端功能

| 功能 | 优先级 | 说明 |
|------|--------|------|
| 管理员登录 | P0 | JWT Token |
| APK 上传 | P0 | 上传时自动解析元数据 |
| 应用信息编辑 | P1 | 修改名称、描述、分类 |
| 应用删除 | P0 | 删除应用及所有版本 |
| 版本管理 | P0 | 查看/删除/设置默认版本 |
| 用户管理 | P1 | 创建/删除用户、修改角色 |
| 访问模式设置 | P1 | 公开/登录模式切换 |
| 修改密码 | P1 | 所有用户可修改自己密码 |

### 3.3 APK 多版本控制（新增核心功能）

#### 3.3.1 设计原则

同一个 `package_name` 可以存在多个不同版本的 APK，全部保存。

```
应用 (App) ─── 1:N ───→ 版本 (AppVersion)

com.example.tool
  ├── v1.0.0 (versionCode: 1)  ← 2025-01-15 上传
  ├── v1.1.0 (versionCode: 2)  ← 2025-03-20 上传
  └── v2.0.0-beta (versionCode: 3) ← 2025-06-10 上传 (标记为默认版本)
```

#### 3.3.2 版本管理规则

- 上传 APK 时，若 `package_name` 已存在且 `versionCode` 不同 → 新增版本
- 若 `package_name` + `versionCode` 相同 → 提示是否覆盖（更新该版本 APK 文件）
- 管理员可设置某个版本为"**默认版本**"（用户下载时默认下载此版本）
- 用户在详情页可查看所有版本列表，选择下载任意版本
- 删除版本只删除单个版本的 APK 文件，不影响其他版本
- 删除应用会删除所有版本及文件

### 3.4 APK 元数据自动提取

| 信息 | 提取方式 |
|------|---------|
| 应用名称 | AndroidManifest.xml → application label |
| 包名 | AndroidManifest.xml → package attribute |
| 版本号 (versionCode) | AndroidManifest.xml |
| 版本名 (versionName) | AndroidManifest.xml |
| 应用图标 | res/mipmap-* 或 res/drawable-* (取最大分辨率) |
| 最低/目标 SDK | AndroidManifest.xml → minSdkVersion / targetSdkVersion |
| 权限列表 | AndroidManifest.xml → uses-permission |
| 应用大小 | 文件系统获取 |
| 文件哈希 | SHA-256 计算（用于校验和去重判断） |
| 上传时间 | 服务器记录 |

### 3.5 不做的功能（MVP）

- ❌ Android 原生客户端
- ❌ 应用评论/评分
- ❌ OAuth/SSO
- ❌ 自动更新推送

### 3.6 移动端适配与 PWA（新增）

#### 3.6.1 移动端适配（P0）

由于用户经常在手机上打开应用商店下载 APK，移动端适配是核心需求：

| 功能 | 优先级 | 说明 |
|------|--------|------|
| 响应式布局 | P0 | 所有页面支持手机/平板/桌面自适应 |
| 移动端导航 | P0 | 侧边栏→顶部Tab，导航栏→紧凑头部 |
| 触控优化 | P0 | 按钮/链接触控区域 ≥ 44px，间距适当增大 |
| 移动端下载流程 | P0 | 下载按钮醒目，APK 直接下载到手机 |

#### 3.6.2 PWA 支持（P1）

让用户可以"添加到主屏幕"，获得类似原生应用的体验：

| 功能 | 优先级 | 说明 |
|------|--------|------|
| manifest.json | P1 | 应用名称、图标、主题色、standalone 模式 |
| Service Worker | P1 | 静态资源缓存，离线时显示回退页面 |
| 安装提示 | P2 | 首次访问时提示"添加到主屏幕" |
| 离线回退页面 | P2 | 无网络时展示"当前离线，请检查网络连接" |

---

## 四、数据库设计（修订版）

### 4.1 ER 图

```
┌──────────────────┐   ┌──────────────────┐   ┌──────────────────────┐
│      users       │   │      apps        │   │    app_versions      │
├──────────────────┤   ├──────────────────┤   ├──────────────────────┤
│ id (PK)          │   │ id (PK)          │   │ id (PK)              │
│ username         │   │ package_name (UQ)│   │ app_id (FK→apps.id) │
│ password_hash    │   │ app_name         │   │ version_name         │
│ role             │   │ description      │   │ version_code         │
│ created_at       │   │ category          │   │ is_default          │
│ updated_at       │   │ icon_path         │   │ apk_path            │
└──────────────────┘   │ created_at        │   │ file_size           │
                       │ updated_at        │   │ file_hash           │
                       └──────────────────┘   │ min_sdk              │
                                              │ target_sdk           │
                       ┌──────────────────┐   │ permissions (JSON)   │
                       │     settings     │   │ icon_path            │
                       ├──────────────────┤   │ created_at           │
                       │ key (PK)         │   │ updated_at           │
                       │ value            │   └──────────────────────┘
                       └──────────────────┘
```

### 4.2 详细表结构

#### users 表

```sql
CREATE TABLE users (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    username      TEXT    NOT NULL UNIQUE,
    password_hash TEXT    NOT NULL,
    role          TEXT    NOT NULL DEFAULT 'user',  -- 'admin' | 'user'
    created_at    DATETIME NOT NULL,
    updated_at    DATETIME NOT NULL
);
```

#### apps 表（应用本体，存储包名等不变信息）

```sql
CREATE TABLE apps (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    package_name  TEXT    NOT NULL UNIQUE,
    app_name      TEXT    NOT NULL,
    description   TEXT    NOT NULL DEFAULT '',
    category      TEXT    NOT NULL DEFAULT '',
    icon_path     TEXT    NOT NULL DEFAULT '',  -- 应用列表展示图标（取默认版本的图标）
    created_at    DATETIME NOT NULL,
    updated_at    DATETIME NOT NULL
);
```

#### app_versions 表（多版本，每个版本独立 APK 文件）

```sql
CREATE TABLE app_versions (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    app_id        INTEGER NOT NULL REFERENCES apps(id) ON DELETE CASCADE,
    version_name  TEXT    NOT NULL DEFAULT '',
    version_code  INTEGER NOT NULL DEFAULT 0,
    is_default    BOOLEAN NOT NULL DEFAULT 0,  -- 是否为默认下载版本
    apk_path      TEXT    NOT NULL,             -- 相对于存储目录的路径
    file_size     INTEGER NOT NULL DEFAULT 0,
    file_hash     TEXT    NOT NULL DEFAULT '',  -- SHA-256
    min_sdk       INTEGER NOT NULL DEFAULT 0,
    target_sdk    INTEGER NOT NULL DEFAULT 0,
    permissions   TEXT    NOT NULL DEFAULT '[]', -- JSON array
    icon_path     TEXT    NOT NULL DEFAULT '',  -- 该版本独立图标（每个版本各自提取，不共享）
    created_at    DATETIME NOT NULL,
    updated_at    DATETIME NOT NULL
);

CREATE INDEX idx_app_versions_app_id ON app_versions(app_id);
-- 同一应用下 versionCode 唯一
CREATE UNIQUE INDEX idx_app_versions_app_id_version_code ON app_versions(app_id, version_code);
```

#### settings 表（系统配置键值对）

```sql
CREATE TABLE settings (
    key           TEXT    PRIMARY KEY,
    value         TEXT    NOT NULL DEFAULT ''
);

-- 默认配置项:
-- 'access_mode'         = 'public' | 'login_required'
-- 'site_name'           = 'PocketPlay'
-- 'upload_max_size'     = '104857600'  (100MB)
```

---

## 五、API 设计（修订版）

### 5.1 认证相关

| 方法 | 径 | 说明 | 认证 |
|------|------|------|------|
| POST | `/api/v1/auth/login` | 用户登录 | 否 |
| POST | `/api/v1/auth/logout` | 登出 | 是 |
| GET | `/api/v1/auth/me` | 当前用户信息 | 是 |
| PUT | `/api/v1/auth/password` | 修改密码 | 是 |

### 5.2 用户管理（管理员）

| 方法 | 径 | 说明 |
|------|------|------|
| GET | `/api/v1/users` | 用户列表 |
| POST | `/api/v1/users` | 创建用户 |
| DELETE | `/api/v1/users/:id` | 删除用户（不能删自己） |
| PUT | `/api/v1/users/:id/role` | 修改用户角色 |

### 5.3 应用管理（管理员）

| 方法 | 径 | 说明 |
|------|------|------|
| POST | `/api/v1/apps` | 上传 APK（multipart/form-data） |
| PUT | `/api/v1/apps/:id` | 更新应用信息（名称、描述、分类） |
| DELETE | `/api/v1/apps/:id` | 删除应用及所有版本文件 |
| PUT | `/api/v1/apps/:id/versions/:vid/default` | 设置默认版本 |
| DELETE | `/api/v1/apps/:id/versions/:vid` | 删除单个版本 |

### 5.4 应用浏览

| 方法 | 路径 | 说明 | 认证 |
|------|------|------|------|
| GET | `/api/v1/apps` | 应用列表（分页、搜索） | 依访问模式 |
| GET | `/api/v1/apps/:id` | 应用详情（含版本列表） | 依访问模式 |
| GET | `/api/v1/apps/:id/versions/:vid/download` | 下载指定版本 APK | 依访问模式 |
| GET | `/api/v1/apps/:id/versions/:vid/icon` | 获取指定版本图标 | 依访问模式 |
| GET | `/api/v1/info` | 服务器信息 + 访问模式 | 否 |

### 5.5 系统设置（管理员）

| 方法 | 径 | 说明 |
|------|------|------|
| GET | `/api/v1/settings` | 获取所有设置 |
| PUT | `/api/v1/settings` | 更新设置 |

### 5.6 响应格式示例

**GET /api/v1/apps/:id（应用详情含版本列表）**

```json
{
  "code": 0,
  "message": "success",
  "data": {
    "id": 1,
    "packageName": "com.example.tool",
    "appName": "实用工具",
    "description": "一个强大的工具集",
    "category": "工具",
    "iconUrl": "/api/v1/apps/1/versions/3/icon",
    "versions": [
      {
        "id": 1,
        "versionName": "1.0.0",
        "versionCode": 1,
        "isDefault": false,
        "fileSize": 10485760,
        "downloadUrl": "/api/v1/apps/1/versions/1/download",
        "createdAt": "2025-01-15T10:00:00Z"
      },
      {
        "id": 2,
        "versionName": "1.1.0",
        "versionCode": 2,
        "isDefault": false,
        "fileSize": 11534336,
        "downloadUrl": "/api/v1/apps/1/versions/2/download",
        "createdAt": "2025-03-20T10:00:00Z"
      },
      {
        "id": 3,
        "versionName": "2.0.0-beta",
        "versionCode": 3,
        "isDefault": true,
        "fileSize": 12582912,
        "downloadUrl": "/api/v1/apps/1/versions/3/download",
        "createdAt": "2025-06-10T10:00:00Z"
      }
    ],
    "createdAt": "2025-01-15T10:00:00Z",
    "updatedAt": "2025-06-10T10:00:00Z"
  }
}
```

---

## 六、前端页面设计（修订版）

### 6.1 路由规划

```
/                       → 应用列表页（首页）
/app/:id                → 应用详情页（含版本列表）
/login                  → 登录页
/admin/apps             → 管理后台 - 应用管理
/admin/apps/upload      → 上传应用
/admin/apps/:id/edit    → 编辑应用
/admin/apps/:id/versions → 版本管理
/admin/users            → 用户管理
/admin/settings         → 系统设置（含访问模式）
```

### 6.2 页面设计要点

**用户端（类 Google Play 风格）：**

- 卡片式网格布局，应用图标 + 名称 + 最新版本号 + 简短描述
- 搜索栏在顶栏
- 应用详情页：左侧大图标 + 基本信息，下方版本列表（可展开）
- 版本列表每行显示：版本名、大小、上传时间、下载按钮
- 默认版本高亮标记

**管理端（简洁实用风格）：**

- 左侧侧边栏导航
- 应用管理表格（包名、名称、版本数、操作按钮）
- 上传页：拖拽上传区域 + 进度条
- 版本管理：版本列表 + 设置默认/删除操作
- 用户管理：简洁表格
- 设置页：访问模式开关 + 其他配置

**移动端适配要点（新增）：**

- 首页：卡片网格(4列) → 单列列表布局，搜索栏全宽
- 详情页：大图标(120px) → 紧凑图标(80px)，信息区垂直堆叠
- 登录页：固定宽度卡片(420px) → 全宽自适应卡片
- 管理后台：侧边栏(240px) → 顶部Tab导航(44px)
- 所有按钮触控区域 ≥ 44×44px
- 分类标签支持横向滚动（overflow-x: auto）

**PWA 设计要点（新增）：**

- `display: standalone` 模式运行，隐藏浏览器地址栏
- 首次访问显示"添加到主屏幕"提示（可手动触发 `beforeinstallprompt` 事件）
- 离线时展示回退页面，提示"当前离线"
- 主题色与系统设计变量 `color.primary` (#3b82f6) 保持一致

### 6.3 状态管理策略

```
认证状态 → React Context (AuthProvider)
  - currentUser
  - isAuthenticated
  - login / logout 方法

应用列表 → Jotai atoms (用于搜索、分页等异步数据)
  - appsAtom: 当前应用列表
  - searchAtom: 搜索关键词
  - pageAtom: 分页状态

简单页面状态 → useState (局部状态，无需全局)
  - 表单输入、loading 状态等
```

---

## 七、后端项目结构

```
pocketplay-server/
├── main.go                        # 入口，embed 前端静态文件
├── go.mod
├── go.sum
├── config/
│   └── config.go                  # 配置（yaml + 环境变量）
├── internal/
│   ├── model/
│   │   ├── user.go                # User 模型
│   │   ├── app.go                 # App 模型
│   │   ├── app_version.go         # AppVersion 模型
│   │   └── setting.go             # Setting 模型
│   ├── handler/
│   │   ├── auth.go                # 登录/登出/密码
│   │   ├── app.go                 # 应用 CRUD + 版本管理
│   │   ├── user.go                # 用户管理
│   │   ├── setting.go             # 系统设置
│   │   └── info.go                # 服务器信息
│   ├── service/
│   │   ├── auth.go                # 认证逻辑 (JWT + bcrypt)
│   │   ├── app.go                 # 应用管理逻辑 (含多版本)
│   │   ├── user.go                # 用户管理逻辑
│   │   └── setting.go             # 设置逻辑
│   ├── repository/
│   │   ├── user.go                # 用户数据访问
│   │   ├── app.go                 # 应用数据访问
│   │   └── setting.go             # 设置数据访问
│   ├── apk/
│   │   ├── parser.go              # APK 解析入口
│   │   ├── manifest.go            # AndroidManifest 解析
│   │   └── resources.go           # 图标提取（每个版本独立提取并保存）
│   ├── middleware/
│   │   ├── auth.go                # JWT 认证中间件
│   │   ├── access_mode.go         # 访问模式中间件（关键！）
│   │   ├── cors.go                # CORS
│   │   └── logger.go              # 日志
│   └── router/
│       └── router.go              # 路由注册
├── dist/                          # 前端构建产物（embed 引用此目录）
├── config.yaml                    # 默认配置
└── Makefile                       # 构建脚本（含 build / docker-build 命令）
```

---

## 八、前端项目结构

```
pocketplay-web/
├── index.html
├── package.json
├── vite.config.ts                 # Vite 8 配置（含 vite-plugin-pwa）
├── tsconfig.json
├── components.json                # shadcn/ui 配置
├── src/
│   ├── main.tsx
│   ├── App.tsx
│   ├── routes.tsx                 # 路由配置 (React Router v7)
│   ├── contexts/
│   │   └── AuthContext.tsx         # 认证 Context Provider
│   ├── atoms/                     # Jotai atoms
│   │   ├── apps.ts                # 应用列表相关 atoms
│   │   └── ui.ts                  # UI 状态 atoms (搜索等)
│   ├── layouts/
│   │   ├── MainLayout.tsx         # 用户端布局
│   │   └── AdminLayout.tsx        # 管理端布局
│   │   ├── MobileNav.tsx          # 移动端导航组件（底部Tab/顶部导航）
│   │   └── ResponsiveLayout.tsx   # 响应式布局切换（桌面/移动端）
│   ├── pages/
│   │   ├── HomePage.tsx           # 应用列表（含桌面卡片+移动端列表双布局）
│   │   ├── AppDetailPage.tsx      # 应用详情 + 版本列表（响应式适配）
│   │   ├── LoginPage.tsx          # 登录（响应式适配）
│   │   ├── admin/
│   │   │   ├── AppListPage.tsx    # 应用管理（桌面表格+移动端卡片列表）
│   │   │   ├── UploadPage.tsx     # 上传
│   │   │   ├── EditPage.tsx       # 编辑
│   │   │   ├── VersionPage.tsx    # 版本管理
│   │   │   ├── UserPage.tsx       # 用户管理
│   │   │   └── SettingsPage.tsx   # 系统设置
│   │   └── NotFoundPage.tsx
│   │   ├── OfflinePage.tsx        # 离线回退页面（PWA）
│   ├── hooks/
│   │   ├── useResponsive.ts       # 响应式断点检测 hook
│   │   ├── useInstallPwa.ts       # PWA 安装提示 hook（beforeinstallprompt）
│   │   └── useOffline.ts          # 离线状态检测 hook
│   ├── components/
│   │   ├── ui/                    # shadcn/ui 组件 (按需引入)
│   │   │   ├── button.tsx
│   │   │   ├── card.tsx
│   │   │   ├── input.tsx
│   │   │   ├── table.tsx
│   │   │   ├── dialog.tsx
│   │   │   ├── select.tsx
│   │   │   ├── badge.tsx
│   │   │   ├── dropdown-menu.tsx
│   │   │   └── progress.tsx
│   │   ├── AppCard.tsx            # 应用卡片（桌面端）
│   │   ├── AppListItem.tsx        # 应用列表项（移动端）
│   │   ├── AppGrid.tsx            # 应用网格（响应式列数切换）
│   │   ├── VersionList.tsx        # 版本列表
│   │   ├── SearchBar.tsx          # 搜索栏（响应式宽度）
│   │   ├── PermissionList.tsx     # 权限展示（响应式换行）
│   │   ├── FileUpload.tsx         # 拖拽上传
│   │   ├── AuthGuard.tsx          # 路由守卫
│   │   ├── InstallPrompt.tsx      # PWA 安装引导弹窗
│   │   ├── AdminTabs.tsx          # 移动端管理 Tab 导航
│   │   ├── MobileHeader.tsx       # 移动端顶部栏
│   ├── services/
│   │   ├── api.ts                 # Axios 实例
│   │   ├── auth.ts                # 认证 API
│   │   ├── apps.ts                # 应用 API
│   │   ├── users.ts               # 用户 API
│   │   └── settings.ts            # 设置 API
│   ├── types/
│   │   ├── app.ts
│   │   ├── user.ts
│   │   └── api.ts
│   └── utils/
│       ├── format.ts              # 文件大小、日期格式化
│       ├── responsive.ts          # 响应式断点常量和工具函数
│       └── constants.ts
└── public/
    ├── default-icon.svg           # 默认应用图标 fallback
    ├── pwa-192x192.png            # PWA 图标 192px
    ├── pwa-512x512.png            # PWA 图标 512px
    └── favicon.svg                # 网站 favicon
```

---

## 九、APK 解析技术方案

### 9.1 解析流程

```
1. 接收上传 APK → 保存到临时目录
2. archive/zip 打开 APK
3. 提取 AndroidManifest.xml → androidbinary 解析
   - package_name, version_code, version_name
   - min_sdk, target_sdk
   - uses-permission 列表
   - application label (应用名)
4. 提取图标 → res/mipmap-* 或 res/drawable-* (选最大分辨率)
5. 计算 APK SHA-256 哈希
6. 移动 APK 到正式存储目录 (按包名+版本组织)
7. 保存图标到 icons 目录
8. 写入数据库 (apps + app_versions)
```

### 9.2 存储目录组织

```
data/
├── apks/
│   └── {package_name}/
│       ├── {version_code}_{version_name}.apk
│       └── ...
├── icons/
│   └── {package_name}/
│       ├── {version_code}_icon.png
│       └── ...
└── pocketplay.db
```

### 9.3 依赖库

```
github.com/shogo82148/androidbinary    # AndroidManifest 解析
github.com/glebarez/sqlite             # 纯 Go SQLite 驱动 (无 CGO)
gorm.io/gorm                           # ORM
github.com/gin-gonic/gin               # HTTP 框架
github.com/golang-jwt/jwt/v5           # JWT
golang.org/x/crypto                    # bcrypt
```

---

## 十、访问模式中间件（核心设计）

这是新增的关键功能，中间件逻辑如下：

```go
func AccessModeMiddleware(db *gorm.DB) gin.HandlerFunc {
    return func(c *gin.Context) {
        // 从 settings 表读取 access_mode
        mode := getSetting(db, "access_mode") // "public" 或 "login_required"

        if mode == "public" {
            // 公开模式：直接放行，浏览/下载无需认证
            c.Next()
            return
        }

        // login_required 模式：所有请求必须携带有效 JWT
        token := c.GetHeader("Authorization")
        if token == "" {
            // 未登录 → 401
            c.AbortWithStatusJSON(401, gin.H{
                "code": 401,
                "message": "login_required",
            })
            return
        }

        // 验证 JWT → 放行
        // ... JWT 验证逻辑
        c.Next()
    }
}
```

前端配合：
- `GET /api/v1/info` 无需认证，返回 `{ accessMode: "public" | "login_required" }`
- 前端根据 `accessMode` 决定是否显示登录页
- 管理员操作（上传/删除等）始终需要 JWT + admin 角色

---

## 十一、部署方案

> **实现现状（与本章设计的差异）**：本章为早期设计稿，实际实现有以下出入，请以代码为准：
> - **未使用 `go:embed`**：前端 `dist/` 由后端在运行时从磁盘提供（`routes.serveFrontend` 按 `../pocketplay-web/dist` → `dist` → `./dist` 探测），因此并非真正的"单文件"，二进制旁需带 `dist/` 目录。
> - **未使用配置文件（`-config config.yaml`）**：所有配置均通过环境变量读取（见 `config/config.go` 与各 README 的环境变量表）。
> - **`JWT_SECRET`**：留空时随机生成并持久化到数据库，不再使用硬编码默认值。
> - **Docker 运行阶段以非 root 用户（`app`）运行**。
>
> 下文保留原始设计以供参考。

项目支持两种部署方式：**单二进制直接运行** 和 **Docker 容器部署**，用户可按场景选择。

### 11.1 单二进制部署

Go 编译为单一可执行文件，前端通过 `embed` 内嵌，无外部依赖：

```go
// main.go 使用 Go embed
//go:embed dist/*
var staticFiles embed.FS

func main() {
    // ...
    // 静态文件服务
    r.StaticFS("/", http.FS(staticFiles))
    // API 路由
    // ...
}
```

部署命令：
```bash
# 编译（交叉编译示例：Linux 目标）
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o pocketplay-server .

# 运行（首次运行自动创建数据库和默认管理员）
./pocketplay-server

# 指定配置文件路径
./pocketplay-server -config /etc/pocketplay/config.yaml
```

**优点**：
- 零依赖，下载即用
- 适合 VPS、本地开发机等轻量部署
- SQLite 数据库和文件存储在同一目录，管理简单

### 11.2 Docker 容器部署

提供 Dockerfile 和 docker-compose.yml，适合容器化环境：

**Dockerfile（多阶段构建）：**

```dockerfile
# ========== 阶段 1：构建前端 ==========
FROM node:22-alpine AS frontend-builder

WORKDIR /app/web
COPY pocketplay-web/ .
RUN npm ci && npm run build

# ========== 阶段 2：构建后端 ==========
FROM golang:1.26-alpine AS backend-builder

WORKDIR /app/server
COPY pocketplay-server/ .
# 将前端构建产物复制到后端的 embed 目录
COPY --from=frontend-builder /app/web/dist ./dist
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o pocketplay-server .

# ========== 阶段 3：最终运行镜像 ==========
FROM alpine:3.21

RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app

# 复制二进制
COPY --from=backend-builder /app/server/pocketplay-server .
# 复制默认配置
COPY pocketplay-server/config.yaml ./config.yaml

# 数据持久化目录
VOLUME /app/data

EXPOSE 8080

ENTRYPOINT ["./pocketplay-server"]
CMD ["-config", "/app/config.yaml"]
```

**docker-compose.yml：**

```yaml
version: "3.8"

services:
  pocketplay:
    build:
      context: .
      dockerfile: Dockerfile
    container_name: pocketplay
    ports:
      - "8080:8080"
    volumes:
      - pocketplay-data:/app/data    # 数据持久化（数据库+APK+图标）
      - ./config.yaml:/app/config.yaml # 自定义配置
    environment:
      - TZ=Asia/Shanghai
    restart: unless-stopped

volumes:
  pocketplay-data:
    name: pocketplay-data
```

**Docker 部署命令：**

```bash
# 方式一：docker-compose（推荐）
docker compose up -d

# 方式二：直接 Docker 运行
docker run -d \
  --name pocketplay \
  -p 8080:8080 \
  -v pocketplay-data:/app/data \
  -v ./config.yaml:/app/config.yaml \
  pocketplay:latest

# 查看日志
docker logs -f pocketplay

# 停止
docker compose down
```

**优点**：
- 标准化容器化部署，环境一致
- 数据通过 Volume 持久化，容器重启不丢失
- 适合云服务器、Kubernetes 等容器编排平台
- 升级方便：只需拉取新镜像重启

### 11.3 配置文件

```yaml
server:
  port: 8080
  host: "0.0.0.0"

database:
  path: "./data/pocketplay.db"

storage:
  base_dir: "./data"    # 可指定任意本地目录（Docker 中建议使用 Volume 路径）
  apk_subdir: "apks"
  icon_subdir: "icons"

auth:
  jwt_secret: "change-me-in-production"
  token_expire_hours: 24

defaults:
  admin_username: "admin"
  admin_password: "admin123"  # 首次启动创建，之后从数据库读取
```

### 11.4 项目根目录结构（包含部署文件）

```
PocketPlay/
├── pocketplay-server/         # Go 后端
│   ├── main.go
│   ├── go.mod / go.sum
│   ├── internal/
│   ├── config/
│   ├── config.yaml
│   └── Makefile
├── pocketplay-web/            # React 前端
│   ├── package.json
│   ├── vite.config.ts
│   ├── src/
│   └── dist/                    # 构建产物（由 Vite 生成）
├── docs/                        # 开发文档
│   └── DEVELOPMENT_PLAN.md      # 本方案文档
├── Dockerfile                   # 多阶段构建（前端→后端→运行）
├── docker-compose.yml           # Docker Compose 配置
├── .dockerignore                # Docker 构建忽略文件
├── .gitignore                   # Git 忽略规则
└── README.md                    # 项目说明 + 部署指南
```

---

## 十二、开发阶段规划

### 第一阶段：基础架构（2-3天）

- [ ] Go 项目初始化（Go 1.26, Gin v1.12, GORM v1.26）
- [ ] React 项目初始化（Vite 8, React 19, Tailwind v4, shadcn/ui）
- [ ] PWA 基础配置（vite-plugin-pwa + manifest.json + PWA 图标）
- [ ] 响应式布局框架（ResponsiveLayout + useResponsive hook + 断点常量）
- [ ] 数据库模型 + 自动迁移
- [ ] 基础路由和中间件框架
- [ ] 前后端联调

### 第二阶段：认证 + 用户系统（2天）

- [ ] JWT 认证 + bcrypt
- [ ] 登录/登出/修改密码 API
- [ ] 用户管理 CRUD API
- [ ] 访问模式中间件
- [ ] 前端 AuthContext + 登录页（响应式适配）
- [ ] PWA 安装引导组件（InstallPrompt + useInstallPwa hook）

### 第三阶段：APK 核心（3天）

- [ ] APK 解析模块（manifest + icon 提取）
- [ ] APK 上传 API（multipart，含多版本逻辑）
- [ ] 应用列表/详情 API
- [ ] 版本列表/下载/删除 API
- [ ] 设置默认版本 API
- [ ] 前端应用列表页（桌面端 AppCard + 移动端 AppListItem 双布局）
- [ ] 前端详情页（响应式：大图标→紧凑图标，版本列表适配）
- [ ] 下载流程优化（移动端 APK 直传到手机）

### 第四阶段：管理后台（2-3天）

- [ ] 应用管理列表（桌面版表格 + 移动版卡片列表）
- [ ] 移动端管理导航（AdminTabs 组件替代侧边栏）
- [ ] 上传页（拖拽 + 进度）
- [ ] 版本管理页
- [ ] 用户管理页
- [ ] 系统设置页（访问模式开关）

### 第五阶段：完善优化 + 部署（1-2天）

- [ ] 搜索 + 分页
- [ ] 响应式适配完善（触控区域、间距、字号调整）
- [ ] 离线回退页面（OfflinePage.tsx + Service Worker 离线策略）
- [ ] 错误处理 + fallback 默认图标
- [ ] PWA 图标生成（从 SVG Logo 自动生成多尺寸 PNG）
- [ ] 打包嵌入前端（Go embed dist/）
- [ ] 编写 Dockerfile（多阶段构建）
- [ ] 编写 docker-compose.yml
- [ ] 编写 .dockerignore
- [ ] 编写 Makefile（build / docker-build / run 命令）
- [ ] 部署文档（README.md）

**总计预估：10-12天**

---

## 十三、与 Selfdroid 对比（修订版）

| 维度 | Selfdroid | PocketPlay v2.1 |
|------|-----------|------------------|
| 后端 | Python 3 / Flask | Go 1.26 / Gin v1.12 |
| 前端 | SSR (Jinja2) | CSR (React 19 SPA) |
| UI | 传统模板 | Tailwind v4 + shadcn/ui |
| 数据库 | 文件系统 | SQLite (GORM) |
| 认证 | Session | JWT |
| 版本管理 | 单版本 | 多版本共存 |
| 用户系统 | 双密码 | 多用户 + 角色权限 |
| 访问控制 | 固定模式 | 可配置公开/登录模式 |
| 部署 | uWSGI + Nginx | 单二进制 + Docker |
| 构建 | 传统 | Vite 8 (Rolldown/Rust) |

---

## 十四、风险评估（修订版）

| 风险 | 影响 | 缓解措施 |
|------|------|---------|
| Go APK 解析库成熟度 | 元数据提取不全 | 先支持基础字段，逐步完善 |
| 多版本文件管理复杂度 | 目录结构需清晰 | 按包名+版本号组织，数据库记录完整路径 |
| 大文件上传 | 内存压力 | 流式上传 + 文件大小限制 |
| SQLite 并发 | 多人上传冲突 | 加 WAL 模式，单管理场景足够 |
| Docker Volume 数据持久化 | 容器重建可能丢数据 | docker-compose 使用 named volume |

---

## 十五、已确认事项 & 待确认事项

### 已确认（评审结论）

| 事项 | 结论 |
|------|------|
| React Router 版本 | v7（稳定成熟） |
| 图标存储策略 | 每个版本独立图标，不共享 |
| Docker 支持 | 包含 Dockerfile + docker-compose.yml |
| MVP 不含应用截图 | 不做 |
| MVP 不含 APK 签名校验 | 不做 |
| MVP 不含下载统计 | 不做 |
| 移动端适配 | P0，所有页面响应式适配 |
| PWA 支持 | P1，standalone 模式 + Service Worker + 安装引导 |

> **文档状态：已确认，可执行（v2.2 最终版，增加移动端适配 + PWA）**
