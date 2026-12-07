import { atom } from 'jotai'
import { SITE_NAME as DEFAULT_SITE_NAME } from '@/utils/constants'

export type AccessMode = 'public' | 'login_required'

const STORAGE_KEY = 'pp-access-mode'
const SITE_NAME_STORAGE_KEY = 'pp-site-name'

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

function getInitialSiteName(): string {
  if (typeof window === 'undefined') return DEFAULT_SITE_NAME
  return localStorage.getItem(SITE_NAME_STORAGE_KEY) || DEFAULT_SITE_NAME
}

const baseSiteNameAtom = atom<string>(getInitialSiteName())

// 站点名称：由 /settings/public 加载后写入并缓存到 localStorage，
// 加载前用常量占位，避免各处硬编码 "PocketPlay"。
export const siteNameAtom = atom(
  (get) => get(baseSiteNameAtom),
  (_get, set, value: string) => {
    const name = value || DEFAULT_SITE_NAME
    set(baseSiteNameAtom, name)
    if (typeof window !== 'undefined') {
      localStorage.setItem(SITE_NAME_STORAGE_KEY, name)
      document.title = name
    }
  }
)
