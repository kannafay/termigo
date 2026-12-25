import { shallowRef } from 'vue'
import { Config, type ProxyConfig, type ProxyUpdate } from './desktop'
import { defaultGlobalProxy, formatGlobalProxyEndpoint, isLocalTargetHost } from './proxyUtils'

export { defaultGlobalProxy, formatGlobalProxyEndpoint, isLocalTargetHost }

export const globalProxy = shallowRef<ProxyConfig>(defaultGlobalProxy())

export async function loadGlobalProxy(): Promise<ProxyConfig> {
  try {
    const cfg = await Config.GetProxy()
    globalProxy.value = cfg
    return cfg
  } catch {
    return globalProxy.value
  }
}

export async function saveGlobalProxy(update: ProxyUpdate): Promise<ProxyConfig> {
  const next = await Config.SaveProxy(update)
  globalProxy.value = next
  return next
}

export async function resetGlobalProxy(): Promise<ProxyConfig> {
  const next = await Config.ResetProxy()
  globalProxy.value = next
  return next
}

export async function testGlobalProxy(update: ProxyUpdate): Promise<number> {
  return await Config.TestProxy(update)
}
