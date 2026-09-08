import api from './api'
import type { AppInfo, AppSummary, AppVersion, PaginatedResponse } from '@/types/app'

// 给 <img>/下载等原生请求的 URL 附加 token（这些请求无法设置 Authorization 头）。
// 仅在非 public 模式下附加：公开模式 GET 本就放行，附加 token 只会让每个 <img>
// 带上长效凭证、并因 token 变化导致浏览器缓存 key 失效。
function withToken(url: string): string {
  if (typeof window === 'undefined') return url
  if (localStorage.getItem('pp-access-mode') === 'public') return url
  const token = localStorage.getItem('token')
  return token ? `${url}?token=${encodeURIComponent(token)}` : url
}

export const appsService = {
  list(params?: { search?: string; category?: string; page?: number; page_size?: number }) {
    return api.get<{ code: number; data: PaginatedResponse<AppSummary> }>('/apps', { params })
  },

  getById(id: number) {
    return api.get<{ code: number; data: AppInfo }>(`/apps/${id}`)
  },

  getCategories() {
    return api.get<{ code: number; data: string[] }>('/apps/categories')
  },

  upload(formData: FormData, onProgress?: (percent: number) => void) {
    return api.post<{ code: number; data: { app: AppInfo; version: AppVersion } }>(
      '/apps/upload',
      formData,
      {
        headers: { 'Content-Type': 'multipart/form-data' },
        // 大文件上传可能远超默认 30s，取消整体超时（进度回调仍可反馈）
        timeout: 0,
        onUploadProgress: (e) => {
          if (onProgress && e.total) {
            onProgress(Math.round((e.loaded / e.total) * 100))
          }
        },
      }
    )
  },

  update(id: number, data: { name?: string; description?: string; category?: string }) {
    return api.put(`/apps/${id}`, data)
  },

  delete(id: number) {
    return api.delete(`/apps/${id}`)
  },

  setDefaultVersion(appId: number, versionId: number) {
    return api.put(`/apps/${appId}/default-version/${versionId}`)
  },

  deleteVersion(appId: number, versionId: number) {
    return api.delete(`/apps/${appId}/versions/${versionId}`)
  },

  getDownloadUrl(versionId: number) {
    return withToken(`/api/download/${versionId}`)
  },

  getIconUrl(appId: number) {
    return withToken(`/api/apps/${appId}/icon`)
  },

  getVersionIconUrl(appId: number, versionId: number) {
    return withToken(`/api/apps/${appId}/versions/${versionId}/icon`)
  },
}
