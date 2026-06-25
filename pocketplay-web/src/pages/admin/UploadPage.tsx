import { useState, useCallback } from 'react'
import { useNavigate } from 'react-router-dom'
import { AdminLayout } from '@/layouts/AdminLayout'
import { appsService } from '@/services/apps'
import { Upload, FilePlus, X, CheckCircle } from 'lucide-react'
import { useResponsive } from '@/hooks/useResponsive'

export default function UploadPage() {
  const [file, setFile] = useState<File | null>(null)
  const [category, setCategory] = useState('')
  const [changeLog, setChangeLog] = useState('')
  const [uploading, setUploading] = useState(false)
  const [dragOver, setDragOver] = useState(false)
  const [success, setSuccess] = useState(false)
  const { isMobile } = useResponsive()
  const navigate = useNavigate()

  const handleFile = useCallback((f: File) => {
    if (!f.name.endsWith('.apk')) {
      alert('只支持 .apk 文件')
      return
    }
    setFile(f)
    setSuccess(false)
  }, [])

  const handleDrop = useCallback((e: React.DragEvent) => {
    e.preventDefault()
    setDragOver(false)
    if (e.dataTransfer.files.length > 0) {
      handleFile(e.dataTransfer.files[0])
    }
  }, [handleFile])

  const handleUpload = async () => {
    if (!file) return
    setUploading(true)
    try {
      const formData = new FormData()
      formData.append('file', file)
      if (category) formData.append('category', category)
      if (changeLog) formData.append('change_log', changeLog)

      await appsService.upload(formData)
      setSuccess(true)
      setFile(null)
      setChangeLog('')
      setTimeout(() => navigate('/admin'), 1500)
    } catch (err: any) {
      alert(err.message || '上传失败')
    } finally {
      setUploading(false)
    }
  }

  return (
    <AdminLayout>
      <h2 className="text-xl font-bold mb-6">上传 APK</h2>

      {success && (
        <div className="flex items-center gap-2 p-3 bg-success/10 border border-success/20 rounded-lg text-sm text-success mb-4">
          <CheckCircle size={16} />
          上传成功！正在跳转到应用列表...
        </div>
      )}

      {/* Drop zone */}
      {!file ? (
        <div
          onDragOver={(e) => { e.preventDefault(); setDragOver(true) }}
          onDragLeave={() => setDragOver(false)}
          onDrop={handleDrop}
          className={`border-2 border-dashed rounded-xl p-10 md:p-16 text-center cursor-pointer transition-colors ${
            dragOver
              ? 'border-primary bg-primary/5'
              : 'border-border hover:border-primary/50 hover:bg-surface'
          }`}
          onClick={() => {
            const input = document.createElement('input')
            input.type = 'file'
            input.accept = '.apk'
            input.onchange = (e) => {
              const f = (e.target as HTMLInputElement).files?.[0]
              if (f) handleFile(f)
            }
            input.click()
          }}
        >
          <Upload size={isMobile ? 36 : 48} className="text-text-muted mx-auto mb-3" />
          <p className="text-text-secondary mb-1">
            拖拽 APK 文件到此处，或<a className="text-primary hover:underline">点击选择文件</a>
          </p>
          <p className="text-xs text-text-muted">仅支持 .apk 格式，最大 200MB</p>
        </div>
      ) : (
        <div className="space-y-4">
          {/* File info */}
          <div className="flex items-center gap-3 p-4 bg-surface border border-border rounded-xl">
            <FilePlus size={20} className="text-primary" />
            <div className="flex-1 min-w-0">
              <p className="text-sm font-medium truncate">{file.name}</p>
              <p className="text-xs text-text-secondary">{(file.size / 1024 / 1024).toFixed(1)} MB</p>
            </div>
            <button
              onClick={() => setFile(null)}
              className="p-1.5 text-text-secondary hover:text-danger rounded-lg hover:bg-danger/5"
            >
              <X size={18} />
            </button>
          </div>

          {/* Category */}
          <div>
            <label className="block text-sm font-medium mb-1.5">分类</label>
            <input
              type="text"
              value={category}
              onChange={(e) => setCategory(e.target.value)}
              placeholder="如: 工具、媒体、社交、开发"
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
      )}
    </AdminLayout>
  )
}
