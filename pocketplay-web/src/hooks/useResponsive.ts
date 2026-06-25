import { useState, useEffect } from 'react'
import { debounce } from '@/utils/helpers'

interface ResponsiveState {
  width: number
  isMobile: boolean
  isTablet: boolean
  isDesktop: boolean
  gridColumns: number
}

export function useResponsive(): ResponsiveState {
  const [state, setState] = useState<ResponsiveState>({
    width: typeof window !== 'undefined' ? window.innerWidth : 1024,
    isMobile: false,
    isTablet: false,
    isDesktop: true,
    gridColumns: 3,
  })

  useEffect(() => {
    const handleResize = debounce(() => {
      const w = window.innerWidth
      setState({
        width: w,
        isMobile: w < 768,
        isTablet: w >= 768 && w < 1024,
        isDesktop: w >= 1024,
        gridColumns: w >= 1280 ? 4 : w >= 1024 ? 3 : w >= 768 ? 2 : 1,
      })
    }, 150)

    handleResize()
    window.addEventListener('resize', handleResize)
    return () => window.removeEventListener('resize', handleResize)
  }, [])

  return state
}
