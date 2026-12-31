import test from 'node:test'
import assert from 'node:assert/strict'
import { buildRouteTopology } from '../src/hosts/topology.ts'

test('buildRouteTopology renders multi-hop jump chain with entry proxy cleanly', () => {
  const bastion1 = {
    id: 'j1',
    name: 'Bastion 1',
    address: '1.1.1.1',
    port: 2222,
    user: 'ops',
    proxy: { type: 'socks5', address: '127.0.0.1', port: 1080, user: '' },
  }
  const bastion2 = {
    id: 'j2',
    name: 'Bastion 2',
    address: '10.0.0.2',
    port: 22,
    user: 'ops',
  }
  const target = {
    id: 't1',
    name: 'Prod DB',
    address: '10.0.1.9',
    port: 22,
    user: 'dba',
  }

  const hops = buildRouteTopology({
    targetLabel: target.name,
    targetAddress: target.address,
    targetPort: target.port,
    targetHost: target,
    mode: 'jump',
    jumpIds: ['j1', 'j2'],
    allHosts: [bastion1, bastion2, target],
    proxyNodes: [],
    globalProxyEndpoint: '',
  })

  assert.deepEqual(
    hops.map((h) => [h.kind, h.label, h.endpoint]),
    [
      ['local', '本机', ''],
      ['proxy', 'SOCKS5', '127.0.0.1:1080'],
      ['jump', 'Bastion 1', '1.1.1.1:2222'],
      ['jump', 'Bastion 2', '10.0.0.2'],
      ['target', 'Prod DB', '10.0.1.9'],
    ],
  )
})

test('buildRouteTopology renders proxy node route cleanly', () => {
  const hops = buildRouteTopology({
    targetLabel: 'Edge',
    targetAddress: 'edge.example.com',
    targetPort: 2200,
    mode: 'node',
    proxy: { type: 'node', nodeId: 'n1', address: '', port: 0, user: '' },
    jumpIds: [],
    allHosts: [],
    proxyNodes: [{ id: 'n1', name: 'Tokyo VLESS', server: 'jp.example.com', port: 443 }],
    globalProxyEndpoint: '',
  })

  assert.deepEqual(
    hops.map((h) => [h.kind, h.label, h.endpoint]),
    [
      ['local', '本机', ''],
      ['proxy', 'Tokyo VLESS', 'jp.example.com:443'],
      ['target', 'Edge', 'edge.example.com:2200'],
    ],
  )
})
