<script setup lang="ts">
import { t } from '../i18n.ts'
import { computed, onMounted, ref, shallowRef, useTemplateRef } from 'vue'
import { Check, Globe, LoaderCircle, Network, Radio, Search, Waypoints, X, Zap } from 'lucide-vue-next'
import EndpointFields from './EndpointFields.vue'
import JumpPicker from './JumpPicker.vue'
import RouteTopology from './RouteTopology.vue'
import { message, type Host, type ProxyNode } from '../desktop'
import { hostJumpChain, validateJumpSelection, wouldCreateJumpCycle } from '../hosts/jumpChain'
import { buildRouteTopology } from '../hosts/topology'
import {
  filterProxyNodes,
  findProxyNode,
  formatCoreLabel,
  formatGlobalProxyEndpoint,
  formatProtocolLabel,
  globalProxy,
  latencyTone,
  loadProxyNodes,
  loadSystemProxy,
  proxyNodes,
  proxySubscriptions,
  systemProxy,
  testProxyNode,
} from '../proxy'
import { toast } from '../toast'
import AppSelect, { type SelectOption } from './ui/AppSelect.vue'
import AppTooltip from './ui/AppTooltip.vue'
import SegmentedControl from './ui/SegmentedControl.vue'

const props = defineProps<{ initial: Host; hosts: Host[] }>()
const selected = shallowRef<string[]>(hostJumpChain(props.initial))
const candidates = computed(() =>
  props.hosts.filter((h) => !wouldCreateJumpCycle(props.hosts, props.initial.id, h.id)),
)
const validation = computed(() => validateJumpSelection(props.hosts, props.initial.id, selected.value))
const proxy = props.initial.proxy
const kind = shallowRef(selected.value.length ? 'jump' : proxy?.type || 'direct')
const lastManualProtocol = shallowRef<'http' | 'socks5'>(proxy?.type === 'socks5' ? 'socks5' : 'http')
const address = shallowRef(proxy?.type === 'http' || proxy?.type === 'socks5' ? (proxy.address ?? '') : '')
const port = shallowRef(proxy?.type === 'http' || proxy?.type === 'socks5' ? (proxy.port ?? 0) : 0)
const user = shallowRef(proxy?.type === 'http' || proxy?.type === 'socks5' ? (proxy.user ?? '') : '')
const nodeId = shallowRef(proxy?.type === 'node' ? (proxy.nodeId ?? '') : '')
const nodeSearch = shallowRef('')
const nodeSource = shallowRef('all')
const testingIds = ref<Set<string>>(new Set())
const endpoint = useTemplateRef('endpoint')
const issue = shallowRef('')

const modes = [
  { get label() { return t('直连') }, value: 'direct', icon: Zap },
  { get label() { return t('跟随全局') }, value: 'global', icon: Globe },
  { get label() { return t('自定义') }, value: 'custom', icon: Network },
  { get label() { return t('代理节点') }, value: 'node', icon: Radio },
  { get label() { return t('跳板机') }, value: 'jump', icon: Waypoints },
]

const protocolOptions = [
  { value: 'http', label: 'HTTP' },
  { value: 'socks5', label: 'SOCKS5' },
] as const

const mode = computed(() => (kind.value === 'http' || kind.value === 'socks5' ? 'custom' : kind.value))
const manualProtocol = computed(() => (kind.value === 'socks5' ? 'socks5' : 'http'))

onMounted(() => {
  void loadProxyNodes()
  if (globalProxy.value.type === 'system') {
    void loadSystemProxy()
  }
})

const globalActiveEndpoint = computed(() =>
  globalProxy.value.type && globalProxy.value.applySsh
    ? formatGlobalProxyEndpoint(globalProxy.value, proxyNodes.value, systemProxy.value)
    : '',
)

const globalSummaryTitle = computed(() => {
  if (!globalProxy.value.type || !globalProxy.value.applySsh) {
    return t('当前未开启全局 SSH 代理，将直接连接目标主机')
  }
  if (globalProxy.value.type === 'system') {
    return globalActiveEndpoint.value
      ? t('当前全局代理：系统代理 ({0})', globalActiveEndpoint.value)
      : t('当前已设为系统代理 (暂未检测到已启用的系统代理，将直连)')
  }
  return globalActiveEndpoint.value
    ? t('当前全局代理：{0}', globalActiveEndpoint.value)
    : t('当前未开启全局 SSH 代理，将直接连接目标主机')
})

const subscriptionNameMap = computed(() => new Map(proxySubscriptions.value.map((item) => [item.id, item.name])))

const sourceOptions = computed<SelectOption[]>(() => {
  const manualCount = proxyNodes.value.filter((item) => !item.subscriptionId).length
  const options: SelectOption[] = [{ value: 'all', label: t('全部来源 ({0})', proxyNodes.value.length) }]
  if (manualCount > 0 || proxySubscriptions.value.length > 0) {
    options.push({ value: 'manual', label: t('手动导入 ({0})', manualCount) })
  }
  for (const sub of proxySubscriptions.value) {
    options.push({ value: sub.id, label: `${sub.name} (${sub.nodeCount})` })
  }
  return options
})

const effectiveNodeSource = computed(() => {
  if (nodeSource.value === 'all' || nodeSource.value === 'manual') return nodeSource.value
  return subscriptionNameMap.value.has(nodeSource.value) ? nodeSource.value : 'all'
})

const filteredNodes = computed(() =>
  filterProxyNodes(proxyNodes.value, {
    source: effectiveNodeSource.value,
    query: nodeSearch.value,
  }),
)

const missingBoundNode = computed(() => !!nodeId.value && !findProxyNode(nodeId.value))

const currentProxyPreview = computed<Host['proxy']>(() => {
  if (kind.value === 'direct' || kind.value === 'jump') return undefined
  if (kind.value === 'global') return { type: 'global', address: '', port: 0, user: '' }
  if (kind.value === 'node') return { type: 'node', address: '', port: 0, user: '', nodeId: nodeId.value }
  return { type: kind.value, address: address.value, port: port.value, user: user.value }
})

const topologyHops = computed(() =>
  buildRouteTopology({
    targetLabel: props.initial.name,
    targetAddress: props.initial.address,
    targetPort: props.initial.port,
    targetHost: props.initial.id ? props.initial : undefined,
    mode: mode.value,
    proxy: currentProxyPreview.value,
    jumpIds: selected.value,
    allHosts: props.hosts,
    proxyNodes: proxyNodes.value,
    globalProxyEndpoint: globalActiveEndpoint.value,
  }),
)

function select(value: string) {
  if (value === 'custom') {
    if (kind.value === 'http' || kind.value === 'socks5') return
    const target = lastManualProtocol.value
    kind.value = target
    if (!port.value) port.value = target === 'http' ? 8080 : 1080
    issue.value = ''
    endpoint.value?.reset()
    return
  }
  if (value === 'node' && !nodeId.value && proxyNodes.value.length > 0) {
    nodeId.value = proxyNodes.value[0]!.id
  }
  kind.value = value
  issue.value = ''
  endpoint.value?.reset()
}

function selectProtocol(value: string) {
  const target = value === 'socks5' ? 'socks5' : 'http'
  const previous = kind.value
  if (previous === target) return
  kind.value = target
  lastManualProtocol.value = target
  issue.value = ''
  if (!port.value || port.value === (previous === 'http' ? 8080 : 1080)) {
    port.value = target === 'http' ? 8080 : 1080
  }
}

function chooseNode(node: ProxyNode) {
  nodeId.value = node.id
  issue.value = ''
}

async function testNode(node: ProxyNode) {
  if (testingIds.value.has(node.id)) return
  const next = new Set(testingIds.value)
  next.add(node.id)
  testingIds.value = next
  try {
    const res = await testProxyNode(node.id)
    if (res.latencyMs > 0) {
      toast.success(t('「{0}」延迟 {1} ms', node.name, res.latencyMs))
    } else {
      toast.error(res.error ? message(res.error) : t('节点测速失败'))
    }
  } catch (e) {
    toast.error(message(e))
  } finally {
    const after = new Set(testingIds.value)
    after.delete(node.id)
    testingIds.value = after
  }
}

function formatEndpoint(node: ProxyNode): string {
  const host = node.server.includes(':') ? `[${node.server}]` : node.server
  return node.port > 0 ? `${host}:${node.port}` : host
}

function latencyLabel(node: ProxyNode): string {
  if (!node.latencyMs) return t('测速')
  if (node.latencyMs < 0) return t('超时')
  return `${node.latencyMs} ms`
}

function prepare() {
  if (kind.value === 'direct') return { proxy: undefined, jumpId: '', jumpIds: undefined }
  if (kind.value === 'global') {
    return { proxy: { type: 'global', address: '', port: 0, user: '' }, jumpId: '', jumpIds: undefined }
  }
  if (kind.value === 'node') {
    if (!nodeId.value || !findProxyNode(nodeId.value)) {
      issue.value = 'node'
      return null
    }
    return {
      proxy: { type: 'node', address: '', port: 0, user: '', nodeId: nodeId.value },
      jumpId: '',
      jumpIds: undefined,
    }
  }
  if (kind.value === 'jump') {
    if (!selected.value.length) {
      issue.value = 'jump'
      return null
    }
    if (!validation.value.ok) {
      issue.value = validation.value.reason
      return null
    }
    return {
      proxy: undefined,
      jumpId: selected.value[0]!,
      jumpIds: selected.value.length > 1 ? [...selected.value] : undefined,
    }
  }
  if (!endpoint.value?.validate()) {
    issue.value = ''
    return null
  }
  if (
    (kind.value === 'http' && user.value.includes(':')) ||
    new TextEncoder().encode(user.value).length > 255 ||
    /\p{Cc}/u.test(user.value)
  ) {
    issue.value = 'user'
    return null
  }
  return {
    proxy: { type: kind.value, address: address.value, port: port.value, user: user.value },
    jumpId: '',
    jumpIds: undefined,
  }
}
defineExpose({ prepare })
</script>

<template>
  <div class="proxy-panel form">
    <div class="field">
      <span>{{ t('代理类型') }}</span>
      <SegmentedControl
        :model-value="mode"
        class="proxy-modes"
        :label="t('代理类型')"
        :items="modes"
        @update:model-value="select"
      />
    </div>
    <RouteTopology v-if="topologyHops.length > 2 || (mode === 'jump' && selected.length > 0)" :hops="topologyHops" />
    <div v-if="kind === 'global'" class="global-summary">
      <div class="summary-head">
        <span class="summary-dot" :data-active="globalActiveEndpoint ? '' : undefined" aria-hidden="true" />
        <span class="summary-title">{{ globalSummaryTitle }}</span>
      </div>
      <p class="summary-hint">
        {{
          globalActiveEndpoint && globalProxy.bypassLocal
            ? t('已开启本机与局域网直连，内网地址会自动跳过代理。')
            : t('可在「设置 → 代理」中统一配置全局代理。')
        }}
      </p>
    </div>
    <p v-else-if="kind === 'direct'" class="notice">{{ t('直接连接目标主机，不使用代理。') }}</p>
    <template v-else-if="kind === 'node'">
      <span v-if="missingBoundNode" class="warning" role="alert">
        {{ t('当前绑定的代理节点已不存在，请重新选择') }}
      </span>
      <p v-if="!proxyNodes.length" class="notice">
        {{ t('尚未导入代理节点，请先在「设置 → 代理 → 代理节点」中导入分享链接或添加订阅。') }}
      </p>
      <div v-else class="node-picker">
          <div class="node-filter">
            <div class="search-box">
              <Search :size="14" class="search-icon" aria-hidden="true" />
              <input
                v-model="nodeSearch"
                type="text"
                class="search-input"
                spellcheck="false"
                :placeholder="t('搜索节点名称、地址或协议')"
                :aria-label="t('搜索节点名称、地址或协议')"
              />
              <button
                v-if="nodeSearch"
                type="button"
                class="search-clear"
                :aria-label="t('清除搜索')"
                @click="nodeSearch = ''"
              >
                <X :size="13" aria-hidden="true" />
              </button>
            </div>
            <AppSelect
              v-if="proxySubscriptions.length > 0"
              v-model="nodeSource"
              class="source-select"
              :label="t('节点来源')"
              :items="sourceOptions"
              hide-label
              compact
            />
          </div>
          <div v-if="!filteredNodes.length" class="empty-match">
            {{ t('没有匹配的代理节点') }}
          </div>
          <div v-else class="node-list" role="radiogroup" :aria-label="t('选择代理节点')">
              <div
                v-for="node in filteredNodes"
                :key="node.id"
                class="node-row"
                :class="{ active: nodeId === node.id }"
              >
                <button
                  type="button"
                  role="radio"
                  class="node-main"
                  :aria-checked="nodeId === node.id"
                  @click="chooseNode(node)"
                >
                  <span class="radio-mark" :class="{ checked: nodeId === node.id }" aria-hidden="true">
                    <Check v-if="nodeId === node.id" :size="11" :stroke-width="2.6" />
                  </span>
                  <span class="node-copy">
                    <span class="node-title-line">
                      <span class="node-name truncate">{{ node.name }}</span>
                      <span class="proto-tag">{{ formatProtocolLabel(node.protocol) }}</span>
                      <span v-if="node.activeCore" class="core-tag" :data-core="node.activeCore">
                        {{ formatCoreLabel(node.activeCore) }}
                      </span>
                    </span>
                    <span class="node-meta truncate">
                      {{ formatEndpoint(node) }}
                      <template
                        v-if="
                          effectiveNodeSource === 'all' &&
                          node.subscriptionId &&
                          subscriptionNameMap.get(node.subscriptionId)
                        "
                      >
                        · {{ subscriptionNameMap.get(node.subscriptionId) }}
                      </template>
                    </span>
                  </span>
                </button>
                <AppTooltip :text="node.lastError ? message(node.lastError) : ''" :disabled="!node.lastError">
                  <button
                    type="button"
                    class="latency-pill"
                    :data-tone="testingIds.has(node.id) ? 'testing' : latencyTone(node.latencyMs)"
                    :disabled="testingIds.has(node.id)"
                    @click="testNode(node)"
                  >
                    <LoaderCircle v-if="testingIds.has(node.id)" :size="12" class="spin" aria-hidden="true" />
                    <span v-else>{{ latencyLabel(node) }}</span>
                  </button>
                </AppTooltip>
              </div>
            </div>
      </div>
      <span v-if="issue === 'node'" class="warning" role="alert">{{ t('请选择一个代理节点') }}</span>
    </template>
    <template v-else-if="kind === 'jump'">
      <p v-if="!candidates.length" class="notice">{{ t('请先在主机库添加可用的跳板机。') }}</p>
      <JumpPicker
        v-else
        :hosts="candidates"
        :all-hosts="hosts"
        :current-id="initial.id"
        v-model="selected"
        @update:model-value="issue = ''"
      />
      <span v-if="issue === 'jump'" class="warning" role="alert">{{ t('请选择跳板机') }}</span>
      <span v-else-if="issue === 'cycle'" class="warning" role="alert">{{ t('跳板机配置存在循环引用') }}</span>
      <span v-else-if="issue === 'duplicate'" class="warning" role="alert">{{ t('跳板链中不能包含重复的跳板机') }}</span>
      <span v-else-if="issue === 'limit'" class="warning" role="alert">{{ t('跳板链最多支持 8 级') }}</span>
      <span v-else-if="issue === 'missing'" class="warning" role="alert">{{ t('跳板机已不存在，请重新选择') }}</span>
    </template>
    <div v-else class="fields">
      <div class="endpoint-row">
        <AppSelect
          :model-value="manualProtocol"
          :label="t('协议')"
          :items="protocolOptions"
          @update:model-value="selectProtocol"
        />
        <EndpointFields ref="endpoint" :label="t('代理地址')" v-model:address="address" v-model:port="port" />
      </div>
      <label>
        {{ t('代理用户名') }}
        <input
          v-model.trim="user"
          maxlength="255"
          spellcheck="false"
          :placeholder="t('无需认证时留空')"
          :aria-invalid="issue === 'user'"
          @input="issue = ''"
        />
        <span v-if="issue === 'user'" class="warning" role="alert">{{ t('请输入有效的代理用户名') }}</span>
      </label>
    </div>
  </div>
</template>

<style scoped>
.proxy-panel {
  display: flex;
  flex-direction: column;
}
.proxy-panel > .field,
.proxy-panel > .warning,
.notice,
.global-summary {
  flex: none;
}
.proxy-modes {
  max-width: 100%;
  overflow-x: auto;
  scrollbar-width: none;
}
.proxy-modes::-webkit-scrollbar {
  display: none;
}
.proxy-modes :deep(.segment) {
  padding-inline: 8px;
  gap: 4px;
  font-size: 12.5px;
}
.notice {
  font-size: 13px;
  color: var(--muted);
  overflow-wrap: anywhere;
}
.global-summary {
  display: grid;
  gap: 4px;
  padding: 12px 14px;
  border-radius: 10px;
  background: var(--group-surface);
}
.summary-head {
  display: flex;
  align-items: center;
  gap: 8px;
}
.summary-dot {
  flex: none;
  width: 7px;
  height: 7px;
  border-radius: 999px;
  background: var(--muted);
}
.summary-dot[data-active] {
  background: var(--status-connected);
}
.summary-title {
  color: var(--ink);
  font-size: 13px;
  font-weight: 500;
  overflow-wrap: anywhere;
}
.summary-hint {
  margin: 0;
  padding-inline-start: 15px;
  color: var(--muted);
  font-size: 12px;
  line-height: 1.45;
}
.node-picker {
  display: flex;
  flex-direction: column;
  border-radius: 10px;
  background: var(--group-surface);
  overflow: hidden;
}
.node-filter {
  flex: none;
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 10px 12px;
  border-bottom: 1px solid var(--group-divider);
}
.search-box {
  position: relative;
  flex: 1;
  min-width: 0;
  display: flex;
  align-items: center;
}
.search-icon {
  position: absolute;
  left: 10px;
  color: var(--muted);
  pointer-events: none;
}
.search-input {
  width: 100%;
  height: 32px;
  padding: 0 28px 0 30px;
  border: 1px solid var(--input-border);
  border-radius: 7px;
  background: var(--field-surface);
  color: var(--ink);
  font-size: 13px;
}
.search-input:focus-visible {
  outline: none;
  border-color: var(--accent);
  box-shadow: var(--focus-ring);
}
.search-clear {
  position: absolute;
  right: 5px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 22px;
  height: 22px;
  border-radius: 5px;
  color: var(--muted);
}
.search-clear:hover {
  background: var(--hover);
  color: var(--ink);
}
.source-select {
  width: 168px;
  flex: none;
}
.empty-match {
  padding: 20px 14px;
  text-align: center;
  color: var(--muted);
  font-size: 12.5px;
}
.node-list {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
}
.node-row {
  position: relative;
  display: flex;
  align-items: center;
  gap: 8px;
  padding-inline-end: 12px;
}
.node-row:not(.active):hover {
  background: var(--hover);
}
.node-row + .node-row::before {
  content: '';
  position: absolute;
  top: 0;
  left: 14px;
  right: 14px;
  height: 0;
  border-top: 1px solid var(--group-divider);
  pointer-events: none;
}
.node-row.active {
  background: var(--accent-soft);
}
.node-main {
  flex: 1;
  min-width: 0;
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 9px 6px 9px 14px;
  text-align: left;
}
.radio-mark {
  flex: none;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 16px;
  height: 16px;
  border-radius: 999px;
  border: 1.5px solid var(--border);
  color: var(--accent-ink);
}
.radio-mark.checked {
  border-color: var(--accent-fill);
  background: var(--accent-fill);
}
.node-copy {
  flex: 1;
  min-width: 0;
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 2px;
}
.node-title-line {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
}
.node-name {
  color: var(--ink);
  font-size: 13.5px;
  font-weight: 500;
  line-height: 1.3;
}
.node-row.active .node-name {
  color: var(--accent);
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
.node-meta {
  color: var(--muted);
  font-family: var(--mono);
  font-size: 11.5px;
  line-height: 1.35;
}
.latency-pill {
  flex: none;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 56px;
  height: 26px;
  padding: 0 8px;
  border-radius: 6px;
  background: var(--hover);
  color: var(--muted);
  font-size: 12px;
  font-weight: 500;
  font-variant-numeric: tabular-nums;
}
.latency-pill:enabled:hover {
  background: var(--highlight);
  color: var(--ink);
}
.latency-pill[data-tone='good'] {
  color: var(--status-connected);
}
.latency-pill[data-tone='warn'] {
  color: var(--favorite);
}
.latency-pill[data-tone='bad'] {
  color: var(--error);
}
.spin {
  animation: spin 0.9s linear infinite;
}
@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}
.fields {
  display: grid;
  gap: var(--field-gap);
  align-content: start;
}
.endpoint-row {
  display: grid;
  grid-template-columns: 118px minmax(0, 1fr);
  gap: 12px;
  align-items: start;
}
</style>
