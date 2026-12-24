<script setup lang="ts">
import { shallowRef, watch } from 'vue'
import { Check, ChevronRight, Copy, FileWarning, Trash2 } from 'lucide-vue-next'
import { Clipboard } from '@wailsio/runtime'
import { Crashes, message, type CrashEntry } from '../desktop'
import { language, t } from '../i18n'
import AppDialog from './ui/AppDialog.vue'
import AppTooltip from './ui/AppTooltip.vue'
import ConfirmDialog from './ui/ConfirmDialog.vue'

const props = withDefaults(defineProps<{ open?: boolean }>(), { open: true })
defineEmits<{ close: [] }>()
const entries = shallowRef<CrashEntry[]>([])
const selected = shallowRef(-1)
const copied = shallowRef(-1)
const confirming = shallowRef(false)
const busy = shallowRef(false)
const error = shallowRef('')
let loadToken = 0

watch(
  () => props.open,
  async (open) => {
    if (!open) {
      confirming.value = false
      return
    }
    const token = ++loadToken
    busy.value = true
    error.value = ''
    copied.value = -1
    try {
      const list = (await Crashes.List()) ?? []
      if (token !== loadToken) return
      entries.value = list
      selected.value = list.length ? 0 : -1
    } catch (e) {
      if (token !== loadToken) return
      error.value = message(e)
    } finally {
      if (token === loadToken) busy.value = false
    }
  },
  { immediate: true },
)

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
    :open="open"
    :title="t('崩溃日志')"
    :icon="FileWarning"
    :width="560"
    :busy="busy"
    :error="error"
    @close="$emit('close')"
  >
    <p v-if="busy && !confirming && !entries.length" class="empty">{{ t('正在读取…') }}</p>
    <p v-else-if="!entries.length && !error" class="empty">{{ t('暂无崩溃记录') }}</p>
    <div v-else class="crash-list">
      <article v-for="(entry, index) in entries" :key="index" class="crash-card">
        <div class="row">
          <button class="toggle" :aria-expanded="selected === index" @click="selected = selected === index ? -1 : index">
            <ChevronRight :size="15" aria-hidden="true" />
            <span class="meta">
              <strong class="kind">{{ source(entry) }} · {{ entry.kind }}</strong>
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
    </div>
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
.crash-list {
  display: grid;
  gap: 10px;
}
.crash-card {
  border-radius: 10px;
  border: 1px solid var(--separator);
  background: var(--surface-card);
  overflow: hidden;
}
.row,
.toggle {
  display: flex;
  align-items: center;
  gap: 8px;
}
.row {
  padding: 4px 8px 4px 4px;
}
.toggle {
  flex: 1;
  min-width: 0;
  text-align: left;
  padding: 8px 8px;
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
.toggle svg {
  transition: transform 140ms var(--ease);
}
.toggle[aria-expanded='true'] svg {
  transform: rotate(90deg);
}
.meta {
  min-width: 0;
}
.kind {
  font-size: 13.5px;
  font-weight: 500;
  color: var(--ink);
}
small {
  display: block;
  margin-top: 2px;
  font-size: 12px;
}
.empty {
  text-align: center;
  padding: 36px 0;
  font-size: 13px;
}
pre {
  background: var(--segment-track);
  border-top: 1px solid var(--separator);
  margin: 0;
  padding: 12px 14px;
  font: 12px/1.6 var(--mono);
  color: var(--label);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  user-select: text;
}
.clear {
  margin-right: auto;
  color: var(--error);
}
</style>
