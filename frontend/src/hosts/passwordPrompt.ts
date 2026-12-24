const storageKey = 'dismissedPasswordPrompts'

function readIds(storage: Pick<Storage, 'getItem'> = localStorage): string[] {
  try {
    const raw: unknown = JSON.parse(storage.getItem(storageKey) ?? '[]')
    if (!Array.isArray(raw)) return []
    const seen = new Set<string>()
    const result: string[] = []
    for (const item of raw) {
      if (typeof item !== 'string') continue
      const id = item.trim()
      if (!id || seen.has(id)) continue
      seen.add(id)
      result.push(id)
    }
    return result
  } catch {
    return []
  }
}

export function isPasswordPromptDismissed(hostId: string, storage: Pick<Storage, 'getItem'> = localStorage): boolean {
  const id = hostId.trim()
  if (!id) return false
  return readIds(storage).includes(id)
}

export function dismissPasswordPrompt(
  hostId: string,
  storage: Pick<Storage, 'getItem' | 'setItem'> = localStorage,
): boolean {
  const id = hostId.trim()
  if (!id) return false
  const ids = readIds(storage)
  if (ids.includes(id)) return true
  try {
    storage.setItem(storageKey, JSON.stringify([...ids, id]))
    return true
  } catch {
    return false
  }
}

export function clearPasswordPromptDismissal(
  hostId: string,
  storage: Pick<Storage, 'getItem' | 'setItem' | 'removeItem'> = localStorage,
): void {
  const id = hostId.trim()
  if (!id) return
  const ids = readIds(storage)
  if (!ids.includes(id)) return
  const next = ids.filter((item) => item !== id)
  try {
    if (next.length) storage.setItem(storageKey, JSON.stringify(next))
    else storage.removeItem(storageKey)
  } catch {
    // Best-effort cleanup only.
  }
}
