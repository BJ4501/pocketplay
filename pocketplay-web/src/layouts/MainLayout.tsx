import { useAuth } from '@/contexts/AuthContext'
import { useOffline } from '@/hooks/useOffline'
import { AppHeader } from '@/components/AppHeader'
import { InstallPrompt } from '@/components/InstallPrompt'
import { MobileSidebar } from '@/components/MobileSidebar'
import type { ReactNode } from 'react'
import { SITE_NAME } from '@/utils/constants'

interface MainLayoutProps {
  children: ReactNode
  showBack?: boolean
  backTo?: string
  title?: string
}

export function MainLayout({ children }: MainLayoutProps) {
  const { user, isAdmin, logout } = useAuth()
  const isOnline = useOffline()

  const handleLogout = () => {
    logout()
    window.location.href = '/'
  }

  return (
    <div className="min-h-screen flex flex-col">
      {/* Offline banner */}
      {!isOnline && (
        <div className="bg-warning text-white text-center text-sm py-1.5 px-4">
          当前离线，部分功能可能不可用
        </div>
      )}

      {/* Header */}
      <AppHeader />

      {/* Main content */}
      <main className="flex-1">
        {children}
      </main>

      {/* Footer */}
      <footer className="py-4 text-center text-xs text-text-secondary border-t border-border">
        {SITE_NAME} - 自托管 APK 应用商店
      </footer>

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
