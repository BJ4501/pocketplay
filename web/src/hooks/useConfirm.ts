import { useCallback } from 'react'
import { useSetAtom } from 'jotai'
import { confirmRequestAtom, type ConfirmOptions } from '@/atoms/feedback'

/**
 * useConfirm 返回一个 Promise 版的确认函数，替代浏览器原生 confirm()。
 *
 *   if (!(await confirm({ title: '确定删除？' }))) return
 */
export function useConfirm() {
  const setRequest = useSetAtom(confirmRequestAtom)

  return useCallback(
    (options: ConfirmOptions) =>
      new Promise<boolean>((resolve) => {
        // 同一时刻只展示一个对话框：新请求到来时把尚未答复的旧请求按"取消"处理，
        // 否则旧 Promise 永远不会 resolve，等待它的调用方会一直挂起（如双击删除按钮）
        setRequest((previous) => {
          previous?.resolve(false)
          return { ...options, resolve }
        })
      }),
    [setRequest]
  )
}
