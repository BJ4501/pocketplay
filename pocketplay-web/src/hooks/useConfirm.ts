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
        setRequest({ ...options, resolve })
      }),
    [setRequest]
  )
}
