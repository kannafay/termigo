<script setup lang="ts">
import { t } from '../i18n.ts'
import { computed } from 'vue'
import { Check, Columns2, FolderInput, FolderOpen, Gauge, ListChecks, LoaderCircle, Pencil, Rows2, SquareTerminal, Star, Trash2, X } from 'lucide-vue-next'
import { formatTarget } from '../composables/useHosts'
import { hostBadgeStyle } from '../hosts/appearance'
import { clearHostLatency, hostLatencies, hostLatencyTone, probeHostLatency } from '../hosts/latency'
import type { HostStatusSummary } from '../hosts/status'
import { hostIconComponent } from './hostAppearance'
import type { Host } from '../desktop'
import ActionMenu, { type Action } from './ui/ActionMenu.vue'
import AppTooltip from './ui/AppTooltip.vue'

const { host, selected, dragging, status, hasSessions, canSplit, selecting, checked, multiActions } = defineProps<{
  host: Host
  selected: boolean
  inFavorites: boolean
  dragging?: boolean
  status?: HostStatusSummary
  hasSessions?: boolean
  canSplit?: boolean
  selecting?: boolean
  checked?: boolean
  multiActions?: () => Action[]
}>()
const statusLabel = computed(() => {
  if (!status) return ''
  if (status.state === 'connected') return status.count > 1 ? t('已连接 · {0} 个会话', status.count) : t('已连接')
  return t('连接中…')
})
const emit = defineEmits<{
  connect: []
  newSession: []
  split: [axis: 'x' | 'y']
  files: []
  edit: []
  move: []
  favorite: []
  remove: []
  enterSelect: []
  toggleSelect: [shift: boolean]
}>()
const latency = computed(() => hostLatencies[host.id])
const latencyText = computed(() => {
  const item = latency.value
  if (!item || (!item.testing && !item.latencyMs)) return ''
  if (item.testing) return ''
  return item.latencyMs > 0 ? `${item.latencyMs}ms` : t('超时')
})
const actions = computed<Action[]>(() => {
  if (selecting && checked && multiActions) {
    return multiActions()
  }
  return [
    ...(hasSessions
      ? [{ label: t('新建终端会话'), icon: SquareTerminal, run: () => emit('newSession') }]
      : []),
    ...(canSplit
      ? [
          {
            label: t('分屏打开'),
            icon: Columns2,
            children: [
              { label: t('向右分屏'), icon: Columns2, run: () => emit('split', 'x') },
              { label: t('向下分屏'), icon: Rows2, run: () => emit('split', 'y') },
            ],
          },
        ]
      : []),
    { label: t('打开 SFTP'), icon: FolderOpen, run: () => emit('files') },
    { label: t('测试延迟'), icon: Gauge, run: () => void probeHostLatency(host) },
    ...(latency.value && (latency.value.testing || latency.value.latencyMs !== 0)
      ? [{ label: t('清除延迟'), icon: X, run: () => clearHostLatency(host.id) }]
      : []),
    { label: t('多选'), icon: ListChecks, run: () => emit('enterSelect') },
    { label: t('编辑主机'), icon: Pencil, separatorBefore: true, run: () => emit('edit') },
    { label: t('移动到分组'), icon: FolderInput, run: () => emit('move') },
    { label: host.favorite ? t('取消收藏') : t('收藏主机'), icon: Star, run: () => emit('favorite') },
    { label: t('删除主机'), icon: Trash2, danger: true, separatorBefore: true, run: () => emit('remove') },
  ]
})

function onOpenClick(event: MouseEvent) {
  if (selecting || event.shiftKey) {
    emit('toggleSelect', event.shiftKey)
    return
  }
  if (event.altKey && canSplit) emit('split', 'x')
  else if (event.ctrlKey || event.metaKey) emit('newSession')
  else emit('connect')
}
</script>

<template>
  <ActionMenu v-slot="{ open }" context :label="t('{0} 主机操作', host.name)" :items="actions">
    <div class="host" :class="{ selected: selecting ? checked : selected, selecting, dragging, 'menu-open': open }">
      <AppTooltip
        :text="[host.name, statusLabel, host.group, formatTarget(host)].filter(Boolean).join('\n')"
        side="top"
        when-truncated
        :disabled="open || dragging"
      >
        <button
          class="open-host"
          :class="{ selecting }"
          :aria-current="!selecting && selected ? true : undefined"
          :aria-pressed="selecting ? !!checked : undefined"
          :aria-label="
            statusLabel
              ? t('连接 {0} {1}', host.name, `${statusLabel} ${formatTarget(host)}`)
              : t('连接 {0} {1}', host.name, formatTarget(host))
          "
          @click="onOpenClick"
          @mousedown.middle.prevent
          @auxclick.middle.prevent="!selecting && emit('newSession')"
        >
          <span class="server" :style="hostBadgeStyle(host.color, host.icon)">
            <component :is="hostIconComponent(host.icon)" :size="15" />
            <span v-if="status" class="status-dot" :data-state="status.state" aria-hidden="true" />
          </span>
          <span class="name">
            <Star v-if="host.favorite && !inFavorites" :size="11.5" class="gold" fill="currentColor" />
            <span class="truncate">{{ host.name }}</span>
            <span v-if="latency?.testing" class="latency-chip" data-tone="testing" aria-hidden="true">
              <LoaderCircle :size="10" class="loading-spin" />
            </span>
            <span
              v-else-if="latencyText"
              class="latency-chip"
              :data-tone="hostLatencyTone(latency?.latencyMs)"
            >
              {{ latencyText }}
            </span>
          </span>
          <small class="truncate">{{ formatTarget(host, false) }}</small>
          <span v-if="selecting" class="check-ring" :class="{ checked }" aria-hidden="true">
            <Check :size="10.5" />
          </span>
        </button>
      </AppTooltip>
      <div v-if="!selecting" class="more">
        <ActionMenu align="start" :label="t('{0} 更多操作', host.name)" :items="actions" />
      </div>
    </div>
  </ActionMenu>
</template>

<style scoped>
@property --host-action-opacity {
  syntax: '<number>';
  inherits: true;
  initial-value: 0;
}
.host,
.name {
  display: flex;
  align-items: center;
}
.host {
  --row-end: 7px;
  --row-hover-bg: color-mix(in srgb, var(--ink) 5%, var(--sidebar));
  --row-selected-bg: color-mix(in srgb, var(--accent) 10%, var(--canvas));
  --row-selected-hover-bg: color-mix(in srgb, var(--accent) 12%, var(--canvas));
  --row-bg: var(--sidebar);
  position: relative;
  border-radius: 7px;
  padding: 0 var(--row-end) 0 7px;
}
.host.selected {
  --row-bg: var(--row-selected-bg);
  background: var(--row-selected-bg);
}
.host:not(.dragging):hover,
.host.menu-open,
.host:has([aria-expanded='true']) {
  --row-bg: var(--row-hover-bg);
  background: var(--row-hover-bg);
}
.host.selected:not(.dragging):hover,
.host.selected.menu-open,
.host.selected:has([aria-expanded='true']) {
  --row-bg: var(--row-selected-hover-bg);
  background: var(--row-selected-hover-bg);
}
.host.selecting.selected:not(.dragging):hover {
  --row-bg: var(--row-selected-bg);
  background: var(--row-selected-bg);
}
.host:not(.dragging):hover,
.host:not(.dragging):has(:focus-visible, [aria-expanded='true']) {
  --host-action-opacity: 1;
}
.more {
  position: absolute;
  right: var(--row-end);
  display: flex;
  opacity: var(--host-action-opacity);
}
/* Fade just the text, keeping the row width and keyboard outline stable. */
.name,
.open-host small {
  mask-image: linear-gradient(
    to left,
    rgb(0 0 0 / calc(1 - var(--host-action-opacity))) var(--icon-button-size),
    black calc(var(--icon-button-size) + 24px)
  );
}
@media (hover: none) {
  .host {
    --host-action-opacity: 1;
  }
}
.host.selecting .name,
.host.selecting .open-host small {
  mask-image: none;
}
.open-host {
  --line: 15px;
  display: grid;
  grid-template-columns: 28px minmax(0, 1fr);
  column-gap: 9px;
  row-gap: 1px;
  line-height: var(--line);
  border-radius: 7px;
  text-align: left;
  flex: 1;
  min-width: 0;
  padding: 7px 0;
}
.open-host.selecting {
  grid-template-columns: 28px minmax(0, 1fr) 28px;
}
.check-ring {
  grid-column: 3;
  grid-row: 1 / span 2;
  align-self: center;
  justify-self: center;
  display: grid;
  place-items: center;
  width: 16px;
  height: 16px;
  border-radius: 999px;
  border: 1.5px solid color-mix(in srgb, var(--ink) 20%, transparent);
  background: transparent;
  color: var(--accent-ink);
  pointer-events: none;
}
.check-ring svg {
  stroke-width: 3;
  opacity: 0;
  scale: 0.5;
}
.host:hover .check-ring:not(.checked) {
  border-color: color-mix(in srgb, var(--accent) 55%, transparent);
}
.check-ring.checked {
  border-color: var(--accent-fill);
  background: var(--accent-fill);
}
.check-ring.checked svg {
  opacity: 1;
  scale: 1;
}
.server {
  position: relative;
  grid-row: span 2;
  align-self: center;
  width: 28px;
  height: 28px;
  display: grid;
  place-items: center;
  background: var(--accent-soft);
  color: var(--accent);
  border-radius: 7px;
}
.status-dot {
  position: absolute;
  right: -2px;
  bottom: -2px;
  width: 7px;
  height: 7px;
  border-radius: 999px;
  background: var(--status-connected);
  box-shadow: 0 0 0 2px var(--row-bg);
  pointer-events: none;
}
.status-dot[data-state='connecting'] {
  background: var(--broadcast);
}
.name {
  font-size: 13px;
  font-weight: 400;
  gap: 5px;
}
.host.selected .name {
  color: var(--strong);
}
.open-host small {
  color: var(--muted);
  font: 11.5px/var(--line) var(--mono);
}
.gold {
  color: var(--favorite);
}
.latency-chip {
  flex: none;
  margin-left: auto;
  padding: 1px 5px;
  border-radius: 4px;
  font: 10.5px/1.15 var(--mono);
  font-variant-numeric: tabular-nums;
}
.latency-chip[data-tone='good'] {
  color: var(--status-connected);
  background: color-mix(in srgb, var(--status-connected) 13%, transparent);
}
.latency-chip[data-tone='warn'] {
  color: var(--broadcast);
  background: var(--broadcast-soft);
}
.latency-chip[data-tone='bad'] {
  color: var(--error);
  background: var(--danger-soft);
}
.latency-chip[data-tone='testing'] {
  color: var(--muted);
}
@media (prefers-reduced-motion: no-preference) {
  .host {
    transition:
      background-color 130ms var(--ease),
      --host-action-opacity 130ms var(--ease);
  }
  .check-ring {
    transition:
      background-color 120ms var(--ease),
      border-color 120ms var(--ease);
  }
  .check-ring svg {
    transition:
      opacity 120ms var(--ease),
      scale 140ms var(--settle);
  }
  .gold {
    transition:
      scale 220ms var(--settle),
      opacity 140ms var(--ease);
  }
  .status-dot {
    transition:
      background-color 150ms var(--ease),
      box-shadow 130ms var(--ease),
      scale 180ms var(--settle),
      opacity 140ms var(--ease);
  }
  .host.dragging .gold,
  .host.dragging .status-dot {
    transition: none;
  }
  .status-dot[data-state='connecting'] {
    animation: status-pulse 1.4s ease-in-out infinite;
  }
  @keyframes status-pulse {
    0%,
    100% {
      opacity: 1;
    }
    50% {
      opacity: 0.4;
    }
  }
  @starting-style {
    .gold {
      opacity: 0;
      scale: 0.5;
    }
    .status-dot {
      opacity: 0;
      scale: 0.4;
    }
  }
}
</style>
