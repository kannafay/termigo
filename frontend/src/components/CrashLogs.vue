<script setup lang="ts">
import { onMounted, shallowRef } from 'vue'
import { Check, ChevronRight, Copy, FileWarning, Trash2 } from 'lucide-vue-next'
import { Clipboard } from '@wailsio/runtime'
import { Crashes, message, type CrashEntry } from '../desktop'
import { language, t } from '../i18n'
import AppDialog from './ui/AppDialog.vue'
import AppTooltip from './ui/AppTooltip.vue'
import ConfirmDialog from './ui/ConfirmDialog.vue'

defineEmits<{ close: [] }>()
const entries = shallowRef<CrashEntry[]>([])
const selected = shallowRef(-1)
const copied = shallowRef(-1)
const confirming = shallowRef(false)
const busy = shallowRef(true)
const error = shallowRef('')

onMounted(async () => {
  try {
    entries.value = await Crashes.List() ?? []
    selected.value = 0
  } catch (e) {
    error.value = message(e)
  } finally {
    busy.value = false
  }
})

function source(entry: CrashEntry) {
  switch (entry.source) {
    case 'go': return 'Go'
    case 'vue': return 'Vue'
    case 'promise': return 'Promise'
    case 'startup': return t('启动')
    default: return 'JavaScript'
  }
}

async function copy(entry: CrashEntry, index: number) {
  try {
    await Clipboard.SetText(JSON.stringify(entry, null, 2))
    copied.value = index
    error.value = ''
  } catch {
    error.value = t('无法复制到剪贴板')
  }
}

async function clear() {
  busy.value = true
  try {
    await Crashes.Clear()
    entries.value = []
    error.value = ''
  } catch (e) {
    error.value = message(e)
  } finally {
    busy.value = confirming.value = false
  }
}
</script>

<template>
  <AppDialog
    open
    :title="t('崩溃日志')"
    :icon="FileWarning"
    :width="488"
    :busy="busy"
    :error="error"
    @close="$emit('close')"
  >
    <p v-if="busy && !confirming" class="empty">{{ t('正在读取…') }}</p>
    <p v-else-if="!entries.length && !error" class="empty">{{ t('暂无崩溃记录') }}</p>
    <article v-for="(entry, index) in entries" :key="index">
      <div class="row">
        <button class="toggle" :aria-expanded="selected === index" @click="selected = selected === index ? -1 : index">
          <ChevronRight :size="15" aria-hidden="true" />
          <span>
            {{ source(entry) }} · {{ entry.kind }}
            <small>{{ new Date(entry.at).toLocaleString(language) }} · Termigo {{ entry.version }}</small>
          </span>
        </button>
        <AppTooltip :text="copied === index ? t('已复制') : t('复制日志')">
          <button class="icon-btn" :aria-label="t('复制日志')" @click="copy(entry, index)">
            <Check v-if="copied === index" /><Copy v-else />
          </button>
        </AppTooltip>
      </div>
      <pre v-if="selected === index">{{ entry.frames?.join('\n') || t('未获取到调用栈') }}</pre>
    </article>
    <template #actions>
      <button v-if="entries.length || error" class="button clear" :disabled="busy" @click="confirming = true">
        <Trash2 :size="15" />{{ t('清空日志') }}
      </button>
      <button class="button" :disabled="busy" @click="$emit('close')">{{ t('关闭') }}</button>
    </template>
  </AppDialog>
  <ConfirmDialog
    :open="confirming"
    :title="t('清空日志')"
    :description="t('删除本机全部崩溃记录？此操作无法撤销。')"
    :busy="busy"
    :confirm-label="t('清空')"
    @close="confirming = false"
    @confirm="clear"
  />
</template>

<style scoped>
.row,
.toggle {
  display: flex;
  align-items: center;
  gap: 8px;
}
.toggle {
  flex: 1;
  min-width: 0;
  text-align: left;
  padding: 9px 6px;
  border-radius: var(--control-radius);
}
.toggle:hover {
  background: var(--hover);
}
.toggle svg,
small,
.empty {
  color: var(--muted);
}
.toggle[aria-expanded='true'] svg {
  transform: rotate(90deg);
}
small {
  display: block;
  margin-top: 3px;
  font-size: 12px;
}
.empty {
  text-align: center;
  padding: 32px 0;
}
pre {
  background: var(--input);
  border-radius: var(--control-radius);
  margin: 4px 0 10px;
  padding: 12px;
  font: 12px/1.6 var(--mono);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  user-select: text;
}
.clear {
  margin-right: auto;
  color: var(--danger);
}
</style>
