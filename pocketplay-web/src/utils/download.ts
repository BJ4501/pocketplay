// triggerDownload 通过隐藏的 <a download> 触发下载。
// 相比 window.open('_blank')：在 PWA standalone 下不会跳出系统浏览器，
// 也不会被 iOS Safari 的弹窗拦截静默失败。
export function triggerDownload(url: string) {
  const a = document.createElement('a')
  a.href = url
  a.rel = 'noopener'
  a.download = ''
  document.body.appendChild(a)
  a.click()
  a.remove()
}
