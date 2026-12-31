<script setup lang="ts">
import { t } from '../i18n.ts'
import { computed, ref, shallowRef, useTemplateRef } from 'vue'
import {
  Activity,
  Check,
  ClipboardPaste,
  FileCode2,
  FileUp,
  Link2,
  LoaderCircle,
  Plus,
  RefreshCw,
  Search,
  Trash2,
  X,
} from 'lucide-vue-next'
import { message, type ProxyNode, type ProxySubscription } from '../desktop'
import {
  addProxySubscription,
  clearManualProxyNodes,
  deleteProxyNode,
  deleteProxySubscription,
  filterProxyNodes,
  formatCoreLabel,
  formatProtocolLabel,
  importProxyNodes,
  importProxySubscriptionFile,
  latencyTone,
  proxyNodes,
  proxySubscriptions,
  refreshProxySubscription,
  replaceProxySubscriptionFile,
  testProxyNode,
  testProxyNodes,
} from '../proxy'
import { toast } from '../toast'
import AppCheckbox from './ui/AppCheckbox.vue'
import AppDialog from './ui/AppDialog.vue'
import AppSelect, { type SelectOption } from './ui/AppSelect.vue'
import AppTooltip from './ui/AppTooltip.vue'
import ConfirmDialog from './ui/ConfirmDialog.vue'
import ScrollArea from './ui/ScrollArea.vue'
import SegmentedControl from './ui/SegmentedControl.vue'

const props = defineProps<{
  activeNodeId: string
  busy?: boolean
}>()
const emit = defineEmits<{
  select: [node: ProxyNode]
}>()

const activeTab = shallowRef<'nodes' | 'subs'>('nodes')
const source = shallowRef('all')
const search = shallowRef('')
const batchTesting = shallowRef(false)
const testingIds = ref<Set<string>>(new Set())
const refreshingSubIds = ref<Set<string>>(new Set())
const deletingNodeIds = ref<Set<string>>(new Set())
const clearingManual = shallowRef(false)

const panelTabs = computed(() => [
  {
    value: 'nodes',
    label: proxyNodes.value.length ? `${t('代理节点')} (${proxyNodes.value.length})` : t('代理节点'),
  },
  {
    value: 'subs',
    label: proxySubscriptions.value.length ? `${t('订阅与配置')} (${proxySubscriptions.value.length})` : t('订阅与配置'),
  },
])

// Paste import dialog
const importOpen = shallowRef(false)
const importText = shallowRef('')
const importing = shallowRef(false)
const importError = shallowRef('')

// Add subscription dialog
const MAX_CONFIG_FILE_BYTES = 10 * 1024 * 1024
const subOpen = shallowRef(false)
const subMode = shallowRef<'url' | 'file'>('url')
const subName = shallowRef('')
const subUrl = shallowRef('')
const subUseProxy = shallowRef(false)
const subFile = shallowRef<{ name: string; size: number; content: string } | null>(null)
const subDragging = shallowRef(false)
const subSaving = shallowRef(false)
const subError = shallowRef('')
const subFileInput = useTemplateRef('subFileInput')
const replaceFileInput = useTemplateRef('replaceFileInput')
const replacingSub = shallowRef<ProxySubscription | null>(null)

const subModes = [
  { value: 'url', get label() { return t('远程链接') }, icon: Link2 },
  { value: 'file', get label() { return t('本地文件') }, icon: FileCode2 },
] as const

// Delete subscription confirmation
const deletingSub = shallowRef<ProxySubscription>()
const deletingSubView = computed<ProxySubscription | undefined>((prev) => deletingSub.value ?? prev)
const deletingSubBusy = shallowRef(false)

const subscriptionNameMap = computed(() => new Map(proxySubscriptions.value.map((item) => [item.id, item.name])))

const manualCount = computed(() => proxyNodes.value.filter((item) => !item.subscriptionId).length)

const sourceOptions = computed<SelectOption[]>(() => {
  const options: SelectOption[] = [
    { value: 'all', label: t('全部来源 ({0})', proxyNodes.value.length) },
  ]
  if (manualCount.value > 0 || proxySubscriptions.value.length > 0) {
    options.push({ value: 'manual', label: t('手动导入 ({0})', manualCount.value) })
  }
  for (const sub of proxySubscriptions.value) {
    options.push({ value: sub.id, label: `${sub.name} (${sub.nodeCount})` })
  }
  return options
})

const effectiveSource = computed(() => {
  if (source.value === 'all' || source.value === 'manual') return source.value
  return subscriptionNameMap.value.has(source.value) ? source.value : 'all'
})

const filteredNodes = computed(() =>
  filterProxyNodes(proxyNodes.value, {
    source: effectiveSource.value,
    query: search.value,
  }),
)

function openImport() {
  importText.value = ''
  importError.value = ''
  importOpen.value = true
}

function closeImport() {
  if (importing.value) return
  importOpen.value = false
  importError.value = ''
}

async function submitImport() {
  if (importing.value) return
  if (!importText.value.trim()) {
    importError.value = t('请输入分享链接或 Clash 配置内容')
    return
  }
  importing.value = true
  importError.value = ''
  try {
    const res = await importProxyNodes(importText.value)
    importOpen.value = false
    importText.value = ''
    activeTab.value = 'nodes'
    if (res.skipped > 0) {
      toast.success(t('已导入 {0} 个节点，跳过 {1} 个无效项', res.added, res.skipped))
    } else {
      toast.success(t('已导入 {0} 个节点', res.added))
    }
  } catch (e) {
    importError.value = message(e)
  } finally {
    importing.value = false
  }
}

function openAddSubscription(initialMode: 'url' | 'file' = 'url') {
  subMode.value = initialMode
  subName.value = ''
  subUrl.value = ''
  subUseProxy.value = false
  subFile.value = null
  subDragging.value = false
  subError.value = ''
  subOpen.value = true
}

function closeAddSubscription() {
  if (subSaving.value) return
  subOpen.value = false
  subFile.value = null
  subDragging.value = false
  subError.value = ''
}

function formatFileSize(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  return `${(bytes / (1024 * 1024)).toFixed(2)} MB`
}

async function readPickedConfigFile(file: File): Promise<{ name: string; size: number; content: string } | null> {
  if (file.size > MAX_CONFIG_FILE_BYTES) {
    subError.value = t('订阅或节点内容过大 (上限 10 MiB)')
    return null
  }
  let content: string
  try {
    content = await file.text()
  } catch (e) {
    subError.value = message(e)
    return null
  }
  if (!content.trim()) {
    subError.value = t('所选配置文件内容为空')
    return null
  }
  return { name: file.name, size: file.size, content }
}

async function onSubFilePick(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file) return
  subError.value = ''
  const parsed = await readPickedConfigFile(file)
  if (parsed) subFile.value = parsed
}

async function onSubFileDrop(event: DragEvent) {
  subDragging.value = false
  const file = event.dataTransfer?.files?.[0]
  if (!file) return
  subError.value = ''
  const parsed = await readPickedConfigFile(file)
  if (parsed) subFile.value = parsed
}

async function submitSubscription() {
  if (subSaving.value) return
  if (subMode.value === 'file') {
    if (!subFile.value) {
      subError.value = t('请先选择本地配置文件')
      return
    }
    subSaving.value = true
    subError.value = ''
    try {
      const res = await importProxySubscriptionFile(
        subName.value.trim(),
        subFile.value.name,
        subFile.value.content,
      )
      subOpen.value = false
      subName.value = ''
      subFile.value = null
      activeTab.value = 'subs'
      if (res.skipped > 0) {
        toast.success(t('已导入配置，新增 {0} 个节点，跳过 {1} 个无效项', res.added, res.skipped))
      } else {
        toast.success(t('已导入配置，新增 {0} 个节点', res.added))
      }
    } catch (e) {
      subError.value = message(e)
    } finally {
      subSaving.value = false
    }
    return
  }

  if (!subUrl.value.trim()) {
    subError.value = t('请输入有效的订阅链接')
    return
  }
  subSaving.value = true
  subError.value = ''
  try {
    const res = await addProxySubscription(subName.value.trim(), subUrl.value.trim(), subUseProxy.value)
    subOpen.value = false
    subName.value = ''
    subUrl.value = ''
    activeTab.value = 'subs'
    if (res.skipped > 0) {
      toast.success(t('已添加订阅，导入 {0} 个节点，跳过 {1} 个无效项', res.added, res.skipped))
    } else {
      toast.success(t('已添加订阅，导入 {0} 个节点', res.added))
    }
  } catch (e) {
    subError.value = message(e)
  } finally {
    subSaving.value = false
  }
}

function inspectSub(sub: ProxySubscription) {
  source.value = sub.id
  search.value = ''
  activeTab.value = 'nodes'
}

function startReplaceSubFile(sub: ProxySubscription) {
  if (refreshingSubIds.value.has(sub.id)) return
  replacingSub.value = sub
  replaceFileInput.value?.click()
}

async function onReplaceSubFilePick(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  const sub = replacingSub.value
  replacingSub.value = null
  if (!file || !sub) return
  if (file.size > MAX_CONFIG_FILE_BYTES) {
    toast.error(t('订阅或节点内容过大 (上限 10 MiB)'))
    return
  }
  const next = new Set(refreshingSubIds.value)
  next.add(sub.id)
  refreshingSubIds.value = next
  try {
    const raw = await file.text()
    const res = await replaceProxySubscriptionFile(sub.id, file.name, raw)
    toast.success(t('已更新「{0}」，共 {1} 个节点', res.subscription.name, res.added))
  } catch (e) {
    toast.error(message(e))
  } finally {
    const after = new Set(refreshingSubIds.value)
    after.delete(sub.id)
    refreshingSubIds.value = after
  }
}

async function refreshSub(sub: ProxySubscription) {
  if (refreshingSubIds.value.has(sub.id)) return
  const next = new Set(refreshingSubIds.value)
  next.add(sub.id)
  refreshingSubIds.value = next
  try {
    const res = await refreshProxySubscription(sub.id)
    toast.success(t('已更新「{0}」，共 {1} 个节点', res.subscription.name, res.added))
  } catch (e) {
    toast.error(message(e))
  } finally {
    const after = new Set(refreshingSubIds.value)
    after.delete(sub.id)
    refreshingSubIds.value = after
  }
}

async function confirmDeleteSub() {
  const sub = deletingSub.value
  if (!sub || deletingSubBusy.value) return
  deletingSubBusy.value = true
  try {
    await deleteProxySubscription(sub.id)
    if (source.value === sub.id) source.value = 'all'
    deletingSub.value = undefined
    toast.success(t('已删除订阅「{0}」', sub.name))
  } catch (e) {
    toast.error(message(e))
  } finally {
    deletingSubBusy.value = false
  }
}

async function removeNode(node: ProxyNode) {
  if (props.busy || deletingNodeIds.value.has(node.id) || clearingManual.value) return
  const next = new Set(deletingNodeIds.value)
  next.add(node.id)
  deletingNodeIds.value = next
  try {
    await deleteProxyNode(node.id)
    toast.success(t('已删除节点「{0}」', node.name))
  } catch (e) {
    toast.error(message(e))
  } finally {
    const after = new Set(deletingNodeIds.value)
    after.delete(node.id)
    deletingNodeIds.value = after
  }
}

async function removeAllManual() {
  if (props.busy || clearingManual.value || manualCount.value === 0) return
  clearingManual.value = true
  try {
    await clearManualProxyNodes()
    toast.success(t('已清空手动导入节点'))
  } catch (e) {
    toast.error(message(e))
  } finally {
    clearingManual.value = false
  }
}

async function testSingle(node: ProxyNode) {
  if (testingIds.value.has(node.id) || batchTesting.value) return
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

async function testVisible() {
  if (batchTesting.value || !filteredNodes.value.length) return
  const ids = filteredNodes.value.map((item) => item.id).filter((id) => !testingIds.value.has(id))
  if (!ids.length) return
  const batchSet = new Set(ids)
  batchTesting.value = true
  testingIds.value = new Set([...testingIds.value, ...ids])
  try {
    const results = await testProxyNodes(ids)
    const ok = results.filter((item) => item.latencyMs > 0).length
    toast.success(t('测速完成：{0} / {1} 个节点可用', ok, results.length))
  } catch (e) {
    toast.error(message(e))
  } finally {
    batchTesting.value = false
    const remaining = new Set(testingIds.value)
    for (const id of batchSet) remaining.delete(id)
    testingIds.value = remaining
  }
}

function formatUpdatedAt(iso?: string): string {
  if (!iso) return ''
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) return ''
  const diffMs = Date.now() - date.getTime()
  if (diffMs < 60_000) return t('刚刚更新')
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}`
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

defineExpose({ openImport, openAddSubscription })
</script>

<template>
  <div class="nodes-panel">
    <section class="pref-section">
      <div class="tabs-head">
        <SegmentedControl
          :model-value="activeTab"
          class="panel-tabs"
          :label="t('节点与订阅')"
          :items="panelTabs"
          fit
          @update:model-value="(val) => { activeTab = val === 'subs' ? 'subs' : 'nodes' }"
        />
        <div v-if="activeTab === 'nodes' && proxyNodes.length" class="head-actions">
          <button
            v-if="effectiveSource === 'manual' && manualCount > 0"
            type="button"
            class="head-action danger"
            :disabled="busy || batchTesting || clearingManual"
            @click="removeAllManual"
          >
            <Trash2 :size="13" aria-hidden="true" />
            {{ t('清空手动') }}
          </button>
          <button type="button" class="head-action" :disabled="busy" @click="openImport">
            <ClipboardPaste :size="13" aria-hidden="true" />
            {{ t('粘贴导入') }}
          </button>
          <button
            type="button"
            class="head-action"
            :disabled="busy || batchTesting || !filteredNodes.length"
            @click="testVisible"
          >
            <LoaderCircle v-if="batchTesting" :size="13" class="spin" aria-hidden="true" />
            <Activity v-else :size="13" aria-hidden="true" />
            {{ batchTesting ? t('测速中…') : t('全部测速') }}
          </button>
        </div>
        <div v-else-if="activeTab === 'subs' && proxySubscriptions.length" class="head-actions">
          <button type="button" class="head-action" :disabled="busy" @click="openAddSubscription('file')">
            <FileUp :size="13" aria-hidden="true" />
            {{ t('导入文件') }}
          </button>
          <button type="button" class="head-action" :disabled="busy" @click="openAddSubscription('url')">
            <Plus :size="13" aria-hidden="true" />
            {{ t('添加订阅') }}
          </button>
        </div>
      </div>

      <input
        ref="replaceFileInput"
        type="file"
        accept=".yaml,.yml,.json,.txt,.conf,text/plain,application/json"
        hidden
        @change="onReplaceSubFilePick"
      />

      <div class="pref-card">
        <template v-if="activeTab === 'nodes'">
          <div v-if="!proxyNodes.length" class="empty-row">
            <p class="empty-copy">{{ t('支持粘贴 vless、vmess、trojan、ss、hy2、tuic 等分享链接或 Clash YAML') }}</p>
            <button type="button" class="button compact-btn" :disabled="busy" @click="openImport">
              <ClipboardPaste :size="14" aria-hidden="true" />
              {{ t('粘贴导入') }}
            </button>
          </div>
          <template v-else>
            <div class="filter-bar">
              <div class="search-box">
                <Search :size="14" class="search-icon" aria-hidden="true" />
                <input
                  v-model="search"
                  type="text"
                  class="search-input"
                  spellcheck="false"
                  :placeholder="t('搜索节点名称、地址或协议')"
                  :aria-label="t('搜索节点名称、地址或协议')"
                />
                <button
                  v-if="search"
                  type="button"
                  class="search-clear"
                  :aria-label="t('清除搜索')"
                  @click="search = ''"
                >
                  <X :size="13" aria-hidden="true" />
                </button>
              </div>
              <AppSelect
                v-if="proxySubscriptions.length > 0"
                v-model="source"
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
            <ScrollArea v-else class="nodes-scroll" fade padding="0">
              <div class="nodes-list" role="list">
                <div
                  v-for="node in filteredNodes"
                  :key="node.id"
                  class="node-row"
                  :class="{ active: activeNodeId === node.id }"
                  role="listitem"
                >
                  <button
                    type="button"
                    class="node-main"
                    :aria-pressed="activeNodeId === node.id"
                    :disabled="busy"
                    @click="emit('select', node)"
                  >
                    <span class="radio-mark" :class="{ checked: activeNodeId === node.id }" aria-hidden="true">
                      <Check v-if="activeNodeId === node.id" :size="11" :stroke-width="2.6" />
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
                        <template v-if="effectiveSource === 'all' && node.subscriptionId && subscriptionNameMap.get(node.subscriptionId)">
                          · {{ subscriptionNameMap.get(node.subscriptionId) }}
                        </template>
                      </span>
                    </span>
                  </button>
                  <div class="row-actions">
                    <AppTooltip :text="node.lastError ? message(node.lastError) : ''" :disabled="!node.lastError">
                      <button
                        type="button"
                        class="latency-pill"
                        :data-tone="testingIds.has(node.id) ? 'testing' : latencyTone(node.latencyMs)"
                        :disabled="testingIds.has(node.id) || batchTesting"
                        @click="testSingle(node)"
                      >
                        <LoaderCircle v-if="testingIds.has(node.id)" :size="12" class="spin" aria-hidden="true" />
                        <span v-else>{{ latencyLabel(node) }}</span>
                      </button>
                    </AppTooltip>
                    <AppTooltip :text="t('删除节点')">
                      <button
                        type="button"
                        class="icon-btn danger"
                        :aria-label="t('删除节点')"
                        :disabled="busy || testingIds.has(node.id) || deletingNodeIds.has(node.id) || clearingManual"
                        @click="removeNode(node)"
                      >
                        <Trash2 :size="14" aria-hidden="true" />
                      </button>
                    </AppTooltip>
                  </div>
                </div>
              </div>
            </ScrollArea>
          </template>
        </template>

        <template v-else>
          <div v-if="!proxySubscriptions.length" class="empty-row">
            <p class="empty-copy">{{ t('支持远程订阅链接，或直接导入本地 Clash YAML / Xray JSON 配置文件') }}</p>
            <div class="empty-actions">
              <button type="button" class="button compact-btn" :disabled="busy" @click="openAddSubscription('file')">
                <FileUp :size="14" aria-hidden="true" />
                {{ t('导入文件') }}
              </button>
              <button type="button" class="button compact-btn" :disabled="busy" @click="openAddSubscription('url')">
                <Link2 :size="14" aria-hidden="true" />
                {{ t('添加订阅') }}
              </button>
            </div>
          </div>
          <ScrollArea v-else class="nodes-scroll" fade padding="0">
            <div class="subs-list" role="list">
              <div v-for="sub in proxySubscriptions" :key="sub.id" class="sub-row" role="listitem">
                <button
                  type="button"
                  class="sub-main"
                  :title="t('查看该订阅的节点')"
                  @click="inspectSub(sub)"
                >
                  <span class="sub-title-line">
                    <span class="sub-name truncate">{{ sub.name }}</span>
                    <span v-if="sub.kind === 'file'" class="subtle-tag">{{ t('本地文件') }}</span>
                    <span v-else-if="sub.useProxy" class="subtle-tag">{{ t('代理拉取') }}</span>
                  </span>
                  <span class="sub-meta truncate" :class="{ failed: !!sub.lastError }">
                    <template v-if="sub.lastError">{{ message(sub.lastError) }}</template>
                    <template v-else>
                      {{ t('{0} 个节点', sub.nodeCount) }}
                      <template v-if="sub.kind === 'file' && sub.fileName && sub.fileName !== sub.name">
                        · {{ sub.fileName }}
                      </template>
                      <template v-if="formatUpdatedAt(sub.updatedAt)"> · {{ formatUpdatedAt(sub.updatedAt) }}</template>
                    </template>
                  </span>
                </button>
                <div class="row-actions">
                  <AppTooltip :text="sub.kind === 'file' ? t('重新导入文件') : t('更新订阅')">
                    <button
                      type="button"
                      class="icon-btn"
                      :aria-label="sub.kind === 'file' ? t('重新导入文件') : t('更新订阅')"
                      :disabled="refreshingSubIds.has(sub.id)"
                      @click="sub.kind === 'file' ? startReplaceSubFile(sub) : refreshSub(sub)"
                    >
                      <FileUp v-if="sub.kind === 'file'" :size="14" aria-hidden="true" />
                      <RefreshCw v-else :size="14" :class="{ spin: refreshingSubIds.has(sub.id) }" aria-hidden="true" />
                    </button>
                  </AppTooltip>
                  <AppTooltip :text="t('删除订阅')">
                    <button
                      type="button"
                      class="icon-btn danger"
                      :aria-label="t('删除订阅')"
                      :disabled="refreshingSubIds.has(sub.id)"
                      @click="deletingSub = sub"
                    >
                      <Trash2 :size="14" aria-hidden="true" />
                    </button>
                  </AppTooltip>
                </div>
              </div>
            </div>
          </ScrollArea>
        </template>
      </div>
    </section>

    <AppDialog
      :open="importOpen"
      :width="480"
      :title="t('粘贴导入节点')"
      :icon="ClipboardPaste"
      :busy="importing"
      :error="importError"
      @close="closeImport"
    >
      <form class="form" novalidate autocomplete="off" @submit.prevent="submitImport">
        <label>
          {{ t('节点分享链接或 Clash 配置') }}
          <textarea
            v-model="importText"
            class="import-textarea"
            rows="7"
            spellcheck="false"
            data-autofocus
            :aria-invalid="!!importError"
            :placeholder="t('粘贴 vless://、vmess://、trojan://、ss://、hy2://、Base64 订阅或 Clash YAML')"
            @input="importError = ''"
            @keydown.ctrl.enter.prevent="submitImport"
          />
        </label>
        <p class="dialog-hint">{{ t('支持多行分享链接、Base64 订阅、Clash / Mihomo YAML 以及 Xray JSON 配置。') }}</p>
        <div class="actions">
          <button type="button" class="button" :disabled="importing" @click="closeImport">{{ t('取消') }}</button>
          <button type="submit" class="button primary" :disabled="importing || !importText.trim()">
            {{ importing ? t('导入中…') : t('导入节点') }}
          </button>
        </div>
      </form>
    </AppDialog>

    <AppDialog
      :open="subOpen"
      :width="460"
      :title="subMode === 'file' ? t('导入配置文件') : t('添加订阅')"
      :icon="subMode === 'file' ? FileCode2 : Link2"
      :busy="subSaving"
      :error="subError"
      @close="closeAddSubscription"
    >
      <form class="form" novalidate autocomplete="off" @submit.prevent="submitSubscription">
        <div class="field">
          <span>{{ t('导入方式') }}</span>
          <SegmentedControl
            :model-value="subMode"
            :fit="false"
            :label="t('导入方式')"
            :items="subModes"
            @update:model-value="(val) => { subMode = val as 'url' | 'file'; subError = '' }"
          />
        </div>
        <label>
          {{ t('配置名称') }}
          <input
            v-model.trim="subName"
            maxlength="80"
            spellcheck="false"
            :placeholder="subMode === 'file' ? t('可选，留空使用文件名') : t('可选，留空自动识别')"
          />
        </label>
        <template v-if="subMode === 'url'">
          <label>
            {{ t('订阅地址') }}
            <input
              v-model.trim="subUrl"
              type="url"
              maxlength="4096"
              spellcheck="false"
              data-autofocus
              placeholder="https://example.com/sub"
              @input="subError = ''"
            />
          </label>
          <div class="checkbox-row">
            <AppCheckbox v-model="subUseProxy" :disabled="subSaving">
              {{ t('通过当前全局代理拉取订阅') }}
            </AppCheckbox>
          </div>
        </template>
        <template v-else>
          <div class="field">
            <span>{{ t('配置文件') }}</span>
            <input
              ref="subFileInput"
              type="file"
              accept=".yaml,.yml,.json,.txt,.conf,text/plain,application/json"
              hidden
              @change="onSubFilePick"
            />
            <div
              class="file-drop"
              :class="{ dragging: subDragging, selected: !!subFile }"
              @dragover.prevent="subDragging = true"
              @dragleave.prevent="
                !($event.currentTarget as HTMLElement).contains($event.relatedTarget as Node | null) &&
                (subDragging = false)
              "
              @drop.prevent="onSubFileDrop"
            >
              <template v-if="subFile">
                <div class="file-picked">
                  <FileCode2 :size="16" class="file-picked-icon" aria-hidden="true" />
                  <div class="file-picked-copy">
                    <span class="file-picked-name truncate">{{ subFile.name }}</span>
                    <span class="file-picked-meta">{{ formatFileSize(subFile.size) }}</span>
                  </div>
                </div>
                <button
                  type="button"
                  class="button compact-btn"
                  :disabled="subSaving"
                  @click="subFileInput?.click()"
                >
                  {{ t('重新选择') }}
                </button>
              </template>
              <button
                v-else
                type="button"
                class="file-drop-trigger"
                data-autofocus
                :disabled="subSaving"
                @click="subFileInput?.click()"
              >
                <FileUp :size="18" aria-hidden="true" />
                <span class="file-drop-title">{{ t('点击选择或拖入配置文件') }}</span>
                <span class="file-drop-sub">{{ t('支持 .yaml / .yml / .json / .txt (上限 10 MiB)') }}</span>
              </button>
            </div>
          </div>
          <p class="dialog-hint">{{ t('支持 Clash / Mihomo YAML、Xray JSON 以及 v2rayN 分享链接文件。') }}</p>
        </template>
        <div class="actions">
          <button type="button" class="button" :disabled="subSaving" @click="closeAddSubscription">{{ t('取消') }}</button>
          <button
            type="submit"
            class="button primary"
            :disabled="subSaving || (subMode === 'url' ? !subUrl.trim() : !subFile)"
          >
            {{
              subMode === 'file'
                ? subSaving
                  ? t('导入中…')
                  : t('导入配置')
                : subSaving
                  ? t('拉取中…')
                  : t('添加并拉取')
            }}
          </button>
        </div>
      </form>
    </AppDialog>

    <ConfirmDialog
      :open="!!deletingSub"
      :title="t('删除订阅')"
      :description="
        deletingSubView
          ? t('删除订阅「{0}」及其包含的 {1} 个节点？此操作无法撤销。', deletingSubView.name, deletingSubView.nodeCount)
          : ''
      "
      :confirm-label="t('删除')"
      :busy="deletingSubBusy"
      @close="deletingSub = undefined"
      @confirm="confirmDeleteSub"
    />
  </div>
</template>

<style scoped>
.nodes-panel {
  display: grid;
  gap: 18px;
}
.pref-section {
  display: grid;
  gap: 8px;
}
.tabs-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 8px 12px;
  padding-inline: 0 4px;
}
.panel-tabs {
  flex: none;
}
.head-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px;
}
.head-action {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  height: 26px;
  padding: 0 8px;
  border-radius: 6px;
  color: var(--label);
  font-size: 12px;
  font-weight: 500;
}
.head-action:enabled:hover {
  background: var(--hover);
  color: var(--ink);
}
.head-action.danger:enabled:hover {
  background: var(--danger-soft);
  color: var(--error);
}
.head-action:disabled {
  opacity: 0.45;
}
.pref-card {
  border-radius: 10px;
  background: var(--group-surface);
  overflow: hidden;
}
.empty-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 10px 14px;
  min-height: 54px;
  padding: 12px 14px;
}
.empty-copy {
  margin: 0;
  flex: 1 1 220px;
  color: var(--muted);
  font-size: 12.5px;
  line-height: 1.45;
}
.empty-actions {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-shrink: 0;
}
.subs-list {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
}
.sub-row {
  position: relative;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  min-height: 50px;
  padding: 0 14px 0 0;
}
.sub-row:hover {
  background: var(--hover);
}
.sub-row + .sub-row::before,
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
.sub-main {
  min-width: 0;
  flex: 1;
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 2px;
  padding: 9px 6px 9px 14px;
  text-align: left;
}
.sub-title-line {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
}
.sub-name {
  color: var(--ink);
  font-size: 13.5px;
  font-weight: 500;
  line-height: 1.3;
}
.subtle-tag {
  flex: none;
  padding: 1px 6px;
  border-radius: 4px;
  background: var(--hover);
  color: var(--muted);
  font-size: 11px;
  line-height: 1.35;
}
.sub-meta {
  margin: 0;
  color: var(--muted);
  font-size: 12px;
  line-height: 1.35;
}
.sub-meta.failed {
  color: var(--error);
}
.filter-bar {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 10px 14px;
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
  width: 170px;
  flex: none;
}
.empty-match {
  padding: 18px 14px;
  text-align: center;
  color: var(--muted);
  font-size: 12.5px;
}
.nodes-scroll {
  max-height: none;
}
.nodes-list {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
}
.node-row {
  position: relative;
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 0 14px 0 0;
}
.node-row:not(.active):hover {
  background: var(--hover);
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
  letter-spacing: 0.02em;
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
.row-actions {
  flex: none;
  display: flex;
  align-items: center;
  gap: 4px;
}
.latency-pill {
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
.icon-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 26px;
  height: 26px;
  border-radius: 6px;
  color: var(--muted);
}
.icon-btn:enabled:hover {
  background: var(--hover);
  color: var(--ink);
}
.icon-btn.danger:enabled:hover {
  background: var(--danger-soft);
  color: var(--error);
}
.icon-btn:disabled {
  opacity: 0.45;
}
.import-textarea {
  font: 12.5px/1.55 var(--mono);
  padding: 10px 12px;
  min-height: 152px;
  max-height: 55vh;
  resize: vertical;
  overflow-wrap: anywhere;
}
.import-textarea::placeholder {
  font-family: var(--font);
  font-size: 13px;
}
.dialog-hint {
  margin: 0;
  color: var(--muted);
  font-size: 12px;
  line-height: 1.45;
}
.checkbox-row {
  display: flex;
  align-items: center;
  justify-content: flex-start;
}
.file-drop {
  border: 1px dashed var(--input-border);
  border-radius: var(--control-radius);
  background: var(--field-surface);
  transition:
    border-color 110ms var(--focus-ease),
    background-color 110ms var(--focus-ease);
}
.file-drop.dragging {
  border-style: solid;
  border-color: var(--accent);
  background: var(--accent-soft);
}
.file-drop.selected {
  border-style: solid;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 10px 12px;
}
.file-drop-trigger {
  width: 100%;
  display: grid;
  justify-items: center;
  gap: 4px;
  padding: 18px 14px;
  border-radius: inherit;
  color: var(--muted);
}
.file-drop-trigger:enabled:hover {
  background: var(--hover);
  color: var(--ink);
}
.file-drop-title {
  color: var(--ink);
  font-size: 13px;
  font-weight: 500;
}
.file-drop-sub {
  color: var(--muted);
  font-size: 12px;
}
.file-picked {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
  flex: 1;
}
.file-picked-icon {
  flex: none;
  color: var(--accent);
}
.file-picked-copy {
  display: grid;
  gap: 1px;
  min-width: 0;
}
.file-picked-name {
  color: var(--ink);
  font-size: 13px;
  font-weight: 500;
}
.file-picked-meta {
  color: var(--muted);
  font-size: 11.5px;
  font-variant-numeric: tabular-nums;
}
.spin {
  animation: spin 0.9s linear infinite;
}
@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}
@media (max-width: 560px) {
  .filter-bar {
    flex-direction: column;
    align-items: stretch;
  }
  .source-select {
    width: 100%;
  }
}
</style>
