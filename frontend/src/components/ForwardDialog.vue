<script setup lang="ts">
import { computed, nextTick, ref, shallowRef, useId, useTemplateRef, watch } from 'vue'
import { ArrowLeftRight, ArrowRight, Plus, Trash2 } from 'lucide-vue-next'
import { validHostAddress } from '../composables/useHosts'
import type { Forward } from '../desktop'
import AppDialog from './ui/AppDialog.vue'
import AppSwitch from './ui/AppSwitch.vue'
import AppTooltip from './ui/AppTooltip.vue'
import SegmentedControl from './ui/SegmentedControl.vue'

const open = defineModel<boolean>('open', { required: true })
const forwards = defineModel<Forward[] | null>()
const directions = [
  { value: 'local', label: '本地转发' },
  { value: 'remote', label: '远程转发' },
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
const rows = ref<ReturnType<typeof draft>[]>([])
const hasRemote = computed(() => rows.value.some((r) => r.enabled && r.direction === 'remote'))

watch(open, (visible) => {
  if (!visible) return
  issue.value = undefined
  rows.value = forwards.value?.length ? forwards.value.map(draft) : [draft()]
})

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
async function reject(key: number, field: keyof Forward, text: string) {
  issue.value = { key, field, text }
  await nextTick()
  form.value?.querySelector<HTMLInputElement>('[aria-invalid=true]')?.focus()
}
function validPort(n: number | string): n is number {
  return typeof n === 'number' && Number.isInteger(n) && n >= 1 && n <= 65535
}
function apply() {
  const next: Forward[] = []
  const used = new Set<string>()
  for (const { key, direction, listenPort, address, port, enabled } of rows.value) {
    if (!validPort(listenPort)) return reject(key, 'listenPort', '监听端口须在 1 到 65535 之间')
    const endpoint = direction + ':' + listenPort
    if (enabled && used.has(endpoint)) return reject(key, 'listenPort', '同一侧的监听端口不能重复')
    if (enabled) used.add(endpoint)
    if (!validHostAddress(address)) return reject(key, 'address', '请输入有效的目标 IP 地址或域名')
    if (!validPort(port)) return reject(key, 'port', '目标端口须在 1 到 65535 之间')
    next.push({ direction, listenPort, address, port, disabled: !enabled })
  }
  forwards.value = next.length ? next : undefined
  open.value = false
}
</script>

<template>
  <AppDialog :open="open" title="端口转发" :icon="ArrowLeftRight" @close="open = false">
    <form ref="form" class="form" novalidate autocomplete="off" @submit.prevent="apply">
      <fieldset
        v-for="(rule, index) in rows"
        :key="rule.key"
        :aria-label="'转发规则 ' + (index + 1)"
        @input="issue = undefined"
      >
        <div class="controls">
          <SegmentedControl
            v-model="rule.direction"
            label="转发方向"
            :items="directions"
            @update:model-value="issue = undefined"
          />
          <AppTooltip :text="rule.enabled ? '停用规则' : '启用规则'">
            <AppSwitch v-model="rule.enabled" aria-label="启用规则" @update:model-value="issue = undefined" />
          </AppTooltip>
          <AppTooltip text="删除规则">
            <button type="button" class="icon-btn remove" aria-label="删除规则" @click="remove(index)">
              <Trash2 />
            </button>
          </AppTooltip>
        </div>
        <div class="endpoints">
          <label>
            {{ rule.direction === 'local' ? '本地端口' : '远程端口' }}
            <input
              v-model.number="rule.listenPort"
              name="listenPort"
              type="number"
              min="1"
              max="65535"
              required
              placeholder="8080"
              :data-autofocus="index === 0 || undefined"
              v-bind="errorAttrs(rule.key, 'listenPort')"
            />
          </label>
          <ArrowRight :size="15" aria-hidden="true" />
          <label>
            {{ rule.direction === 'local' ? '远程地址' : '本地地址' }}
            <input
              v-model.trim="rule.address"
              spellcheck="false"
              maxlength="253"
              required
              placeholder="IP 地址或域名"
              v-bind="errorAttrs(rule.key, 'address')"
            />
          </label>
          <label>
            目标端口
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
        </div>
        <p v-if="issue?.key === rule.key" :id="errorId" role="alert" class="warning">{{ issue.text }}</p>
      </fieldset>
      <p v-if="!rows.length" class="empty">暂无转发规则</p>
      <p v-if="hasRemote" class="notice">远程转发允许服务器访问本地目标。实际监听范围由服务器决定。</p>
      <div class="actions">
        <button type="button" class="text-action add" @click="add"><Plus />添加规则</button>
        <button type="button" class="button" @click="open = false">取消</button>
        <button type="submit" class="button primary">确定</button>
      </div>
    </form>
  </AppDialog>
</template>

<style scoped>
fieldset {
  min-width: 0;
  display: grid;
  gap: 12px;
}
fieldset + fieldset {
  border-top: 1px solid var(--separator);
  padding-top: var(--field-gap);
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
  text-align: center;
  padding: var(--field-gap);
}
.add {
  margin-right: auto;
  color: var(--accent);
  padding-inline: 8px;
  height: var(--control-height);
  border-radius: var(--control-radius);
}
.add:hover {
  background: var(--hover);
}
</style>
