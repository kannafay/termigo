<script setup lang="ts">
import { computed, onBeforeUnmount, shallowRef, watch } from 'vue'
import { ArrowRight, Network, Plus, Trash2 } from 'lucide-vue-next'
import { t } from '../i18n.ts'
import { Hosts, message, Sessions, type Forward, type Host, type LiveForward } from '../desktop'
import { formatPreviewBytes } from '../composables/filePreview'
import { toast } from '../toast'
import AppCheckbox from './ui/AppCheckbox.vue'
import AppDialog from './ui/AppDialog.vue'
import AppSwitch from './ui/AppSwitch.vue'
import AppTooltip from './ui/AppTooltip.vue'
import SegmentedControl from './ui/SegmentedControl.vue'

const props = defineProps<{
  open: boolean
  sessionId: string
  host: Host | null
}>()

const emit = defineEmits<{
  close: []
  hostsUpdated: [hosts: Host[]]
  activeCount: [count: number]
}>()

const rules = shallowRef<LiveForward[]>([])
const loading = shallowRef(false)
const busy = shallowRef(false)
const errorText = shallowRef('')

const direction = shallowRef<'local' | 'remote' | 'dynamic'>('local')
const listenPort = shallowRef('')
const targetAddress = shallowRef('127.0.0.1')
const targetPort = shallowRef('')
const saveToHost = shallowRef(false)
let pollTimer: ReturnType<typeof setInterval> | undefined

const directionItems = computed(() => [
  { value: 'local', label: t('本地 (-L)') },
  { value: 'remote', label: t('远程 (-R)') },
  { value: 'dynamic', label: t('动态 (-D)') },
])

function directionBadge(dir: string) {
  if (dir === 'remote') return '-R'
  if (dir === 'dynamic') return '-D'
  return '-L'
}

function stopPolling() {
  if (pollTimer !== undefined) {
    clearInterval(pollTimer)
    pollTimer = undefined
  }
}

async function refresh(silent = false) {
  const sid = props.sessionId
  if (!sid) {
    rules.value = []
    emit('activeCount', 0)
    return
  }
  if (!silent) loading.value = true
  try {
    const list = (await Sessions.ListForwards(sid)) ?? []
    if (sid !== props.sessionId) return
    rules.value = list
    emit('activeCount', list.filter((item) => item.status === 'active').length)
    if (!silent) errorText.value = ''
  } catch (e) {
    if (!silent) errorText.value = message(e)
  } finally {
    if (!silent) loading.value = false
  }
}

watch(
  () => [props.open, props.sessionId] as const,
  ([open, sid]) => {
    stopPolling()
    if (!open || !sid) {
      errorText.value = ''
      return
    }
    void refresh(false)
    pollTimer = setInterval(() => void refresh(true), 2000)
  },
  { immediate: true },
)

onBeforeUnmount(stopPolling)

function parsePort(raw: string): number {
  const n = Number(raw.trim())
  return Number.isInteger(n) && n >= 1 && n <= 65535 ? n : 0
}

async function addRule() {
  if (busy.value || !props.sessionId) return
  const lp = parsePort(listenPort.value)
  if (!lp) {
    errorText.value = t('端口须在 1 到 65535 之间')
    return
  }
  const dir = direction.value
  let addr = ''
  let tp = 0
  if (dir !== 'dynamic') {
    addr = targetAddress.value.trim()
    tp = parsePort(targetPort.value)
    if (!addr) {
      errorText.value = t('请输入目标地址')
      return
    }
    if (!tp) {
      errorText.value = t('端口须在 1 到 65535 之间')
      return
    }
  }
  const rule: Forward = {
    direction: dir,
    listenPort: lp,
    address: addr,
    port: tp,
    disabled: false,
  }
  busy.value = true
  errorText.value = ''
  try {
    await Sessions.AddForward(props.sessionId, rule)
    if (saveToHost.value && props.host?.id) {
      const updatedHost: Host = {
        ...props.host,
        forwards: [...(props.host.forwards ?? []), rule],
      }
      const nextHosts = await Hosts.Save(updatedHost)
      emit('hostsUpdated', nextHosts ?? [])
    }
    listenPort.value = ''
    targetPort.value = ''
    saveToHost.value = false
    await refresh(true)
    toast.success(t('已添加并启动端口转发'))
  } catch (e) {
    errorText.value = message(e)
  } finally {
    busy.value = false
  }
}

async function toggleRule(item: LiveForward, active: boolean) {
  if (busy.value || !props.sessionId) return
  busy.value = true
  errorText.value = ''
  try {
    await Sessions.ToggleForward(props.sessionId, item.id, active)
    await refresh(true)
  } catch (e) {
    errorText.value = message(e)
    await refresh(true)
  } finally {
    busy.value = false
  }
}

async function removeRule(item: LiveForward) {
  if (busy.value || !props.sessionId) return
  busy.value = true
  errorText.value = ''
  try {
    await Sessions.RemoveForward(props.sessionId, item.id)
    await refresh(true)
  } catch (e) {
    errorText.value = message(e)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <AppDialog
    :open="open"
    :title="t('端口转发')"
    :icon="Network"
    :width="620"
    :busy="busy"
    :error="errorText"
    @close="emit('close')"
  >
    <div class="forwards-shell">
      <div class="rules-list">
        <p v-if="loading && !rules.length" class="empty-note">{{ t('正在读取…') }}</p>
        <p v-else-if="!rules.length" class="empty-note">{{ t('当前会话暂无端口转发') }}</p>
        <div v-for="item in rules" :key="item.id" class="rule-row">
          <div class="rule-main">
            <div class="rule-top">
              <span class="status-dot" :data-status="item.status" aria-hidden="true" />
              <span class="dir-chip">{{ directionBadge(item.direction) }}</span>
              <span class="endpoint truncate">
                <template v-if="item.direction === 'dynamic'">
                  SOCKS5 127.0.0.1:{{ item.listenPort }}
                </template>
                <template v-else>
                  127.0.0.1:{{ item.listenPort }}
                  <ArrowRight :size="12" class="arrow" aria-hidden="true" />
                  {{ item.address }}:{{ item.port }}
                </template>
              </span>
            </div>
            <div class="rule-stats">
              <span v-if="item.status === 'error' && item.error" class="rule-err truncate">{{ item.error }}</span>
              <template v-else>
                <span>{{ t('活动 {0}', item.activeConns) }}</span>
                <span>{{ t('累计 {0}', item.totalConns) }}</span>
                <span>↓ {{ formatPreviewBytes(item.bytesIn) }}</span>
                <span>↑ {{ formatPreviewBytes(item.bytesOut) }}</span>
              </template>
            </div>
          </div>
          <div class="rule-actions">
            <AppSwitch
              :model-value="item.status === 'active'"
              :disabled="busy"
              :aria-label="t('切换端口转发状态')"
              @update:model-value="(val) => toggleRule(item, val)"
            />
            <AppTooltip :text="t('移除')">
              <button
                type="button"
                class="icon-btn danger-btn"
                :disabled="busy"
                :aria-label="t('移除')"
                @click="removeRule(item)"
              >
                <Trash2 :size="14" />
              </button>
            </AppTooltip>
          </div>
        </div>
      </div>

      <form class="add-card" @submit.prevent="addRule">
        <div class="add-head">
          <SegmentedControl
            v-model="direction"
            :label="t('转发类型')"
            :items="directionItems"
            fit
          />
        </div>
        <div class="add-grid" :class="{ dynamic: direction === 'dynamic' }">
          <input
            v-model="listenPort"
            class="field-input"
            type="text"
            inputmode="numeric"
            maxlength="5"
            :placeholder="t('监听端口')"
            :aria-label="t('监听端口')"
          />
          <template v-if="direction !== 'dynamic'">
            <input
              v-model="targetAddress"
              class="field-input"
              type="text"
              :placeholder="t('目标地址')"
              :aria-label="t('目标地址')"
            />
            <input
              v-model="targetPort"
              class="field-input"
              type="text"
              inputmode="numeric"
              maxlength="5"
              :placeholder="t('目标端口')"
              :aria-label="t('目标端口')"
            />
          </template>
          <button type="submit" class="button primary add-btn" :disabled="busy">
            <Plus :size="14" aria-hidden="true" />
            {{ t('添加') }}
          </button>
        </div>
        <label v-if="host?.id" class="save-check">
          <AppCheckbox v-model="saveToHost" />
          <span>{{ t('同时保存到主机配置') }}</span>
        </label>
      </form>
    </div>
  </AppDialog>
</template>

<style scoped>
.forwards-shell {
  display: flex;
  flex-direction: column;
  gap: 14px;
}
.rules-list {
  display: flex;
  flex-direction: column;
  border-radius: 10px;
  background: var(--group-surface);
  overflow: hidden;
}
.empty-note {
  padding: 22px 14px;
  text-align: center;
  color: var(--muted);
  font-size: 13px;
}
.rule-row {
  position: relative;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 10px 14px;
}
.rule-row + .rule-row::before {
  content: '';
  position: absolute;
  top: 0;
  left: 14px;
  right: 14px;
  border-top: 1px solid var(--group-divider);
}
.rule-main {
  min-width: 0;
  flex: 1;
  display: flex;
  flex-direction: column;
  gap: 3px;
}
.rule-top {
  display: flex;
  align-items: center;
  gap: 7px;
  min-width: 0;
}
.status-dot {
  flex: none;
  width: 7px;
  height: 7px;
  border-radius: 999px;
  background: var(--muted);
}
.status-dot[data-status='active'] {
  background: var(--status-connected);
}
.status-dot[data-status='error'] {
  background: var(--error);
}
.dir-chip {
  flex: none;
  padding: 1px 6px;
  border-radius: 5px;
  background: var(--accent-soft);
  color: var(--accent);
  font: 11px/1.3 var(--mono);
  font-weight: 600;
}
.endpoint {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font: 12.5px/1.3 var(--mono);
  color: var(--ink);
  min-width: 0;
}
.arrow {
  flex: none;
  color: var(--muted);
}
.rule-stats {
  display: flex;
  align-items: center;
  gap: 12px;
  padding-left: 14px;
  font-size: 11.5px;
  color: var(--muted);
  font-variant-numeric: tabular-nums;
}
.rule-err {
  color: var(--error);
}
.rule-actions {
  flex: none;
  display: inline-flex;
  align-items: center;
  gap: 8px;
}
.danger-btn:hover {
  color: var(--error);
}
.add-card {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 12px 14px;
  border-radius: 10px;
  background: var(--group-surface);
}
.add-head {
  display: flex;
  align-items: center;
}
.add-grid {
  display: grid;
  grid-template-columns: 92px minmax(0, 1fr) 92px auto;
  gap: 8px;
}
.add-grid.dynamic {
  grid-template-columns: minmax(0, 1fr) auto;
}
.field-input {
  height: var(--control-height-sm);
  padding: 0 10px;
  border: 1px solid var(--input-border);
  border-radius: var(--control-radius-sm);
  background: var(--field-surface);
  color: var(--ink);
  font: 13px/1.2 var(--mono);
  min-width: 0;
}
.field-input:focus {
  border-color: var(--accent);
  box-shadow: var(--focus-ring);
  outline: none;
}
.add-btn {
  height: var(--control-height-sm);
  padding: 0 12px;
}
.save-check {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  font-size: 12.5px;
  color: var(--label);
  cursor: pointer;
  width: fit-content;
}
</style>
