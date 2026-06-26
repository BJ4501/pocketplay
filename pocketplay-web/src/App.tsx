import { useEffect } from 'react'
import { AuthProvider } from '@/contexts/AuthContext'
import { Provider as JotaiProvider, useSetAtom } from 'jotai'
import AppRoutes from '@/routes'
import { settingsService } from '@/services/settings'
import { accessModeAtom } from '@/atoms/settings'

// 启动时加载一次公开设置（访问模式等），供全局使用
function SettingsLoader() {
  const setAccessMode = useSetAtom(accessModeAtom)
  useEffect(() => {
    settingsService
      .getPublic()
      .then((res) => {
        const mode = res.data.data?.access_mode
        if (mode) setAccessMode(mode)
      })
      .catch(() => {})
  }, [setAccessMode])
  return null
}

export default function App() {
  return (
    <JotaiProvider>
      <AuthProvider>
        <SettingsLoader />
        <AppRoutes />
      </AuthProvider>
    </JotaiProvider>
  )
}
