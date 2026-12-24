<script setup lang="ts">
import { t } from '../i18n.ts'
import { onBeforeUnmount, onMounted, useTemplateRef } from 'vue'
import type { Host } from '../desktop'
import { splitActions } from '../composables/useTabActions'
import type { PaneLayout } from '../terminal/layout'
import TerminalPane from './TerminalPane.vue'
import ResizeHandle from './ui/ResizeHandle.vue'

const props = defineProps<{
  layout: PaneLayout
  host: Host | null
  shell?: string
  active: boolean
  skipForwards: boolean
  autoReconnect: boolean
}>()
const emit = defineEmits<{ close: []; connected: [host: Host] }>()
const area = useTemplateRef('area')
const panes = useTemplateRef('panes')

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
  <div ref="area" class="terminals" :inert="!active">
    <TerminalPane
      v-for="pane in layout.bounds.width ? layout.geometry.panes : []"
      :key="pane.key"
      ref="panes"
      :style="position(pane)"
      :host="host"
      :shell="shell"
      :active="active"
      :focused="layout.current === pane.key"
      :skip-forwards="skipForwards || pane.key !== 0"
      :pane-actions="() => splitActions(layout, pane.key)"
      :auto-reconnect="autoReconnect"
      :class="{ selected: layout.current === pane.key && layout.geometry.panes.length > 1 }"
      @pointerdown.capture="layout.current = pane.key"
      @focusin="layout.current = pane.key"
      @connected="emit('connected', $event)"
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
</template>

<style scoped>
.terminals {
  position: absolute;
  inset: 0;
  overflow: clip;
}
.terminals[inert] {
  visibility: hidden;
}
.selected {
  box-shadow: inset 0 2px var(--accent);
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
