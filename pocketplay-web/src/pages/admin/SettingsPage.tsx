import { useState, useEffect } from 'react'
import { useSetAtom } from 'jotai'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { AdminLayout } from '@/layouts/AdminLayout'
import { settingsService } from '@/services/settings'
import { queryKeys } from '@/services/queryKeys'
import { useToast } from '@/hooks/useToast'
import { getErrorMessage } from '@/utils/helpers'
import { accessModeAtom, siteNameAtom } from '@/atoms/settings'
import { Globe, Shield, CheckCircle, Circle, Save, HardDrive } from 'lucide-react'

type AccessMode = 'public' | 'login_required'

const BYTES_PER_MB = 1024 * 1024

export default function SettingsPage() {
  const [siteName, setSiteName] = useState('')
  const [accessMode, setAccessMode] = useState<AccessMode>('public')
  const [uploadMaxMB, setUploadMaxMB] = useState('')
  const [message, setMessage] = useState('')
  const setAccessModeGlobal = useSetAtom(accessModeAtom)
  const setSiteNameGlobal = useSetAtom(siteNameAtom)
  const toast = useToast()
  const queryClient = useQueryClient()

  const settingsQuery = useQuery({
    queryKey: queryKeys.settings.public,
    queryFn: settingsService.getPublic,
  })

  // 表单初值来自服务端，之后由用户编辑
  useEffect(() => {
    const data = settingsQuery.data
    if (!data) return
    setSiteName(data.site_name)
    setAccessMode(data.access_mode)
    setUploadMaxMB(String(Math.round((data.upload_max_size || 0) / BYTES_PER_MB)))
  }, [settingsQuery.data])

  const saveMutation = useMutation({
    mutationFn: (uploadMaxSize: number) =>
      settingsService.update({
        site_name: siteName,
        access_mode: accessMode,
        upload_max_size: uploadMaxSize,
      }),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: queryKeys.settings.public })
      setAccessModeGlobal(accessMode)
      setSiteNameGlobal(siteName)
      setMessage('设置已保存')
      toast('设置已保存', 'success')
    },
    onError: (err) => setMessage(getErrorMessage(err, '保存失败')),
  })
  const saving = saveMutation.isPending

  const handleSave = () => {
    setMessage('')
    const mb = Number(uploadMaxMB)
    if (!Number.isFinite(mb) || mb <= 0) {
      setMessage('上传上限必须是大于 0 的数字（MB）')
      return
    }
    saveMutation.mutate(Math.round(mb * BYTES_PER_MB))
  }

  return (
    <AdminLayout>
      <h2 className="text-xl font-bold mb-6">系统设置</h2>

      {message && (
        <div className={`p-3 border rounded-lg text-sm mb-4 max-w-2xl ${
          message.includes('失败') ? 'bg-danger/5 border-danger/20 text-danger' : 'bg-success/10 border-success/20 text-success'
        }`}>
          {message}
        </div>
      )}

      <div className="max-w-2xl space-y-6">
        {/* Access mode card */}
        <div className="bg-card border border-border rounded-xl p-6">
          <div className="flex items-center gap-2 mb-2">
            <Shield size={20} className="text-primary" />
            <h3 className="text-lg font-bold">访问模式</h3>
          </div>
          <p className="text-sm text-text-secondary mb-4">
            控制未登录用户是否可以浏览和下载应用。
          </p>
          <div className="space-y-3">
            <AccessOption
              active={accessMode === 'public'}
              title="公开模式"
              desc="任何人都可以浏览和下载应用，无需登录。"
              onClick={() => setAccessMode('public')}
            />
            <AccessOption
              active={accessMode === 'login_required'}
              title="登录模式"
              desc="必须登录后才能浏览和下载应用。"
              onClick={() => setAccessMode('login_required')}
            />
          </div>
        </div>

        {/* Site name card */}
        <div className="bg-card border border-border rounded-xl p-6">
          <div className="flex items-center gap-2 mb-4">
            <Globe size={20} className="text-primary" />
            <h3 className="text-lg font-bold">站点名称</h3>
          </div>
          <input
            type="text"
            value={siteName}
            onChange={(e) => setSiteName(e.target.value)}
            className="w-full h-11 px-4 bg-surface border border-border rounded-lg text-sm focus:outline-none focus:border-primary"
          />
        </div>

        {/* Upload size card */}
        <div className="bg-card border border-border rounded-xl p-6">
          <div className="flex items-center gap-2 mb-2">
            <HardDrive size={20} className="text-primary" />
            <h3 className="text-lg font-bold">上传大小上限</h3>
          </div>
          <p className="text-sm text-text-secondary mb-4">
            单个 APK 允许上传的最大体积（单位 MB）。
          </p>
          <div className="relative">
            <input
              type="number"
              min={1}
              value={uploadMaxMB}
              onChange={(e) => setUploadMaxMB(e.target.value)}
              className="w-full h-11 pl-4 pr-12 bg-surface border border-border rounded-lg text-sm focus:outline-none focus:border-primary"
            />
            <span className="absolute right-4 top-1/2 -translate-y-1/2 text-sm text-text-secondary">MB</span>
          </div>
        </div>

        {/* Save */}
        <button
          onClick={handleSave}
          disabled={saving}
          className="flex items-center justify-center gap-2 px-6 h-12 bg-primary text-white font-bold rounded-lg hover:bg-primary-dark disabled:opacity-50 transition-colors"
        >
          <Save size={18} />
          {saving ? '保存中...' : '保存设置'}
        </button>
      </div>
    </AdminLayout>
  )
}

interface AccessOptionProps {
  active: boolean
  title: string
  desc: string
  onClick: () => void
}

function AccessOption({ active, title, desc, onClick }: AccessOptionProps) {
  return (
    <button
      onClick={onClick}
      className={`w-full text-left rounded-lg p-4 transition-colors ${
        active ? 'bg-primary/5 border-2 border-primary' : 'bg-surface border-2 border-transparent hover:border-primary/30'
      }`}
    >
      <div className="flex items-center justify-between mb-1">
        <span className={`font-bold ${active ? 'text-primary' : 'text-text-secondary'}`}>{title}</span>
        {active ? (
          <CheckCircle size={20} className="text-primary" />
        ) : (
          <Circle size={20} className="text-border" />
        )}
      </div>
      <p className="text-sm text-text-secondary">{desc}</p>
    </button>
  )
}
