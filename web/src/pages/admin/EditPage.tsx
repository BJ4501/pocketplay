import { useState, useEffect } from 'react'
import { useParams, useNavigate } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { AdminLayout } from '@/layouts/AdminLayout'
import { appsService } from '@/services/apps'
import { queryKeys } from '@/services/queryKeys'
import { useToast } from '@/hooks/useToast'
import { getErrorMessage } from '@/utils/helpers'
import { ArrowLeft } from 'lucide-react'

export default function EditPage() {
  const { id } = useParams<{ id: string }>()
  const appId = id ? parseInt(id) : 0
  const [name, setName] = useState('')
  const [description, setDescription] = useState('')
  const [category, setCategory] = useState('')
  const navigate = useNavigate()
  const toast = useToast()
  const queryClient = useQueryClient()

  const appQuery = useQuery({
    queryKey: queryKeys.apps.detail(appId),
    queryFn: () => appsService.getById(appId),
    enabled: appId > 0,
  })
  const app = appQuery.data ?? null
  const loadError = appQuery.error ? getErrorMessage(appQuery.error, '加载应用失败') : ''

  // 表单只在数据首次到达时初始化，避免覆盖用户正在编辑的内容
  useEffect(() => {
    if (!app) return
    setName(app.name)
    setDescription(app.description || '')
    setCategory(app.category || '')
  }, [app])

  const updateMutation = useMutation({
    mutationFn: () => appsService.update(appId, { name, description, category }),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: queryKeys.apps.all })
      toast('已保存修改', 'success')
      navigate('/admin')
    },
    onError: (err) => toast(getErrorMessage(err, '保存失败'), 'error'),
  })

  const handleSave = (e: React.FormEvent) => {
    e.preventDefault()
    if (appId > 0) updateMutation.mutate()
  }
  const saving = updateMutation.isPending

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

      {loadError && (
        <div className="max-w-lg mb-4 p-3 bg-danger/5 border border-danger/20 rounded-lg text-sm text-danger flex items-center justify-between gap-3">
          <span>加载失败：{loadError}</span>
          <button
            onClick={() => appQuery.refetch()}
            className="shrink-0 px-3 h-8 border border-border rounded-lg hover:bg-surface"
          >
            重试
          </button>
        </div>
      )}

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
