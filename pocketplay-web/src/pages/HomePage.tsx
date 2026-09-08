import { useState, useEffect } from 'react'
import { useAtom } from 'jotai'
import { searchQueryAtom, categoryFilterAtom } from '@/atoms/apps'
import { useDebounce } from '@/hooks/useDebounce'
import { appsService } from '@/services/apps'
import { AppGrid } from '@/components/AppGrid'
import { Pagination } from '@/components/Pagination'
import { MainLayout } from '@/layouts/MainLayout'
import type { AppSummary } from '@/types/app'

const PAGE_SIZE = 20

export default function HomePage() {
  const [searchQuery] = useAtom(searchQueryAtom)
  const [categoryFilter, setCategoryFilter] = useAtom(categoryFilterAtom)
  const debouncedSearch = useDebounce(searchQuery, 300)
  const [apps, setApps] = useState<AppSummary[]>([])
  const [categories, setCategories] = useState<string[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [page, setPage] = useState(1)
  const [total, setTotal] = useState(0)

  useEffect(() => {
    loadCategories()
  }, [])

  // 搜索词或分类变化时回到第一页
  useEffect(() => {
    setPage(1)
  }, [debouncedSearch, categoryFilter])

  useEffect(() => {
    loadApps()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [debouncedSearch, categoryFilter, page])

  const loadApps = async () => {
    setLoading(true)
    setError(null)
    try {
      const res = await appsService.list({
        search: debouncedSearch || undefined,
        category: categoryFilter || undefined,
        page,
        page_size: PAGE_SIZE,
      })
      setApps(res.data.data?.apps || [])
      setTotal(res.data.data?.total || 0)
    } catch (err) {
      setApps([])
      setError(err instanceof Error ? err.message : '网络错误')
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
            共 {total} 个应用
          </span>
        </div>

        {/* App grid */}
        <AppGrid apps={apps} loading={loading} error={error} onRetry={loadApps} />

        <Pagination page={page} pageSize={PAGE_SIZE} total={total} onChange={setPage} />
      </div>
    </MainLayout>
  )
}
