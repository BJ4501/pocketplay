import { AppCard } from '@/components/AppCard'
import { Spinner } from '@/components/Spinner'
import type { AppSummary } from '@/types/app'

interface AppGridProps {
  apps: AppSummary[]
  loading?: boolean
  error?: string | null
  onRetry?: () => void
}

export function AppGrid({ apps, loading, error, onRetry }: AppGridProps) {
  if (loading) {
    return (
      <div className="flex items-center justify-center py-20">
        <Spinner />
      </div>
    )
  }

  if (error) {
    return (
      <div className="text-center py-16">
        <p className="text-danger mb-3">加载失败：{error}</p>
        {onRetry && (
          <button
            onClick={onRetry}
            className="px-4 h-9 text-sm border border-border rounded-lg hover:bg-surface transition-colors"
          >
            重试
          </button>
        )}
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

  // 移动端单列、宽屏多列，全部交给 CSS：不再按 isMobile 渲染两套卡片
  return (
    <div className="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-3 gap-3 md:gap-4">
      {apps.map((app) => (
        <AppCard key={app.id} app={app} />
      ))}
    </div>
  )
}
