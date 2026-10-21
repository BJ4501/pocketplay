import { createContext, useContext, useState, useEffect, useCallback, type ReactNode } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { authService } from '@/services/auth'
import { ApiError } from '@/services/api'
import type { LoginRequest } from '@/types/app'

/**
 * 登录态管理：token 与用户信息持久化在 localStorage，启动时先乐观渲染再用 /auth/me 校验。
 * 退出登录或凭证失效时同时清空 TanStack Query 缓存，避免换账号后看到上一个账号的数据。
 */

interface AuthUser {
  user_id: number
  username: string
  role: string
}

interface AuthContextType {
  user: AuthUser | null
  loading: boolean
  login: (data: LoginRequest) => Promise<void>
  logout: () => void
  /** 用服务端新签发的 token 替换本地凭证（如修改密码后旧 token 已被吊销） */
  replaceToken: (token: string) => void
  isAdmin: boolean
}

const AuthContext = createContext<AuthContextType | null>(null)

/** 清除本地持久化的凭证 */
function clearStoredCredentials() {
  localStorage.removeItem('token')
  localStorage.removeItem('user')
}

/** 读取本地缓存的用户信息，损坏时清除并返回 null */
function readStoredUser(): AuthUser | null {
  const saved = localStorage.getItem('user')
  if (!saved) return null
  try {
    return JSON.parse(saved) as AuthUser
  } catch {
    localStorage.removeItem('user')
    return null
  }
}

/** 只有服务端明确拒绝凭证时才视为登出；网络错误、超时、5xx 都保留本地登录态 */
function isCredentialRejected(err: unknown): boolean {
  return err instanceof ApiError && (err.status === 401 || err.status === 403)
}

/**
 * useSessionValidation 在启动时校验本地 token：
 * 先用缓存的用户信息乐观渲染，再调 /auth/me 核对 token 是否有效、角色是否变化。
 */
function useSessionValidation(setUser: (user: AuthUser | null) => void, setLoading: (v: boolean) => void) {
  useEffect(() => {
    if (!localStorage.getItem('token')) {
      setLoading(false)
      return
    }
    setUser(readStoredUser())

    let cancelled = false
    authService
      .getMe()
      .then(({ user_id, username, role }) => {
        if (cancelled) return
        const fresh: AuthUser = { user_id, username, role }
        localStorage.setItem('user', JSON.stringify(fresh))
        setUser(fresh)
      })
      .catch((err) => {
        // 离线打开 PWA 时 /auth/me 必然失败，此时保留缓存的登录态，后续请求会再次校验
        if (cancelled || !isCredentialRejected(err)) return
        clearStoredCredentials()
        setUser(null)
      })
      .finally(() => {
        if (!cancelled) setLoading(false)
      })

    return () => {
      cancelled = true
    }
  }, [setUser, setLoading])
}

/** AuthProvider 向子树提供登录态与登录/登出操作，必须位于 QueryClientProvider 之内 */
export function AuthProvider({ children }: { children: ReactNode }) {
  const [user, setUser] = useState<AuthUser | null>(null)
  const [loading, setLoading] = useState(true)
  const queryClient = useQueryClient()

  useSessionValidation(setUser, setLoading)

  // 监听 api 层广播的 401 事件：清除登录态与缓存，交由 AuthGuard 走 SPA 路由跳转
  useEffect(() => {
    const onUnauthorized = () => {
      setUser(null)
      queryClient.clear()
    }
    window.addEventListener('auth:unauthorized', onUnauthorized)
    return () => window.removeEventListener('auth:unauthorized', onUnauthorized)
  }, [queryClient])

  const login = useCallback(async (data: LoginRequest) => {
    const { token, user_id, username, role } = await authService.login(data)
    const userData: AuthUser = { user_id, username, role }
    // 清掉匿名状态下的缓存，登录后按新身份重新拉取
    queryClient.clear()
    localStorage.setItem('token', token)
    localStorage.setItem('user', JSON.stringify(userData))
    setUser(userData)
  }, [queryClient])

  const logout = useCallback(() => {
    clearStoredCredentials()
    queryClient.clear()
    setUser(null)
  }, [queryClient])

  const replaceToken = useCallback((token: string) => {
    localStorage.setItem('token', token)
  }, [])

  const isAdmin = user?.role === 'admin'

  return (
    <AuthContext.Provider value={{ user, loading, login, logout, replaceToken, isAdmin }}>
      {children}
    </AuthContext.Provider>
  )
}

/** useAuth 读取登录态，必须在 AuthProvider 内使用 */
export function useAuth() {
  const ctx = useContext(AuthContext)
  if (!ctx) throw new Error('useAuth must be used within AuthProvider')
  return ctx
}
