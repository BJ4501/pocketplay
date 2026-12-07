import { http } from './api'
import type { LoginRequest, LoginResponse } from '@/types/app'

export interface CurrentUser {
  user_id: number
  username: string
  role: string
}

export const authService = {
  login(data: LoginRequest) {
    return http.post<LoginResponse>('/auth/login', data)
  },

  getMe() {
    return http.get<CurrentUser>('/auth/me')
  },

  /** 修改密码；服务端会吊销旧 token 并返回新 token，调用方需替换本地凭证 */
  changePassword(oldPassword: string, newPassword: string) {
    return http.put<{ token: string }>('/auth/password', {
      old_password: oldPassword,
      new_password: newPassword,
    })
  },
}
