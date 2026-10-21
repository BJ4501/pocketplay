import axios, { type AxiosRequestConfig } from 'axios'
import type { ApiResponse } from '@/types/api'

/**
 * ApiError 是 service 层抛出的统一错误：message 为可直接展示的中文文案，
 * status 为 HTTP 状态码（网络错误、超时等没有响应时为 undefined），
 * 便于调用方区分"凭证失效"与"暂时连不上服务器"。
 */
export class ApiError extends Error {
  readonly status?: number

  constructor(message: string, status?: number) {
    super(message)
    this.name = 'ApiError'
    this.status = status
  }
}

const api = axios.create({
  baseURL: '/api',
  timeout: 30000,
})

// Request interceptor - attach token
api.interceptors.request.use((config) => {
  const token = localStorage.getItem('token')
  if (token) {
    config.headers.Authorization = `Bearer ${token}`
  }
  return config
})

// Response interceptor - handle errors
api.interceptors.response.use(
  (response) => {
    const data = response.data as ApiResponse
    if (data.code !== 0) {
      return Promise.reject(new ApiError(data.message || '请求失败', response.status))
    }
    return response
  },
  (error) => {
    const status: number | undefined = error.response?.status
    if (status === 401) {
      // 只清凭证并广播事件，由 AuthProvider/AuthGuard 通过 SPA 路由跳转，
      // 不做整页 window.location 跳转（避免丢失 SPA 状态与明显闪烁）。
      localStorage.removeItem('token')
      localStorage.removeItem('user')
      if (typeof window !== 'undefined') {
        window.dispatchEvent(new CustomEvent('auth:unauthorized'))
      }
    }
    const message = error.response?.data?.message || error.message || '网络错误'
    return Promise.reject(new ApiError(message, status))
  }
)

/**
 * http 在 axios 之上再包一层：直接解包统一响应里的 data 字段，
 * 让每个 service 都能返回类型化的 Promise<T>，调用处不用再写 res.data.data。
 * 失败时（业务 code != 0 或网络/HTTP 错误）由拦截器抛出带中文消息的 Error。
 */
async function request<T>(config: AxiosRequestConfig): Promise<T> {
  const res = await api.request<ApiResponse<T>>(config)
  return res.data.data as T
}

export const http = {
  get: <T>(url: string, config?: AxiosRequestConfig) =>
    request<T>({ ...config, method: 'GET', url }),
  post: <T>(url: string, data?: unknown, config?: AxiosRequestConfig) =>
    request<T>({ ...config, method: 'POST', url, data }),
  put: <T>(url: string, data?: unknown, config?: AxiosRequestConfig) =>
    request<T>({ ...config, method: 'PUT', url, data }),
  delete: <T>(url: string, config?: AxiosRequestConfig) =>
    request<T>({ ...config, method: 'DELETE', url }),
}
