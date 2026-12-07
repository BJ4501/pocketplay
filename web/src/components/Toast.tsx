import { useAtom } from 'jotai'
import { toastsAtom, type ToastType } from '@/atoms/feedback'
import { CheckCircle, AlertCircle, Info, X } from 'lucide-react'

const styles: Record<ToastType, { icon: typeof Info; className: string }> = {
  success: { icon: CheckCircle, className: 'text-success' },
  error: { icon: AlertCircle, className: 'text-danger' },
  info: { icon: Info, className: 'text-primary' },
}

/** Toaster 渲染全局提示队列，在 App 根部挂载一次即可；提示由 useToast() 触发 */
export function Toaster() {
  const [toasts, setToasts] = useAtom(toastsAtom)

  if (toasts.length === 0) return null

  return (
    <div
      className="fixed z-50 left-1/2 -translate-x-1/2 bottom-6 md:bottom-auto md:top-6 flex flex-col gap-2 w-[min(92vw,26rem)]"
      role="status"
      aria-live="polite"
    >
      {toasts.map((toast) => {
        const { icon: Icon, className } = styles[toast.type]
        return (
          <div
            key={toast.id}
            className="flex items-start gap-2.5 bg-card border border-border rounded-xl shadow-lg px-3.5 py-3 animate-slide-up"
          >
            <Icon size={18} className={`${className} shrink-0 mt-0.5`} />
            <p className="flex-1 text-sm text-text-primary break-words">{toast.message}</p>
            <button
              onClick={() => setToasts((prev) => prev.filter((t) => t.id !== toast.id))}
              className="p-1 -m-1 text-text-muted hover:text-text-primary transition-colors"
              aria-label="关闭提示"
            >
              <X size={16} />
            </button>
          </div>
        )
      })}
    </div>
  )
}
