import { useState, useEffect } from 'react'
import { useParams, useNavigate, Link } from 'react-router-dom'
import { AdminLayout } from '@/layouts/AdminLayout'
import { Spinner } from '@/components/Spinner'
import { appsService } from '@/services/apps'
import { useToast } from '@/hooks/useToast'
import { useConfirm } from '@/hooks/useConfirm'
import { getErrorMessage } from '@/utils/helpers'
import { formatFileSize, formatDate } from '@/utils/format'
import type { AppInfo, AppVersion } from '@/types/app'
import { ArrowLeft, CheckCircle, Star, Trash2 } from 'lucide-react'

export default function VersionPage() {
  const { id } = useParams<{ id: string }>()
  const [app, setApp] = useState<AppInfo | null>(null)
  const [loading, setLoading] = useState(true)
  const navigate = useNavigate()
  const toast = useToast()
  const confirm = useConfirm()

  useEffect(() => {
    if (id) loadApp(parseInt(id))
  }, [id])

  const loadApp = async (appId: number) => {
    try {
      const res = await appsService.getById(appId)
      setApp(res.data.data)
    } catch (err) {
      console.error('Failed to load app:', err)
    } finally {
      setLoading(false)
    }
  }

  const handleSetDefault = async (versionId: number) => {
    if (!id) return
    try {
      await appsService.setDefaultVersion(parseInt(id), versionId)
      loadApp(parseInt(id))
      toast('已设为默认版本', 'success')
    } catch (err) {
      toast(getErrorMessage(err), 'error')
    }
  }

  const handleDelete = async (version: AppVersion) => {
    if (!id) return
    const ok = await confirm({
      title: `删除版本 v${version.version_name}？`,
      description: '该版本的 APK 文件会一并删除，此操作不可撤销。',
      confirmText: '删除',
      danger: true,
    })
    if (!ok) return
    try {
      await appsService.deleteVersion(parseInt(id), version.id)
      loadApp(parseInt(id))
      toast('已删除版本', 'success')
    } catch (err) {
      toast(getErrorMessage(err, '删除失败'), 'error')
    }
  }

  return (
    <AdminLayout>
      <button
        onClick={() => navigate('/admin')}
        className="flex items-center gap-1.5 text-sm text-text-secondary hover:text-text-primary mb-4"
      >
        <ArrowLeft size={16} />
        返回
      </button>

      <h2 className="text-xl font-bold mb-1">版本管理</h2>
      {app && <p className="text-sm text-text-secondary mb-6">{app.name}</p>}

      {loading ? (
        <div className="flex justify-center py-10">
          <Spinner className="w-6 h-6" />
        </div>
      ) : (
        <div className="space-y-3">
          {app?.versions?.map((version) => (
            <div
              key={version.id}
              className="bg-card border border-border rounded-xl p-4"
            >
              <div className="flex items-center justify-between">
                <div>
                  <div className="flex items-center gap-2">
                    <span className="font-medium">v{version.version_name}</span>
                    {version.id === app.default_version_id && (
                      <span className="inline-flex items-center gap-0.5 px-1.5 py-0.5 bg-primary/10 text-primary text-[11px] font-medium rounded-full">
                        <Star size={11} />
                        默认版本
                      </span>
                    )}
                  </div>
                  <div className="text-xs text-text-secondary mt-0.5">
                    {formatFileSize(version.file_size)} · 版本号 {version.version_code} · {formatDate(version.created_at)}
                  </div>
                </div>
                <div className="flex items-center gap-1">
                  {version.id !== app?.default_version_id && (
                    <button
                      onClick={() => handleSetDefault(version.id)}
                      className="p-2 text-text-secondary hover:text-primary hover:bg-surface rounded-lg transition-colors"
                      title="设为默认版本"
                    >
                      <CheckCircle size={16} />
                    </button>
                  )}
                  <button
                    onClick={() => handleDelete(version)}
                    className="p-2 text-text-secondary hover:text-danger hover:bg-danger/5 rounded-lg transition-colors"
                    title="删除版本"
                  >
                    <Trash2 size={16} />
                  </button>
                </div>
              </div>
            </div>
          ))}
          {(!app?.versions || app.versions.length === 0) && (
            <p className="text-center text-text-secondary py-10">暂无版本</p>
          )}
        </div>
      )}

      <div className="mt-6 pt-6 border-t border-border">
        <Link
          to="/admin/upload"
          state={{ expectedPackage: app?.package_name, appName: app?.name }}
          className="inline-flex items-center gap-2 px-4 py-2 bg-primary text-white rounded-lg text-sm font-medium hover:bg-primary-dark transition-colors"
        >
          上传新版本
        </Link>
      </div>
    </AdminLayout>
  )
}
