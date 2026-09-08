import api from './api'
import type { PublicSettings } from '@/types/app'

export const settingsService = {
  getPublic() {
    return api.get<{ code: number; data: PublicSettings }>('/settings/public')
  },

  update(data: { site_name?: string; access_mode?: string; upload_max_size?: number }) {
    return api.put('/settings', data)
  },
}
