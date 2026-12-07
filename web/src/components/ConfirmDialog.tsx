import { useCallback, useEffect, useRef } from 'react'
import { useAtom } from 'jotai'
import { confirmRequestAtom } from '@/atoms/feedback'

/** ConfirmDialog 渲染全局确认弹窗，在 App 根部挂载一次即可；由 useConfirm() 触发 */
export function ConfirmDialog() {
  const [request, setRequest] = useAtom(confirmRequestAtom)
  const confirmButtonRef = useRef<HTMLButtonElement>(null)

  const close = useCallback(
    (confirmed: boolean) => {
      request?.resolve(confirmed)
      setRequest(null)
    },
    [request, setRequest]
  )

  // 打开时聚焦确认按钮，并支持 Esc 取消
  useEffect(() => {
    if (!request) return
    confirmButtonRef.current?.focus()
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') close(false)
    }
    document.addEventListener('keydown', onKeyDown)
    // 弹窗打开时锁定背景滚动
    const previousOverflow = document.body.style.overflow
    document.body.style.overflow = 'hidden'
    return () => {
      document.removeEventListener('keydown', onKeyDown)
      document.body.style.overflow = previousOverflow
    }
  }, [request, close])

  if (!request) return null

  const {
    title,
    description,
    confirmText = '确定',
    cancelText = '取消',
    danger = false,
  } = request

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center p-4 bg-black/40"
      onClick={() => close(false)}
    >
      <div
        role="dialog"
        aria-modal="true"
        aria-label={title}
        className="w-full max-w-sm bg-card border border-border rounded-2xl shadow-xl p-5 animate-slide-up"
        onClick={(e) => e.stopPropagation()}
      >
        <h3 className="text-base font-bold text-text-primary">{title}</h3>
        {description && (
          <p className="mt-2 text-sm text-text-secondary break-words">{description}</p>
        )}
        <div className="mt-5 flex gap-2 justify-end">
          <button
            onClick={() => close(false)}
            className="px-4 h-10 text-sm border border-border rounded-lg hover:bg-surface transition-colors"
          >
            {cancelText}
          </button>
          <button
            ref={confirmButtonRef}
            onClick={() => close(true)}
            className={`px-4 h-10 text-sm font-medium text-white rounded-lg transition-colors ${
              danger ? 'bg-danger hover:opacity-90' : 'bg-primary hover:bg-primary-dark'
            }`}
          >
            {confirmText}
          </button>
        </div>
      </div>
    </div>
  )
}
