import { atom } from 'jotai'

export type ToastType = 'success' | 'error' | 'info'

export interface ToastItem {
  id: number
  type: ToastType
  message: string
}

/** 当前展示中的 Toast 队列 */
export const toastsAtom = atom<ToastItem[]>([])

export interface ConfirmOptions {
  title: string
  description?: string
  confirmText?: string
  cancelText?: string
  danger?: boolean
}

/** 待确认的对话框请求；resolve 在用户点击确认/取消后调用 */
export interface ConfirmRequest extends ConfirmOptions {
  resolve: (confirmed: boolean) => void
}

export const confirmRequestAtom = atom<ConfirmRequest | null>(null)
