import { useState, useEffect } from 'react'
import { debounce } from '@/utils/helpers'

interface ResponsiveState {
  width: number
  isMobile: boolean
  isTablet: boolean
  isDesktop: boolean
  gridColumns: number
}

// 根据宽度同步计算响应式状态
function computeState(width: number): ResponsiveState {
  return {
    width,
    isMobile: width < 768,
    isTablet: width >= 768 && width < 1024,
    isDesktop: width >= 1024,
    gridColumns: width >= 1280 ? 4 : width >= 1024 ? 3 : width >= 768 ? 2 : 1,
  }
}

// 默认宽度：无 window 时（理论上不会发生，这里是 SPA）退回桌面宽度
const DEFAULT_WIDTH = 1024

export function useResponsive(): ResponsiveState {
  // 关键：首帧就用真实窗口宽度初始化，避免先渲染 PC 布局再跳到移动端造成的闪烁
  const [state, setState] = useState<ResponsiveState>(() =>
    computeState(typeof window !== 'undefined' ? window.innerWidth : DEFAULT_WIDTH)
  )

  useEffect(() => {
    // 挂载后立即同步一次（非防抖），确保与当前窗口一致
    const measure = () => setState(computeState(window.innerWidth))
    measure()

    // resize 事件才使用防抖，避免高频触发
    const handleResize = debounce(measure, 150)
    window.addEventListener('resize', handleResize)
    return () => window.removeEventListener('resize', handleResize)
  }, [])

  return state
}
