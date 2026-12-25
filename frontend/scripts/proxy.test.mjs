import assert from 'node:assert/strict'
import test from 'node:test'
import { defaultGlobalProxy, formatGlobalProxyEndpoint, isLocalTargetHost } from '../src/proxyUtils.ts'

test('defaultGlobalProxy enables app, ssh and local bypass while proxy is off', () => {
  const cfg = defaultGlobalProxy()
  assert.equal(cfg.type, '')
  assert.equal(cfg.applyApp, true)
  assert.equal(cfg.applySsh, true)
  assert.equal(cfg.bypassLocal, true)
})

test('formatGlobalProxyEndpoint formats IPv4, IPv6 and disabled states', () => {
  assert.equal(formatGlobalProxyEndpoint({ type: '', address: '127.0.0.1', port: 7890 }), '')
  assert.equal(formatGlobalProxyEndpoint({ type: 'http', address: '127.0.0.1', port: 7890 }), 'HTTP · 127.0.0.1:7890')
  assert.equal(formatGlobalProxyEndpoint({ type: 'socks5', address: '::1', port: 1080 }), 'SOCKS5 · [::1]:1080')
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
