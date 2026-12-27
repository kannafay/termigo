export interface GlobalProxySummary {
  type: string
  address?: string
  port?: number
  user?: string
  hasPassword?: boolean
  nodeId?: string
  core?: string
  applyApp: boolean
  applySsh: boolean
  bypassLocal: boolean
}

export interface ProxyNodeSummary {
  id: string
  name: string
  protocol: string
  server: string
  port: number
  subscriptionId?: string
  cores?: readonly string[] | null
  activeCore?: string
  latencyMs?: number
  lastError?: string
  testedAt?: string
}

export interface SystemProxySummary {
  enabled: boolean
  type?: string
  address?: string
  port?: number
  source?: string
  override?: string
}

export function defaultGlobalProxy(): GlobalProxySummary {
  return {
    type: '',
    address: '',
    port: 0,
    user: '',
    hasPassword: false,
    nodeId: '',
    core: '',
    applyApp: true,
    applySsh: true,
    bypassLocal: true,
  }
}

const PROTOCOL_LABELS: Record<string, string> = {
  vless: 'VLESS',
  vmess: 'VMess',
  trojan: 'Trojan',
  ss: 'SS',
  ssr: 'SSR',
  hysteria: 'Hysteria',
  hysteria2: 'HY2',
  tuic: 'TUIC',
  socks5: 'SOCKS5',
  http: 'HTTP',
  anytls: 'AnyTLS',
  mieru: 'Mieru',
  wireguard: 'WireGuard',
}

export function formatProtocolLabel(protocol: string): string {
  const key = protocol.trim().toLowerCase()
  if (!key) return ''
  return PROTOCOL_LABELS[key] ?? key.toUpperCase()
}

export function formatCoreLabel(core?: string): string {
  const key = (core ?? '').trim().toLowerCase()
  if (key === 'xray') return 'Xray'
  if (key === 'mihomo') return 'mihomo'
  return ''
}

export function latencyTone(latencyMs?: number): 'idle' | 'good' | 'warn' | 'bad' {
  if (!latencyMs) return 'idle'
  if (latencyMs < 0) return 'bad'
  if (latencyMs <= 200) return 'good'
  if (latencyMs <= 500) return 'warn'
  return 'bad'
}

export function formatSystemProxyEndpoint(sys?: SystemProxySummary | null): string {
  if (!sys?.enabled || !sys.address || !sys.port) return ''
  const kind = (sys.type || 'http').toUpperCase()
  const host = sys.address.includes(':') ? `[${sys.address}]` : sys.address
  return `${kind} · ${host}:${sys.port}`
}

export function formatGlobalProxyEndpoint(
  cfg: Pick<GlobalProxySummary, 'type' | 'address' | 'port' | 'nodeId'>,
  nodes?: readonly ProxyNodeSummary[],
  sys?: SystemProxySummary | null,
): string {
  if (!cfg.type) return ''
  if (cfg.type === 'system') {
    return formatSystemProxyEndpoint(sys)
  }
  if (cfg.type === 'node') {
    if (!cfg.nodeId || !nodes?.length) return ''
    const node = nodes.find((item) => item.id === cfg.nodeId)
    if (!node) return ''
    const proto = formatProtocolLabel(node.protocol)
    return proto ? `${node.name} (${proto})` : node.name
  }
  if (!cfg.address || !cfg.port) return ''
  const host = cfg.address.includes(':') ? `[${cfg.address}]` : cfg.address
  return `${cfg.type.toUpperCase()} · ${host}:${cfg.port}`
}

export function filterProxyNodes<T extends ProxyNodeSummary>(
  nodes: readonly T[],
  options: { source?: string; query?: string },
): T[] {
  const source = options.source ?? 'all'
  const q = (options.query ?? '').trim().toLowerCase()
  return nodes.filter((node) => {
    if (source === 'manual') {
      if (node.subscriptionId) return false
    } else if (source !== 'all') {
      if (node.subscriptionId !== source) return false
    }
    if (!q) return true
    const proto = formatProtocolLabel(node.protocol).toLowerCase()
    const core = (node.activeCore ?? '').toLowerCase()
    return (
      node.name.toLowerCase().includes(q) ||
      node.server.toLowerCase().includes(q) ||
      node.protocol.toLowerCase().includes(q) ||
      proto.includes(q) ||
      core.includes(q) ||
      String(node.port).includes(q)
    )
  })
}

export function isLocalTargetHost(address: string): boolean {
  const cleaned = address.trim().replace(/^\[|\]$/g, '').replace(/\.$/, '').toLowerCase()
  if (!cleaned) return false
  if (cleaned === 'localhost' || cleaned.endsWith('.localhost') || cleaned.endsWith('.local')) return true
  if (cleaned === '::1' || cleaned === '::' || cleaned.startsWith('fe80:') || /^f[cd][0-9a-f]{2}:/.test(cleaned)) {
    return true
  }
  const ipv4 = /^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})$/.exec(cleaned)
  if (!ipv4) return false
  const [a, b, c, d] = [Number(ipv4[1]), Number(ipv4[2]), Number(ipv4[3]), Number(ipv4[4])]
  if ([a, b, c, d].some((n) => n > 255)) return false
  return (
    a === 0 ||
    a === 10 ||
    a === 127 ||
    (a === 169 && b === 254) ||
    (a === 172 && b >= 16 && b <= 31) ||
    (a === 192 && b === 168)
  )
}
