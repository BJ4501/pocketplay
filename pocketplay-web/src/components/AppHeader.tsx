import { Link, useNavigate } from 'react-router-dom'
import { useAuth } from '@/contexts/AuthContext'
import { useResponsive } from '@/hooks/useResponsive'
import { useAtom, useAtomValue } from 'jotai'
import { searchQueryAtom } from '@/atoms/apps'
import { siteNameAtom } from '@/atoms/settings'
import { mobileMenuOpenAtom, themeAtom } from '@/atoms/ui'
import { Search, Menu, Settings, LogOut, Sun, Moon, KeyRound } from 'lucide-react'
import { useState, useRef, useEffect } from 'react'

export function AppHeader() {
  const { user, isAdmin, logout } = useAuth()
  const { isMobile } = useResponsive()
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
    logout()
    setShowDropdown(false)
    window.location.href = '/'
  }

  const handleSearch = (e: React.FormEvent) => {
    e.preventDefault()
    navigate('/')
  }

  return (
    <header className="sticky top-0 z-50 bg-card border-b border-border">
      <div className="max-w-7xl mx-auto px-4 h-14 md:h-16 flex items-center gap-3">
        {/* Logo */}
        <Link to="/" className="flex items-center gap-2 shrink-0">
          <img src="/logo.svg" alt={SITE_NAME} className={isMobile ? 'h-6 w-auto' : 'h-7 w-auto'} />
          <span className="text-lg font-bold text-text-primary">
            {SITE_NAME}
          </span>
        </Link>

        {/* Search */}
        {!isMobile && (
          <form onSubmit={handleSearch} className="flex-1 max-w-md mx-auto">
            <div className="relative">
              <Search size={16} className="absolute left-3 top-1/2 -translate-y-1/2 text-text-secondary" />
              <input
                type="text"
                value={searchInput}
                onChange={(e) => setSearchInput(e.target.value)}
                placeholder="搜索应用..."
                className="w-full h-9 pl-9 pr-3 bg-surface border border-border rounded-full text-sm focus:outline-none focus:border-primary focus:ring-1 focus:ring-primary/30"
              />
            </div>
          </form>
        )}

        {/* Spacer */}
        {isMobile && <div className="flex-1" />}

        {/* Navigation */}
        {!isMobile && (
          <nav className="flex items-center gap-1">
            <button
              onClick={() => toggleTheme()}
              className="w-9 h-9 flex items-center justify-center text-text-secondary hover:text-text-primary hover:bg-surface rounded-lg transition-colors"
              title={theme === 'dark' ? '切换到浅色' : '切换到深色'}
            >
              {theme === 'dark' ? <Sun size={18} /> : <Moon size={18} />}
            </button>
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
        )}

        {/* Mobile theme toggle */}
        {isMobile && (
          <button
            onClick={() => toggleTheme()}
            className="w-8 h-8 flex items-center justify-center rounded-lg text-text-secondary hover:bg-surface transition-colors"
            title={theme === 'dark' ? '切换到浅色' : '切换到深色'}
          >
            {theme === 'dark' ? <Sun size={18} /> : <Moon size={18} />}
          </button>
        )}

        {/* Mobile menu button */}
        {isMobile && (
          <button
            onClick={() => {
              if (user) {
                setMobileMenuOpen(true)
              } else {
                navigate('/login')
              }
            }}
            className="w-8 h-8 flex items-center justify-center rounded-lg hover:bg-surface transition-colors"
          >
            {user ? (
              <div className="w-7 h-7 rounded-full bg-primary flex items-center justify-center text-white text-xs font-bold">
                {user.username.charAt(0).toUpperCase()}
              </div>
            ) : (
              <Menu size={20} />
            )}
          </button>
        )}
      </div>

      {/* Mobile search */}
      {isMobile && (
        <div className="px-4 pb-3">
          <form onSubmit={handleSearch}>
            <div className="relative">
              <Search size={15} className="absolute left-3 top-1/2 -translate-y-1/2 text-text-secondary" />
              <input
                type="text"
                value={searchInput}
                onChange={(e) => setSearchInput(e.target.value)}
                placeholder="搜索应用..."
                className="w-full h-10 pl-9 pr-3 bg-surface border border-border rounded-full text-sm focus:outline-none focus:border-primary"
              />
            </div>
          </form>
        </div>
      )}
    </header>
  )
}
