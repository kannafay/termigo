<script setup lang="ts">
import { language, t } from '../i18n.ts'
import { computed, nextTick, shallowRef, useTemplateRef, watch } from 'vue'
import { History, SquareTerminal, Star, Trash2, X } from 'lucide-vue-next'
import type { Host } from '../desktop'
import { formatTarget } from '../composables/useHosts'
import type { useRecentConnections } from '../composables/useRecentConnections'
import { hostBadgeStyle } from '../hosts/appearance'
import { hostIconComponent } from './hostAppearance'
import AppDialog from './ui/AppDialog.vue'
import AppSwitch from './ui/AppSwitch.vue'
import AppTooltip from './ui/AppTooltip.vue'
import ConfirmDialog from './ui/ConfirmDialog.vue'
import ScrollArea from './ui/ScrollArea.vue'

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
  const buttons = list.value?.querySelectorAll<HTMLButtonElement>('button.reopen')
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
      <div v-if="rows.length" class="entry-card">
        <ScrollArea class="entry-scroll" fade padding="0">
          <div ref="list" class="entry-list">
            <div v-for="({ key, host, at }, index) in rows" :key="key" class="entry">
              <template v-if="host">
                <AppTooltip
                  :text="[host.name, formatTarget(host), new Date(at).toLocaleString(language)].join('\n')"
                  side="top"
                  when-truncated
                >
                  <button class="reopen" :aria-label="t('连接 {0}', formatTarget(host))" @click="emit('connect', host)">
                    <span
                      class="host-badge"
                      :style="host.id ? hostBadgeStyle(host.color, host.icon) : undefined"
                      aria-hidden="true"
                    >
                      <component :is="host.id ? hostIconComponent(host.icon) : SquareTerminal" :size="15" />
                    </span>
                    <span class="entry-copy">
                      <span class="entry-name">
                        <Star
                          v-if="host.id && host.favorite"
                          :size="11.5"
                          class="gold"
                          fill="currentColor"
                          aria-hidden="true"
                        />
                        <span class="truncate">{{ host.id ? host.name : formatTarget(host, false) }}</span>
                      </span>
                      <span v-if="host.id" class="endpoint truncate">{{ formatTarget(host, false) }}</span>
                    </span>
                    <time :datetime="new Date(at).toISOString()">{{ date.format(at) }}</time>
                  </button>
                </AppTooltip>
              </template>
              <span v-else class="reopen unavailable">{{ t('主机不可用') }}</span>
              <AppTooltip :text="t('移除')">
                <button
                  class="icon-btn remove-btn"
                  :aria-label="t('移除记录 {0}', host?.name ?? '')"
                  @click="forget(key, index)"
                >
                  <X :size="14" />
                </button>
              </AppTooltip>
            </div>
          </div>
        </ScrollArea>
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
  grid-template-columns: minmax(0, 1fr);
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
  min-height: 40px;
  padding: 4px 10px 4px 12px;
  border-radius: 10px;
  background: var(--group-surface);
  color: var(--ink);
}
.toolbar-label {
  font-size: 13px;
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
.entry-card {
  border-radius: 10px;
  background: var(--group-surface);
  overflow: hidden;
}
.entry-scroll {
  max-height: min(420px, 56vh);
}
.entry-list {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  padding: 5px;
}
.entry {
  position: relative;
  border-radius: 7px;
  padding: 0 5px 0 7px;
  min-width: 0;
}
.entry:hover {
  background: color-mix(in srgb, var(--ink) 5%, transparent);
}
.reopen {
  flex: 1;
  min-width: 0;
  display: flex;
  align-items: center;
  gap: 9px;
  padding: 7px 4px 7px 0;
  border-radius: 7px;
  text-align: left;
}
.reopen.unavailable {
  color: var(--muted);
  font-size: 13px;
}
.host-badge {
  flex: none;
  display: grid;
  place-items: center;
  width: 28px;
  height: 28px;
  border-radius: 7px;
  background: var(--accent-soft);
  color: var(--accent);
}
.entry-copy {
  --line: 15px;
  flex: 1;
  min-width: 0;
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  row-gap: 1px;
  line-height: var(--line);
}
.entry-name {
  display: flex;
  align-items: center;
  gap: 5px;
  min-width: 0;
  color: var(--ink);
  font-size: 13px;
  font-weight: 400;
  line-height: var(--line);
}
.gold {
  flex: none;
  color: var(--favorite);
}
.endpoint {
  color: var(--muted);
  font: 11.5px/var(--line) var(--mono);
}
time {
  flex: none;
  color: var(--muted);
  font-size: 11.5px;
  font-variant-numeric: tabular-nums;
}
.remove-btn {
  width: 24px;
  height: 24px;
  border-radius: 6px;
  color: var(--muted);
}
.remove-btn:hover {
  background: var(--danger-soft);
  color: var(--error);
}
.empty {
  display: grid;
  justify-items: center;
  gap: 8px;
  padding: 28px 16px;
  border-radius: 10px;
  background: var(--group-surface);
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
