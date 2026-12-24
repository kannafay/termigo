<script setup lang="ts">
import { language, t } from '../i18n.ts'
import { computed, nextTick, shallowRef, useTemplateRef, watch } from 'vue'
import { History, Trash2, X } from 'lucide-vue-next'
import type { Host } from '../desktop'
import { formatTarget } from '../composables/useHosts'
import type { useRecentConnections } from '../composables/useRecentConnections'
import AppDialog from './ui/AppDialog.vue'
import AppSwitch from './ui/AppSwitch.vue'
import AppTooltip from './ui/AppTooltip.vue'
import ConfirmDialog from './ui/ConfirmDialog.vue'

const props = defineProps<{ open: boolean; recent: ReturnType<typeof useRecentConnections> }>()
const emit = defineEmits<{ close: []; connect: [host: Host]; quick: [] }>()
const { rows, enabled, setEnabled, error, clear, remove } = props.recent
const confirming = shallowRef(false)
const list = useTemplateRef('list')
const quick = useTemplateRef('quick')
const date = computed(() => new Intl.DateTimeFormat(language.value, {
  month: '2-digit',
  day: '2-digit',
  hour: '2-digit',
  minute: '2-digit',
  hour12: false,
}))

watch(
  () => props.open,
  () => (confirming.value = false),
)
async function forget(key: string, index: number) {
  if (!remove(key)) return
  await nextTick()
  const buttons = list.value?.querySelectorAll<HTMLButtonElement>('.reopen')
  const next = buttons?.[index] ?? buttons?.[buttons.length - 1] ?? quick.value
  next?.focus({ preventScroll: true })
}
function clearAll() {
  confirming.value = false
  clear()
  void nextTick(() => quick.value?.focus())
}
</script>

<template>
  <AppDialog :open="open" :width="520" :icon="History" :title="t('最近连接')" :error="error" @close="emit('close')">
    <div class="recent-wrap">
      <div class="toolbar">
        <AppSwitch :model-value="enabled" :aria-label="t('记录最近连接')" @update:model-value="setEnabled" />
        <span class="toolbar-label">{{ t('记录最近连接') }}</span>
        <button v-if="rows.length || error" class="text-action clear" @click="confirming = true">
          <Trash2 :size="14" />{{ t('清空记录') }}
        </button>
      </div>
      <div v-if="rows.length" ref="list" class="entry-list">
        <div v-for="({ key, host, at }, index) in rows" :key="key" class="entry">
          <template v-if="host">
            <AppTooltip
              :text="[host.name, formatTarget(host), new Date(at).toLocaleString(language)].join('\n')"
              side="right"
            >
              <button class="reopen" :aria-label="t('连接 {0}', formatTarget(host))" @click="emit('connect', host)">
                <span class="truncate">{{ host.id ? host.name : formatTarget(host, false) }}</span>
                <span v-if="host.id" class="truncate endpoint">{{ formatTarget(host, false) }}</span>
                <time :datetime="new Date(at).toISOString()">{{ date.format(at) }}</time>
              </button>
            </AppTooltip>
          </template>
          <span v-else class="reopen">{{ t('主机不可用') }}</span>
          <AppTooltip :text="t('移除记录')">
            <button class="icon-btn" :aria-label="t('移除记录 {0}', host?.name ?? '')" @click="forget(key, index)">
              <X :size="14" />
            </button>
          </AppTooltip>
        </div>
      </div>
      <div v-else-if="!error" class="empty">
        <History :size="24" aria-hidden="true" />
        <p role="status">{{ enabled ? t('暂无最近连接') : t('已暂停记录') }}</p>
        <button ref="quick" class="link" @click="emit('quick')">{{ t('快速连接') }}</button>
      </div>
    </div>
  </AppDialog>
  <ConfirmDialog
    :open="confirming"
    :title="t('清空最近连接')"
    :icon="Trash2"
    :description="t('清空本地连接记录？已保存的主机和运行中的会话将保留。')"
    :confirm-label="t('清空')"
    @close="confirming = false"
    @confirm="clearAll"
  />
</template>

<style scoped>
.recent-wrap {
  display: grid;
  gap: 12px;
}
.toolbar,
.entry {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 13px;
}
.toolbar {
  min-height: 46px;
  padding: 6px 12px 6px 14px;
  border-radius: 10px;
  border: 1px solid var(--separator);
  background: var(--surface-card);
  color: var(--ink);
}
.toolbar-label {
  font-size: 13.5px;
}
.clear {
  margin-left: auto;
  gap: 5px;
  padding: 4px 8px;
  border-radius: 6px;
  color: var(--muted);
}
.clear:hover {
  background: var(--danger-soft);
  color: var(--error);
}
.entry-list {
  display: grid;
  padding: 4px;
  gap: 2px;
  border-radius: 10px;
  border: 1px solid var(--separator);
  background: var(--surface-card);
}
.entry {
  padding-right: 6px;
  border-radius: 7px;
}
.entry:hover {
  background: var(--hover);
}
.reopen {
  flex: 1;
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  min-width: 0;
  min-height: 44px;
  align-content: center;
  padding: 8px 10px;
  gap: 2px 8px;
  border-radius: inherit;
  text-align: left;
  font-size: 13.5px;
}
time,
.endpoint {
  color: var(--muted);
  font-size: 12px;
  font-variant-numeric: tabular-nums;
}
time {
  grid-area: 1 / 2 / span 2;
  align-self: center;
}
.empty {
  display: grid;
  justify-items: center;
  gap: 8px;
  padding: 28px 16px;
  border-radius: 10px;
  border: 1px dashed var(--border);
  background: var(--surface-card);
  color: var(--muted);
  font-size: 13px;
}
.empty .link {
  padding: 4px 8px;
  border-radius: 6px;
}
.empty .link:hover {
  background: var(--accent-soft);
}
</style>
