import { useState, useEffect } from 'react'
import { useSetAtom } from 'jotai'
import { AdminLayout } from '@/layouts/AdminLayout'
import { settingsService } from '@/services/settings'
import { accessModeAtom } from '@/atoms/settings'
import { Globe, Shield, CheckCircle, Circle, Save } from 'lucide-react'
import type { PublicSettings as Settings } from '@/types/app'

type AccessMode = 'public' | 'login_required'

export default function SettingsPage() {
  const [, setSettings] = useState<Settings>({ site_name: '', access_mode: 'public' })
  const [siteName, setSiteName] = useState('')
  const [accessMode, setAccessMode] = useState<AccessMode>('public')
  const [saving, setSaving] = useState(false)
  const [message, setMessage] = useState('')
  const setAccessModeGlobal = useSetAtom(accessModeAtom)

  useEffect(() => {
    loadSettings()
  }, [])

  const loadSettings = async () => {
    try {
      const res = await settingsService.getPublic()
      const data = res.data.data
      setSettings(data)
      setSiteName(data.site_name)
      setAccessMode(data.access_mode)
    } catch (err) {
      console.error('Failed to load settings:', err)
    }
  }

  const handleSave = async () => {
    setSaving(true)
    setMessage('')
    try {
      await settingsService.update({ site_name: siteName, access_mode: accessMode })
      setAccessModeGlobal(accessMode)
      setMessage('设置已保存')
    } catch (err: any) {
      setMessage(err.message || '保存失败')
    } finally {
      setSaving(false)
    }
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
