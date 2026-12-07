import { useEffect, useState } from 'react'

// useDebounce 返回在 value 停止变化 delay 毫秒后才更新的防抖值。
// 用于搜索框等高频输入，避免每次按键都触发请求。
export function useDebounce<T>(value: T, delay = 300): T {
  const [debounced, setDebounced] = useState(value)

  useEffect(() => {
    const timer = setTimeout(() => setDebounced(value), delay)
    return () => clearTimeout(timer)
  }, [value, delay])

  return debounced
}
