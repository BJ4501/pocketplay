import { AuthProvider } from '@/contexts/AuthContext'
import { Provider as JotaiProvider } from 'jotai'
import AppRoutes from '@/routes'

export default function App() {
  return (
    <JotaiProvider>
      <AuthProvider>
        <AppRoutes />
      </AuthProvider>
    </JotaiProvider>
  )
}
