import { shallowRef } from 'vue'
import {
  Config,
  type CustomProxy,
  type CustomProxyUpdate,
  type ProxyConfig,
  type ProxyCoresSnapshot,
  type ProxyNode,
  type ProxyNodeImportResult,
  type ProxyNodeSnapshot,
  type ProxyNodeTestResult,
  type ProxySubscription,
  type ProxySubscriptionResult,
  type ProxyUpdate,
  type SystemProxyInfo,
} from './desktop'
import { rawMessage } from './errors'
import {
  defaultGlobalProxy,
  filterProxyNodes,
  formatCoreLabel,
  formatGlobalProxyEndpoint,
  formatProtocolLabel,
  formatSystemProxyEndpoint,
  isLocalTargetHost,
  latencyTone,
} from './proxyUtils'

export {
  defaultGlobalProxy,
  filterProxyNodes,
  formatCoreLabel,
  formatGlobalProxyEndpoint,
  formatProtocolLabel,
  formatSystemProxyEndpoint,
  isLocalTargetHost,
  latencyTone,
}

export const globalProxy = shallowRef<ProxyConfig>(defaultGlobalProxy())
export const systemProxy = shallowRef<SystemProxyInfo>({ enabled: false })
export const proxyNodes = shallowRef<ProxyNode[]>([])
export const proxySubscriptions = shallowRef<ProxySubscription[]>([])
export const proxyCores = shallowRef<ProxyCoresSnapshot | null>(null)
export const customProxyLatencies = shallowRef<Record<string, { ms: number; error?: string }>>({})

let globalProxyGen = 0
let systemProxyGen = 0
let proxyNodesGen = 0
let proxyCoresGen = 0

function applyGlobalProxy(cfg: ProxyConfig): ProxyConfig {
  globalProxyGen++
  globalProxy.value = cfg
  return cfg
}

export function setCustomProxyLatency(id: string, ms: number, error?: string) {
  if (!id) return
  customProxyLatencies.value = {
    ...customProxyLatencies.value,
    [id]: error ? { ms, error } : { ms },
  }
}

export function clearCustomProxyLatency(id: string) {
  if (!id || !Object.hasOwn(customProxyLatencies.value, id)) return
  const next = { ...customProxyLatencies.value }
  delete next[id]
  customProxyLatencies.value = next
}

function applySnapshot(snapshot: ProxyNodeSnapshot | null | undefined): ProxyNodeSnapshot {
  proxyNodesGen++
  const subscriptions = snapshot?.subscriptions ?? []
  const nodes = snapshot?.nodes ?? []
  proxySubscriptions.value = subscriptions
  proxyNodes.value = nodes
  return { subscriptions, nodes }
}

function mergeTestResults(results: readonly ProxyNodeTestResult[]) {
  if (!results.length) return
  const byId = new Map(results.map((item) => [item.id, item]))
  proxyNodes.value = proxyNodes.value.map((node) => {
    const res = byId.get(node.id)
    if (!res) return node
    return {
      ...node,
      latencyMs: res.latencyMs,
      lastError: res.error ?? '',
      testedAt: res.testedAt ?? node.testedAt,
    }
  })
}

export function findProxyNode(id?: string): ProxyNode | undefined {
  if (!id) return undefined
  return proxyNodes.value.find((item) => item.id === id)
}

export function findCustomProxy(id?: string): CustomProxy | undefined {
  if (!id) return undefined
  return (globalProxy.value.customProxies ?? []).find((item) => item.id === id)
}

export async function loadGlobalProxy(): Promise<ProxyConfig> {
  const gen = ++globalProxyGen
  try {
    const cfg = await Config.GetProxy()
    if (gen === globalProxyGen) {
      globalProxy.value = cfg
    }
    return globalProxy.value
  } catch {
    return globalProxy.value
  }
}

export async function loadSystemProxy(): Promise<SystemProxyInfo> {
  const gen = ++systemProxyGen
  try {
    const info = await Config.GetSystemProxy()
    if (gen === systemProxyGen) {
      systemProxy.value = info
    }
    return systemProxy.value
  } catch {
    return systemProxy.value
  }
}

export async function loadProxyNodes(): Promise<ProxyNodeSnapshot> {
  const gen = ++proxyNodesGen
  try {
    const snapshot = await Config.ListProxyNodes()
    if (gen === proxyNodesGen) {
      proxySubscriptions.value = snapshot?.subscriptions ?? []
      proxyNodes.value = snapshot?.nodes ?? []
    }
    return { subscriptions: proxySubscriptions.value, nodes: proxyNodes.value }
  } catch {
    return { subscriptions: proxySubscriptions.value, nodes: proxyNodes.value }
  }
}

export async function saveGlobalProxy(update: ProxyUpdate): Promise<ProxyConfig> {
  const prevCore = globalProxy.value.core ?? ''
  const next = await Config.SaveProxy(update)
  applyGlobalProxy(next)
  if ((next.core ?? '') !== prevCore) {
    await loadProxyNodes()
  }
  return next
}

export async function resetGlobalProxy(): Promise<ProxyConfig> {
  const next = await Config.ResetProxy()
  applyGlobalProxy(next)
  proxyNodesGen++
  proxySubscriptions.value = []
  proxyNodes.value = []
  customProxyLatencies.value = {}
  if (proxyCores.value) {
    void loadProxyCores()
  }
  return next
}

export async function testGlobalProxy(update: ProxyUpdate): Promise<number> {
  try {
    const ms = await Config.TestProxy(update)
    if (update.type === 'node' && update.nodeId) {
      mergeTestResults([{ id: update.nodeId, latencyMs: ms, testedAt: new Date().toISOString() }])
    }
    return ms
  } catch (e) {
    if (update.type === 'node' && update.nodeId) {
      mergeTestResults([
        { id: update.nodeId, latencyMs: -1, error: rawMessage(e), testedAt: new Date().toISOString() },
      ])
    }
    throw e
  }
}

export async function saveCustomProxy(update: CustomProxyUpdate): Promise<ProxyConfig> {
  const next = await Config.SaveCustomProxy(update)
  applyGlobalProxy(next)
  if (update.id) clearCustomProxyLatency(update.id)
  return next
}

export async function selectCustomProxy(id: string): Promise<ProxyConfig> {
  const next = await Config.SelectCustomProxy(id)
  applyGlobalProxy(next)
  return next
}

export async function deleteCustomProxy(id: string): Promise<ProxyConfig> {
  const next = await Config.DeleteCustomProxy(id)
  applyGlobalProxy(next)
  clearCustomProxyLatency(id)
  return next
}

export async function testCustomProxy(update: CustomProxyUpdate): Promise<number> {
  return await Config.TestCustomProxy(update)
}

export async function importProxyNodes(raw: string): Promise<ProxyNodeImportResult> {
  const res = await Config.ImportProxyNodes(raw)
  applySnapshot(res.snapshot)
  return res
}

export async function addProxySubscription(
  name: string,
  url: string,
  useProxy: boolean,
): Promise<ProxySubscriptionResult> {
  const res = await Config.AddProxySubscription(name, url, useProxy)
  applySnapshot(res.snapshot)
  return res
}

export async function importProxySubscriptionFile(
  name: string,
  fileName: string,
  raw: string,
): Promise<ProxySubscriptionResult> {
  const res = await Config.ImportProxySubscriptionFile(name, fileName, raw)
  applySnapshot(res.snapshot)
  return res
}

export async function replaceProxySubscriptionFile(
  id: string,
  fileName: string,
  raw: string,
): Promise<ProxySubscriptionResult> {
  const res = await Config.ReplaceProxySubscriptionFile(id, fileName, raw)
  applySnapshot(res.snapshot)
  await loadGlobalProxy()
  return res
}

export async function refreshProxySubscription(id: string): Promise<ProxySubscriptionResult> {
  try {
    const res = await Config.RefreshProxySubscription(id)
    applySnapshot(res.snapshot)
    await loadGlobalProxy()
    return res
  } catch (e) {
    await loadProxyNodes()
    throw e
  }
}

export async function deleteProxySubscription(id: string): Promise<ProxyNodeSnapshot> {
  const snap = await Config.DeleteProxySubscription(id)
  applySnapshot(snap)
  await loadGlobalProxy()
  return snap
}

export async function deleteProxyNode(id: string): Promise<ProxyNodeSnapshot> {
  const snap = await Config.DeleteProxyNode(id)
  applySnapshot(snap)
  await loadGlobalProxy()
  return snap
}

export async function clearManualProxyNodes(): Promise<ProxyNodeSnapshot> {
  const snap = await Config.ClearManualProxyNodes()
  applySnapshot(snap)
  await loadGlobalProxy()
  return snap
}

export async function testProxyNode(id: string): Promise<ProxyNodeTestResult> {
  const res = await Config.TestProxyNode(id)
  mergeTestResults([res])
  return res
}

export async function testProxyNodes(ids: string[] = []): Promise<ProxyNodeTestResult[]> {
  const results = (await Config.TestProxyNodes(ids)) ?? []
  mergeTestResults(results)
  return results
}

export async function loadProxyCores(): Promise<ProxyCoresSnapshot | null> {
  const gen = ++proxyCoresGen
  try {
    const snap = await Config.GetProxyCores()
    if (gen === proxyCoresGen) {
      proxyCores.value = snap
    }
    return proxyCores.value
  } catch {
    return proxyCores.value
  }
}

export async function checkProxyCoreUpdates(
  coreName: '' | 'all' | 'xray' | 'mihomo' = 'all',
  includePrerelease = false,
): Promise<ProxyCoresSnapshot> {
  try {
    const snap = await Config.CheckProxyCoreUpdates(coreName, includePrerelease)
    proxyCoresGen++
    proxyCores.value = snap
    return snap
  } catch (e) {
    await loadProxyCores()
    throw e
  }
}

export async function installProxyCoreVersion(
  coreName: string,
  version: string,
  activate = true,
): Promise<ProxyCoresSnapshot> {
  try {
    const snap = await Config.InstallProxyCoreVersion(coreName, version, activate)
    proxyCoresGen++
    proxyCores.value = snap
    if (activate) await loadGlobalProxy()
    return snap
  } catch (e) {
    await loadProxyCores()
    throw e
  }
}

export async function selectProxyCoreVersion(
  coreName: string,
  version: string,
): Promise<ProxyCoresSnapshot> {
  const snap = await Config.SelectProxyCoreVersion(coreName, version)
  proxyCoresGen++
  proxyCores.value = snap
  await loadGlobalProxy()
  return snap
}

export async function deleteProxyCoreVersion(
  coreName: string,
  version: string,
): Promise<ProxyCoresSnapshot> {
  try {
    const snap = await Config.DeleteProxyCoreVersion(coreName, version)
    proxyCoresGen++
    proxyCores.value = snap
    await loadGlobalProxy()
    return snap
  } catch (e) {
    await loadProxyCores()
    throw e
  }
}
