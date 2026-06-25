import { useState, useEffect } from 'react'
import { useParams, useNavigate } from 'react-router-dom'
import { AdminLayout } from '@/layouts/AdminLayout'
import { appsService } from '@/services/apps'
import { ArrowLeft } from 'lucide-react'
import type { AppInfo } from '@/types/app'

export default function EditPage() {
  const { id } = useParams<{ id: string }>()
  const [app, setApp] = useState<AppInfo | null>(null)
  const [name, setName] = useState('')
  const [description, setDescription] = useState('')
  const [category, setCategory] = useState('')
  const [saving, setSaving] = useState(false)
  const navigate = useNavigate()

  useEffect(() => {
    if (id) loadApp(parseInt(id))
  }, [id])

  const loadApp = async (appId: number) => {
    try {
      const res = await appsService.getById(appId)
      const data = res.data.data
      setApp(data)
      setName(data.name)
      setDescription(data.description || '')
      setCategory(data.category || '')
    } catch (err) {
      console.error('Failed to load app:', err)
      navigate('/admin')
    }
  }

  const handleSave = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!id) return
    setSaving(true)
    try {
      await appsService.update(parseInt(id), { name, description, category })
      navigate('/admin')
    } catch (err: any) {
      alert(err.message || '保存失败')
    } finally {
      setSaving(false)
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

      <h2 className="text-xl font-bold mb-6">编辑应用</h2>

      <form onSubmit={handleSave} className="max-w-lg space-y-4">
        <div>
          <label className="block text-sm font-medium mb-1.5">包名</label>
          <input
            type="text"
            value={app?.package_name || ''}
            disabled
            className="w-full h-11 px-3 bg-surface border border-border rounded-lg text-sm text-text-muted cursor-not-allowed"
          />
        </div>
        <div>
          <label className="block text-sm font-medium mb-1.5">名称</label>
          <input
            type="text"
            value={name}
            onChange={(e) => setName(e.target.value)}
            className="w-full h-11 px-3 bg-surface border border-border rounded-lg text-sm focus:outline-none focus:border-primary"
            required
          />
        </div>
        <div>
          <label className="block text-sm font-medium mb-1.5">分类</label>
          <input
            type="text"
            value={category}
            onChange={(e) => setCategory(e.target.value)}
            placeholder="如: 工具"
            className="w-full h-11 px-3 bg-surface border border-border rounded-lg text-sm focus:outline-none focus:border-primary"
          />
        </div>
        <div>
          <label className="block text-sm font-medium mb-1.5">描述</label>
          <textarea
            value={description}
            onChange={(e) => setDescription(e.target.value)}
            rows={4}
            className="w-full px-3 py-2 bg-surface border border-border rounded-lg text-sm focus:outline-none focus:border-primary resize-none"
          />
        </div>
        <button
          type="submit"
          disabled={saving}
          className="px-6 h-11 bg-primary text-white font-medium rounded-lg hover:bg-primary-dark disabled:opacity-50 transition-colors"
        >
          {saving ? '保存中...' : '保存修改'}
        </button>
      </form>
    </AdminLayout>
  )
}
