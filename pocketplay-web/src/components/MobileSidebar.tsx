import { useEffect } from 'react'
import { useAtom } from 'jotai'
import { mobileMenuOpenAtom } from '@/atoms/ui'
import { Link } from 'react-router-dom'
import { useAuth } from '@/contexts/AuthContext'
import { useLogout } from '@/hooks/useLogout'
import { X, Settings, LogOut, Home, KeyRound } from 'lucide-react'

/**
 * MobileSidebar 是移动端的账号侧栏，由 AppHeader 的头像按钮打开。
 * 作为全局覆盖层在路由根部挂载一次，前台与管理后台共用，
 * 避免某个布局漏挂导致按钮无反应、atom 残留到其他页面突然弹出。
 */
export function MobileSidebar() {
  const [open, setOpen] = useAtom(mobileMenuOpenAtom)
  const { user, isAdmin } = useAuth()
  const handleLogout = useLogout()
  const isLoggedIn = !!user
  const username = user?.username

  // 打开时锁定 body 滚动并支持 Esc 关闭
  useEffect(() => {
    if (!open) return
    const prevOverflow = document.body.style.overflow
    document.body.style.overflow = 'hidden'
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setOpen(false)
    }
    window.addEventListener('keydown', onKey)
    return () => {
      document.body.style.overflow = prevOverflow
      window.removeEventListener('keydown', onKey)
    }
  }, [open, setOpen])

  if (!open) return null

  return (
    <>
      {/* Backdrop */}
      <div
        className="fixed inset-0 bg-black/50 z-50"
        onClick={() => setOpen(false)}
      />

      {/* Sidebar */}
      <div className="fixed top-0 right-0 bottom-0 w-72 bg-card z-50 shadow-xl animate-slide-in">
        <div className="flex items-center justify-between p-4 border-b border-border">
          <span className="text-lg font-bold">菜单</span>
          <button
            onClick={() => setOpen(false)}
            className="w-8 h-8 flex items-center justify-center rounded-lg hover:bg-surface"
          >
            <X size={20} />
          </button>
        </div>

        <div className="p-4">
          {isLoggedIn && (
            <div className="flex items-center gap-3 p-3 bg-surface rounded-lg mb-4">
              <div className="w-10 h-10 rounded-full bg-primary flex items-center justify-center text-white font-bold">
                {username?.charAt(0).toUpperCase()}
              </div>
              <div>
                <div className="font-medium text-sm">{username}</div>
                <div className="text-xs text-text-secondary">
                  {isAdmin ? '管理员' : '用户'}
                </div>
              </div>
            </div>
          )}

          <nav className="space-y-1">
            <Link
              to="/"
              onClick={() => setOpen(false)}
              className="flex items-center gap-3 px-3 py-2.5 rounded-lg text-sm text-text-secondary hover:bg-surface"
            >
              <Home size={18} />
              首页
            </Link>
            {isAdmin && (
              <Link
                to="/admin"
                onClick={() => setOpen(false)}
                className="flex items-center gap-3 px-3 py-2.5 rounded-lg text-sm text-text-secondary hover:bg-surface"
              >
                <Settings size={18} />
                管理后台
              </Link>
            )}
            {isLoggedIn && (
              <Link
                to="/account/password"
                onClick={() => setOpen(false)}
                className="flex items-center gap-3 px-3 py-2.5 rounded-lg text-sm text-text-secondary hover:bg-surface"
              >
                <KeyRound size={18} />
                修改密码
              </Link>
            )}
          </nav>
        </div>

        {isLoggedIn && (
          <div className="absolute bottom-0 left-0 right-0 p-4 border-t border-border">
            <button
              onClick={() => {
                setOpen(false)
                handleLogout()
              }}
              className="w-full flex items-center justify-center gap-2 px-4 py-2.5 text-sm text-danger bg-danger/5 rounded-lg hover:bg-danger/10 transition-colors"
            >
              <LogOut size={16} />
              退出登录
            </button>
          </div>
        )}
      </div>
    </>
  )
}
