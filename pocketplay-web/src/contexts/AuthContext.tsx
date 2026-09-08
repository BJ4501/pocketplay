import { createContext, useContext, useState, useEffect, useCallback, type ReactNode } from 'react'
import { authService } from '@/services/auth'
import type { LoginRequest } from '@/types/app'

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
  isAdmin: boolean
}

const AuthContext = createContext<AuthContextType | null>(null)

export function AuthProvider({ children }: { children: ReactNode }) {
  const [user, setUser] = useState<AuthUser | null>(null)
  const [loading, setLoading] = useState(true)

  useEffect(() => {
    const token = localStorage.getItem('token')
    const savedUser = localStorage.getItem('user')
    if (!token) {
      setLoading(false)
      return
    }

    // 先用本地缓存乐观渲染，避免刷新闪烁
    if (savedUser) {
      try {
        setUser(JSON.parse(savedUser))
      } catch {
        localStorage.removeItem('user')
      }
    }

    // 用 /auth/me 校验 token 是否仍有效、角色是否变化；失败则清除登录态
    let cancelled = false
    authService
      .getMe()
      .then((res) => {
        if (cancelled) return
        const data = res.data.data
        const fresh: AuthUser = {
          user_id: data.user_id,
          username: data.username,
          role: data.role,
        }
        localStorage.setItem('user', JSON.stringify(fresh))
        setUser(fresh)
      })
      .catch(() => {
        if (cancelled) return
        localStorage.removeItem('token')
        localStorage.removeItem('user')
        setUser(null)
      })
      .finally(() => {
        if (!cancelled) setLoading(false)
      })

    return () => {
      cancelled = true
    }
  }, [])

  // 监听 api 层广播的 401 事件：清除登录态，交由 AuthGuard 走 SPA 路由跳转
  useEffect(() => {
    const onUnauthorized = () => setUser(null)
    window.addEventListener('auth:unauthorized', onUnauthorized)
    return () => window.removeEventListener('auth:unauthorized', onUnauthorized)
  }, [])

  const login = useCallback(async (data: LoginRequest) => {
    const res = await authService.login(data)
    const { token, user_id, username, role } = res.data.data
    const userData: AuthUser = { user_id, username, role }
    localStorage.setItem('token', token)
    localStorage.setItem('user', JSON.stringify(userData))
    setUser(userData)
  }, [])

  const logout = useCallback(() => {
    localStorage.removeItem('token')
    localStorage.removeItem('user')
    setUser(null)
  }, [])

  const isAdmin = user?.role === 'admin'

  return (
    <AuthContext.Provider value={{ user, loading, login, logout, isAdmin }}>
      {children}
    </AuthContext.Provider>
  )
}

export function useAuth() {
  const ctx = useContext(AuthContext)
  if (!ctx) throw new Error('useAuth must be used within AuthProvider')
  return ctx
}
