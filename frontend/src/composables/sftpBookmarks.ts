import { shallowRef } from 'vue'
import type { Host } from '../desktop'

export type DirectoryBookmark = {
  path: string
  createdAt: number
}

type BookmarkStore = Record<string, DirectoryBookmark[]>

const storageKey = 'sftpDirectoryBookmarks'
const maxPerScope = 30
const maxScopes = 120

export function bookmarkScopeKey(host?: Pick<Host, 'id' | 'user' | 'address' | 'port'> | null, wslDistro?: string): string {
  if (host) {
    return host.id ? `host:${host.id}` : `remote:${host.user}@${host.address}:${host.port}`
  }
  return wslDistro ? `wsl:${wslDistro}` : 'local'
}

export function normalizeBookmarkPath(raw: string): string {
  const trimmed = raw.trim()
  if (!trimmed || trimmed === '此电脑') return ''
  if (trimmed === '/' || /^[a-zA-Z]:\\$/.test(trimmed)) return trimmed
  return trimmed.replace(/[\\/]+$/, '') || trimmed
}

export function shortBookmarkName(fullPath: string): string {
  if (fullPath === '/' || /^[a-zA-Z]:\\?$/.test(fullPath)) return fullPath
  const parts = fullPath.split(/[\\/]/).filter(Boolean)
  return parts[parts.length - 1] ?? fullPath
}

export function parseBookmarks(raw: string | null): BookmarkStore {
  if (!raw) return {}
  try {
    const parsed = JSON.parse(raw)
    if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) return {}
    const out: BookmarkStore = {}
    let scopes = 0
    for (const [scope, list] of Object.entries(parsed as Record<string, unknown>)) {
      if (scopes >= maxScopes || !scope || !Array.isArray(list)) continue
      const seen = new Set<string>()
      const items: DirectoryBookmark[] = []
      for (const entry of list) {
        if (items.length >= maxPerScope || !entry || typeof entry !== 'object') continue
        const p = normalizeBookmarkPath(String((entry as Record<string, unknown>).path ?? ''))
        if (!p || p.length > 1024 || seen.has(p)) continue
        seen.add(p)
        const ts = Number((entry as Record<string, unknown>).createdAt)
        items.push({ path: p, createdAt: Number.isFinite(ts) ? ts : 0 })
      }
      if (items.length) {
        out[scope] = items
        scopes++
      }
    }
    return out
  } catch {
    return {}
  }
}

function loadStore(): BookmarkStore {
  try {
    return typeof localStorage !== 'undefined' ? parseBookmarks(localStorage.getItem(storageKey)) : {}
  } catch {
    return {}
  }
}

function persistStore(next: BookmarkStore) {
  bookmarksStore.value = next
  try {
    if (typeof localStorage !== 'undefined') {
      localStorage.setItem(storageKey, JSON.stringify(next))
    }
  } catch {
    // Keep in-memory state when localStorage is unavailable.
  }
}

export const bookmarksStore = shallowRef<BookmarkStore>(loadStore())

export function refreshSftpBookmarks() {
  bookmarksStore.value = loadStore()
}

export function startSftpBookmarksSync() {
  if (typeof window === 'undefined') return () => {}
  const onStorage = (event: StorageEvent) => {
    if (event.key === null || event.key === storageKey) refreshSftpBookmarks()
  }
  window.addEventListener('storage', onStorage)
  return () => window.removeEventListener('storage', onStorage)
}

export function listBookmarks(scope: string): DirectoryBookmark[] {
  return bookmarksStore.value[scope] ?? []
}

export function isBookmarked(scope: string, rawPath: string): boolean {
  const path = normalizeBookmarkPath(rawPath)
  if (!path) return false
  return listBookmarks(scope).some((item) => item.path === path)
}

export function toggleBookmark(scope: string, rawPath: string): boolean {
  const path = normalizeBookmarkPath(rawPath)
  if (!path) return false
  const current = listBookmarks(scope)
  const exists = current.some((item) => item.path === path)
  const nextList = exists
    ? current.filter((item) => item.path !== path)
    : [{ path, createdAt: Date.now() }, ...current].slice(0, maxPerScope)
  const nextStore = { ...bookmarksStore.value }
  if (nextList.length) nextStore[scope] = nextList
  else delete nextStore[scope]
  persistStore(nextStore)
  return !exists
}

export function removeBookmark(scope: string, rawPath: string) {
  const path = normalizeBookmarkPath(rawPath)
  const current = listBookmarks(scope)
  const nextList = current.filter((item) => item.path !== path)
  if (nextList.length === current.length) return
  const nextStore = { ...bookmarksStore.value }
  if (nextList.length) nextStore[scope] = nextList
  else delete nextStore[scope]
  persistStore(nextStore)
}
