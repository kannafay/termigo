<script setup lang="ts">
import { t } from '../i18n.ts'
import { computed, onMounted, shallowRef, useTemplateRef, watch } from 'vue'
import { Ban, ClipboardPaste, Globe, Monitor, PlugZap, Plus, Radio, RefreshCw } from 'lucide-vue-next'
import { message, type CustomProxy, type ProxyNode, type ProxyUpdate } from '../desktop'
import {
  findCustomProxy,
  findProxyNode,
  formatCoreLabel,
  formatProtocolLabel,
  formatSystemProxyEndpoint,
  globalProxy,
  loadGlobalProxy,
  loadProxyNodes,
  loadSystemProxy,
  proxyNodes,
  saveGlobalProxy,
  selectCustomProxy,
  systemProxy,
  testCustomProxy,
  testGlobalProxy,
} from '../proxy'
import { toast } from '../toast'
import CustomProxiesPanel from './CustomProxiesPanel.vue'
import ProxyNodesPanel from './ProxyNodesPanel.vue'
import AppSwitch from './ui/AppSwitch.vue'
import AppTooltip from './ui/AppTooltip.vue'
import SegmentedControl from './ui/SegmentedControl.vue'

type ViewMode = '' | 'system' | 'custom' | 'node'

function deriveViewMode(proxyType: string): ViewMode {
  if (proxyType === 'system') return 'system'
  if (proxyType === 'http' || proxyType === 'socks5') return 'custom'
  if (proxyType === 'node') return 'node'
  return ''
}

const viewMode = shallowRef<ViewMode>(deriveViewMode(globalProxy.value.type || ''))
const core = shallowRef(globalProxy.value.core || '')
const applyApp = shallowRef(globalProxy.value.applyApp)
const applySsh = shallowRef(globalProxy.value.applySsh)
const bypassLocal = shallowRef(globalProxy.value.bypassLocal)
const customPanel = useTemplateRef('customPanel')
const nodesPanel = useTemplateRef('nodesPanel')
const saving = shallowRef(false)
const testing = shallowRef(false)
const refreshingSystem = shallowRef(false)

const modes = [
  { value: '', get label() { return t('关闭') }, icon: Ban },
  { value: 'system', get label() { return t('系统代理') }, icon: Monitor },
  { value: 'custom', get label() { return t('自定义') }, icon: Globe },
  { value: 'node', get label() { return t('代理节点') }, icon: Radio },
] as const

const coreModes = [
  { value: '', get label() { return t('自动') } },
  { value: 'xray', label: 'Xray' },
  { value: 'mihomo', label: 'mihomo' },
] as const

const customProxies = computed(() => globalProxy.value.customProxies ?? [])
const activeGlobalCustomId = computed(() =>
  globalProxy.value.type === 'http' || globalProxy.value.type === 'socks5'
    ? (globalProxy.value.customId ?? '')
    : '',
)
const activeCustom = computed(() => findCustomProxy(activeGlobalCustomId.value))
const activeGlobalNodeId = computed(() =>
  globalProxy.value.type === 'node' ? (globalProxy.value.nodeId ?? '') : '',
)
const activeNode = computed(() => findProxyNode(activeGlobalNodeId.value))
const systemEndpoint = computed(() => formatSystemProxyEndpoint(systemProxy.value))

function syncScopeFromStore() {
  const cfg = globalProxy.value
  core.value = cfg.core || ''
  applyApp.value = cfg.applyApp
  applySsh.value = cfg.applySsh
  bypassLocal.value = cfg.bypassLocal
}

onMounted(async () => {
  await Promise.all([loadGlobalProxy(), loadProxyNodes(), loadSystemProxy()])
  viewMode.value = deriveViewMode(globalProxy.value.type || '')
  syncScopeFromStore()
})

watch(globalProxy, (cfg) => {
  syncScopeFromStore()
  if (cfg.type) {
    viewMode.value = deriveViewMode(cfg.type)
  }
})

function buildPayloadFromStore(overrides: Partial<ProxyUpdate> = {}): ProxyUpdate {
  const cfg = globalProxy.value
  return {
    type: cfg.type || '',
    address: cfg.address ?? '',
    port: cfg.port ?? 0,
    user: cfg.user ?? '',
    hasPassword: !!cfg.hasPassword,
    customId: cfg.customId ?? '',
    nodeId: cfg.nodeId ?? '',
    core: core.value,
    applyApp: applyApp.value,
    applySsh: applySsh.value,
    bypassLocal: bypassLocal.value,
    passwordAction: '',
    password: '',
    ...overrides,
  }
}

async function persistUpdate(overrides: Partial<ProxyUpdate>, successToast?: string) {
  if (saving.value) return
  saving.value = true
  try {
    await saveGlobalProxy(buildPayloadFromStore(overrides))
    if (successToast) toast.success(successToast)
  } catch (e) {
    toast.error(message(e))
  } finally {
    saving.value = false
  }
}

function selectMode(next: string) {
  if (saving.value) return
  const target: ViewMode =
    next === 'system' || next === 'custom' || next === 'node' ? next : ''
  viewMode.value = target
  const currentType = globalProxy.value.type || ''

  if (target === '') {
    if (currentType !== '') {
      void persistUpdate({ type: '' }, t('已关闭全局代理'))
    }
    return
  }

  if (target === 'system') {
    void loadSystemProxy()
    if (currentType !== 'system') {
      void persistUpdate({ type: 'system' }, t('已启用系统代理'))
    }
    return
  }

  if (target === 'custom') {
    if (currentType !== 'http' && currentType !== 'socks5') {
      const chosen = findCustomProxy(globalProxy.value.customId) ?? customProxies.value[0]
      if (chosen) {
        void activateCustomProxy(chosen, true)
      }
    }
    return
  }

  if (target === 'node') {
    if (currentType !== 'node') {
      const chosen = findProxyNode(globalProxy.value.nodeId) ?? proxyNodes.value[0]
      if (chosen) {
        void activateNode(chosen, true)
      }
    }
  }
}

async function activateCustomProxy(item: CustomProxy, enabling = false) {
  if (saving.value) return
  saving.value = true
  try {
    await selectCustomProxy(item.id)
    toast.success(enabling ? t('已启用自定义代理：{0}', item.name) : t('已切换自定义代理：{0}', item.name))
  } catch (e) {
    toast.error(message(e))
  } finally {
    saving.value = false
  }
}

async function activateNode(node: ProxyNode, enabling = false) {
  await persistUpdate(
    { type: 'node', nodeId: node.id },
    enabling ? t('已启用全局节点：{0}', node.name) : t('已切换全局节点：{0}', node.name),
  )
}

async function selectCore(next: string) {
  if (saving.value || next === core.value) return
  const prev = core.value
  core.value = next
  const label = next === 'xray' ? 'Xray' : next === 'mihomo' ? 'mihomo' : t('自动')
  saving.value = true
  try {
    await saveGlobalProxy(buildPayloadFromStore({ core: next }))
    toast.success(t('已切换代理内核：{0}', label))
  } catch (e) {
    core.value = prev
    toast.error(message(e))
  } finally {
    saving.value = false
  }
}

async function refreshSystemProxy() {
  if (refreshingSystem.value) return
  refreshingSystem.value = true
  try {
    const info = await loadSystemProxy()
    const ep = formatSystemProxyEndpoint(info)
    if (ep) {
      toast.success(t('已检测到系统代理：{0}', ep))
    } else {
      toast.info(t('当前未检测到已启用的系统代理'))
    }
  } finally {
    refreshingSystem.value = false
  }
}

function onScopeChange() {
  void persistUpdate({})
}

async function testActive() {
  if (testing.value || saving.value) return
  testing.value = true
  try {
    if (viewMode.value === 'custom' && activeCustom.value) {
      const item = activeCustom.value
      const ms = await testCustomProxy({
        id: item.id,
        type: item.type,
        address: item.address,
        port: item.port,
        user: item.user ?? '',
      })
      toast.success(t('代理连接正常 · {0} ms', ms))
      return
    }
    if (viewMode.value === 'system') {
      const ms = await testGlobalProxy(buildPayloadFromStore({ type: 'system' }))
      toast.success(t('代理连接正常 · {0} ms', ms))
      return
    }
    if (viewMode.value === 'node' && activeNode.value) {
      const ms = await testGlobalProxy(buildPayloadFromStore({ type: 'node', nodeId: activeNode.value.id }))
      toast.success(t('代理连接正常 · {0} ms', ms))
    }
  } catch (e) {
    toast.error(message(e))
  } finally {
    testing.value = false
  }
}

function formatHostPort(host: string, portNum: number): string {
  const formatted = host.includes(':') ? `[${host}]` : host
  return portNum > 0 ? `${formatted}:${portNum}` : formatted
}
</script>

<template>
  <div class="proxy-prefs">
    <section class="pref-section">
      <h3>{{ t('全局代理') }}</h3>
      <div class="pref-card">
        <div class="pref">
          <span class="pref-label">{{ t('代理类型') }}</span>
          <SegmentedControl
            :model-value="viewMode"
            class="mode-control"
            :label="t('代理类型')"
            :items="modes"
            fit
            @update:model-value="selectMode"
          />
        </div>

        <div v-if="viewMode === 'system'" class="active-node-row">
          <template v-if="systemEndpoint">
            <div class="active-node-info">
              <span class="active-dot" aria-hidden="true" />
              <div class="active-node-copy">
                <div class="active-node-title">
                  <span class="active-node-name truncate">{{ systemEndpoint }}</span>
                  <span class="proto-tag">{{ systemProxy.source === 'env' ? t('环境变量') : 'Windows' }}</span>
                </div>
                <span class="system-sub truncate">
                  {{
                    systemProxy.override
                      ? t('自动跟随系统代理及绕过规则')
                      : t('自动跟随当前系统代理设置')
                  }}
                </span>
              </div>
            </div>
            <div class="system-actions">
              <AppTooltip :text="t('重新检测系统代理')">
                <button
                  type="button"
                  class="icon-btn"
                  :aria-label="t('重新检测系统代理')"
                  :disabled="refreshingSystem || testing || saving"
                  @click="refreshSystemProxy"
                >
                  <RefreshCw :size="14" :class="{ spin: refreshingSystem }" aria-hidden="true" />
                </button>
              </AppTooltip>
              <button type="button" class="button compact-btn" :disabled="testing || saving" @click="testActive">
                <PlugZap :size="14" aria-hidden="true" />
                {{ testing ? t('测试中…') : t('测试代理') }}
              </button>
            </div>
          </template>
          <template v-else>
            <div class="active-node-info">
              <span class="active-dot inactive" aria-hidden="true" />
              <div class="active-node-copy">
                <span class="active-node-name">{{ t('当前未检测到已启用的系统代理') }}</span>
                <span class="system-sub">{{ t('在 Windows 设置或代理工具中开启后将自动生效，未开启时直连') }}</span>
              </div>
            </div>
            <button
              type="button"
              class="button compact-btn"
              :disabled="refreshingSystem || saving"
              @click="refreshSystemProxy"
            >
              <RefreshCw :size="14" :class="{ spin: refreshingSystem }" aria-hidden="true" />
              {{ t('重新检测') }}
            </button>
          </template>
        </div>

        <div v-else-if="viewMode === 'custom'" class="active-node-row">
          <template v-if="activeCustom">
            <div class="active-node-info">
              <span class="active-dot" aria-hidden="true" />
              <div class="active-node-copy">
                <div class="active-node-title">
                  <span class="active-node-name truncate">{{ activeCustom.name }}</span>
                  <span class="proto-tag">{{ activeCustom.type.toUpperCase() }}</span>
                </div>
                <span class="active-node-meta truncate">
                  {{ formatHostPort(activeCustom.address, activeCustom.port) }}
                  <template v-if="activeCustom.user"> · {{ activeCustom.user }}</template>
                </span>
              </div>
            </div>
            <button type="button" class="button compact-btn" :disabled="testing || saving" @click="testActive">
              <PlugZap :size="14" aria-hidden="true" />
              {{ testing ? t('测试中…') : t('测试代理') }}
            </button>
          </template>
          <template v-else-if="!customProxies.length">
            <p class="empty-node-hint">{{ t('尚未添加自定义代理，请先添加 HTTP 或 SOCKS5 代理。') }}</p>
            <button type="button" class="button compact-btn" @click="customPanel?.openCreate()">
              <Plus :size="14" aria-hidden="true" />
              {{ t('添加代理') }}
            </button>
          </template>
          <p v-else class="empty-node-hint">{{ t('请在下方自定义代理列表中点击一项启用。') }}</p>
        </div>

        <div v-else-if="viewMode === 'node'" class="active-node-row">
          <template v-if="activeNode">
            <div class="active-node-info">
              <span class="active-dot" aria-hidden="true" />
              <div class="active-node-copy">
                <div class="active-node-title">
                  <span class="active-node-name truncate">{{ activeNode.name }}</span>
                  <span class="proto-tag">{{ formatProtocolLabel(activeNode.protocol) }}</span>
                  <span v-if="activeNode.activeCore" class="core-tag" :data-core="activeNode.activeCore">
                    {{ formatCoreLabel(activeNode.activeCore) }}
                  </span>
                </div>
                <span class="active-node-meta truncate">{{ formatHostPort(activeNode.server, activeNode.port) }}</span>
              </div>
            </div>
            <button type="button" class="button compact-btn" :disabled="testing || saving" @click="testActive">
              <PlugZap :size="14" aria-hidden="true" />
              {{ testing ? t('测试中…') : t('测试节点') }}
            </button>
          </template>
          <template v-else-if="!proxyNodes.length">
            <p class="empty-node-hint">{{ t('尚未导入代理节点，请先粘贴导入链接或添加订阅。') }}</p>
            <button type="button" class="button compact-btn" @click="nodesPanel?.openImport()">
              <ClipboardPaste :size="14" aria-hidden="true" />
              {{ t('粘贴导入') }}
            </button>
          </template>
          <p v-else class="empty-node-hint">{{ t('请在下方节点列表中点击一个节点启用。') }}</p>
        </div>
      </div>
    </section>

    <CustomProxiesPanel
      v-if="viewMode === 'custom'"
      ref="customPanel"
      :active-custom-id="activeGlobalCustomId"
      :busy="saving"
      @select="(item) => activateCustomProxy(item)"
    />

    <template v-else-if="viewMode === 'node'">
      <ProxyNodesPanel ref="nodesPanel" :active-node-id="activeGlobalNodeId" :busy="saving" @select="(node) => activateNode(node)" />

      <section class="pref-section">
        <h3>{{ t('代理引擎') }}</h3>
        <div class="pref-card">
          <div class="pref scope-row">
            <div class="scope-copy">
              <span class="pref-label">{{ t('代理内核') }}</span>
              <p class="scope-hint">{{ t('自动模式：VLESS / VMess / Trojan 优先走 Xray，其余协议走 mihomo') }}</p>
            </div>
            <SegmentedControl
              :model-value="core"
              class="mode-control"
              :label="t('代理内核')"
              :items="coreModes"
              fit
              @update:model-value="selectCore"
            />
          </div>
        </div>
      </section>
    </template>

    <section class="pref-section">
      <h3>{{ t('作用范围') }}</h3>
      <div class="pref-card">
        <div class="pref scope-row">
          <div class="scope-copy">
            <span class="pref-label">{{ t('应用网络') }}</span>
            <p class="scope-hint">{{ t('检查更新与下载更新时使用全局代理') }}</p>
          </div>
          <AppSwitch v-model="applyApp" :aria-label="t('应用网络')" @update:model-value="onScopeChange" />
        </div>
        <div class="pref scope-row">
          <div class="scope-copy">
            <span class="pref-label">{{ t('SSH 与 SFTP 连接') }}</span>
            <p class="scope-hint">{{ t('所有主机默认跟随全局代理，也可在单个主机中单独修改') }}</p>
          </div>
          <AppSwitch v-model="applySsh" :aria-label="t('SSH 与 SFTP 连接')" @update:model-value="onScopeChange" />
        </div>
        <div class="pref scope-row">
          <div class="scope-copy">
            <span class="pref-label">{{ t('本机与局域网直连') }}</span>
            <p class="scope-hint">{{ t('自动跳过 localhost、127.0.0.1 及常见内网网段') }}</p>
          </div>
          <AppSwitch v-model="bypassLocal" :aria-label="t('本机与局域网直连')" @update:model-value="onScopeChange" />
        </div>
      </div>
    </section>
  </div>
</template>

<style scoped>
.proxy-prefs {
  display: grid;
  align-content: start;
  gap: 18px;
}
.pref-section {
  display: grid;
  gap: 6px;
}
.pref-section h3 {
  padding-inline: 14px;
  color: var(--muted);
  font-size: 12px;
  font-weight: 500;
  line-height: 1.3;
}
.pref-card {
  border-radius: 10px;
  background: var(--group-surface);
  overflow: hidden;
}
.pref {
  position: relative;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 8px 16px;
  min-height: 48px;
  padding: 8px 14px;
}
.pref + .pref::before,
.pref + .active-node-row::before {
  content: '';
  position: absolute;
  top: 0;
  left: 14px;
  right: 14px;
  height: 0;
  border-top: 1px solid var(--group-divider);
  pointer-events: none;
}
.pref-label {
  color: var(--ink);
  font-size: 13.5px;
  line-height: 1.3;
}
.mode-control {
  width: auto;
  max-width: 100%;
  flex: none;
}
.active-node-row {
  position: relative;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  min-height: 52px;
  padding: 10px 14px;
}
.active-node-info {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
  flex: 1;
}
.active-dot {
  flex: none;
  width: 7px;
  height: 7px;
  border-radius: 999px;
  background: var(--status-connected);
}
.active-dot.inactive {
  background: var(--muted);
}
.system-sub {
  color: var(--muted);
  font-size: 12px;
  line-height: 1.4;
}
.system-actions {
  flex: none;
  display: flex;
  align-items: center;
  gap: 6px;
}
.icon-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 32px;
  height: 32px;
  border-radius: 7px;
  border: 1px solid var(--input-border);
  background: var(--field-surface);
  color: var(--label);
}
.icon-btn:enabled:hover {
  background: var(--hover);
  color: var(--ink);
}
.icon-btn:disabled {
  opacity: 0.45;
}
.spin {
  animation: spin 0.9s linear infinite;
}
@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}
.active-node-copy {
  min-width: 0;
  display: grid;
  gap: 2px;
}
.active-node-title {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
}
.active-node-name {
  color: var(--ink);
  font-size: 13.5px;
  font-weight: 500;
  line-height: 1.3;
}
.proto-tag {
  flex: none;
  padding: 1px 6px;
  border-radius: 4px;
  background: var(--hover);
  color: var(--label);
  font-size: 10.5px;
  font-weight: 600;
  line-height: 1.4;
}
.core-tag {
  flex: none;
  padding: 1px 5px;
  border-radius: 4px;
  background: var(--hover);
  color: var(--muted);
  font-size: 10.5px;
  font-weight: 500;
  line-height: 1.4;
}
.core-tag[data-core='xray'] {
  background: var(--accent-soft);
  color: var(--accent);
}
.active-node-meta {
  color: var(--muted);
  font-family: var(--mono);
  font-size: 11.5px;
  line-height: 1.35;
}
.empty-node-hint {
  margin: 0;
  color: var(--muted);
  font-size: 12.5px;
  line-height: 1.45;
}
.compact-btn {
  height: 32px;
  padding-inline: 12px;
  gap: 6px;
  font-size: 13px;
  flex-shrink: 0;
}
.scope-row {
  padding-block: 10px;
}
.scope-copy {
  display: grid;
  gap: 2px;
  flex: 1 1 200px;
  min-width: 0;
}
.scope-hint {
  margin: 0;
  color: var(--muted);
  font-size: 12px;
  line-height: 1.45;
}
</style>
