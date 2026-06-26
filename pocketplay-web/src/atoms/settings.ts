import { atom } from 'jotai'

export type AccessMode = 'public' | 'login_required'

const STORAGE_KEY = 'pp-access-mode'

function getInitial(): AccessMode | null {
  if (typeof window === 'undefined') return null
  const v = localStorage.getItem(STORAGE_KEY)
  return v === 'public' || v === 'login_required' ? v : null
}

const baseAccessModeAtom = atom<AccessMode | null>(getInitial())

// 读取/写入访问模式：写入时缓存到 localStorage，避免下次加载时顶栏闪烁
export const accessModeAtom = atom(
  (get) => get(baseAccessModeAtom),
  (_get, set, value: AccessMode) => {
    set(baseAccessModeAtom, value)
    if (typeof window !== 'undefined') {
      localStorage.setItem(STORAGE_KEY, value)
    }
  }
)
