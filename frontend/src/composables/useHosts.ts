import { language } from '../i18n.ts'
import { computed, shallowRef } from 'vue'
import type { Hosts, Host, HostOrder, CredentialEdit } from '../desktop'
import { fail, useErrorMessage } from '../errors.ts'
import { parseGroupOrder, sortGroups, validGroupName } from '../hosts/order.ts'
import { orderHostsForDeletion } from '../hosts/multiSelect.ts'
import { clearPasswordPromptDismissal } from '../hosts/passwordPrompt.ts'

type HostAPI = Pick<typeof Hosts, 'List' | 'Save' | 'SaveCredential' | 'Delete' | 'Reorder'>

// hosts.json owns group membership. Only empty folders and custom group order need separate storage.
const folderKey = 'hostFolders'
const groupOrderKey = 'hostGroupOrder'
function readEmptyFolders(): string[] {
  try {
    const names: unknown = JSON.parse(localStorage.getItem(folderKey) ?? '[]')
    if (Array.isArray(names)) return names.filter((name) => typeof name === 'string' && name.trim())
  } catch {
    // An unavailable WebView preference must not prevent loading the host file.
  }
  return []
}
function readGroupOrder(): string[] {
  try {
    return parseGroupOrder(localStorage.getItem(groupOrderKey))
  } catch {
    return []
  }
}

export function useHosts(api: HostAPI) {
  // Undefined until the first successful response. Wails can return null for an empty library.
  const hosts = shallowRef<Host[]>()
  const error = useErrorMessage()
  const loadError = useErrorMessage()
  const busy = shallowRef(false)
  const emptyFolders = shallowRef(readEmptyFolders())
  const groupOrder = shallowRef(readGroupOrder())
  const groups = computed(() => {
    const names = new Set(emptyFolders.value)
    for (const host of hosts.value ?? []) if (host.group) names.add(host.group)
    return sortGroups(names, groupOrder.value, language.value)
  })

  function setEmptyFolders(names: string[], failure = error) {
    try {
      localStorage.setItem(folderKey, JSON.stringify(names))
      emptyFolders.value = names
      failure.value = ''
      return true
    } catch {
      failure.value = '无法保存空分组，请检查本地存储空间'
      return false
    }
  }

  function setGroupOrder(names: string[], failure = loadError) {
    try {
      if (names.length) localStorage.setItem(groupOrderKey, JSON.stringify(names))
      else localStorage.removeItem(groupOrderKey)
      groupOrder.value = names
      return true
    } catch {
      failure.value = '无法保存分组顺序，请检查本地存储空间'
      return false
    }
  }

  function createGroup(name: string) {
    const trimmed = name.trim()
    if (!validGroupName(trimmed) || groups.value.includes(trimmed)) return false
    if (!setEmptyFolders([...emptyFolders.value, trimmed])) return false
    if (groupOrder.value.length) setGroupOrder([...groups.value])
    return true
  }

  function removeEmptyGroup(name: string) {
    if (busy.value || !hosts.value || hosts.value.some((h) => h.group === name)) return false
    if (!setEmptyFolders(emptyFolders.value.filter((group) => group !== name))) return false
    if (groupOrder.value.includes(name)) {
      setGroupOrder(groupOrder.value.filter((group) => group !== name))
    }
    return true
  }

  async function renameGroup(from: string, to: string) {
    const oldName = from.trim()
    const nextName = to.trim()
    if (busy.value || !hosts.value || !oldName || !validGroupName(nextName) || oldName === nextName) return false
    if (groups.value.includes(nextName)) return false
    const hasHosts = hosts.value.some((host) => host.group === oldName)
    if (!hasHosts) {
      if (!emptyFolders.value.includes(oldName)) return false
      const nextEmpty = emptyFolders.value.map((group) => (group === oldName ? nextName : group))
      if (!setEmptyFolders(nextEmpty)) return false
      if (groupOrder.value.includes(oldName)) {
        setGroupOrder(groupOrder.value.map((group) => (group === oldName ? nextName : group)))
      }
      return true
    }
    const order: HostOrder[] = hosts.value.map((host) => ({
      id: host.id,
      group: host.group === oldName ? nextName : host.group,
    }))
    const ok = await change(() => api.Reorder(order), error, oldName)
    if (ok && groupOrder.value.includes(oldName)) {
      setGroupOrder(groupOrder.value.map((group) => (group === oldName ? nextName : group)))
    }
    return ok
  }

  async function deleteGroup(name: string) {
    const target = name.trim()
    if (busy.value || !hosts.value || !target) return false
    const hasHosts = hosts.value.some((host) => host.group === target)
    if (!hasHosts) return removeEmptyGroup(target)
    const order: HostOrder[] = hosts.value.map((host) => ({
      id: host.id,
      group: host.group === target ? '' : host.group,
    }))
    const ok = await change(() => api.Reorder(order), error, target)
    if (ok && groupOrder.value.includes(target)) {
      setGroupOrder(groupOrder.value.filter((group) => group !== target))
    }
    return ok
  }

  function reorderGroups(ordered: string[]) {
    if (!ordered.length) return false
    const next = sortGroups(groups.value, ordered, language.value)
    return setGroupOrder(next, loadError)
  }

  async function change(
    request: () => Promise<Host[] | null>,
    failure = error,
    dropGroup?: string,
    knownGroups?: string[],
  ) {
    if (busy.value) return false
    busy.value = true
    error.value = ''
    if (failure === loadError) loadError.value = ''
    const currentGroups = knownGroups ?? groups.value
    try {
      const next = (await request()) ?? []
      // Moving or deleting the last host leaves an empty group the user can reuse.
      const occupied = new Set(next.map((host) => host.group))
      const empty = currentGroups.filter((group) => group !== dropGroup && !occupied.has(group))
      hosts.value = next
      loadError.value = ''
      if (
        empty.length !== emptyFolders.value.length ||
        empty.some((name, i) => name !== emptyFolders.value[i])
      ) {
        setEmptyFolders(empty, loadError)
      }
      return true
    } catch (e) {
      failure.value = e
      return false
    } finally {
      busy.value = false
    }
  }

  async function reorderHosts(order: HostOrder[]) {
    if (busy.value || !hosts.value || !order.length) return false
    const previous = hosts.value
    const previousGroups = groups.value
    const previousEmpty = emptyFolders.value
    const byId = new Map(previous.map((item) => [item.id, item]))
    const optimistic: Host[] = []
    const seen = new Set<string>()
    for (const entry of order) {
      const existing = byId.get(entry.id)
      if (!existing || seen.has(entry.id)) continue
      seen.add(entry.id)
      optimistic.push(existing.group === entry.group ? existing : { ...existing, group: entry.group })
    }
    for (const existing of previous) {
      if (!seen.has(existing.id)) optimistic.push(existing)
    }
    const occupied = new Set(optimistic.map((host) => host.group))
    const optimisticEmpty = previousGroups.filter((group) => !occupied.has(group))
    emptyFolders.value = optimisticEmpty
    hosts.value = optimistic
    const ok = await change(() => api.Reorder(order), loadError, undefined, previousGroups)
    if (!ok) {
      emptyFolders.value = previousEmpty
      hosts.value = previous
    }
    return ok
  }

  async function moveHosts(ids: readonly string[], targetGroup: string) {
    if (busy.value || !hosts.value || !ids.length) return false
    const group = targetGroup.trim()
    if (group && !validGroupName(group)) return false
    const idSet = new Set(ids)
    const order: HostOrder[] = hosts.value.map((host) => ({
      id: host.id,
      group: idSet.has(host.id) ? group : host.group,
    }))
    return change(() => api.Reorder(order), error)
  }

  async function setFavorites(ids: readonly string[], favorite: boolean) {
    if (busy.value || !hosts.value || !ids.length) return false
    const idSet = new Set(ids)
    const targets = hosts.value.filter((h) => idSet.has(h.id) && h.favorite !== favorite)
    if (!targets.length) return true
    busy.value = true
    error.value = ''
    try {
      let latest = hosts.value
      for (const item of targets) {
        latest = (await api.Save({ ...item, favorite })) ?? []
      }
      hosts.value = latest
      loadError.value = ''
      return true
    } catch (e) {
      error.value = e
      return false
    } finally {
      busy.value = false
    }
  }

  async function removeHosts(ids: readonly string[]) {
    if (busy.value || !hosts.value || !ids.length) return false
    const idSet = new Set(ids)
    const ordered = orderHostsForDeletion(hosts.value.filter((h) => idSet.has(h.id)))
    if (!ordered.length) return true
    busy.value = true
    error.value = ''
    const currentGroups = groups.value
    try {
      let latest = hosts.value
      for (const item of ordered) {
        latest = (await api.Delete(item.id)) ?? []
        clearPasswordPromptDismissal(item.id)
      }
      const occupied = new Set(latest.map((host) => host.group))
      const empty = currentGroups.filter((group) => !occupied.has(group))
      hosts.value = latest
      loadError.value = ''
      if (
        empty.length !== emptyFolders.value.length ||
        empty.some((name, i) => name !== emptyFolders.value[i])
      ) {
        setEmptyFolders(empty, loadError)
      }
      return true
    } catch (e) {
      error.value = e
      return false
    } finally {
      busy.value = false
    }
  }

  return {
    hosts,
    busy,
    error,
    loadError,
    groups,
    createGroup,
    renameGroup,
    deleteGroup,
    removeEmptyGroup,
    reorderGroups,
    reorderHosts,
    moveHosts,
    setFavorites,
    removeHosts,
    restore(items: Host[]) {
      hosts.value = items
      emptyFolders.value = readEmptyFolders()
      groupOrder.value = readGroupOrder()
      loadError.value = ''
    },
    load: () => change(api.List, loadError),
    save: (host: Host, edit?: CredentialEdit) =>
      change(() => (edit?.action ? api.SaveCredential(host, edit) : api.Save(host))),
    remove: async (id: string) => {
      const ok = await change(() => api.Delete(id))
      if (ok) clearPasswordPromptDismissal(id)
      return ok
    },
  }
}

export function emptyHost(): Host {
  return {
    id: '',
    address: '',
    port: 22,
    user: '',
    group: '',
    name: '',
    favorite: false,
    auth: '',
    identityFile: '',
  }
}

export function formatTarget(host: { address: string; port: number; user?: string }, showDefaultPort = true) {
  const address = host.address.includes(':') ? `[${host.address}]` : host.address
  const port = showDefaultPort || host.port !== 22 ? `:${host.port}` : ''
  return `${host.user}@${address}${port}`
}

// Match the host labels accepted by host.Normalize before opening a session tab.
const hostLabel = /^[a-zA-Z0-9_](?:[a-zA-Z0-9_-]{0,61}[a-zA-Z0-9_])?$/

export function validHostAddress(value: string) {
  const address = value.replace(/^\[(.+)\]$/, '$1')
  if (!address || address.length > 253) return false
  if (address.includes(':')) {
    return /^[a-fA-F0-9:.]+$/.test(address) && URL.canParse(`http://[${address}]/`)
  }
  return address
    .replace(/\.$/, '')
    .split('.')
    .every((label) => hostLabel.test(label))
}

export function parseTarget(value: string): Host {
  const match = /^([a-zA-Z0-9_][\w.-]{0,63})@(\[[a-fA-F0-9:.]+\]|[a-zA-Z0-9_][\w.-]*)(?::(\d{1,5}))?$/.exec(
    value.trim(),
  )
  if (!match) fail('请使用 用户名@主机地址 或 用户名@主机地址:端口')
  const port = Number(match[3] ?? '22')
  if (port < 1 || port > 65535) fail('端口须在 1 到 65535 之间')
  const address = match[2]!.replace(/^\[|\]$/g, '')
  if (!validHostAddress(address)) fail('请输入有效的 IP 地址或主机名')
  return { ...emptyHost(), address, user: match[1]!, port, name: address }
}
