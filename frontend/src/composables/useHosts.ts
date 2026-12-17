import { language, t, type Message } from '../i18n.ts'
import { computed, shallowRef } from 'vue'
import type { Hosts, Host, CredentialEdit } from '../desktop'
import { message } from '../errors.ts'

type HostAPI = Pick<typeof Hosts, 'List' | 'Save' | 'SaveCredential' | 'Delete'>

// hosts.json owns group membership. Only empty folders need separate storage.
const folderKey = 'hostFolders'
function readEmptyFolders(): string[] {
  try {
    const names: unknown = JSON.parse(localStorage.getItem(folderKey) ?? '[]')
    if (Array.isArray(names)) return names.filter((name) => typeof name === 'string' && name.trim())
  } catch {
    // An unavailable WebView preference must not prevent loading the host file.
  }
  return []
}

export function useHosts(api: HostAPI) {
  // Undefined until the first successful response. Wails can return null for an empty library.
  const hosts = shallowRef<Host[]>()
  const error = shallowRef('')
  const loadError = shallowRef('')
  const busy = shallowRef(false)
  const emptyFolders = shallowRef(readEmptyFolders())
  const groups = computed(() => {
    const names = new Set(emptyFolders.value)
    for (const host of hosts.value ?? []) if (host.group) names.add(host.group)
    return [...names].sort((a, b) => a.localeCompare(b, language.value, { numeric: true }))
  })

  function setEmptyFolders(names: string[], failure = error) {
    try {
      localStorage.setItem(folderKey, JSON.stringify(names))
      emptyFolders.value = names
      failure.value = ''
      return true
    } catch {
      failure.value = t('无法保存空分组，请检查本地存储空间')
      return false
    }
  }

  function createGroup(name: string) {
    if (!name || groups.value.includes(name)) return false
    return setEmptyFolders([...emptyFolders.value, name])
  }

  function removeEmptyGroup(name: string) {
    if (busy.value || !hosts.value || hosts.value.some((h) => h.group === name)) return false
    return setEmptyFolders(emptyFolders.value.filter((group) => group !== name))
  }

  async function change(request: () => Promise<Host[] | null>, failure = error) {
    if (busy.value) return false
    busy.value = true
    error.value = ''
    if (failure === loadError) loadError.value = ''
    try {
      const next = (await request()) ?? []
      // Moving or deleting the last host leaves an empty group the user can reuse.
      const occupied = new Set(next.map((host) => host.group))
      const empty = groups.value.filter((group) => !occupied.has(group))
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
      failure.value = message(e)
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
    removeEmptyGroup,
    restore(items: Host[]) {
      hosts.value = items
      emptyFolders.value = readEmptyFolders()
      loadError.value = ''
    },
    load: () => change(api.List, loadError),
    save: (host: Host, edit?: CredentialEdit) =>
      change(() => (edit?.action ? api.SaveCredential(host, edit) : api.Save(host))),
    remove: (id: string) => change(() => api.Delete(id)),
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

function invalidTarget(reason: Message): never {
  throw new Error(reason)
}

export function parseTarget(value: string): Host {
  const match = /^([a-zA-Z0-9_][\w.-]{0,63})@(\[[a-fA-F0-9:.]+\]|[a-zA-Z0-9_][\w.-]*)(?::(\d{1,5}))?$/.exec(
    value.trim(),
  )
  if (!match) invalidTarget('请使用 用户名@主机地址 或 用户名@主机地址:端口')
  const port = Number(match[3] ?? '22')
  if (port < 1 || port > 65535) invalidTarget('端口须在 1 到 65535 之间')
  const address = match[2]!.replace(/^\[|\]$/g, '')
  if (!validHostAddress(address)) invalidTarget('请输入有效的 IP 地址或主机名')
  return { ...emptyHost(), address, user: match[1]!, port, name: address }
}
