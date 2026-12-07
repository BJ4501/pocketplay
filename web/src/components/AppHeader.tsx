import { Link, useNavigate } from 'react-router-dom'
import { useAuth } from '@/contexts/AuthContext'
import { useLogout } from '@/hooks/useLogout'
import { useAtom, useAtomValue } from 'jotai'
import { searchQueryAtom } from '@/atoms/apps'
import { siteNameAtom } from '@/atoms/settings'
import { mobileMenuOpenAtom, themeAtom } from '@/atoms/ui'
import { Search, Menu, Settings, LogOut, Sun, Moon, KeyRound } from 'lucide-react'
import { useState, useRef, useEffect } from 'react'

interface AppHeaderProps {
  /** 额外的类名，供布局按断点隐藏整个顶栏（sticky 必须直接作用在 header 上） */
  className?: string
}

export function AppHeader({ className }: AppHeaderProps = {}) {
  const { user, isAdmin } = useAuth()
  const logout = useLogout()
  const SITE_NAME = useAtomValue(siteNameAtom)
  const [searchInput, setSearchInput] = useAtom(searchQueryAtom)
  const [, setMobileMenuOpen] = useAtom(mobileMenuOpenAtom)
  const [theme, toggleTheme] = useAtom(themeAtom)
  const [showDropdown, setShowDropdown] = useState(false)
  const dropdownRef = useRef<HTMLDivElement>(null)
  const navigate = useNavigate()

  useEffect(() => {
    const handler = (e: MouseEvent) => {
      if (dropdownRef.current && !dropdownRef.current.contains(e.target as Node)) {
        setShowDropdown(false)
      }
    }
    document.addEventListener('mousedown', handler)
    return () => document.removeEventListener('mousedown', handler)
  }, [])

  const handleLogout = () => {
    setShowDropdown(false)
    logout()
  }

  const handleSearch = (e: React.FormEvent) => {
    e.preventDefault()
    navigate('/')
  }

  return (
    <header className={`sticky top-0 z-50 bg-card border-b border-border ${className ?? ''}`}>
      {/* 一套 DOM + 纯 CSS 响应式：搜索框在移动端换行到第二行（order-last + w-full），
          桌面端回到标题行中间；不再用 JS 判断宽度渲染两套结构。 */}
      <div className="max-w-7xl mx-auto px-4 py-2.5 md:py-0 md:h-16 flex flex-wrap items-center gap-x-3 gap-y-2.5">
        {/* Logo */}
        <Link to="/" className="flex items-center gap-2 shrink-0">
          <img src="/logo.svg" alt={SITE_NAME} className="h-6 md:h-7 w-auto" />
          <span className="text-lg font-bold text-text-primary">
            {SITE_NAME}
          </span>
        </Link>

        {/* Search（移动端整行、桌面端居中） */}
        <form
          onSubmit={handleSearch}
          className="order-last w-full md:order-none md:w-auto md:flex-1 md:max-w-md md:mx-auto"
        >
          <div className="relative">
            <Search size={16} className="absolute left-3 top-1/2 -translate-y-1/2 text-text-secondary" />
            <input
              type="text"
              value={searchInput}
              onChange={(e) => setSearchInput(e.target.value)}
              placeholder="搜索应用..."
              className="w-full h-10 md:h-9 pl-9 pr-3 bg-surface border border-border rounded-full text-sm focus:outline-none focus:border-primary focus:ring-1 focus:ring-primary/30"
            />
          </div>
        </form>

        {/* Spacer（仅移动端把右侧按钮推到行尾） */}
        <div className="flex-1 md:hidden" />

        {/* 主题切换（两端共用同一个按钮） */}
        <button
          onClick={() => toggleTheme()}
          className="w-9 h-9 flex items-center justify-center text-text-secondary hover:text-text-primary hover:bg-surface rounded-lg transition-colors"
          title={theme === 'dark' ? '切换到浅色' : '切换到深色'}
        >
          {theme === 'dark' ? <Sun size={18} /> : <Moon size={18} />}
        </button>

        {/* Navigation（桌面端：管理入口 + 账号下拉） */}
        <nav className="hidden md:flex items-center gap-1">
            {isAdmin && (
              <Link
                to="/admin"
                className="px-3 py-1.5 text-sm text-text-secondary hover:text-text-primary hover:bg-surface rounded-lg transition-colors"
              >
                <Settings size={16} className="inline mr-1" />
                管理
              </Link>
            )}
            {user ? (
              <div className="relative" ref={dropdownRef}>
                <button
                  onClick={() => setShowDropdown(!showDropdown)}
                  className="w-9 h-9 rounded-full bg-primary flex items-center justify-center text-white text-sm font-bold hover:bg-primary-dark transition-colors"
                >
                  {user.username.charAt(0).toUpperCase()}
                </button>
                {showDropdown && (
                  <div className="absolute right-0 top-10 w-48 bg-card border border-border rounded-lg shadow-lg py-1 z-50">
                    <div className="px-3 py-2 border-b border-border">
                      <div className="text-sm font-medium">{user.username}</div>
                      <div className="text-xs text-text-secondary">{user.role}</div>
                    </div>
                    <Link
                      to="/account/password"
                      onClick={() => setShowDropdown(false)}
                      className="w-full flex items-center gap-2 px-3 py-2 text-sm text-text-secondary hover:bg-surface transition-colors"
                    >
                      <KeyRound size={14} />
                      修改密码
                    </Link>
                    <button
                      onClick={handleLogout}
                      className="w-full flex items-center gap-2 px-3 py-2 text-sm text-text-secondary hover:bg-surface transition-colors"
                    >
                      <LogOut size={14} />
                      退出登录
                    </button>
                  </div>
                )}
              </div>
            ) : (
              <Link
                to="/login"
                className="px-4 py-1.5 text-sm font-medium bg-primary text-white rounded-lg hover:bg-primary-dark transition-colors"
              >
                登录
              </Link>
            )}
        </nav>

        {/* 移动端账号入口：已登录打开侧栏，未登录直接去登录页 */}
        <button
          onClick={() => {
            if (user) {
              setMobileMenuOpen(true)
            } else {
              navigate('/login')
            }
          }}
          className="md:hidden w-9 h-9 flex items-center justify-center rounded-lg hover:bg-surface transition-colors"
          aria-label={user ? '打开菜单' : '登录'}
        >
          {user ? (
            <span className="w-7 h-7 rounded-full bg-primary flex items-center justify-center text-white text-xs font-bold">
              {user.username.charAt(0).toUpperCase()}
            </span>
          ) : (
            <Menu size={20} />
          )}
        </button>
      </div>
    </header>
  )
}
