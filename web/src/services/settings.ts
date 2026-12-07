import { http } from './api'
import type { PublicSettings } from '@/types/app'

export interface UpdateSettingsPayload {
  site_name?: string
  access_mode?: string
  upload_max_size?: number
}

export const settingsService = {
  getPublic() {
    return http.get<PublicSettings>('/settings/public')
  },

  update(data: UpdateSettingsPayload) {
    return http.put<PublicSettings>('/settings', data)
  },
}
