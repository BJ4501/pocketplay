import { http } from './api'
import type { User } from '@/types/app'

export interface CreateUserPayload {
  username: string
  password: string
  role: string
}

export const usersService = {
  list() {
    return http.get<User[]>('/users')
  },

  create(data: CreateUserPayload) {
    return http.post<User>('/users', data)
  },

  updateRole(id: number, role: string) {
    return http.put<User>(`/users/${id}/role`, { role })
  },

  delete(id: number) {
    return http.delete<void>(`/users/${id}`)
  },
}
