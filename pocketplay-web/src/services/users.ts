import api from './api'
import type { User } from '@/types/app'

export const usersService = {
  list() {
    return api.get<{ code: number; data: User[] }>('/users')
  },

  create(data: { username: string; password: string; role: string }) {
    return api.post('/users', data)
  },

  updateRole(id: number, role: string) {
    return api.put(`/users/${id}/role`, { role })
  },

  delete(id: number) {
    return api.delete(`/users/${id}`)
  },
}
