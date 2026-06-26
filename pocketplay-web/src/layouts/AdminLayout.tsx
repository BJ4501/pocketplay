import { useAuth } from '@/contexts/AuthContext'
import { useResponsive } from '@/hooks/useResponsive'
import { AppHeader } from '@/components/AppHeader'
import { AdminTabs } from '@/components/AdminTabs'
import {
  Package,
  Users,
  Settings,
  Upload,
  ArrowLeft,
} from 'lucide-react'
import { Link, useLocation, useNavigate } from 'react-router-dom'
import type { ReactNode } from 'react'

const navItems = [
  { path: '/admin', icon: Package, label: '应用管理' },
  { path: '/admin/upload', icon: Upload, label: '上传 APK' },
  { path: '/admin/users', icon: Users, label: '用户管理' },
  { path: '/admin/settings', icon: Settings, label: '系统设置' },
]

// 移动端底部 Tab：仅保留 3 个主入口，上传通过页面内按钮进入（与设计稿一致）
const mobileTabs = [
  { path: '/admin', icon: Package, label: '应用' },
  { path: '/admin/users', icon: Users, label: '用户' },
  { path: '/admin/settings', icon: Settings, label: '设置' },
]

interface AdminLayoutProps {
  children: ReactNode
}

export function AdminLayout({ children }: AdminLayoutProps) {
  const { isAdmin } = useAuth()
  const { isMobile } = useResponsive()
  const location = useLocation()
  const navigate = useNavigate()

  const currentPath = location.pathname

  if (!isAdmin) {
    return (
      <div className="flex items-center justify-center min-h-[60vh]">
        <div className="text-center">
          <h2 className="text-xl font-bold mb-2">无权限访问</h2>
          <p className="text-text-secondary mb-4">需要管理员权限才能访问管理后台</p>
          <Link to="/" className="text-primary hover:underline">
            返回首页
          </Link>
        </div>
      </div>
    )
  }

  return (
    <div className="min-h-screen flex flex-col">
      {/* Header */}
      <AppHeader />

      {/* Back button */}
      <div className="px-4 py-3 border-b border-border">
        <button
          onClick={() => navigate('/')}
          className="flex items-center gap-1.5 text-sm text-text-secondary hover:text-text-primary transition-colors"
        >
          <ArrowLeft size={16} />
          <span>返回应用商店</span>
        </button>
      </div>

      <div className="flex-1 flex flex-col md:flex-row">
        {/* Desktop sidebar */}
        {!isMobile && (
          <aside className="w-60 border-r border-border bg-card shrink-0">
            <nav className="p-4 space-y-1">
              <div className="px-3 py-2 text-xs font-semibold text-text-muted uppercase tracking-wider">
                管理后台
              </div>
              {navItems.map((item) => {
                const isActive = currentPath === item.path
                const Icon = item.icon
                return (
                  <Link
                    key={item.path}
                    to={item.path}
                    className={`flex items-center gap-3 px-3 py-2.5 rounded-lg text-sm transition-colors ${
                      isActive
                        ? 'bg-primary/10 text-primary font-medium'
                        : 'text-text-secondary hover:bg-surface hover:text-text-primary'
                    }`}
                  >
                    <Icon size={18} />
                    <span>{item.label}</span>
                  </Link>
                )
              })}
            </nav>
          </aside>
        )}

        {/* Mobile tabs */}
        {isMobile && <AdminTabs items={mobileTabs} currentPath={currentPath} />}

        {/* Content */}
        <main className="flex-1 overflow-auto">
          <div className={isMobile ? 'p-4' : 'p-6'}>
            {children}
          </div>
        </main>
      </div>
    </div>
  )
}
