# PocketPlay Web

PocketPlay 自托管 APK 应用商店的前端，基于 React + TypeScript + Vite 构建，支持响应式布局与 PWA。

## 技术栈

- **框架**: React 19 + TypeScript 6
- **构建**: Vite 8（Rolldown）
- **样式**: Tailwind CSS 4
- **状态**: Jotai（`atoms/`）+ 少量 React Context（`contexts/AuthContext`）
- **路由**: React Router 7（`BrowserRouter`，History 模式）
- **请求**: axios（统一封装在 `services/api.ts`）
- **PWA**: vite-plugin-pwa（Workbox）
- **Lint**: oxlint

## 开发

```bash
npm install
npm run dev
```

开发服务器运行在 http://localhost:5173，通过 `vite.config.ts` 的 proxy 将 `/api` 代理到后端 http://localhost:8080。请先启动后端（见 `../pocketplay-server`）。

## 构建

```bash
npm run build      # tsc 类型检查 + vite 打包，产物在 dist/
npm run preview    # 本地预览打包产物
npm run lint       # oxlint
```

生产部署时，后端会从磁盘 `dist/` 目录提供这些静态资源（详见根目录 README 与 Dockerfile）。

## 目录结构

```
src/
├── pages/          # 页面（首页、详情、登录、修改密码、admin/* 后台页）
├── components/     # 通用组件（AppHeader、AppGrid、Pagination、AuthGuard 等）
├── layouts/        # 布局（MainLayout、AdminLayout）
├── contexts/       # AuthContext（登录态，启动时调用 /auth/me 校验）
├── atoms/          # Jotai 状态（settings：访问模式/站点名称；apps：搜索/分类）
├── hooks/          # useResponsive、useDebounce、useInstallPwa、useOffline
├── services/       # API 封装（api/auth/apps/settings/users）
├── types/          # TypeScript 类型
└── utils/          # 常量与工具函数
```

## 与后端的约定

- 所有请求走 `services/api.ts` 的 axios 实例：请求拦截器附加 `Authorization: Bearer <token>`；响应按 `code !== 0` 判失败；遇 HTTP 401 清除本地凭证并广播 `auth:unauthorized` 事件（由 `AuthProvider` 处理，不做整页跳转）。
- 访问模式取值为 `'public' | 'login_required'`（与后端一致）。
- 站点名称、访问模式、上传上限由 `GET /api/settings/public` 提供，启动时写入 Jotai atom。
