<script setup lang="ts">
import { t } from '../i18n.ts'
import { computed } from 'vue'
import { File, Folder } from 'lucide-vue-next'
import type { Entry } from '../desktop'
import { parsePermissions, symbolicPermissions, togglePermission } from '../composables/filePermissions'
import AppCheckbox from './ui/AppCheckbox.vue'
import AppTooltip from './ui/AppTooltip.vue'

const { item, busy } = defineProps<{ item: Entry; busy: boolean }>()
const code = defineModel<string>({ required: true })
const mode = computed(() => parsePermissions(code.value, item.permissions))
// Keep the checkboxes stable while the octal field is partially typed.
const preview = computed<number>((previous) => mode.value ?? previous ?? 0)
const folder = computed(() => item.kind === 'directory')
const actions = computed(() => [t('读取'), t('写入'), folder.value ? t('进入') : t('执行')])
const groups = [
  { get label() { return t('所有者') }, bits: [0o400, 0o200, 0o100] },
  { get label() { return t('所属组') }, bits: [0o040, 0o020, 0o010] },
  { get label() { return t('其他用户') }, bits: [0o004, 0o002, 0o001] },
]
const special = [
  { label: 'SetUID', bit: 0o4000, get hint() { return t('设置用户 ID 位') } },
  { label: 'SetGID', bit: 0o2000, get hint() { return t('设置组 ID 位') } },
  { label: 'Sticky', bit: 0o1000, get hint() { return t('设置粘滞位') } },
]
function toggle(bit: number) {
  if (item.permissions) code.value = togglePermission(preview.value, bit, item.permissions)
}

function showFullMode() {
  if (mode.value !== undefined && code.value.length === 3 && item.permissions?.length === 4) {
    code.value = mode.value.toString(8).padStart(4, '0')
  }
}
</script>

<template>
  <div class="target">
    <component :is="folder ? Folder : File" :size="16" />
    <AppTooltip :text="item.name">
      <bdi class="truncate">{{ item.name }}</bdi>
    </AppTooltip>
    <code>{{ mode === undefined ? '—' : symbolicPermissions(mode) }}</code>
  </div>
  <div class="matrix">
    <table :aria-label="t('读写权限')">
      <thead>
        <tr>
          <th></th>
          <th v-for="action in actions" :key="action" scope="col">{{ action }}</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="group in groups" :key="group.label">
          <th scope="row">{{ group.label }}</th>
          <td v-for="(bit, index) in group.bits" :key="bit">
            <AppCheckbox
              :aria-label="group.label + actions[index]"
              :disabled="busy"
              :model-value="!!(preview & bit)"
              @update:model-value="toggle(bit)"
            />
          </td>
        </tr>
      </tbody>
    </table>
    <div class="special">
      <AppTooltip v-for="flag in special" :key="flag.bit" :text="flag.hint">
        <AppCheckbox
          :disabled="busy"
          :model-value="!!(preview & flag.bit)"
          @update:model-value="toggle(flag.bit)"
        >
          {{ flag.label }}
        </AppCheckbox>
      </AppTooltip>
    </div>
  </div>
  <label class="octal">
    {{ t('八进制权限') }}
    <span v-if="mode === undefined" class="warning" role="alert">{{ t('请输入 3 或 4 位数字 (0–7)') }}</span>
    <input
      v-model="code"
      data-autofocus
      autocomplete="off"
      :aria-label="t('八进制权限')"
      inputmode="numeric"
      spellcheck="false"
      :readonly="busy"
      :aria-invalid="mode === undefined"
      @focus="($event.target as HTMLInputElement).select()"
      @blur="showFullMode"
    />
  </label>
</template>

<style scoped>
.target {
  display: flex;
  align-items: center;
  gap: 8px;
}
.target svg {
  color: var(--accent);
}
.target code {
  margin-left: auto;
  color: var(--muted);
  font: 13px var(--mono);
  user-select: text;
}
.matrix {
  border: 1px solid var(--input-border);
  border-radius: var(--control-radius);
  background: var(--field-surface);
  padding: 6px 12px;
}
table {
  width: 100%;
  table-layout: fixed;
  font-size: 13px;
  color: var(--label);
}
th,
td {
  height: 34px;
  text-align: center;
  font-weight: 400;
}
thead th {
  color: var(--muted);
}
th:first-child {
  text-align: left;
  width: 30%;
}
.special {
  display: flex;
  align-items: center;
  justify-content: space-between;
  border-top: 1px solid var(--separator);
  margin-top: 6px;
  padding-top: 6px;
}
.form .octal {
  grid-template-columns: auto 1fr 96px;
  align-items: center;
}
.octal input {
  grid-column: 3;
  text-align: center;
  font: 14px var(--mono);
}
.octal .warning {
  text-align: right;
  font-size: 12px;
}
</style>
