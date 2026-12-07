import { useState } from 'react'
import { useAtomValue } from 'jotai'
import { useInstallPwa } from '@/hooks/useInstallPwa'
import { Download, X } from 'lucide-react'
import { siteNameAtom } from '@/atoms/settings'

export function InstallPrompt() {
  const { isInstallable, install } = useInstallPwa()
  const SITE_NAME = useAtomValue(siteNameAtom)
  const [dismissed, setDismissed] = useState(false)

  if (!isInstallable || dismissed) return null

  return (
    <div className="fixed bottom-4 left-4 right-4 md:left-auto md:right-4 md:w-80 bg-card border border-border rounded-xl shadow-lg p-4 z-40 animate-slide-up">
      <div className="flex items-start gap-3">
        <div className="w-10 h-10 rounded-xl bg-primary flex items-center justify-center shrink-0">
          <Download size={20} className="text-white" />
        </div>
        <div className="flex-1 min-w-0">
          <h4 className="text-sm font-semibold">安装 {SITE_NAME}</h4>
          <p className="text-xs text-text-secondary mt-0.5">
            添加到主屏幕，像原生应用一样使用
          </p>
          <button
            onClick={install}
            className="mt-2 px-4 py-1.5 bg-primary text-white text-xs font-medium rounded-lg hover:bg-primary-dark transition-colors"
          >
            立即安装
          </button>
        </div>
        <button
          onClick={() => setDismissed(true)}
          className="shrink-0 w-6 h-6 flex items-center justify-center text-text-secondary hover:text-text-primary"
        >
          <X size={16} />
        </button>
      </div>
    </div>
  )
}
