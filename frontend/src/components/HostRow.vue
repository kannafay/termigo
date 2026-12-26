<script setup lang="ts">
import { t } from '../i18n.ts'
import { computed } from 'vue'
import { FolderCode, FolderInput, FolderOpen, Pencil, SquareTerminal, Star, Trash2, X } from 'lucide-vue-next'
import { formatTarget } from '../composables/useHosts'
import { hostBadgeStyle } from '../hosts/appearance'
import type { HostSessionItem } from '../hosts/sessions'
import type { HostStatusSummary } from '../hosts/status'
import { hostIconComponent } from './hostAppearance'
import type { Host } from '../desktop'
import ActionMenu from './ui/ActionMenu.vue'
import AppTooltip from './ui/AppTooltip.vue'

const { host, selected, dragging, status, sessions } = defineProps<{
  host: Host
  selected: boolean
  inFavorites: boolean
  dragging?: boolean
  status?: HostStatusSummary
  sessions?: HostSessionItem[]
}>()
const statusLabel = computed(() => {
  if (!status) return ''
  if (status.state === 'connected') return status.count > 1 ? t('已连接 · {0} 个会话', status.count) : t('已连接')
  return t('连接中…')
})
const emit = defineEmits<{
  connect: []
  newSession: []
  selectTab: [key: number]
  closeTab: [key: number]
  files: []
  project: []
  edit: []
  move: []
  favorite: []
  remove: []
}>()
const actions = computed(() => [
  ...(sessions?.length
    ? [{ label: t('新建终端会话'), icon: SquareTerminal, run: () => emit('newSession') }]
    : []),
  { label: t('打开 SFTP'), icon: FolderOpen, run: () => emit('files') },
  { label: t('打开远程项目'), icon: FolderCode, run: () => emit('project') },
  { label: t('编辑主机'), icon: Pencil, separatorBefore: true, run: () => emit('edit') },
  { label: t('移动到分组'), icon: FolderInput, run: () => emit('move') },
  { label: host.favorite ? t('取消收藏') : t('收藏主机'), icon: Star, run: () => emit('favorite') },
  { label: t('删除主机'), icon: Trash2, danger: true, separatorBefore: true, run: () => emit('remove') },
])

function onOpenClick(event: MouseEvent) {
  if (event.ctrlKey || event.metaKey) emit('newSession')
  else emit('connect')
}

function sessionIcon(kind: HostSessionItem['kind']) {
  if (kind === 'sftp') return FolderOpen
  if (kind === 'project') return FolderCode
  return SquareTerminal
}
</script>

<template>
  <div class="host-entry">
    <ActionMenu v-slot="{ open }" context :label="t('{0} 主机操作', host.name)" :items="actions">
      <div class="host" :class="{ selected, 'menu-open': open }">
        <AppTooltip
          :text="[host.name, statusLabel, host.group, formatTarget(host)].filter(Boolean).join('\n')"
          side="right"
          :side-offset="20"
          :disabled="open || dragging"
        >
          <button
            class="open-host"
            :aria-current="selected || undefined"
            :aria-label="
              statusLabel
                ? t('连接 {0} {1}', host.name, `${statusLabel} ${formatTarget(host)}`)
                : t('连接 {0} {1}', host.name, formatTarget(host))
            "
            @click="onOpenClick"
            @auxclick.middle.prevent="emit('newSession')"
          >
            <span class="server" :style="hostBadgeStyle(host.color, host.icon)">
              <component :is="hostIconComponent(host.icon)" :size="16" />
              <span v-if="status" class="status-dot" :data-state="status.state" aria-hidden="true" />
            </span>
            <span class="name">
              <Star v-if="host.favorite && !inFavorites" :size="12" class="gold" fill="currentColor" />
              <span class="truncate">{{ host.name }}</span>
            </span>
            <small class="truncate">{{ formatTarget(host, false) }}</small>
          </button>
        </AppTooltip>
        <span v-if="sessions && sessions.length > 1" class="session-count" aria-hidden="true">
          {{ sessions.length }}
        </span>
        <div class="more">
          <ActionMenu align="start" :label="t('{0} 更多操作', host.name)" :items="actions" />
        </div>
      </div>
    </ActionMenu>
    <div v-if="sessions?.length" class="host-sessions" role="list" :aria-label="t('{0} 活跃会话', host.name)">
      <div
        v-for="item in sessions"
        :key="item.key"
        class="session-chip"
        :class="{ active: item.active }"
        role="listitem"
      >
        <button
          type="button"
          class="session-select"
          :aria-current="item.active ? 'page' : undefined"
          @click="emit('selectTab', item.key)"
          @auxclick.middle.prevent="emit('closeTab', item.key)"
        >
          <component :is="sessionIcon(item.kind)" :size="13" class="session-icon" aria-hidden="true" />
          <span class="truncate">{{ item.label }}</span>
        </button>
        <button
          type="button"
          class="session-close"
          :aria-label="t('关闭 {0}', item.label)"
          @click.stop="emit('closeTab', item.key)"
        >
          <X :size="12" aria-hidden="true" />
        </button>
      </div>
    </div>
  </div>
</template>

<style scoped>
@property --host-action-opacity {
  syntax: '<number>';
  inherits: true;
  initial-value: 0;
}
.host-entry {
  min-width: 0;
}
.host,
.name {
  display: flex;
  align-items: center;
}
.host {
  --row-end: 4px;
  --row-hover-bg: color-mix(in srgb, var(--ink) 5%, var(--sidebar));
  --row-selected-bg: color-mix(in srgb, var(--accent) 10%, var(--sidebar));
  --row-selected-hover-bg: color-mix(in srgb, var(--accent) 14%, var(--sidebar));
  --row-bg: var(--sidebar);
  position: relative;
  border-radius: var(--control-radius);
  padding: 0 var(--row-end) 0 8px;
  margin-bottom: 2px;
}
.host.selected {
  --row-bg: var(--row-selected-bg);
  background: var(--row-selected-bg);
}
.host:hover,
.host.menu-open,
.host:has([aria-expanded='true']) {
  --row-bg: var(--row-hover-bg);
  background: var(--row-hover-bg);
}
.host.selected:hover,
.host.selected.menu-open,
.host.selected:has([aria-expanded='true']) {
  --row-bg: var(--row-selected-hover-bg);
  background: var(--row-selected-hover-bg);
}
.host:hover,
.host:has(:focus-visible, [aria-expanded='true']) {
  --host-action-opacity: 1;
}
.session-count {
  position: absolute;
  right: 8px;
  min-width: 18px;
  height: 18px;
  padding: 0 5px;
  border-radius: 999px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  font-size: 11px;
  font-weight: 550;
  font-variant-numeric: tabular-nums;
  color: var(--muted);
  background: color-mix(in srgb, var(--ink) 6%, transparent);
  opacity: calc(1 - var(--host-action-opacity));
  pointer-events: none;
}
.host.selected .session-count {
  color: var(--accent);
  background: color-mix(in srgb, var(--accent) 14%, transparent);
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
.open-host {
  --line: 16px;
  display: grid;
  grid-template-columns: calc(2 * var(--line)) minmax(0, 1fr);
  column-gap: 8px;
  line-height: var(--line);
  border-radius: var(--control-radius);
  text-align: left;
  flex: 1;
  min-width: 0;
  padding: 10px 0;
}
.server {
  position: relative;
  grid-row: span 2;
  display: grid;
  place-items: center;
  background: var(--accent-soft);
  color: var(--accent);
  border-radius: var(--control-radius);
}
.status-dot {
  position: absolute;
  right: -2px;
  bottom: -2px;
  width: 8px;
  height: 8px;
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
  font-weight: 520;
  gap: 6px;
}
.host.selected .name {
  color: var(--strong);
  font-weight: 580;
}
.open-host small {
  color: var(--muted);
  font-size: 12px;
}
.gold {
  color: var(--favorite);
}
.host-sessions {
  display: grid;
  gap: 1px;
  margin: -1px 0 4px 40px;
  padding-inline-end: 2px;
}
.session-chip {
  display: flex;
  align-items: center;
  min-width: 0;
  height: 26px;
  border-radius: 6px;
  padding: 0 3px 0 0;
}
.session-chip:hover {
  background: var(--hover);
}
.session-chip.active {
  background: var(--accent-soft);
}
.session-chip.active:hover {
  background: color-mix(in srgb, var(--accent) 16%, transparent);
}
.session-select {
  flex: 1;
  min-width: 0;
  height: 100%;
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 0 6px 0 8px;
  border-radius: 6px;
  color: var(--muted);
  font-size: 12px;
  text-align: left;
}
.session-chip:hover .session-select {
  color: var(--ink);
}
.session-chip.active .session-select {
  color: var(--accent);
  font-weight: 520;
}
.session-icon {
  flex: none;
  opacity: 0.85;
}
.session-close {
  flex: none;
  width: 20px;
  height: 20px;
  border-radius: 5px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  color: var(--muted);
  opacity: 0;
}
.session-chip:hover .session-close,
.session-chip.active .session-close,
.session-chip:focus-within .session-close {
  opacity: 1;
}
.session-close:hover {
  color: var(--ink);
  background: color-mix(in srgb, var(--ink) 8%, transparent);
}
@media (hover: none) {
  .session-close {
    opacity: 1;
  }
}
@media (prefers-reduced-motion: no-preference) {
  .host {
    transition:
      background-color 130ms var(--ease),
      --host-action-opacity 130ms var(--ease);
  }
  .session-chip,
  .session-close {
    transition:
      background-color 110ms var(--ease),
      color 110ms var(--ease),
      opacity 110ms var(--ease);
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
