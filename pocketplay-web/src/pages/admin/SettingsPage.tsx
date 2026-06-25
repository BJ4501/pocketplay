import { useState, useEffect } from 'react'
import { AdminLayout } from '@/layouts/AdminLayout'
import { settingsService } from '@/services/settings'
import { Globe, Lock, CheckCircle, Circle } from 'lucide-react'
import type { PublicSettings as Settings } from '@/types/app'

export default function SettingsPage() {
  const [, setSettings] = useState<Settings>({ site_name: '', access_mode: 'public' })
  const [siteName, setSiteName] = useState('')
  const [accessMode, setAccessMode] = useState<'public' | 'login'>('public')
  const [saving, setSaving] = useState(false)
  const [message, setMessage] = useState('')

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
        <div className={`p-3 border rounded-lg text-sm mb-4 ${
          message.includes('失败') ? 'bg-danger/5 border-danger/20 text-danger' : 'bg-success/10 border-success/20 text-success'
        }`}>
          {message}
        </div>
      )}

      <div className="max-w-lg space-y-6">
        {/* Access mode */}
        <div>
          <h3 className="text-base font-semibold mb-3">访问模式</h3>
          <p className="text-sm text-text-secondary mb-4">
            公开模式下，所有人都可以浏览应用列表。登录模式下，需要登录才能访问。
          </p>
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <button
              onClick={() => setAccessMode('public')}
              className={`flex items-start gap-3 p-4 rounded-xl border-2 transition-colors text-left ${
                accessMode === 'public'
                  ? 'border-primary bg-primary/5'
                  : 'border-border hover:border-primary/30'
              }`}
            >
              {accessMode === 'public' ? (
                <CheckCircle size={20} className="text-primary shrink-0 mt-0.5" />
              ) : (
                <Circle size={20} className="text-text-muted shrink-0 mt-0.5" />
              )}
              <div>
                <div className="flex items-center gap-2 mb-1">
                  <Globe size={16} className="text-text-secondary" />
                  <span className="font-medium text-sm">公开模式</span>
                </div>
                <p className="text-xs text-text-secondary">任何人可浏览，登录后才能上传和管理</p>
              </div>
            </button>
            <button
              onClick={() => setAccessMode('login')}
              className={`flex items-start gap-3 p-4 rounded-xl border-2 transition-colors text-left ${
                accessMode === 'login'
                  ? 'border-primary bg-primary/5'
                  : 'border-border hover:border-primary/30'
              }`}
            >
              {accessMode === 'login' ? (
                <CheckCircle size={20} className="text-primary shrink-0 mt-0.5" />
              ) : (
                <Circle size={20} className="text-text-muted shrink-0 mt-0.5" />
              )}
              <div>
                <div className="flex items-center gap-2 mb-1">
                  <Lock size={16} className="text-text-secondary" />
                  <span className="font-medium text-sm">登录模式</span>
                </div>
                <p className="text-xs text-text-secondary">需要登录后才能浏览和下载</p>
              </div>
            </button>
          </div>
        </div>

        {/* Site name */}
        <div>
          <h3 className="text-base font-semibold mb-3">站点名称</h3>
          <input
            type="text"
            value={siteName}
            onChange={(e) => setSiteName(e.target.value)}
            className="w-full h-11 px-3 bg-surface border border-border rounded-lg text-sm focus:outline-none focus:border-primary"
          />
        </div>

        {/* Save */}
        <button
          onClick={handleSave}
          disabled={saving}
          className="px-6 h-11 bg-primary text-white font-medium rounded-lg hover:bg-primary-dark disabled:opacity-50 transition-colors"
        >
          {saving ? '保存中...' : '保存设置'}
        </button>
      </div>
    </AdminLayout>
  )
}
