import { useEffect } from 'react'
import { AuthProvider } from '@/contexts/AuthContext'
import { Provider as JotaiProvider, useSetAtom } from 'jotai'
import AppRoutes from '@/routes'
import { settingsService } from '@/services/settings'
import { accessModeAtom, siteNameAtom } from '@/atoms/settings'
import { Toaster } from '@/components/Toast'
import { ConfirmDialog } from '@/components/ConfirmDialog'

// 启动时加载一次公开设置（访问模式、站点名称等），供全局使用
function SettingsLoader() {
  const setAccessMode = useSetAtom(accessModeAtom)
  const setSiteName = useSetAtom(siteNameAtom)
  useEffect(() => {
    settingsService
      .getPublic()
      .then((res) => {
        const data = res.data.data
        if (data?.access_mode) setAccessMode(data.access_mode)
        if (data?.site_name) setSiteName(data.site_name)
      })
      .catch(() => {})
  }, [setAccessMode, setSiteName])
  return null
}

export default function App() {
  return (
    <JotaiProvider>
      <AuthProvider>
        <SettingsLoader />
        <AppRoutes />
        <Toaster />
        <ConfirmDialog />
      </AuthProvider>
    </JotaiProvider>
  )
}
