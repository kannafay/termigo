<script setup lang="ts">
import { t } from '../i18n.ts'
import { shallowRef, useTemplateRef } from 'vue'
import { ArrowRight, Server, X } from 'lucide-vue-next'
import { formatTarget, parseTarget } from '../composables/useHosts'
import type { HostPickerItem } from '../hosts/picker'
import type { Host } from '../desktop'
import { message, rawMessage } from '../errors'
import HostPickerList from './HostPickerList.vue'

const { hosts } = defineProps<{ hosts: Host[] }>()
const emit = defineEmits<{ choose: [host: Host] }>()
const input = useTemplateRef('input')
const pickerList = useTemplateRef('pickerList')
defineExpose({ focus: () => input.value?.focus({ preventScroll: true }) })
const target = shallowRef('')
const error = shallowRef('')

function pickItem(item: HostPickerItem) {
  if (item.kind === 'host') emit('choose', item.host)
}

function connect() {
  const picked = pickerList.value?.activeItem()
  if (picked) {
    pickItem(picked)
    return
  }
  const raw = target.value.trim()
  if (!raw) return
  try {
    emit('choose', parseTarget(raw))
  } catch (e) {
    // If the input matches a single saved host by name/group, open it directly.
    const single = pickerList.value?.singleMatch()
    if (single) {
      pickItem(single)
      return
    }
    error.value = rawMessage(e)
    input.value?.focus()
  }
}

function clearTarget() {
  target.value = ''
  error.value = ''
  pickerList.value?.clearActive()
  input.value?.focus()
}

function onInputKeydown(event: KeyboardEvent) {
  if (event.isComposing) return
  if (event.key === 'Escape' && target.value) {
    event.preventDefault()
    clearTarget()
    return
  }
  if (event.key === 'Enter' && pickerList.value?.activeItem()) {
    event.preventDefault()
    connect()
    return
  }
  if (event.key === 'ArrowDown') {
    if (pickerList.value?.moveActive(1)) event.preventDefault()
  } else if (event.key === 'ArrowUp') {
    if (pickerList.value?.moveActive(-1)) event.preventDefault()
  }
}

function hostAriaLabel(item: HostPickerItem) {
  return item.kind === 'host' ? t('打开 SFTP {0} {1}', item.host.name, formatTarget(item.host)) : item.label
}
</script>

<template>
  <section class="picker" :aria-label="t('选择远程主机')">
    <h2 class="picker-title"><Server />{{ t('远程') }}</h2>
    <form class="form" @submit.prevent="connect">
      <input
        ref="input"
        v-model="target"
        :aria-label="t('搜索主机或输入 SFTP 地址')"
        :placeholder="t('主机名或 用户名@主机:端口')"
        autocomplete="off"
        spellcheck="false"
        :aria-invalid="!!error"
        @input=";(error = ''), pickerList?.clearActive()"
        @keydown="onInputKeydown"
      />
      <div class="input-actions">
        <button
          v-if="target"
          type="button"
          class="icon-btn clear-btn"
          :aria-label="t('清除搜索')"
          @mousedown.prevent
          @click="clearTarget"
        >
          <X :size="14" />
        </button>
        <button class="icon-btn submit-btn" type="submit" :aria-label="t('连接 SFTP')" :disabled="!target.trim()">
          <ArrowRight :size="15" />
        </button>
      </div>
    </form>
    <p v-if="error" class="warning" role="alert">{{ message(error) }}</p>
    <HostPickerList
      ref="pickerList"
      :hosts="hosts"
      :query="target"
      :label="t('选择远程主机')"
      :empty-text="target.trim() ? t('没有匹配的已保存主机') : t('输入地址连接远程主机')"
      :item-aria-label="hostAriaLabel"
      show-favorite
      padding="2px 12px 12px"
      @select="pickItem"
    >
      <template #trailing>
        <ArrowRight :size="14" class="target-arrow" aria-hidden="true" />
      </template>
    </HostPickerList>
  </section>
</template>

<style scoped>
.picker {
  display: flex;
  flex-direction: column;
  min-height: 0;
  gap: 10px;
  padding-top: 14px;
}
.picker-title {
  display: flex;
  align-items: center;
  height: 28px;
  flex: none;
  gap: 8px;
  font-weight: 600;
}
.picker-title,
.form,
.warning {
  margin-inline: 14px;
}
.picker-title svg {
  color: var(--accent);
}
.form {
  position: relative;
}
.form input {
  font-size: 13px;
  padding-right: 64px;
  background: var(--quick);
}
.input-actions {
  position: absolute;
  top: 4px;
  right: 4px;
  display: inline-flex;
  align-items: center;
  gap: 2px;
}
.clear-btn {
  color: var(--muted);
}
.submit-btn {
  color: var(--accent);
}
.target-arrow {
  flex: none;
  color: var(--muted);
  opacity: 0;
  transform: translateX(-3px);
}
:deep(.picker-row:hover) .target-arrow,
:deep(.picker-row[data-active]) .target-arrow {
  opacity: 1;
  color: var(--accent);
  transform: none;
}
@media (prefers-reduced-motion: no-preference) {
  .target-arrow {
    transition:
      opacity 120ms var(--ease),
      transform 120ms var(--ease),
      color 120ms var(--ease);
  }
}
</style>
