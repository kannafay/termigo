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

function applySnapshot(snapshot: ProxyNodeSnapshot | null | undefined): ProxyNodeSnapshot {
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
  try {
    const cfg = await Config.GetProxy()
    globalProxy.value = cfg
    return cfg
  } catch {
    return globalProxy.value
  }
}

export async function loadSystemProxy(): Promise<SystemProxyInfo> {
  try {
    const info = await Config.GetSystemProxy()
    systemProxy.value = info
    return info
  } catch {
    return systemProxy.value
  }
}

export async function loadProxyNodes(): Promise<ProxyNodeSnapshot> {
  try {
    const snapshot = await Config.ListProxyNodes()
    return applySnapshot(snapshot)
  } catch {
    return { subscriptions: proxySubscriptions.value, nodes: proxyNodes.value }
  }
}

export async function saveGlobalProxy(update: ProxyUpdate): Promise<ProxyConfig> {
  const prevCore = globalProxy.value.core ?? ''
  const next = await Config.SaveProxy(update)
  globalProxy.value = next
  if ((next.core ?? '') !== prevCore) {
    await loadProxyNodes()
  }
  return next
}

export async function resetGlobalProxy(): Promise<ProxyConfig> {
  const next = await Config.ResetProxy()
  globalProxy.value = next
  proxySubscriptions.value = []
  proxyNodes.value = []
  if (proxyCores.value) {
    void loadProxyCores()
  }
  return next
}

export async function testGlobalProxy(update: ProxyUpdate): Promise<number> {
  const ms = await Config.TestProxy(update)
  if (update.type === 'node' && update.nodeId) {
    mergeTestResults([{ id: update.nodeId, latencyMs: ms, testedAt: new Date().toISOString() }])
  }
  return ms
}

export async function saveCustomProxy(update: CustomProxyUpdate): Promise<ProxyConfig> {
  const next = await Config.SaveCustomProxy(update)
  globalProxy.value = next
  return next
}

export async function selectCustomProxy(id: string): Promise<ProxyConfig> {
  const next = await Config.SelectCustomProxy(id)
  globalProxy.value = next
  return next
}

export async function deleteCustomProxy(id: string): Promise<ProxyConfig> {
  const next = await Config.DeleteCustomProxy(id)
  globalProxy.value = next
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
  try {
    const snap = await Config.GetProxyCores()
    proxyCores.value = snap
    return snap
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
    proxyCores.value = snap
    await loadGlobalProxy()
    return snap
  } catch (e) {
    await loadProxyCores()
    throw e
  }
}
