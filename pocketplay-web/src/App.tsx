import { useEffect } from 'react'
import { AuthProvider } from '@/contexts/AuthContext'
import { Provider as JotaiProvider, useSetAtom } from 'jotai'
import { QueryClient, QueryClientProvider, useQuery } from '@tanstack/react-query'
import AppRoutes from '@/routes'
import { settingsService } from '@/services/settings'
import { queryKeys } from '@/services/queryKeys'
import { accessModeAtom, siteNameAtom } from '@/atoms/settings'
import { Toaster } from '@/components/Toast'
import { ConfirmDialog } from '@/components/ConfirmDialog'

// 服务端数据统一由 TanStack Query 管理：自动处理 loading/error/缓存/去重。
// NAS 内网场景下数据变动不频繁，给一个较长的 staleTime，失败只重试一次。
const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 30_000,
      retry: 1,
      refetchOnWindowFocus: false,
    },
  },
})

// 启动时加载一次公开设置（访问模式、站点名称等），写入全局 atom 供 UI 使用
function SettingsLoader() {
  const setAccessMode = useSetAtom(accessModeAtom)
  const setSiteName = useSetAtom(siteNameAtom)
  const { data } = useQuery({
    queryKey: queryKeys.settings.public,
    queryFn: settingsService.getPublic,
  })

  useEffect(() => {
    if (!data) return
    if (data.access_mode) setAccessMode(data.access_mode)
    if (data.site_name) setSiteName(data.site_name)
  }, [data, setAccessMode, setSiteName])

  return null
}

export default function App() {
  return (
    <QueryClientProvider client={queryClient}>
      <JotaiProvider>
        <AuthProvider>
          <SettingsLoader />
          <AppRoutes />
          <Toaster />
          <ConfirmDialog />
        </AuthProvider>
      </JotaiProvider>
    </QueryClientProvider>
  )
}
