import api from './api'
import type { LoginRequest, LoginResponse } from '@/types/app'

export const authService = {
  login(data: LoginRequest) {
    return api.post<{ code: number; data: LoginResponse }>('/auth/login', data)
  },

  getMe() {
    return api.get<{ code: number; data: { user_id: number; username: string; role: string } }>(
      '/auth/me'
    )
  },

  changePassword(oldPassword: string, newPassword: string) {
    return api.put('/auth/password', {
      old_password: oldPassword,
      new_password: newPassword,
    })
  },
}
