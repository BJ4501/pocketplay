import { Link } from 'react-router-dom'
import { MainLayout } from '@/layouts/MainLayout'

export default function NotFoundPage() {
  return (
    <MainLayout>
      <div className="min-h-[70vh] flex items-center justify-center px-4">
        <div className="text-center">
          <h2 className="text-6xl font-bold text-text-muted mb-2">404</h2>
          <p className="text-sm text-text-secondary mb-4">页面不存在</p>
          <Link
            to="/"
            className="inline-flex px-4 py-2 bg-primary text-white text-sm font-medium rounded-lg hover:bg-primary-dark transition-colors"
          >
            返回首页
          </Link>
        </div>
      </div>
    </MainLayout>
  )
}
