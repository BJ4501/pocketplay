import { useState } from 'react'
import { useNavigate, useLocation, Navigate } from 'react-router-dom'
import { useAuth } from '@/contexts/AuthContext'
import { MainLayout } from '@/layouts/MainLayout'
import { getErrorMessage } from '@/utils/helpers'
import { User, Lock, AlertCircle } from 'lucide-react'
import { useAtomValue } from 'jotai'
import { siteNameAtom } from '@/atoms/settings'

export default function LoginPage() {
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const SITE_NAME = useAtomValue(siteNameAtom)
  const { login, user } = useAuth()
  const navigate = useNavigate()
  const location = useLocation()

  // Redirect if already logged in（渲染期用 Navigate，避免在渲染中调用 navigate）
  if (user) {
    const from = (location.state as any)?.from?.pathname || '/'
    return <Navigate to={from} replace />
  }

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    setError('')
    if (!username.trim() || !password.trim()) {
      setError('请输入用户名和密码')
      return
    }
    setSubmitting(true)
    try {
      await login({ username, password })
      const from = (location.state as any)?.from?.pathname || '/'
      navigate(from, { replace: true })
    } catch (err) {
      setError(getErrorMessage(err, '登录失败'))
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <MainLayout>
      <div className="min-h-[70vh] flex items-center justify-center px-4">
        <div className="w-full max-w-md">
          {/* Logo */}
          <div className="text-center mb-8">
            <div className="inline-flex items-center gap-2 mb-3">
              <img src="/logo.svg" alt={SITE_NAME} className="h-8 w-auto" />
              <span className="text-2xl font-bold">{SITE_NAME}</span>
            </div>
            <p className="text-sm text-text-secondary">登录以访问应用商店</p>
          </div>

          {/* Login form */}
          <div className="bg-card border border-border rounded-xl p-6 md:p-8 shadow-sm">
            {error && (
              <div className="flex items-center gap-2 p-3 bg-danger/5 border border-danger/20 rounded-lg text-sm text-danger mb-4">
                <AlertCircle size={16} />
                {error}
              </div>
            )}

            <form onSubmit={handleSubmit} className="space-y-4">
              <div>
                <label className="block text-sm font-medium mb-1.5">用户名</label>
                <div className="relative">
                  <User size={16} className="absolute left-3 top-1/2 -translate-y-1/2 text-text-secondary" />
                  <input
                    type="text"
                    value={username}
                    onChange={(e) => setUsername(e.target.value)}
                    placeholder="请输入用户名"
                    className="w-full h-11 pl-9 pr-3 bg-surface border border-border rounded-lg text-sm focus:outline-none focus:border-primary focus:ring-1 focus:ring-primary/30"
                    autoFocus
                  />
                </div>
              </div>

              <div>
                <label className="block text-sm font-medium mb-1.5">密码</label>
                <div className="relative">
                  <Lock size={16} className="absolute left-3 top-1/2 -translate-y-1/2 text-text-secondary" />
                  <input
                    type="password"
                    value={password}
                    onChange={(e) => setPassword(e.target.value)}
                    placeholder="请输入密码"
                    className="w-full h-11 pl-9 pr-3 bg-surface border border-border rounded-lg text-sm focus:outline-none focus:border-primary focus:ring-1 focus:ring-primary/30"
                  />
                </div>
              </div>

              <button
                type="submit"
                disabled={submitting}
                className="w-full h-11 bg-primary text-white font-medium rounded-lg hover:bg-primary-dark disabled:opacity-50 transition-colors"
              >
                {submitting ? '登录中...' : '登录'}
              </button>
            </form>

            <p className="text-center text-xs text-text-muted mt-4">
              首次使用？请联系管理员创建账户
            </p>
          </div>
        </div>
      </div>
    </MainLayout>
  )
}
