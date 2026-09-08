import { Link } from 'react-router-dom'
import type { AppInfo } from '@/types/app'
import { appsService } from '@/services/apps'
import { triggerDownload } from '@/utils/download'
import { Download } from 'lucide-react'

interface AppCardProps {
  app: AppInfo
}

export function AppCard({ app }: AppCardProps) {
  const latestVersion = app.versions?.[0]
  const defaultVersion = app.versions?.find((v) => v.id === app.default_version_id)
  const displayVer = defaultVersion || latestVersion
  const versionCount = app.versions?.length || 0

  const handleDownload = (e: React.MouseEvent) => {
    e.preventDefault()
    e.stopPropagation()
    if (displayVer) {
      triggerDownload(appsService.getDownloadUrl(displayVer.id))
    }
  }

  return (
    <Link
      to={`/app/${app.id}`}
      className="group flex flex-col gap-3 bg-card border border-border rounded-xl p-4 hover:shadow-md hover:border-primary/30 transition-all duration-200"
    >
      {/* Icon + name + package */}
      <div className="flex items-center gap-3">
        <div className="w-14 h-14 rounded-lg bg-surface border border-border flex items-center justify-center shrink-0 p-1.5">
          {app.icon_path ? (
            <img
              src={appsService.getIconUrl(app.id)}
              alt={app.name}
              className="w-full h-full object-contain"
            />
          ) : (
            <span className="text-xl font-bold text-primary">{app.name.charAt(0)}</span>
          )}
        </div>
        <div className="min-w-0">
          <h3 className="font-bold text-text-primary truncate">{app.name}</h3>
          <p className="text-xs text-text-secondary truncate">{app.package_name}</p>
        </div>
      </div>

      {/* Description */}
      <p className="text-sm text-text-secondary line-clamp-2 min-h-[2.5rem]">
        {app.description || '暂无描述'}
      </p>

      {/* Version info */}
      <div className="flex items-center justify-between">
        <span className="text-xs text-text-secondary">
          {displayVer ? `v${displayVer.version_name}` : '暂无版本'}
        </span>
        {versionCount > 0 && (
          <span className="px-2 py-0.5 bg-surface rounded-full text-xs text-text-secondary">
            {versionCount}个版本
          </span>
        )}
      </div>

      {/* Download button */}
      <button
        onClick={handleDownload}
        disabled={!displayVer}
        className="flex items-center justify-center gap-2 h-10 w-full bg-primary text-white rounded-lg text-sm font-bold hover:bg-primary-dark disabled:opacity-50 transition-colors"
      >
        <Download size={16} />
        <span>下载 APK</span>
      </button>
    </Link>
  )
}
