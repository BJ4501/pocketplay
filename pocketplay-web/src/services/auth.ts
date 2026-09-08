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

  changePassword(oldPassword: string, newPassword: string) {
    return http.put<void>('/auth/password', {
      old_password: oldPassword,
      new_password: newPassword,
    })
  },
}
