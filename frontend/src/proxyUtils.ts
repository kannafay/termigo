export interface GlobalProxySummary {
  type: string
  address?: string
  port?: number
  user?: string
  hasPassword?: boolean
  applyApp: boolean
  applySsh: boolean
  bypassLocal: boolean
}

export function defaultGlobalProxy(): GlobalProxySummary {
  return {
    type: '',
    address: '',
    port: 0,
    user: '',
    hasPassword: false,
    applyApp: true,
    applySsh: true,
    bypassLocal: true,
  }
}

export function formatGlobalProxyEndpoint(cfg: Pick<GlobalProxySummary, 'type' | 'address' | 'port'>): string {
  if (!cfg.type || !cfg.address || !cfg.port) return ''
  const host = cfg.address.includes(':') ? `[${cfg.address}]` : cfg.address
  return `${cfg.type.toUpperCase()} · ${host}:${cfg.port}`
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
