import { useState, useEffect } from 'react'
import { useAtom } from 'jotai'
import { searchQueryAtom, categoryFilterAtom } from '@/atoms/apps'
import { useDebounce } from '@/hooks/useDebounce'
import { appsService } from '@/services/apps'
import { AppGrid } from '@/components/AppGrid'
import { MainLayout } from '@/layouts/MainLayout'
import type { AppInfo } from '@/types/app'

export default function HomePage() {
  const [searchQuery] = useAtom(searchQueryAtom)
  const [categoryFilter, setCategoryFilter] = useAtom(categoryFilterAtom)
  const debouncedSearch = useDebounce(searchQuery, 300)
  const [apps, setApps] = useState<AppInfo[]>([])
  const [categories, setCategories] = useState<string[]>([])
  const [loading, setLoading] = useState(true)

  useEffect(() => {
    loadCategories()
  }, [])

  useEffect(() => {
    loadApps()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [debouncedSearch, categoryFilter])

  const loadApps = async () => {
    setLoading(true)
    try {
      const res = await appsService.list({
        search: debouncedSearch || undefined,
        category: categoryFilter || undefined,
      })
      setApps(res.data.data?.apps || [])
    } catch (err) {
      console.error('Failed to load apps:', err)
    } finally {
      setLoading(false)
    }
  }

  const loadCategories = async () => {
    try {
      const res = await appsService.getCategories()
      setCategories(res.data.data || [])
    } catch (err) {
      console.error('Failed to load categories:', err)
    }
  }

  return (
    <MainLayout>
      <div className="max-w-7xl mx-auto px-4 py-4 md:py-6">
        {/* Category tabs */}
        {categories.length > 1 && (
          <div className="flex gap-2 mb-4 md:mb-6 overflow-x-auto pb-1 scrollbar-hide">
            <button
              onClick={() => setCategoryFilter('')}
              className={`px-3.5 py-1.5 rounded-full text-sm font-medium whitespace-nowrap transition-colors ${
                !categoryFilter
                  ? 'bg-primary text-white'
                  : 'bg-surface text-text-secondary border border-border hover:border-primary hover:text-primary'
              }`}
            >
              全部
            </button>
            {categories.map((cat) => (
              <button
                key={cat}
                onClick={() => setCategoryFilter(cat)}
                className={`px-3.5 py-1.5 rounded-full text-sm font-medium whitespace-nowrap transition-colors ${
                  categoryFilter === cat
                    ? 'bg-primary text-white'
                    : 'bg-surface text-text-secondary border border-border hover:border-primary hover:text-primary'
                }`}
              >
                {cat}
              </button>
            ))}
          </div>
        )}

        {/* Title */}
        <div className="flex items-center justify-between mb-4">
          <h2 className="text-lg md:text-xl font-bold">
            {searchQuery ? `搜索: "${searchQuery}"` : '所有应用'}
          </h2>
          <span className="text-sm text-text-secondary">
            共 {apps.length} 个应用
          </span>
        </div>

        {/* App grid */}
        <AppGrid apps={apps} loading={loading} />
      </div>
    </MainLayout>
  )
}
