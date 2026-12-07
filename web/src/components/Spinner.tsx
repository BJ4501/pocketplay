// Spinner 统一的加载指示器，替换各处重复的 border+animate-spin 标记。
// 通过 className 控制尺寸，默认 w-8 h-8。
export function Spinner({ className = 'w-8 h-8' }: { className?: string }) {
  return (
    <div
      className={`${className} border-2 border-primary border-t-transparent rounded-full animate-spin`}
    />
  )
}
