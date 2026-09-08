import { Link } from 'react-router-dom'
import type { AppSummary } from '@/types/app'
import { appsService } from '@/services/apps'
import { triggerDownload } from '@/utils/download'
import { formatFileSize } from '@/utils/format'
import { AppIcon } from '@/components/AppIcon'
import { Download } from 'lucide-react'

interface AppCardProps {
  app: AppSummary
}

/**
 * 应用卡片：移动端与桌面端共用同一套 DOM，只靠断点调整间距与按钮形态。
 *
 * 结构上不再是「<Link> 里套 <button>」——那既不符合 HTML 交互元素嵌套规范，
 * 也会打乱键盘焦点顺序。这里改用「拉伸链接」：标题里的 <Link> 用 after 伪元素
 * 覆盖整张卡片，下载按钮叠在其上（relative z-10），两者互为兄弟节点。
 */
export function AppCard({ app }: AppCardProps) {
  const version = app.display_version

  const handleDownload = () => {
    if (version) triggerDownload(appsService.getDownloadUrl(version.id))
  }

  return (
    <article className="relative flex items-center gap-3 bg-card border border-border rounded-xl p-3 md:p-4 transition-all duration-200 hover:border-primary/30 hover:shadow-md focus-within:border-primary">
      <div className="w-14 h-14 rounded-xl bg-surface border border-border flex items-center justify-center shrink-0 p-1.5">
        <AppIcon
          src={app.icon_path ? appsService.getIconUrl(app.id) : undefined}
          name={app.name}
          letterClassName="text-lg font-bold text-primary"
        />
      </div>

      <div className="flex-1 min-w-0">
        <h3 className="font-semibold text-sm md:text-base text-text-primary truncate">
          {/* after 伪元素铺满整张卡片，让整卡可点，同时保持只有一个链接节点 */}
          <Link
            to={`/app/${app.id}`}
            className="after:absolute after:inset-0 after:rounded-xl focus:outline-none"
          >
            {app.name}
          </Link>
        </h3>
        <p className="text-xs text-text-secondary truncate">{app.package_name}</p>
        <p className="mt-0.5 text-xs text-text-secondary truncate">
          {app.description || '暂无描述'}
        </p>
        <div className="mt-1 flex items-center gap-1.5 text-[11px] text-text-muted">
          {version ? (
            <>
              <span>v{version.version_name}</span>
              <span>·</span>
              <span>{formatFileSize(version.file_size || 0)}</span>
            </>
          ) : (
            <span>暂无版本</span>
          )}
          {app.version_count > 1 && (
            <>
              <span>·</span>
              <span>{app.version_count}个版本</span>
            </>
          )}
        </div>
      </div>

      <button
        onClick={handleDownload}
        disabled={!version}
        aria-label={version ? `下载 ${app.name} v${version.version_name}` : '暂无可下载版本'}
        className="relative z-10 shrink-0 w-11 h-11 md:w-auto md:h-10 md:px-4 flex items-center justify-center gap-1.5 bg-primary text-white rounded-lg text-sm font-bold hover:bg-primary-dark disabled:opacity-50 transition-colors"
      >
        <Download size={18} />
        <span className="hidden md:inline">下载</span>
      </button>
    </article>
  )
}
