import { shallowRef } from 'vue'

// Like empty host folders, these lists follow the current WebView profile.
export function useLocalList<T>(key: string, label: string, valid: (item: T) => boolean) {
  const entries = shallowRef<T[]>([])
  const error = shallowRef('')

  function load() {
    try {
      const saved = JSON.parse(localStorage.getItem(key) ?? '[]')
      if (!Array.isArray(saved) || !saved.every(valid)) throw new Error()
      entries.value = saved
      error.value = ''
      return true
    } catch {
      entries.value = []
      error.value = `无法读取${label}，请检查本地数据`
      return false
    }
  }

  function save(next: T[]) {
    try {
      if (next.length) localStorage.setItem(key, JSON.stringify(next))
      else localStorage.removeItem(key)
      entries.value = next
      error.value = ''
      return true
    } catch {
      error.value = `无法保存${label}，请检查本地存储空间`
      return false
    }
  }

  return { entries, error, load, save }
}
