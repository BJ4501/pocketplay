import { useAuth } from '@/contexts/AuthContext'
import { useOffline } from '@/hooks/useOffline'
import { AppHeader } from '@/components/AppHeader'
import { InstallPrompt } from '@/components/InstallPrompt'
import { MobileSidebar } from '@/components/MobileSidebar'
import { ArrowLeft } from 'lucide-react'
import { useNavigate } from 'react-router-dom'
import { useAtomValue } from 'jotai'
import { accessModeAtom, siteNameAtom } from '@/atoms/settings'
import type { ReactNode } from 'react'

interface MainLayoutProps {
  children: ReactNode
  /** 移动端使用的简化顶栏（返回箭头 + 标题）；不传则使用默认 AppHeader */
  mobileHeader?: { title: string; backTo?: string }
}

export function MainLayout({ children, mobileHeader }: MainLayoutProps) {
  const { user, isAdmin, logout } = useAuth()
  const isOnline = useOffline()
  const navigate = useNavigate()
  const accessMode = useAtomValue(accessModeAtom)
  const SITE_NAME = useAtomValue(siteNameAtom)

  const handleLogout = () => {
    logout()
    window.location.href = '/'
  }

  // 强制登录模式下，未登录用户（如登录页）隐藏顶部状态栏
  const hideHeader = accessMode === 'login_required' && !user

  return (
    <div className="min-h-screen flex flex-col">
      {/* Offline banner */}
      {!isOnline && (
        <div className="bg-warning text-white text-center text-sm py-1.5 px-4">
          当前离线，部分功能可能不可用
        </div>
      )}

      {/* Header：页面提供 mobileHeader 时，移动端用简化标题栏、桌面端仍用完整 AppHeader，
          两者用 CSS 断点切换，不再靠 JS 判断窗口宽度 */}
      {!hideHeader && mobileHeader && (
        <header className="md:hidden sticky top-0 z-50 bg-card border-b border-border">
          <div className="h-14 px-4 flex items-center gap-3">
            <button
              onClick={() => (mobileHeader.backTo ? navigate(mobileHeader.backTo) : navigate(-1))}
              className="w-9 h-9 flex items-center justify-center rounded-lg hover:bg-surface transition-colors"
              aria-label="返回"
            >
              <ArrowLeft size={20} />
            </button>
            <span className="text-lg font-bold truncate">{mobileHeader.title}</span>
          </div>
        </header>
      )}
      {!hideHeader && <AppHeader className={mobileHeader ? 'hidden md:block' : undefined} />}

      {/* Main content */}
      <main className="flex-1">
        {children}
      </main>

      {/* Footer */}
      {!hideHeader && (
        <footer className="py-4 text-center text-xs text-text-secondary border-t border-border">
          {SITE_NAME} - 自托管 APK 应用商店
        </footer>
      )}

      {/* PWA install prompt */}
      <InstallPrompt />

      {/* Mobile sidebar */}
      <MobileSidebar
        isLoggedIn={!!user}
        isAdmin={isAdmin}
        username={user?.username}
        onLogout={handleLogout}
      />
    </div>
  )
}
