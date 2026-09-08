import { useState, useEffect } from 'react'
import { useParams, Link } from 'react-router-dom'
import { appsService } from '@/services/apps'
import { MainLayout } from '@/layouts/MainLayout'
import { useResponsive } from '@/hooks/useResponsive'
import { triggerDownload } from '@/utils/download'
import { formatFileSize, formatDate, parsePermissions } from '@/utils/format'
import type { AppInfo } from '@/types/app'
import { ArrowLeft, Download, CheckCircle } from 'lucide-react'

export default function AppDetailPage() {
  const { id } = useParams<{ id: string }>()
  const [app, setApp] = useState<AppInfo | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const { isMobile } = useResponsive()

  useEffect(() => {
    if (id) loadApp(parseInt(id))
  }, [id])

  const loadApp = async (appId: number) => {
    setLoading(true)
    setError(null)
    try {
      const res = await appsService.getById(appId)
      setApp(res.data.data)
    } catch (err) {
      setApp(null)
      setError(err instanceof Error ? err.message : '网络错误')
    } finally {
      setLoading(false)
    }
  }

  const handleDownload = (versionId: number) => {
    triggerDownload(appsService.getDownloadUrl(versionId))
  }

  if (loading) {
    return (
      <MainLayout>
        <div className="flex items-center justify-center min-h-[60vh]">
          <div className="w-8 h-8 border-2 border-primary border-t-transparent rounded-full animate-spin" />
        </div>
      </MainLayout>
    )
  }

  if (!app) {
    return (
      <MainLayout>
        <div className="text-center py-20">
          <h2 className="text-xl font-bold mb-2">{error ? '加载失败' : '应用不存在'}</h2>
          {error && <p className="text-sm text-danger mb-3">{error}</p>}
          <div className="flex items-center justify-center gap-3">
            {error && id && (
              <button
                onClick={() => loadApp(parseInt(id))}
                className="px-4 h-9 text-sm border border-border rounded-lg hover:bg-surface transition-colors"
              >
                重试
              </button>
            )}
            <Link to="/" className="text-primary hover:underline">返回首页</Link>
          </div>
        </div>
      </MainLayout>
    )
  }

  const defaultVersion = app.versions?.find((v) => v.id === app.default_version_id)
  const perms = defaultVersion ? parsePermissions(defaultVersion.permissions) : []

  return (
    <MainLayout mobileHeader={{ title: '应用详情', backTo: '/' }}>
      <div className="max-w-4xl mx-auto px-4 py-4 md:py-6">
        {/* Back button (desktop only; mobile uses the top bar) */}
        {!isMobile && (
          <Link
            to="/"
            className="inline-flex items-center gap-1.5 text-sm text-text-secondary hover:text-text-primary mb-4 transition-colors"
          >
            <ArrowLeft size={16} />
            <span>返回</span>
          </Link>
        )}

        {/* App info */}
        <div className={`flex gap-4 md:gap-6 ${isMobile ? '' : 'items-start'}`}>
          {/* Icon */}
          <div className={`rounded-2xl bg-gradient-to-br from-primary/20 to-purple-500/20 flex items-center justify-center shrink-0 ${
            isMobile ? 'w-20 h-20' : 'w-28 h-28'
          }`}>
            {app.icon_path ? (
              <img
                src={appsService.getIconUrl(app.id)}
                alt={app.name}
                className={`object-contain ${isMobile ? 'w-14 h-14' : 'w-20 h-20'}`}
              />
            ) : (
              <div className={`rounded-xl bg-primary flex items-center justify-center text-white font-bold ${
                isMobile ? 'w-14 h-14 text-xl' : 'w-20 h-20 text-3xl'
              }`}>
                {app.name.charAt(0)}
              </div>
            )}
          </div>

          {/* Info */}
          <div className="flex-1 min-w-0">
            <h1 className="text-xl md:text-2xl font-bold">{app.name}</h1>
            <p className="text-sm text-text-secondary mt-1">{app.package_name}</p>
            <div className="flex flex-wrap items-center gap-2 mt-2">
              <span className="px-2 py-0.5 bg-surface border border-border rounded-full text-xs text-text-secondary">
                {app.category}
              </span>
              {defaultVersion && (
                <>
                  <span className="text-xs text-text-muted">
                    {formatFileSize(defaultVersion.file_size)}
                  </span>
                  <span className="text-xs text-text-muted">
                    SDK {defaultVersion.min_sdk}-{defaultVersion.target_sdk}
                  </span>
                </>
              )}
            </div>
          </div>
        </div>

        {/* Description */}
        <div className="mt-4 md:mt-6">
          <p className="text-sm text-text-secondary leading-relaxed">
            {app.description || '暂无描述'}
          </p>
        </div>

        {/* Download button */}
        {defaultVersion && (
          <button
            onClick={() => handleDownload(defaultVersion.id)}
            className={`mt-4 flex items-center justify-center gap-2 bg-primary text-white rounded-xl font-semibold hover:bg-primary-dark transition-colors ${
              isMobile ? 'w-full h-12' : 'w-64 h-11'
            }`}
          >
            <Download size={isMobile ? 20 : 18} />
            <span>下载 v{defaultVersion.version_name}</span>
          </button>
        )}

        {/* Permissions */}
        {perms.length > 0 && (
          <div className="mt-6">
            <h3 className="text-base font-semibold mb-3">应用权限</h3>
            <div className="flex flex-wrap gap-2">
              {perms.map((perm) => (
                <span
                  key={perm}
                  className="px-2.5 py-1 bg-surface border border-border rounded-md text-xs text-text-secondary"
                >
                  {perm}
                </span>
              ))}
            </div>
          </div>
        )}

        {/* Versions */}
        {app.versions && app.versions.length > 0 && (
          <div className="mt-6">
            <h3 className="text-base font-semibold mb-3">所有版本 ({app.versions.length})</h3>
            <div className="space-y-2">
              {app.versions.map((version) => (
                <div
                  key={version.id}
                  className={`flex items-center justify-between p-3 md:p-4 bg-card border rounded-xl transition-colors ${
                    version.id === app.default_version_id
                      ? 'border-primary/30 bg-primary/5'
                      : 'border-border'
                  }`}
                >
                  <div className="flex items-center gap-3 flex-1 min-w-0">
                    {/* Version icon（优先用该版本自己的图标） */}
                    <div className="w-11 h-11 rounded-md bg-surface border border-border flex items-center justify-center shrink-0 p-1">
                      {version.icon_path ? (
                        <img
                          src={appsService.getVersionIconUrl(app.id, version.id)}
                          alt={`${app.name} v${version.version_name}`}
                          className="w-full h-full object-contain"
                        />
                      ) : (
                        <span className="text-sm font-bold text-primary">{app.name.charAt(0)}</span>
                      )}
                    </div>
                    <div className="flex-1 min-w-0">
                      <div className="flex items-center gap-2">
                        <span className="font-medium text-sm">v{version.version_name}</span>
                        {version.id === app.default_version_id && (
                          <span className="inline-flex items-center gap-0.5 px-1.5 py-0.5 bg-primary/10 text-primary text-[11px] font-medium rounded-full">
                            <CheckCircle size={11} />
                            默认
                          </span>
                        )}
                      </div>
                      <div className="text-xs text-text-secondary mt-0.5 truncate">
                        {formatFileSize(version.file_size)} · {formatDate(version.created_at)} · SDK {version.min_sdk}-{version.target_sdk}
                        {version.change_log && (
                          <span className="ml-2 text-text-muted">{version.change_log}</span>
                        )}
                      </div>
                    </div>
                  </div>
                  <button
                    onClick={() => handleDownload(version.id)}
                    className={`flex items-center justify-center gap-1.5 rounded-lg bg-primary text-white hover:bg-primary-dark transition-colors shrink-0 ${
                      isMobile ? 'w-9 h-9' : 'h-9 px-4'
                    }`}
                  >
                    <Download size={isMobile ? 16 : 16} />
                    {!isMobile && <span className="text-sm font-bold">下载</span>}
                  </button>
                </div>
              ))}
            </div>
          </div>
        )}
      </div>
    </MainLayout>
  )
}
