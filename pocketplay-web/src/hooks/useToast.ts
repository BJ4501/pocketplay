import { useCallback } from 'react'
import { useSetAtom } from 'jotai'
import { toastsAtom, type ToastType } from '@/atoms/feedback'

const AUTO_DISMISS_MS = 4000

let nextId = 1

/**
 * useToast 返回一个展示轻提示的函数，替代浏览器原生 alert()。
 * 提示会自动消失，也可以在 <Toaster> 里手动关闭。
 */
export function useToast() {
  const setToasts = useSetAtom(toastsAtom)

  return useCallback(
    (message: string, type: ToastType = 'info') => {
      if (!message) return
      const id = nextId++
      setToasts((prev) => [...prev, { id, type, message }])
      setTimeout(() => {
        setToasts((prev) => prev.filter((t) => t.id !== id))
      }, AUTO_DISMISS_MS)
    },
    [setToasts]
  )
}
