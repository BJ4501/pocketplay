import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { AdminLayout } from '@/layouts/AdminLayout'
import { Spinner } from '@/components/Spinner'
import { useAuth } from '@/contexts/AuthContext'
import { useResponsive } from '@/hooks/useResponsive'
import { usersService } from '@/services/users'
import { queryKeys } from '@/services/queryKeys'
import { useToast } from '@/hooks/useToast'
import { useConfirm } from '@/hooks/useConfirm'
import { getErrorMessage } from '@/utils/helpers'
import { formatDate } from '@/utils/format'
import { UserPlus, Trash2, Shield } from 'lucide-react'
import type { User as UserType } from '@/types/app'

export default function UserPage() {
  const [showForm, setShowForm] = useState(false)
  const [newUsername, setNewUsername] = useState('')
  const [newPassword, setNewPassword] = useState('')
  const [newRole, setNewRole] = useState('user')
  const { user: currentUser } = useAuth()
  const { isMobile } = useResponsive()
  const toast = useToast()
  const confirm = useConfirm()
  const queryClient = useQueryClient()

  const usersQuery = useQuery({
    queryKey: queryKeys.users.all,
    queryFn: usersService.list,
  })
  const users = usersQuery.data ?? []
  const loading = usersQuery.isPending

  const invalidateUsers = () =>
    queryClient.invalidateQueries({ queryKey: queryKeys.users.all })

  const createMutation = useMutation({
    mutationFn: () =>
      usersService.create({ username: newUsername, password: newPassword, role: newRole }),
    onSuccess: () => {
      setNewUsername('')
      setNewPassword('')
      setShowForm(false)
      invalidateUsers()
      toast('已创建用户', 'success')
    },
    onError: (err) => toast(getErrorMessage(err, '创建失败'), 'error'),
  })

  const roleMutation = useMutation({
    mutationFn: ({ id, role }: { id: number; role: string }) =>
      usersService.updateRole(id, role),
    onSuccess: (_data, variables) => {
      invalidateUsers()
      toast(`已改为${variables.role === 'admin' ? '管理员' : '普通用户'}`, 'success')
    },
    onError: (err) => toast(getErrorMessage(err, '修改角色失败'), 'error'),
  })

  const deleteMutation = useMutation({
    mutationFn: (id: number) => usersService.delete(id),
    onSuccess: () => {
      invalidateUsers()
      toast('已删除用户', 'success')
    },
    onError: (err) => toast(getErrorMessage(err, '删除失败'), 'error'),
  })

  const creating = createMutation.isPending

  const handleCreate = (e: React.FormEvent) => {
    e.preventDefault()
    if (!newUsername.trim() || !newPassword.trim()) return
    createMutation.mutate()
  }

  const handleChangeRole = async (user: UserType) => {
    const nextRole = user.role === 'admin' ? 'user' : 'admin'
    const label = nextRole === 'admin' ? '管理员' : '普通用户'
    const ok = await confirm({
      title: `修改「${user.username}」的角色？`,
      description: `角色将变更为${label}。`,
      confirmText: '修改',
    })
    if (ok) roleMutation.mutate({ id: user.id, role: nextRole })
  }

  const handleDelete = async (user: UserType) => {
    const ok = await confirm({
      title: `删除用户「${user.username}」？`,
      description: '删除后该账号将无法登录，此操作不可撤销。',
      confirmText: '删除',
      danger: true,
    })
    if (ok) deleteMutation.mutate(user.id)
  }

  const isSelf = (u: UserType) => u.id === currentUser?.user_id

  return (
    <AdminLayout>
      <div className="flex items-center justify-between mb-6">
        <h2 className="text-xl font-bold">用户管理</h2>
        <button
          onClick={() => setShowForm(!showForm)}
          className="flex items-center gap-2 px-4 py-2 bg-primary text-white rounded-lg text-sm font-medium hover:bg-primary-dark transition-colors"
        >
          <UserPlus size={16} />
          创建用户
        </button>
      </div>

      {showForm && (
        <form onSubmit={handleCreate} className="bg-card border border-border rounded-xl p-4 mb-6 space-y-3 max-w-md">
          <div>
            <label className="block text-sm font-medium mb-1">用户名</label>
            <input
              type="text"
              value={newUsername}
              onChange={(e) => setNewUsername(e.target.value)}
              className="w-full h-10 px-3 bg-surface border border-border rounded-lg text-sm focus:outline-none focus:border-primary"
              placeholder="至少3位"
              required
            />
          </div>
          <div>
            <label className="block text-sm font-medium mb-1">密码</label>
            <input
              type="password"
              value={newPassword}
              onChange={(e) => setNewPassword(e.target.value)}
              className="w-full h-10 px-3 bg-surface border border-border rounded-lg text-sm focus:outline-none focus:border-primary"
              placeholder="至少6位"
              required
            />
          </div>
          <div>
            <label className="block text-sm font-medium mb-1">角色</label>
            <select
              value={newRole}
              onChange={(e) => setNewRole(e.target.value)}
              className="w-full h-10 px-3 bg-surface border border-border rounded-lg text-sm focus:outline-none focus:border-primary"
            >
              <option value="user">普通用户 (user)</option>
              <option value="admin">管理员 (admin)</option>
            </select>
          </div>
          <div className="flex gap-2">
            <button
              type="submit"
              disabled={creating}
              className="px-4 h-9 bg-primary text-white text-sm rounded-lg hover:bg-primary-dark disabled:opacity-50"
            >
              {creating ? '创建中...' : '创建'}
            </button>
            <button
              type="button"
              onClick={() => setShowForm(false)}
              className="px-4 h-9 border border-border text-sm rounded-lg hover:bg-surface"
            >
              取消
            </button>
          </div>
        </form>
      )}

      {loading ? (
        <div className="flex justify-center py-10">
          <Spinner className="w-6 h-6" />
        </div>
      ) : isMobile ? (
        /* Mobile: card list */
        <div className="space-y-2">
          {users.map((u) => (
            <div key={u.id} className="bg-card border border-border rounded-xl p-3 space-y-2">
              <div className="flex items-center justify-between">
                <div>
                  <div className="font-medium text-sm">{u.username}</div>
                  <div className="text-xs text-text-secondary">{formatDate(u.created_at)}</div>
                </div>
                <RoleBadge role={u.role} />
              </div>
              <div className="flex gap-2">
                <button
                  onClick={() => handleChangeRole(u)}
                  disabled={isSelf(u)}
                  className="flex-1 flex items-center justify-center gap-1 px-3 py-1.5 text-xs border border-border rounded-lg hover:bg-surface disabled:opacity-40"
                >
                  <Shield size={12} />修改角色
                </button>
                {!isSelf(u) && (
                  <button
                    onClick={() => handleDelete(u)}
                    className="flex items-center justify-center gap-1 px-3 py-1.5 text-xs border border-danger/30 text-danger rounded-lg hover:bg-danger/5"
                  >
                    <Trash2 size={12} />删除
                  </button>
                )}
              </div>
            </div>
          ))}
          {users.length === 0 && <p className="text-center text-text-secondary py-10">暂无用户</p>}
        </div>
      ) : (
        /* Desktop: table */
        <div className="bg-card border border-border rounded-xl overflow-hidden">
          <table className="w-full text-sm">
            <thead>
              <tr className="border-b border-border bg-surface">
                <th className="text-left px-4 py-3 font-medium text-text-secondary w-16">ID</th>
                <th className="text-left px-4 py-3 font-medium text-text-secondary">用户名</th>
                <th className="text-left px-4 py-3 font-medium text-text-secondary">角色</th>
                <th className="text-left px-4 py-3 font-medium text-text-secondary">创建时间</th>
                <th className="text-right px-4 py-3 font-medium text-text-secondary">操作</th>
              </tr>
            </thead>
            <tbody>
              {users.map((u) => (
                <tr key={u.id} className="border-b border-border hover:bg-surface/50">
                  <td className="px-4 py-3 text-text-secondary">{u.id}</td>
                  <td className="px-4 py-3 font-medium">{u.username}</td>
                  <td className="px-4 py-3"><RoleBadge role={u.role} /></td>
                  <td className="px-4 py-3 text-text-secondary">{formatDate(u.created_at)}</td>
                  <td className="px-4 py-3">
                    <div className="flex items-center justify-end gap-1">
                      <button
                        onClick={() => handleChangeRole(u)}
                        disabled={isSelf(u)}
                        className="p-2 text-text-secondary hover:text-primary hover:bg-surface rounded-lg transition-colors disabled:opacity-30 disabled:hover:bg-transparent"
                        title="修改角色"
                      >
                        <Shield size={15} />
                      </button>
                      <button
                        onClick={() => handleDelete(u)}
                        disabled={isSelf(u)}
                        className="p-2 text-text-secondary hover:text-danger hover:bg-danger/5 rounded-lg transition-colors disabled:opacity-30 disabled:hover:bg-transparent"
                        title="删除"
                      >
                        <Trash2 size={15} />
                      </button>
                    </div>
                  </td>
                </tr>
              ))}
              {users.length === 0 && (
                <tr>
                  <td colSpan={5} className="px-4 py-10 text-center text-text-secondary">暂无用户</td>
                </tr>
              )}
            </tbody>
          </table>
        </div>
      )}
    </AdminLayout>
  )
}

function RoleBadge({ role }: { role: 'admin' | 'user' }) {
  return role === 'admin' ? (
    <span className="inline-block px-3 py-0.5 bg-primary text-white rounded-full text-xs font-bold">管理员</span>
  ) : (
    <span className="inline-block px-3 py-0.5 bg-surface border border-border text-text-secondary rounded-full text-xs">普通用户</span>
  )
}
