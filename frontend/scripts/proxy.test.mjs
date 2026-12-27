import assert from 'node:assert/strict'
import test from 'node:test'
import {
  defaultGlobalProxy,
  filterProxyNodes,
  formatCoreLabel,
  formatGlobalProxyEndpoint,
  formatProtocolLabel,
  formatSystemProxyEndpoint,
  isLocalTargetHost,
  latencyTone,
} from '../src/proxyUtils.ts'

test('defaultGlobalProxy enables app, ssh and local bypass while proxy is off', () => {
  const cfg = defaultGlobalProxy()
  assert.equal(cfg.type, '')
  assert.equal(cfg.nodeId, '')
  assert.equal(cfg.applyApp, true)
  assert.equal(cfg.applySsh, true)
  assert.equal(cfg.bypassLocal, true)
})

test('formatGlobalProxyEndpoint formats IPv4, IPv6, node and disabled states', () => {
  const nodes = [
    { id: 'pn_1', name: 'HK 01', protocol: 'vless', server: 'hk.example.com', port: 443 },
    { id: 'pn_2', name: 'US HY2', protocol: 'hysteria2', server: 'us.example.com', port: 443 },
  ]
  assert.equal(formatGlobalProxyEndpoint({ type: '', address: '127.0.0.1', port: 7890 }), '')
  assert.equal(formatGlobalProxyEndpoint({ type: 'http', address: '127.0.0.1', port: 7890 }), 'HTTP · 127.0.0.1:7890')
  assert.equal(formatGlobalProxyEndpoint({ type: 'socks5', address: '::1', port: 1080 }), 'SOCKS5 · [::1]:1080')
  assert.equal(formatGlobalProxyEndpoint({ type: 'node', nodeId: 'pn_1' }, nodes), 'HK 01 (VLESS)')
  assert.equal(formatGlobalProxyEndpoint({ type: 'node', nodeId: 'pn_2' }, nodes), 'US HY2 (HY2)')
  assert.equal(formatGlobalProxyEndpoint({ type: 'node', nodeId: 'pn_missing' }, nodes), '')
  assert.equal(
    formatSystemProxyEndpoint({ enabled: true, type: 'http', address: '127.0.0.1', port: 7897 }),
    'HTTP · 127.0.0.1:7897',
  )
  assert.equal(formatSystemProxyEndpoint({ enabled: false, type: 'http', address: '127.0.0.1', port: 7897 }), '')
  assert.equal(
    formatGlobalProxyEndpoint(
      { type: 'system' },
      nodes,
      { enabled: true, type: 'socks5', address: '::1', port: 10808 },
    ),
    'SOCKS5 · [::1]:10808',
  )
  assert.equal(formatGlobalProxyEndpoint({ type: 'system' }, nodes, { enabled: false }), '')
})

test('formatProtocolLabel and latencyTone classify node labels and thresholds', () => {
  assert.equal(formatProtocolLabel('vless'), 'VLESS')
  assert.equal(formatProtocolLabel('vmess'), 'VMess')
  assert.equal(formatProtocolLabel('hysteria2'), 'HY2')
  assert.equal(formatProtocolLabel('ss'), 'SS')
  assert.equal(formatProtocolLabel('trojan'), 'Trojan')
  assert.equal(formatCoreLabel('xray'), 'Xray')
  assert.equal(formatCoreLabel('mihomo'), 'mihomo')
  assert.equal(formatCoreLabel(''), '')

  assert.equal(latencyTone(undefined), 'idle')
  assert.equal(latencyTone(0), 'idle')
  assert.equal(latencyTone(45), 'good')
  assert.equal(latencyTone(200), 'good')
  assert.equal(latencyTone(201), 'warn')
  assert.equal(latencyTone(500), 'warn')
  assert.equal(latencyTone(501), 'bad')
  assert.equal(latencyTone(-1), 'bad')
})

test('filterProxyNodes filters by source and search query', () => {
  const nodes = [
    { id: '1', name: 'Hong Kong 01', protocol: 'vless', activeCore: 'xray', server: 'hk1.example.com', port: 443, subscriptionId: 'sub_a' },
    { id: '2', name: 'Tokyo Direct', protocol: 'trojan', activeCore: 'xray', server: 'jp1.example.com', port: 8443 },
    { id: '3', name: 'US West', protocol: 'hysteria2', activeCore: 'mihomo', server: 'us1.example.com', port: 443, subscriptionId: 'sub_b' },
  ]
  assert.deepEqual(
    filterProxyNodes(nodes, { source: 'manual' }).map((n) => n.id),
    ['2'],
  )
  assert.deepEqual(
    filterProxyNodes(nodes, { source: 'sub_a' }).map((n) => n.id),
    ['1'],
  )
  assert.deepEqual(
    filterProxyNodes(nodes, { query: 'hy2' }).map((n) => n.id),
    ['3'],
  )
  assert.deepEqual(
    filterProxyNodes(nodes, { query: 'xray' }).map((n) => n.id),
    ['1', '2'],
  )
  assert.deepEqual(
    filterProxyNodes(nodes, { query: '8443' }).map((n) => n.id),
    ['2'],
  )
})

test('isLocalTargetHost matches localhost, loopback and RFC1918 LAN targets only', () => {
  for (const host of [
    'localhost',
    'API.LOCALHOST.',
    'nas.local',
    '127.0.0.1',
    '10.16.10.21',
    '172.16.0.1',
    '172.31.255.254',
    '192.168.50.10',
    '169.254.1.5',
    '::1',
    '[::1]',
    'fe80::1',
    'fd00::1',
  ]) {
    assert.equal(isLocalTargetHost(host), true, host)
  }
  for (const host of ['', 'example.com', '104.233.234.81', '172.15.0.1', '172.32.0.1', '2606:4700::1111']) {
    assert.equal(isLocalTargetHost(host), false, host)
  }
})
