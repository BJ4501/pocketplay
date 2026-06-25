import { useResponsive } from '@/hooks/useResponsive'
import { AppCard } from '@/components/AppCard'
import { AppListItem } from '@/components/AppListItem'
import type { AppInfo } from '@/types/app'

interface AppGridProps {
  apps: AppInfo[]
  loading?: boolean
}

export function AppGrid({ apps, loading }: AppGridProps) {
  const { isMobile } = useResponsive()

  if (loading) {
    return (
      <div className="flex items-center justify-center py-20">
        <div className="w-8 h-8 border-2 border-primary border-t-transparent rounded-full animate-spin" />
      </div>
    )
  }

  if (apps.length === 0) {
    return (
      <div className="text-center py-16">
        <p className="text-text-secondary">暂无应用</p>
      </div>
    )
  }

  if (isMobile) {
    return (
      <div className="space-y-3">
        {apps.map((app) => (
          <AppListItem key={app.id} app={app} />
        ))}
      </div>
    )
  }

  return (
    <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4 gap-4">
      {apps.map((app) => (
        <AppCard key={app.id} app={app} />
      ))}
    </div>
  )
}
