import { Link } from 'react-router-dom'
import type { AppInfo } from '@/types/app'
import { formatFileSize } from '@/utils/format'
import { Download } from 'lucide-react'

interface AppListItemProps {
  app: AppInfo
}

export function AppListItem({ app }: AppListItemProps) {
  const latestVersion = app.versions?.[0]
  const defaultVersion = app.versions?.find((v) => v.id === app.default_version_id)
  const displayVer = defaultVersion || latestVersion

  return (
    <Link
      to={`/app/${app.id}`}
      className="flex items-center gap-3 bg-card border border-border rounded-xl p-3 active:bg-surface transition-colors"
      style={{ minHeight: 88 }}
    >
      {/* Icon */}
      <div className="w-14 h-14 rounded-xl bg-gradient-to-br from-primary/20 to-purple-500/20 flex items-center justify-center shrink-0">
        {app.icon_path ? (
          <img
            src={`/api/icons/${app.icon_path}`}
            alt={app.name}
            className="w-10 h-10 object-contain"
          />
        ) : (
          <div className="w-9 h-9 rounded-lg bg-primary flex items-center justify-center text-white text-base font-bold">
            {app.name.charAt(0)}
          </div>
        )}
      </div>

      {/* Info */}
      <div className="flex-1 min-w-0">
        <h3 className="font-semibold text-sm text-text-primary truncate">
          {app.name}
        </h3>
        <p className="text-xs text-text-secondary mt-0.5 truncate">
          {app.description || '暂无描述'}
        </p>
        {displayVer && (
          <div className="flex items-center gap-1.5 mt-1 text-[11px] text-text-muted">
            <span>v{displayVer.version_name}</span>
            <span>·</span>
            <span>{formatFileSize(displayVer.file_size || 0)}</span>
          </div>
        )}
      </div>

      {/* Download button */}
      <div className="w-9 h-9 rounded-lg bg-primary flex items-center justify-center text-white shrink-0">
        <Download size={16} />
      </div>
    </Link>
  )
}
