<script setup lang="ts">
import { t } from '../i18n.ts'
import { computed, onBeforeUnmount, onMounted, useTemplateRef } from 'vue'
import { Radio, X } from 'lucide-vue-next'
import type { Host } from '../desktop'
import { splitActions } from '../composables/useTabActions'
import { useBroadcastContext } from '../composables/useBroadcast'
import type { PaneLayout } from '../terminal/layout'
import TerminalPane from './TerminalPane.vue'
import AppTooltip from './ui/AppTooltip.vue'
import ResizeHandle from './ui/ResizeHandle.vue'

const props = defineProps<{
  tabKey: number
  title: string
  layout: PaneLayout
  host: Host | null
  shell?: string
  initialPath?: string
  active: boolean
  skipForwards: boolean
  autoReconnect: boolean
}>()
const emit = defineEmits<{
  close: []
  connected: [host: Host]
  openSftp: [host: Host, path: string]
  hostsUpdated: [hosts: Host[]]
}>()
const broadcast = useBroadcastContext()
const area = useTemplateRef('area')
const panes = useTemplateRef('panes')
const broadcasting = computed(() => broadcast.isTabBroadcasting(props.tabKey))
const broadcastLabel = computed(() =>
  broadcast.mode.value === 'tab'
    ? t('广播中 · 当前页签 {0} 屏', broadcast.activeCount.value)
    : t('广播中 · {0} 个会话', broadcast.activeCount.value),
)

function measure() {
  const el = area.value
  if (!el?.clientWidth || !el.clientHeight) return
  const { width, height } = props.layout.bounds
  if (el.clientWidth !== width || el.clientHeight !== height)
    props.layout.bounds = { x: 0, y: 0, width: el.clientWidth, height: el.clientHeight }
}
const observer = new ResizeObserver(measure)
onMounted(() => {
  measure()
  observer.observe(area.value!)
})
onBeforeUnmount(() => observer.disconnect())

function position(box: { x: number; y: number; width: number; height: number }) {
  return { left: box.x + 'px', top: box.y + 'px', width: box.width + 'px', height: box.height + 'px' }
}

function close(key: number) {
  if (props.layout.geometry.panes.length === 1) emit('close')
  else props.layout.close(key)
}
defineExpose({ focus: () => panes.value?.find((pane) => pane?.$props.focused)?.focus() })
</script>

<template>
  <div class="terminal-workspace" :inert="!active">
    <div v-if="broadcasting" class="broadcast-bar" role="status">
      <Radio class="broadcast-icon" :size="14" aria-hidden="true" />
      <span class="broadcast-label">{{ broadcastLabel }}</span>
      <button type="button" class="pill-btn" @click="broadcast.openDialog(tabKey)">{{ t('管理') }}</button>
      <AppTooltip :text="t('停止广播')" side="bottom">
        <button type="button" class="icon-btn pill-close" :aria-label="t('停止广播')" @click="broadcast.stop()">
          <X :size="14" />
        </button>
      </AppTooltip>
    </div>
    <div ref="area" class="terminals">
      <TerminalPane
        v-for="pane in layout.bounds.width ? layout.geometry.panes : []"
        :key="pane.key"
        ref="panes"
        :style="position(pane)"
        :tab-key="tabKey"
        :pane-key="pane.key"
        :pane-count="layout.geometry.panes.length"
        :title="title"
        :host="host"
        :shell="shell"
        :initial-path="pane.key === 0 ? initialPath : undefined"
        :active="active"
        :focused="layout.current === pane.key"
        :skip-forwards="skipForwards || pane.key !== 0"
        :pane-actions="() => splitActions(layout, pane.key)"
        :auto-reconnect="autoReconnect"
        :class="{ selected: layout.current === pane.key && layout.geometry.panes.length > 1 }"
        @pointerdown.capture="layout.current = pane.key"
        @focusin="layout.current = pane.key"
        @connected="emit('connected', $event)"
        @open-sftp="(h, p) => emit('openSftp', h, p)"
        @hosts-updated="emit('hostsUpdated', $event)"
        @close="close(pane.key)"
      />
      <ResizeHandle
        v-for="divider in layout.geometry.dividers"
        :key="'split-' + divider.split.key"
        :split="divider.split.axis"
        :style="position(divider)"
        :size="divider.size"
        :min="divider.min"
        :max="divider.max"
        :aria-label="divider.split.axis === 'x' ? t('调整左右分屏') : t('调整上下分屏')"
        @preview="layout.preview = $event === undefined ? undefined : { key: divider.split.key, size: $event }"
        @change="layout.resize(divider, $event)"
      />
    </div>
  </div>
</template>

<style scoped>
.terminal-workspace {
  position: absolute;
  inset: 0;
  display: flex;
  flex-direction: column;
  overflow: clip;
}
.terminal-workspace[inert] {
  visibility: hidden;
}
.terminals {
  position: relative;
  flex: 1;
  min-height: 0;
  overflow: clip;
}
.selected {
  box-shadow: inset 0 2px var(--accent);
}
.broadcast-bar {
  flex: none;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  height: 32px;
  padding-inline: 12px;
  background: color-mix(in srgb, var(--broadcast-soft) 72%, var(--panel));
  border-bottom: 1px solid color-mix(in srgb, var(--broadcast) 40%, var(--border));
  font-size: 12px;
  white-space: nowrap;
}
.broadcast-icon {
  color: var(--broadcast);
}
.broadcast-label {
  color: var(--ink);
  font-weight: 500;
}
.pill-btn {
  padding: 2px 8px;
  border-radius: 5px;
  font-size: 12px;
  color: var(--broadcast);
  background: var(--broadcast-soft);
}
.pill-btn:hover {
  background: color-mix(in srgb, var(--broadcast) 26%, transparent);
}
.pill-close {
  width: 22px;
  height: 22px;
}
@media (prefers-reduced-motion: no-preference) {
  .pane {
    transition:
      box-shadow 120ms var(--ease),
      opacity 120ms var(--ease);
  }
  @starting-style {
    .pane {
      opacity: 0;
    }
  }
}
</style>
