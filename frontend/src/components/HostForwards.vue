<script setup lang="ts">
import { t } from '../i18n.ts'
import { computed, nextTick, ref, shallowRef, useId, useTemplateRef } from 'vue'
import { ArrowLeftToLine, ArrowRight, ArrowRightFromLine, Plus, Shuffle, Trash2 } from 'lucide-vue-next'
import { validHostAddress } from '../composables/useHosts'
import type { Forward } from '../desktop'
import AppSwitch from './ui/AppSwitch.vue'
import AppTooltip from './ui/AppTooltip.vue'
import SegmentedControl from './ui/SegmentedControl.vue'

const props = defineProps<{ initial?: Forward[] | null }>()
const directions = [
  { value: 'local', get label() { return t('本地转发') }, icon: ArrowRightFromLine },
  { value: 'remote', get label() { return t('远程转发') }, icon: ArrowLeftToLine },
  { value: 'dynamic', get label() { return t('动态转发') }, icon: Shuffle },
]
const form = useTemplateRef('form')
const errorId = useId()
const issue = shallowRef<{ key: number; field: keyof Forward; text: string }>()
let nextKey = 0
function draft(rule?: Forward) {
  return {
    key: ++nextKey,
    enabled: !rule?.disabled,
    direction: rule?.direction ?? 'local',
    listenPort: rule?.listenPort ?? '',
    address: rule?.address ?? '127.0.0.1',
    port: rule?.port ?? '',
  }
}
const rows = ref(props.initial?.map(draft) ?? [])
const hasRemote = computed(() => rows.value.some((r) => r.enabled && r.direction === 'remote'))
const hasDynamic = computed(() => rows.value.some((r) => r.enabled && r.direction === 'dynamic'))

async function focusRow(index: number) {
  await nextTick()
  const inputs = form.value?.querySelectorAll<HTMLInputElement>('[name=listenPort]')
  const target =
    inputs?.[index] ?? inputs?.[index - 1] ?? form.value?.querySelector<HTMLButtonElement>('.add')
  target?.focus()
}

function add() {
  rows.value.push(draft())
  void focusRow(rows.value.length - 1)
}
function remove(index: number) {
  rows.value.splice(index, 1)
  issue.value = undefined
  void focusRow(index)
}

function errorAttrs(key: number, field: keyof Forward) {
  return issue.value?.key === key && issue.value.field === field
    ? { 'aria-invalid': true, 'aria-describedby': errorId }
    : {}
}
function reject(key: number, field: keyof Forward, text: string) {
  issue.value = { key, field, text }
  return null
}
function validPort(n: number | string): n is number {
  return typeof n === 'number' && Number.isInteger(n) && n >= 1 && n <= 65535
}
function prepare() {
  const next: Forward[] = []
  const used = new Set<string>()
  for (const { key, direction, listenPort, address, port, enabled } of rows.value) {
    if (!validPort(listenPort)) return reject(key, 'listenPort', t('监听端口须在 1 到 65535 之间'))
    const side = direction === 'remote' ? 'remote' : 'local'
    const endpoint = side + ':' + listenPort
    if (enabled && used.has(endpoint)) return reject(key, 'listenPort', t('同一侧的监听端口不能重复'))
    if (enabled) used.add(endpoint)
    if (direction === 'dynamic') {
      next.push({ direction, listenPort, address: '', port: 0, disabled: !enabled })
      continue
    }
    if (!validHostAddress(address)) return reject(key, 'address', t('请输入有效的目标 IP 地址或域名'))
    if (!validPort(port)) return reject(key, 'port', t('目标端口须在 1 到 65535 之间'))
    next.push({ direction, listenPort, address, port, disabled: !enabled })
  }
  return next
}
defineExpose({ prepare })
</script>

<template>
  <div ref="form" class="form">
    <fieldset
      v-for="(rule, index) in rows"
      :key="rule.key"
      :aria-label="t('转发规则 {0}', index + 1)"
      @input="issue = undefined"
    >
      <div class="controls">
        <SegmentedControl
          v-model="rule.direction"
          :label="t('转发方向')"
          :items="directions"
          @update:model-value="issue = undefined"
        />
        <AppSwitch v-model="rule.enabled" :aria-label="t('启用规则')" @update:model-value="issue = undefined" />
        <AppTooltip :text="t('删除规则')">
          <button type="button" class="icon-btn remove" :aria-label="t('删除规则')" @click="remove(index)">
            <Trash2 :size="14" aria-hidden="true" />
          </button>
        </AppTooltip>
      </div>
      <div class="endpoints" :class="{ dynamic: rule.direction === 'dynamic' }">
        <label>
          {{ rule.direction === 'remote' ? t('远程端口') : t('本地端口') }}
          <input
            v-model.number="rule.listenPort"
            name="listenPort"
            type="number"
            min="1"
            max="65535"
            required
            :placeholder="rule.direction === 'dynamic' ? '1080' : '8080'"
            v-bind="errorAttrs(rule.key, 'listenPort')"
          />
        </label>
        <template v-if="rule.direction === 'dynamic'">
          <div class="dynamic-endpoint">
            <span>{{ t('本地 SOCKS5 代理') }}</span>
            <code>127.0.0.1:{{ rule.listenPort || 1080 }}</code>
          </div>
        </template>
        <template v-else>
          <ArrowRight :size="15" aria-hidden="true" />
          <label>
            {{ rule.direction === 'local' ? t('远程地址') : t('本地地址') }}
            <input
              v-model.trim="rule.address"
              spellcheck="false"
              maxlength="253"
              required
              :placeholder="t('IP 地址或域名')"
              v-bind="errorAttrs(rule.key, 'address')"
            />
          </label>
          <label>
            {{ t('目标端口') }}
            <input
              v-model.number="rule.port"
              type="number"
              min="1"
              max="65535"
              required
              placeholder="80"
              v-bind="errorAttrs(rule.key, 'port')"
            />
          </label>
        </template>
      </div>
      <p v-if="issue?.key === rule.key" :id="errorId" role="alert" class="warning">{{ issue.text }}</p>
    </fieldset>
    <p v-if="hasDynamic" class="notice">{{ t('动态转发在本地 127.0.0.1 监听 SOCKS5 代理，由 SSH 服务器转发连接。') }}</p>
    <p v-if="hasRemote" class="notice">{{ t('远程转发允许服务器访问本地目标。实际监听范围由服务器决定。') }}</p>
    <div :class="{ empty: !rows.length }">
      <p v-if="!rows.length">{{ t('暂无转发规则') }}</p>
      <button type="button" class="text-action add" @click="add"><Plus />{{ t('添加规则') }}</button>
    </div>
  </div>
</template>

<style scoped>
fieldset {
  min-width: 0;
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 12px;
  padding: 14px;
  border-radius: 10px;
  background: var(--group-surface);
}
.controls,
.endpoints {
  display: grid;
  align-items: center;
  gap: 10px;
}
.controls {
  grid-template-columns: minmax(0, 1fr) auto auto;
}
.endpoints {
  grid-template-columns: 86px auto minmax(0, 1fr) 86px;
  align-items: end;
}
.endpoints.dynamic {
  grid-template-columns: 112px minmax(0, 1fr);
}
.dynamic-endpoint {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  height: var(--control-height);
  padding: 0 12px;
  border-radius: var(--control-radius);
  border: 1px solid var(--input-border);
  background: var(--field-surface);
  color: var(--muted);
  font-size: 12.5px;
}
.dynamic-endpoint code {
  color: var(--ink);
  font-family: var(--mono);
}
.endpoints svg {
  align-self: end;
  margin-bottom: calc((var(--control-height) - 15px) / 2);
  color: var(--muted);
}
.remove:hover {
  background: var(--danger-soft);
  color: var(--error);
}
.empty,
.notice {
  font-size: 13px;
  color: var(--muted);
}
.empty {
  display: grid;
  justify-items: center;
  gap: 8px;
  padding: 36px 16px;
  border-radius: 10px;
  background: var(--group-surface);
}
.add {
  color: var(--accent);
  padding-inline: 8px;
  height: var(--control-height);
  border-radius: var(--control-radius);
}
.add:hover {
  background: var(--hover);
}
</style>
