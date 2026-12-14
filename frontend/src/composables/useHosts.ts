import { computed, shallowRef } from 'vue'
import { Hosts, message, type Host } from '../desktop'

export function useHosts() {
  const hosts = shallowRef<Host[]>([])
  const error = shallowRef('')
  const busy = shallowRef(false)
  const groups = computed(() => [...new Set(hosts.value.map((h) => h.group).filter(Boolean))].sort())

  async function change(request: () => Promise<Host[] | null>) {
    if (busy.value) return false
    busy.value = true
    error.value = ''
    try {
      hosts.value = (await request()) ?? []
      return true
    } catch (e) {
      error.value = message(e)
      return false
    } finally {
      busy.value = false
    }
  }

  return {
    hosts,
    busy,
    error,
    groups,
    load: () => change(Hosts.List),
    save: (host: Host) => change(() => Hosts.Save(host)),
    remove: (id: string) => change(() => Hosts.Delete(id)),
  }
}

export function emptyHost(): Host {
  return { id: '', address: '', port: 22, user: '', group: '', name: '', favorite: false }
}

export function parseTarget(value: string): Host {
  const match = /^([a-zA-Z0-9_][\w.-]{0,63})@(\[[a-fA-F0-9:.]+\]|[a-zA-Z0-9_][\w.-]*)(?::(\d{1,5}))?$/.exec(
    value.trim(),
  )
  if (!match) throw new Error('请使用 用户名@主机地址 或 用户名@主机地址:端口')
  const port = Number(match[3] ?? '22')
  if (port < 1 || port > 65535) throw new Error('端口须在 1 到 65535 之间')
  const address = match[2]!.replace(/^\[|\]$/g, '')
  return { ...emptyHost(), address, user: match[1]!, port, name: address }
}
