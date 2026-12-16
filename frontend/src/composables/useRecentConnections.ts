import { t } from '../i18n.ts'
import { computed, shallowRef, watch, type Ref } from 'vue'
import type { Host } from '../desktop'
import { formatTarget, parseTarget } from './useHosts'
import { useLocalList } from './useLocalList'

type Recent = { at: number } & ({ id: string } | { target: string })
const enabledKey = 'rememberConnections'
const limit = 20

function valid(entry: Recent) {
  if (!Number.isSafeInteger(entry?.at) || entry.at < 0 || !Number.isFinite(new Date(entry.at).getTime()))
    return false
  if (Object.keys(entry).length !== 2) return false
  if ('id' in entry) return typeof entry.id === 'string' && !!entry.id
  // Reuse quick-connect validation before any stored string can be reopened.
  return typeof entry.target === 'string' && formatTarget(parseTarget(entry.target)) === entry.target
}
function key(entry: Recent) {
  return 'id' in entry ? 'host:' + entry.id : 'quick:' + entry.target
}

export function useRecentConnections(hosts: Readonly<Ref<Host[] | undefined>>) {
  const { entries, error, load, save } = useLocalList('recentConnections', '最近连接', valid)
  const enabled = shallowRef(false)
  let loaded = load()
  try {
    enabled.value = localStorage.getItem(enabledKey) !== 'false'
  } catch {
    error.value = t('无法读取记录偏好，已暂停记录')
  }

  function setEnabled(value: boolean) {
    try {
      localStorage.setItem(enabledKey, String(value))
      enabled.value = value
      if (loaded) error.value = ''
    } catch {
      error.value = t('无法保存记录偏好，请检查本地存储空间')
    }
  }

  function record(host: Host) {
    if (!enabled.value || !loaded) return
    // Never serialize a Host. Saved entries resolve their current configuration by ID.
    if (host.id && hosts.value && !hosts.value.some((item) => item.id === host.id)) return
    const at = Date.now()
    const latest = host.id ? { id: host.id, at } : { target: formatTarget(host), at }
    save([latest, ...entries.value.filter((entry) => key(entry) !== key(latest))].slice(0, limit))
  }

  watch(hosts, (current) => {
    if (!current || !loaded) return
    const ids = new Set(current.map((host) => host.id))
    const kept = entries.value.filter((entry) => !('id' in entry) || ids.has(entry.id))
    if (kept.length !== entries.value.length) save(kept)
  })

  const rows = computed(() =>
    entries.value.map((entry) => ({
      key: key(entry),
      at: entry.at,
      host: 'id' in entry ? hosts.value?.find((item) => item.id === entry.id) : parseTarget(entry.target),
    })),
  )

  function remove(id: string) {
    return save(entries.value.filter((entry) => key(entry) !== id))
  }
  function clear() {
    if (save([])) loaded = true
  }
  return { rows, error, enabled, setEnabled, record, remove, clear }
}
