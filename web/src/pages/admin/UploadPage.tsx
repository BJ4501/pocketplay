import { useState, useCallback, useMemo, useRef } from 'react'
import { Link, useNavigate, useLocation } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { AdminLayout } from '@/layouts/AdminLayout'
import { AppIcon } from '@/components/AppIcon'
import { appsService, type UploadResult } from '@/services/apps'
import { settingsService } from '@/services/settings'
import { queryKeys } from '@/services/queryKeys'
import { UploadCloud, FilePlus, X, CheckCircle, ArrowLeft } from 'lucide-react'
import { useToast } from '@/hooks/useToast'
import { getErrorMessage } from '@/utils/helpers'
import { formatFileSize, parsePermissions } from '@/utils/format'
import { PRESET_CATEGORIES } from '@/utils/constants'

export default function UploadPage() {
  const [file, setFile] = useState<File | null>(null)
  const [category, setCategory] = useState('')
  const [changeLog, setChangeLog] = useState('')
  const [progress, setProgress] = useState(0)
  const [dragOver, setDragOver] = useState(false)
  const [result, setResult] = useState<UploadResult | null>(null)
  const fileInputRef = useRef<HTMLInputElement>(null)
  const toast = useToast()
  const navigate = useNavigate()
  const location = useLocation()
  const queryClient = useQueryClient()
  const uploadContext = location.state as { expectedPackage?: string; appName?: string } | null

  const categoriesQuery = useQuery({
    queryKey: queryKeys.apps.categories,
    queryFn: appsService.getCategories,
  })
  const settingsQuery = useQuery({
    queryKey: queryKeys.settings.public,
    queryFn: settingsService.getPublic,
  })
  const maxUploadSize = settingsQuery.data?.upload_max_size ?? null

  // 预置分类 + 库中已有分类去重合并
  const categoryOptions = useMemo(() => {
    const merged = [...PRESET_CATEGORIES, ...(categoriesQuery.data ?? [])]
    return Array.from(new Set(merged.filter(Boolean)))
  }, [categoriesQuery.data])

  const handleFile = useCallback((f: File) => {
    if (!f.name.toLowerCase().endsWith('.apk')) {
      toast('只支持 .apk 文件', 'error')
      return
    }
    if (maxUploadSize && f.size > maxUploadSize) {
      toast(`文件大小超过限制（最大 ${formatFileSize(maxUploadSize)}）`, 'error')
      return
    }
    setFile(f)
    setResult(null)
  }, [maxUploadSize, toast])

  const handleDrop = useCallback((e: React.DragEvent) => {
    e.preventDefault()
    setDragOver(false)
    if (e.dataTransfer.files.length > 0) {
      handleFile(e.dataTransfer.files[0])
    }
  }, [handleFile])

  const uploadMutation = useMutation({
    mutationFn: (selected: File) => {
      const formData = new FormData()
      formData.append('file', selected)
      if (category) formData.append('category', category)
      if (changeLog) formData.append('change_log', changeLog)
      return appsService.upload(formData, setProgress)
    },
    onSuccess: (data) => {
      // 上传后应用列表与分类都变了，让相关查询重新拉取
      queryClient.invalidateQueries({ queryKey: queryKeys.apps.all })
      setResult(data)
      setFile(null)
      setChangeLog('')
      // 从版本管理页进来时，提醒包名不符：说明传成了另一个应用（已作为新应用入库）
      const expected = uploadContext?.expectedPackage
      if (expected && data.app.package_name !== expected) {
        toast(`包名为 ${data.app.package_name}，与预期的 ${expected} 不符，已作为独立应用保存`, 'error')
      } else {
        toast('上传成功', 'success')
      }
    },
    onError: (err) => toast(getErrorMessage(err, '上传失败'), 'error'),
  })
  const uploading = uploadMutation.isPending

  const handleUpload = () => {
    if (!file) return
    setProgress(0)
    uploadMutation.mutate(file)
  }

  return (
    <AdminLayout>
      {/* Page header */}
      <div className="flex items-center justify-between mb-6">
        <h2 className="text-xl font-bold">上传 APK</h2>
        <Link
          to="/admin"
          className="flex items-center gap-1.5 px-3 py-1.5 bg-surface border border-border rounded-lg text-sm text-text-secondary hover:text-text-primary transition-colors"
        >
          <ArrowLeft size={16} />
          返回列表
        </Link>
      </div>

      {/* 从版本管理页跳转来的"上传新版本"提示 */}
      {uploadContext?.expectedPackage && (
        <div className="bg-primary/5 border border-primary/20 rounded-xl p-3 mb-4 text-sm text-text-secondary">
          正在为「{uploadContext.appName || uploadContext.expectedPackage}」上传新版本，
          请确保所选 APK 的包名为 <span className="font-mono text-text-primary">{uploadContext.expectedPackage}</span>。
        </div>
      )}

      {/* Parse result preview */}
      {result && (
        <div className="bg-card border border-border rounded-xl p-5 mb-4">
          <div className="flex items-center gap-2 mb-4">
            <CheckCircle size={18} className="text-success" />
            <span className="text-sm font-bold text-success">APK 解析成功</span>
          </div>
          <div className="flex gap-4">
            <div className="w-16 h-16 rounded-lg bg-gradient-to-br from-primary/20 to-purple-500/20 flex items-center justify-center shrink-0">
              <div className="w-12 h-12 flex items-center justify-center">
                <AppIcon
                  src={result.app.icon_path ? appsService.getIconUrl(result.app.id) : undefined}
                  name={result.app.name}
                  letterClassName="text-xl font-bold text-primary"
                />
              </div>
            </div>
            <div className="flex-1 min-w-0 space-y-1 text-sm">
              <p className="text-text-primary">应用名称：{result.app.name}</p>
              <p className="text-text-secondary break-all">包名：{result.app.package_name}</p>
              <p className="text-text-secondary">版本：v{result.version.version_name} (code: {result.version.version_code})</p>
              <p className="text-text-secondary">SDK：min {result.version.min_sdk} / target {result.version.target_sdk}</p>
              <p className="text-text-secondary break-all">权限：{parsePermissions(result.version.permissions).join(', ') || '无'}</p>
              {result.version.file_hash && (
                <p className="text-xs text-text-muted break-all">SHA-256：{result.version.file_hash.slice(0, 16)}...</p>
              )}
            </div>
          </div>
          <div className="flex gap-2 mt-4">
            <button
              onClick={() => navigate('/admin')}
              className="px-4 h-9 bg-primary text-white text-sm font-medium rounded-lg hover:bg-primary-dark transition-colors"
            >
              返回列表
            </button>
            <button
              onClick={() => setResult(null)}
              className="px-4 h-9 border border-border text-sm rounded-lg hover:bg-surface transition-colors"
            >
              继续上传
            </button>
          </div>
        </div>
      )}

      {/* Upload progress */}
      {uploading && (
        <div className="mb-4">
          <div className="flex items-center justify-between mb-2">
            <span className="text-sm font-bold">上传进度</span>
            <span className="text-sm font-bold text-primary">{progress}%</span>
          </div>
          <div className="w-full h-2 bg-surface rounded-full overflow-hidden">
            <div
              className="h-full bg-primary rounded-full transition-all duration-200"
              style={{ width: `${progress}%` }}
            />
          </div>
        </div>
      )}

      {/* Drop zone */}
      {!file && !result ? (
        <div
          onDragOver={(e) => { e.preventDefault(); setDragOver(true) }}
          onDragLeave={() => setDragOver(false)}
          onDrop={handleDrop}
          className={`flex flex-col items-center justify-center gap-3 border-2 border-dashed rounded-xl p-10 md:p-16 text-center cursor-pointer transition-colors ${
            dragOver
              ? 'border-primary bg-primary/5'
              : 'border-border hover:border-primary/50 hover:bg-surface'
          }`}
          onClick={() => fileInputRef.current?.click()}
        >
          <input
            ref={fileInputRef}
            type="file"
            accept=".apk"
            className="hidden"
            onChange={(e) => {
              const f = e.target.files?.[0]
              if (f) handleFile(f)
              e.target.value = '' // 允许再次选择同一文件
            }}
          />
          <UploadCloud className="w-9 h-9 md:w-12 md:h-12 text-text-muted" />
          <p className="text-text-secondary">
            拖拽 APK 文件到此处上传，或<span className="text-primary">点击选择文件</span>
          </p>
          <p className="text-xs text-text-muted">
            仅支持 .apk 格式{maxUploadSize ? ` · 最大 ${formatFileSize(maxUploadSize)}` : ''}
          </p>
        </div>
      ) : file ? (
        <div className="space-y-4">
          {/* File info */}
          <div className="flex items-center gap-3 p-4 bg-surface border border-border rounded-xl">
            <FilePlus size={20} className="text-primary" />
            <div className="flex-1 min-w-0">
              <p className="text-sm font-medium truncate">{file.name}</p>
              <p className="text-xs text-text-secondary">{formatFileSize(file.size)}</p>
            </div>
            {!uploading && (
              <button
                onClick={() => setFile(null)}
                className="p-1.5 text-text-secondary hover:text-danger rounded-lg hover:bg-danger/5"
              >
                <X size={18} />
              </button>
            )}
          </div>

          {/* Category */}
          <div>
            <label className="block text-sm font-medium mb-1.5">分类</label>
            <div className="flex flex-wrap gap-2 mb-2">
              {categoryOptions.map((cat) => (
                <button
                  key={cat}
                  type="button"
                  onClick={() => setCategory((prev) => (prev === cat ? '' : cat))}
                  className={`px-3 py-1 rounded-full text-xs font-medium transition-colors ${
                    category === cat
                      ? 'bg-primary text-white'
                      : 'bg-surface border border-border text-text-secondary hover:border-primary hover:text-primary'
                  }`}
                >
                  {cat}
                </button>
              ))}
            </div>
            <input
              type="text"
              value={category}
              onChange={(e) => setCategory(e.target.value)}
              placeholder="点击上方标签快速选择，或手动输入自定义分类"
              className="w-full h-11 px-3 bg-surface border border-border rounded-lg text-sm focus:outline-none focus:border-primary"
            />
          </div>

          {/* Change log */}
          <div>
            <label className="block text-sm font-medium mb-1.5">更新日志 (可选)</label>
            <textarea
              value={changeLog}
              onChange={(e) => setChangeLog(e.target.value)}
              placeholder="此版本的更新内容..."
              rows={3}
              className="w-full px-3 py-2 bg-surface border border-border rounded-lg text-sm focus:outline-none focus:border-primary resize-none"
            />
          </div>

          {/* Upload button */}
          <button
            onClick={handleUpload}
            disabled={uploading}
            className="w-full h-11 bg-primary text-white font-medium rounded-xl hover:bg-primary-dark disabled:opacity-50 transition-colors"
          >
            {uploading ? '上传中...' : '开始上传'}
          </button>
        </div>
      ) : null}
    </AdminLayout>
  )
}
