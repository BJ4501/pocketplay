import { Navigate, useLocation } from 'react-router-dom'
import { useAtomValue } from 'jotai'
import { accessModeAtom } from '@/atoms/settings'
import { useAuth } from '@/contexts/AuthContext'
import { Spinner } from '@/components/Spinner'
import type { ReactNode } from 'react'

// AccessGuard 用于公开内容页（首页、详情页）：
// 当访问模式为 login_required 且未登录时，直接跳转登录页，
// 避免先渲染页面、再请求收 401、再整页跳转造成的闪烁。
// 访问模式未知（首次加载尚未取到设置）时不拦截，交由接口层处理。
export function AccessGuard({ children }: { children: ReactNode }) {
  const accessMode = useAtomValue(accessModeAtom)
  const { user, loading } = useAuth()
  const location = useLocation()

  if (accessMode === 'login_required') {
    if (loading) {
      return (
        <div className="flex items-center justify-center min-h-[60vh]">
          <Spinner />
        </div>
      )
    }
    if (!user) {
      return <Navigate to="/login" state={{ from: location }} replace />
    }
  }

  return <>{children}</>
}
