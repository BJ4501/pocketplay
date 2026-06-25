import { useState, useEffect } from 'react'
import { AdminLayout } from '@/layouts/AdminLayout'
import { useAuth } from '@/contexts/AuthContext'
import { usersService } from '@/services/users'
import { formatDate } from '@/utils/format'
import { UserPlus, Trash2, Shield, User } from 'lucide-react'
import type { User as UserType } from '@/types/app'

export default function UserPage() {
  const [users, setUsers] = useState<UserType[]>([])
  const [loading, setLoading] = useState(true)
  const [showForm, setShowForm] = useState(false)
  const [newUsername, setNewUsername] = useState('')
  const [newPassword, setNewPassword] = useState('')
  const [newRole, setNewRole] = useState('viewer')
  const [creating, setCreating] = useState(false)
  const { user: currentUser } = useAuth()

  useEffect(() => {
    loadUsers()
  }, [])

  const loadUsers = async () => {
    try {
      const res = await usersService.list()
      setUsers(res.data.data || [])
    } catch (err) {
      console.error('Failed to load users:', err)
    } finally {
      setLoading(false)
    }
  }

  const handleCreate = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!newUsername.trim() || !newPassword.trim()) return
    setCreating(true)
    try {
      await usersService.create({ username: newUsername, password: newPassword, role: newRole })
      setNewUsername('')
      setNewPassword('')
      setShowForm(false)
      loadUsers()
    } catch (err: any) {
      alert(err.message || '创建失败')
    } finally {
      setCreating(false)
    }
  }

  const handleDelete = async (user: UserType) => {
    if (!confirm(`确定删除用户「${user.username}」？`)) return
    try {
      await usersService.delete(user.id)
      setUsers((prev) => prev.filter((u) => u.id !== user.id))
    } catch (err: any) {
      alert(err.message || '删除失败')
    }
  }

  return (
    <AdminLayout>
      <div className="flex items-center justify-between mb-6">
        <h2 className="text-xl font-bold">用户管理</h2>
        <button
          onClick={() => setShowForm(!showForm)}
          className="flex items-center gap-2 px-4 py-2 bg-primary text-white rounded-lg text-sm font-medium hover:bg-primary-dark transition-colors"
        >
          <UserPlus size={16} />
          添加用户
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
              <option value="viewer">用户 (viewer)</option>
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
          <div className="w-6 h-6 border-2 border-primary border-t-transparent rounded-full animate-spin" />
        </div>
      ) : (
        <div className="space-y-2">
          {users.map((u) => (
            <div
              key={u.id}
              className="flex items-center justify-between bg-card border border-border rounded-xl p-3"
            >
              <div className="flex items-center gap-3">
                <div className={`w-9 h-9 rounded-full flex items-center justify-center ${
                  u.role === 'admin' ? 'bg-primary/10 text-primary' : 'bg-surface text-text-secondary'
                }`}>
                  {u.role === 'admin' ? <Shield size={18} /> : <User size={18} />}
                </div>
                <div>
                  <div className="font-medium text-sm">{u.username}</div>
                  <div className="text-xs text-text-secondary">
                    {u.role === 'admin' ? '管理员' : '用户'} · {formatDate(u.created_at)}
                  </div>
                </div>
              </div>
              {u.id !== currentUser?.user_id && (
                <button
                  onClick={() => handleDelete(u)}
                  className="p-2 text-text-secondary hover:text-danger hover:bg-danger/5 rounded-lg transition-colors"
                >
                  <Trash2 size={16} />
                </button>
              )}
            </div>
          ))}
          {users.length === 0 && (
            <p className="text-center text-text-secondary py-10">暂无用户</p>
          )}
        </div>
      )}
    </AdminLayout>
  )
}
