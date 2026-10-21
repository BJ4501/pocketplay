import { BrowserRouter, Routes, Route, Outlet } from 'react-router-dom'
import { Suspense, lazy } from 'react'
import { AuthGuard } from '@/components/AuthGuard'
import { AccessGuard } from '@/components/AccessGuard'
import { Spinner } from '@/components/Spinner'
import { MobileSidebar } from '@/components/MobileSidebar'

// Lazy load pages for code splitting
const HomePage = lazy(() => import('@/pages/HomePage'))
const AppDetailPage = lazy(() => import('@/pages/AppDetailPage'))
const LoginPage = lazy(() => import('@/pages/LoginPage'))
const OfflinePage = lazy(() => import('@/pages/OfflinePage'))
const NotFoundPage = lazy(() => import('@/pages/NotFoundPage'))
const ChangePasswordPage = lazy(() => import('@/pages/ChangePasswordPage'))

// Admin pages
const AppListPage = lazy(() => import('@/pages/admin/AppListPage'))
const UploadPage = lazy(() => import('@/pages/admin/UploadPage'))
const EditPage = lazy(() => import('@/pages/admin/EditPage'))
const VersionPage = lazy(() => import('@/pages/admin/VersionPage'))
const UserPage = lazy(() => import('@/pages/admin/UserPage'))
const SettingsPage = lazy(() => import('@/pages/admin/SettingsPage'))

function PageLoader() {
  return (
    <div className="flex items-center justify-center min-h-[60vh]">
      <Spinner />
    </div>
  )
}

export default function AppRoutes() {
  return (
    <BrowserRouter>
      <Suspense fallback={<PageLoader />}>
        <Routes>
          {/* Public routes（login_required 模式下由 AccessGuard 守卫） */}
          <Route
            path="/"
            element={
              <AccessGuard>
                <HomePage />
              </AccessGuard>
            }
          />
          <Route
            path="/app/:id"
            element={
              <AccessGuard>
                <AppDetailPage />
              </AccessGuard>
            }
          />
          <Route path="/login" element={<LoginPage />} />
          <Route path="/offline" element={<OfflinePage />} />
          <Route
            path="/account/password"
            element={
              <AuthGuard>
                <ChangePasswordPage />
              </AuthGuard>
            }
          />

          {/* Admin routes：统一由带 Outlet 的布局路由做管理员守卫 */}
          <Route
            element={
              <AuthGuard requireAdmin>
                <Outlet />
              </AuthGuard>
            }
          >
            <Route path="/admin" element={<AppListPage />} />
            <Route path="/admin/upload" element={<UploadPage />} />
            <Route path="/admin/edit/:id" element={<EditPage />} />
            <Route path="/admin/versions/:id" element={<VersionPage />} />
            <Route path="/admin/users" element={<UserPage />} />
            <Route path="/admin/settings" element={<SettingsPage />} />
          </Route>

          {/* Fallback */}
          <Route path="*" element={<NotFoundPage />} />
        </Routes>
      </Suspense>

      {/* 全局移动端侧栏：需要路由上下文（内含 Link），因此挂在 BrowserRouter 内 */}
      <MobileSidebar />
    </BrowserRouter>
  )
}
