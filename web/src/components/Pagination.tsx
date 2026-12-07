import { useEffect } from 'react'
import { ChevronLeft, ChevronRight } from 'lucide-react'

interface PaginationProps {
  page: number
  pageSize: number
  total: number
  onChange: (page: number) => void
}

// Pagination 提供简单的上一页/下一页分页控件。
// total<=pageSize 时不渲染（无需分页）。
// 当前页超出总页数（如删掉末页最后一条）时自动回退到最后一页，避免停在空白页。
export function Pagination({ page, pageSize, total, onChange }: PaginationProps) {
  const totalPages = Math.max(1, Math.ceil(total / pageSize))

  useEffect(() => {
    if (total > 0 && page > totalPages) onChange(totalPages)
  }, [page, total, totalPages, onChange])

  if (total <= pageSize) return null

  return (
    <div className="flex items-center justify-center gap-3 mt-6">
      <button
        onClick={() => onChange(page - 1)}
        disabled={page <= 1}
        className="flex items-center gap-1 px-3 h-9 text-sm border border-border rounded-lg hover:bg-surface disabled:opacity-40 disabled:cursor-not-allowed transition-colors"
      >
        <ChevronLeft size={16} />
        上一页
      </button>
      <span className="text-sm text-text-secondary">
        第 {page} / {totalPages} 页
      </span>
      <button
        onClick={() => onChange(page + 1)}
        disabled={page >= totalPages}
        className="flex items-center gap-1 px-3 h-9 text-sm border border-border rounded-lg hover:bg-surface disabled:opacity-40 disabled:cursor-not-allowed transition-colors"
      >
        下一页
        <ChevronRight size={16} />
      </button>
    </div>
  )
}
