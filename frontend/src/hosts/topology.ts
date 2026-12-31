import type { Host, ProxyNode } from '../desktop'

type HostProxy = NonNullable<Host['proxy']>

export type RouteHop = {
  id: string
  kind: 'local' | 'proxy' | 'jump' | 'target'
  label: string
  endpoint: string
  host?: Host
}

function hostEndpoint(h: Pick<Host, 'address' | 'port'>): string {
  const addr = h.address.includes(':') ? `[${h.address}]` : h.address
  return h.port && h.port !== 22 ? `${addr}:${h.port}` : addr
}

function proxySummary(
  proxy: HostProxy | undefined,
  nodes: readonly ProxyNode[],
  globalSummary: string,
): { label: string; endpoint: string } | null {
  if (!proxy || !proxy.type || proxy.type === 'direct') return null
  if (proxy.type === 'global') {
    return globalSummary ? { label: '全局代理', endpoint: globalSummary } : null
  }
  if (proxy.type === 'node') {
    const node = nodes.find((n) => n.id === proxy.nodeId)
    if (!node) return { label: '代理节点', endpoint: '' }
    const addr = node.server.includes(':') ? `[${node.server}]` : node.server
    return { label: node.name, endpoint: node.port > 0 ? `${addr}:${node.port}` : addr }
  }
  if (proxy.type === 'http' || proxy.type === 'socks5') {
    const addr = proxy.address?.includes(':') ? `[${proxy.address}]` : (proxy.address ?? '')
    return {
      label: proxy.type.toUpperCase(),
      endpoint: addr && proxy.port ? `${addr}:${proxy.port}` : addr,
    }
  }
  return null
}

// Builds the ordered hop topology: Local -> [Proxy] -> [Jump 1 -> Jump 2 ...] -> Target.
export function buildRouteTopology(options: {
  targetLabel: string
  targetAddress: string
  targetPort: number
  targetHost?: Host
  mode: string
  proxy?: HostProxy
  jumpIds: readonly string[]
  allHosts: readonly Host[]
  proxyNodes: readonly ProxyNode[]
  globalProxyEndpoint: string
}): RouteHop[] {
  const hops: RouteHop[] = [{ id: 'local', kind: 'local', label: '本机', endpoint: '' }]
  const byId = new Map(options.allHosts.map((h) => [h.id, h]))

  if (options.mode === 'jump' && options.jumpIds.length > 0) {
    const resolvedJumps: Host[] = []
    const visited = new Set<string>()
    for (const jid of options.jumpIds) {
      const h = byId.get(jid)
      if (!h || visited.has(h.id)) continue
      visited.add(h.id)
      resolvedJumps.push(h)
    }
    // Check if the first jump hop itself traverses a proxy.
    const firstJumpProxy = resolvedJumps[0]
      ? proxySummary(resolvedJumps[0].proxy, options.proxyNodes, options.globalProxyEndpoint)
      : null
    if (firstJumpProxy) {
      hops.push({
        id: 'proxy-entry',
        kind: 'proxy',
        label: firstJumpProxy.label,
        endpoint: firstJumpProxy.endpoint,
      })
    }
    for (const hop of resolvedJumps) {
      hops.push({
        id: `jump:${hop.id}`,
        kind: 'jump',
        label: hop.name,
        endpoint: hostEndpoint(hop),
        host: hop,
      })
    }
  } else {
    const directProxy = proxySummary(options.proxy, options.proxyNodes, options.globalProxyEndpoint)
    if (directProxy) {
      hops.push({
        id: 'proxy',
        kind: 'proxy',
        label: directProxy.label,
        endpoint: directProxy.endpoint,
      })
    }
  }

  hops.push({
    id: options.targetHost?.id ? `target:${options.targetHost.id}` : 'target',
    kind: 'target',
    label: options.targetLabel || options.targetAddress || '目标主机',
    endpoint: options.targetAddress
      ? hostEndpoint({ address: options.targetAddress, port: options.targetPort || 22 })
      : '',
    host: options.targetHost,
  })
  return hops
}
