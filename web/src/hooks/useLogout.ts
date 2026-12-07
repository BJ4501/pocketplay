import { useCallback } from 'react'
import { useNavigate } from 'react-router-dom'
import { useAuth } from '@/contexts/AuthContext'

/**
 * useLogout 返回"退出登录并回到首页"的函数。
 * 走 SPA 路由跳转而非 window.location 整页刷新：登录态与查询缓存已由 AuthContext.logout 清理，
 * 登录模式下回到首页会再被 AccessGuard 引导到登录页。
 */
export function useLogout() {
  const { logout } = useAuth()
  const navigate = useNavigate()

  return useCallback(() => {
    logout()
    navigate('/', { replace: true })
  }, [logout, navigate])
}
