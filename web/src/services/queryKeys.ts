import type { AppListParams } from './apps'

/**
 * TanStack Query 的键集中在这里定义，避免各页面手写字符串导致失效范围对不上。
 * 失效整个列表用 queryKeys.apps.all，失效单个应用用 queryKeys.apps.detail(id)。
 */
export const queryKeys = {
  apps: {
    all: ['apps'] as const,
    list: (params: AppListParams) => ['apps', 'list', params] as const,
    detail: (id: number) => ['apps', 'detail', id] as const,
    categories: ['apps', 'categories'] as const,
  },
  users: {
    all: ['users'] as const,
  },
  settings: {
    public: ['settings', 'public'] as const,
  },
}
