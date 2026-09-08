import { Link } from 'react-router-dom'
import type { ElementType } from 'react'

interface TabItem {
  path: string
  icon: ElementType
  label: string
}

interface AdminTabsProps {
  items: TabItem[]
  currentPath: string
  /** 额外类名，供布局按断点显示/隐藏 */
  className?: string
}

export function AdminTabs({ items, currentPath, className }: AdminTabsProps) {
  return (
    <div className={`flex border-b border-border bg-card overflow-x-auto ${className ?? ''}`}>
      {items.map((item) => {
        const isActive = currentPath === item.path
        const Icon = item.icon
        return (
          <Link
            key={item.path}
            to={item.path}
            className={`flex items-center gap-1.5 px-4 py-3 text-sm font-medium whitespace-nowrap border-b-2 transition-colors ${
              isActive
                ? 'border-primary text-primary'
                : 'border-transparent text-text-secondary hover:text-text-primary'
            }`}
          >
            <Icon size={16} />
            <span>{item.label}</span>
          </Link>
        )
      })}
    </div>
  )
}
