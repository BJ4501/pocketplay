import { Link } from 'react-router-dom'
import type { AppInfo } from '@/types/app'
import { formatFileSize } from '@/utils/format'
import { Download } from 'lucide-react'

interface AppCardProps {
  app: AppInfo
}

export function AppCard({ app }: AppCardProps) {
  const latestVersion = app.versions?.[0]
  const defaultVersion = app.versions?.find((v) => v.id === app.default_version_id)
  const displayVer = defaultVersion || latestVersion

  return (
    <Link
      to={`/app/${app.id}`}
      className="group bg-card border border-border rounded-xl p-5 hover:shadow-md hover:border-primary/30 transition-all duration-200"
    >
      {/* Icon */}
      <div className="w-16 h-16 rounded-xl bg-gradient-to-br from-primary/20 to-purple-500/20 flex items-center justify-center mb-3 group-hover:scale-105 transition-transform">
        {app.icon_path ? (
          <img
            src={`/api/icons/${app.icon_path}`}
            alt={app.name}
            className="w-12 h-12 object-contain"
          />
        ) : (
          <div className="w-10 h-10 rounded-lg bg-primary flex items-center justify-center text-white text-lg font-bold">
            {app.name.charAt(0)}
          </div>
        )}
      </div>

      {/* Info */}
      <h3 className="font-semibold text-text-primary truncate">{app.name}</h3>
      <p className="text-xs text-text-secondary mt-1 line-clamp-2 min-h-[2rem]">
        {app.description || '暂无描述'}
      </p>

      {/* Meta */}
      <div className="flex items-center justify-between mt-3 pt-3 border-t border-border">
        <div className="flex items-center gap-1.5 text-xs text-text-secondary">
          {displayVer && (
            <>
              <span>v{displayVer.version_name}</span>
              <span>·</span>
              <span>{formatFileSize(displayVer.file_size || 0)}</span>
            </>
          )}
          {!displayVer && <span>暂无版本</span>}
        </div>
        <div className="w-8 h-8 rounded-lg bg-primary/10 flex items-center justify-center text-primary group-hover:bg-primary group-hover:text-white transition-colors">
          <Download size={15} />
        </div>
      </div>
    </Link>
  )
}
