import { useState } from 'react'
import { MainLayout } from '@/layouts/MainLayout'
import { authService } from '@/services/auth'
import { useAuth } from '@/contexts/AuthContext'
import { getErrorMessage } from '@/utils/helpers'
import { Lock, AlertCircle, CheckCircle } from 'lucide-react'

export default function ChangePasswordPage() {
  const [oldPassword, setOldPassword] = useState('')
  const [newPassword, setNewPassword] = useState('')
  const [confirmPassword, setConfirmPassword] = useState('')
  const [error, setError] = useState('')
  const [success, setSuccess] = useState(false)
  const [submitting, setSubmitting] = useState(false)
  const { replaceToken } = useAuth()

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    setError('')
    setSuccess(false)

    if (!oldPassword || !newPassword) {
      setError('请填写旧密码和新密码')
      return
    }
    if (newPassword.length < 6) {
      setError('新密码至少 6 位')
      return
    }
    if (newPassword !== confirmPassword) {
      setError('两次输入的新密码不一致')
      return
    }

    setSubmitting(true)
    try {
      // 服务端已吊销所有旧 token（含当前会话），换上新 token 才能继续保持登录
      const { token } = await authService.changePassword(oldPassword, newPassword)
      replaceToken(token)
      setSuccess(true)
      setOldPassword('')
      setNewPassword('')
      setConfirmPassword('')
    } catch (err) {
      setError(getErrorMessage(err, '修改失败'))
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <MainLayout mobileHeader={{ title: '修改密码', backTo: '/' }}>
      <div className="max-w-md mx-auto px-4 py-6">
        <h2 className="text-xl font-bold mb-6">修改密码</h2>

        <div className="bg-card border border-border rounded-xl p-6">
          {error && (
            <div className="flex items-center gap-2 p-3 bg-danger/5 border border-danger/20 rounded-lg text-sm text-danger mb-4">
              <AlertCircle size={16} />
              {error}
            </div>
          )}
          {success && (
            <div className="flex items-center gap-2 p-3 bg-success/10 border border-success/20 rounded-lg text-sm text-success mb-4">
              <CheckCircle size={16} />
              密码修改成功
            </div>
          )}

          <form onSubmit={handleSubmit} className="space-y-4">
            <PasswordField label="旧密码" value={oldPassword} onChange={setOldPassword} placeholder="请输入当前密码" />
            <PasswordField label="新密码" value={newPassword} onChange={setNewPassword} placeholder="至少 6 位" />
            <PasswordField label="确认新密码" value={confirmPassword} onChange={setConfirmPassword} placeholder="再次输入新密码" />

            <button
              type="submit"
              disabled={submitting}
              className="w-full h-11 bg-primary text-white font-medium rounded-lg hover:bg-primary-dark disabled:opacity-50 transition-colors"
            >
              {submitting ? '提交中...' : '确认修改'}
            </button>
          </form>
        </div>
      </div>
    </MainLayout>
  )
}

interface PasswordFieldProps {
  label: string
  value: string
  onChange: (v: string) => void
  placeholder?: string
}

function PasswordField({ label, value, onChange, placeholder }: PasswordFieldProps) {
  return (
    <div>
      <label className="block text-sm font-medium mb-1.5">{label}</label>
      <div className="relative">
        <Lock size={16} className="absolute left-3 top-1/2 -translate-y-1/2 text-text-secondary" />
        <input
          type="password"
          value={value}
          onChange={(e) => onChange(e.target.value)}
          placeholder={placeholder}
          className="w-full h-11 pl-9 pr-3 bg-surface border border-border rounded-lg text-sm focus:outline-none focus:border-primary focus:ring-1 focus:ring-primary/30"
        />
      </div>
    </div>
  )
}
