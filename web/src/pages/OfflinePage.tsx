import { Link } from 'react-router-dom'
import { MainLayout } from '@/layouts/MainLayout'
import { WifiOff } from 'lucide-react'

export default function OfflinePage() {
  return (
    <MainLayout>
      <div className="min-h-[70vh] flex items-center justify-center px-4">
        <div className="text-center">
          <div className="w-16 h-16 rounded-full bg-surface flex items-center justify-center mx-auto mb-4">
            <WifiOff size={32} className="text-text-muted" />
          </div>
          <h2 className="text-xl font-bold mb-2">当前离线</h2>
          <p className="text-sm text-text-secondary mb-4">
            请检查网络连接后重试
          </p>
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
