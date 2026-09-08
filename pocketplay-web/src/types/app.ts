export interface AppBase {
  id: number
  package_name: string
  name: string
  description: string
  category: string
  icon_path: string
  default_version_id: number | null
  created_at: string
  updated_at: string
}

/** 详情接口（GET /apps/:id、上传响应）返回的完整应用，含全部版本 */
export interface AppInfo extends AppBase {
  versions: AppVersion[]
}

/** 列表接口（GET /apps）返回的精简应用：只带版本数量与展示用版本 */
export interface AppSummary extends AppBase {
  version_count: number
  display_version: AppVersionBrief | null
}

/** 列表接口里的精简版本信息 */
export interface AppVersionBrief {
  id: number
  app_id: number
  version_name: string
  version_code: number
  file_size: number
}

export interface AppVersion {
  id: number
  app_id: number
  version_name: string
  version_code: number
  file_size: number
  icon_path: string
  min_sdk: number
  target_sdk: number
  permissions: string
  change_log: string
  downloads: number
  file_hash?: string
  created_at: string
}

export interface User {
  id: number
  username: string
  role: 'admin' | 'user'
  created_at: string
  updated_at: string
}

export interface LoginRequest {
  username: string
  password: string
}

export interface LoginResponse {
  token: string
  user_id: number
  username: string
  role: string
}

export interface PublicSettings {
  site_name: string
  access_mode: 'public' | 'login_required'
  upload_max_size: number // 字节
}

export interface PaginatedResponse<T> {
  apps: T[]
  total: number
  page: number
  page_size: number
}
