import { useState } from 'react'

interface AppIconProps {
  // 图标 URL；为空时回退到应用名首字母
  src?: string
  name: string
  // 首字母兜底的样式（尺寸/字号随使用场景不同）
  letterClassName?: string
}

// AppIcon 统一"有图标显示图片、无图标或加载失败显示首字母"的兜底逻辑，
// 图片始终 w-full h-full object-contain 填充外层容器（容器样式由调用方决定）。
export function AppIcon({ src, name, letterClassName = 'text-base font-bold text-primary' }: AppIconProps) {
  // 记录加载失败的 URL 而不是布尔值：src 变化后自动重新尝试，无需额外 effect 重置
  const [failedSrc, setFailedSrc] = useState<string | null>(null)

  if (src && src !== failedSrc) {
    return (
      <img
        src={src}
        alt={name}
        className="w-full h-full object-contain"
        onError={() => setFailedSrc(src)}
      />
    )
  }
  return <span className={letterClassName}>{name.charAt(0)}</span>
}
