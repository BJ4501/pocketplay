import api from './api'
import type { AppInfo, PaginatedResponse } from '@/types/app'

export const appsService = {
  list(params?: { search?: string; category?: string; page?: number; page_size?: number }) {
    return api.get<{ code: number; data: PaginatedResponse<AppInfo> }>('/apps', { params })
  },

  getById(id: number) {
    return api.get<{ code: number; data: AppInfo }>(`/apps/${id}`)
  },

  getCategories() {
    return api.get<{ code: number; data: string[] }>('/apps/categories')
  },

  upload(formData: FormData) {
    return api.post('/apps/upload', formData, {
      headers: { 'Content-Type': 'multipart/form-data' },
    })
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
    return `/api/download/${versionId}`
  },
}
