<script setup lang="ts">
import { t } from '../../i18n.ts'
import { onBeforeUnmount, shallowRef } from 'vue'
import { Separator } from 'reka-ui'
import AppTooltip from './AppTooltip.vue'
import AppTooltipProvider from './AppTooltipProvider.vue'

defineOptions({ inheritAttrs: false })
const props = defineProps<{ size: number; min: number; max: number; split?: 'x' | 'y'; reverse?: boolean }>()
const emit = defineEmits<{ preview: [size?: number]; change: [size?: number] }>()
const drag = shallowRef<{ id: number; handle: HTMLElement; origin: number; size: number }>()

function coordinate(event: PointerEvent) {
  return props.split === 'y' ? event.clientY : event.clientX
}

function clamp(size: number) {
  return Math.min(props.max, Math.max(props.min, Math.round(size)))
}

function start(event: PointerEvent) {
  if (!event.isPrimary || event.button !== 0 || drag.value) return
  // Keep focus in the active terminal or input on pointer resize.
  event.preventDefault()
  const handle = event.currentTarget as HTMLElement
  handle.setPointerCapture(event.pointerId)
  drag.value = { id: event.pointerId, handle, origin: coordinate(event), size: props.size }
  window.addEventListener('blur', cancel)
  window.addEventListener('keydown', escape, true)
}

function resize(event: PointerEvent) {
  const start = drag.value
  if (!start || event.pointerId !== start.id) return
  const delta = (coordinate(event) - start.origin) * (props.reverse ? -1 : 1)
  const size = clamp(start.size + delta)
  const moved = size !== Math.round(start.size)
  if (event.type === 'pointermove') {
    emit('preview', moved ? size : undefined)
  } else {
    cancel()
    if (moved) emit('change', size)
  }
}

function cancel() {
  const current = drag.value
  if (!current) return
  drag.value = undefined
  window.removeEventListener('blur', cancel)
  window.removeEventListener('keydown', escape, true)
  if (current.handle.hasPointerCapture(current.id)) current.handle.releasePointerCapture(current.id)
  emit('preview')
}

function escape(event: KeyboardEvent) {
  if (event.key !== 'Escape') return
  event.stopPropagation()
  cancel()
}

function onKey(event: KeyboardEvent) {
  if (drag.value || event.ctrlKey || event.altKey || event.metaKey) return
  const step = (event.shiftKey ? 1 : 8) * (props.reverse ? -1 : 1)
  switch (event.key) {
    case props.split === 'y' ? 'ArrowUp' : 'ArrowLeft':
      emit('change', clamp(props.size - step))
      break
    case props.split === 'y' ? 'ArrowDown' : 'ArrowRight':
      emit('change', clamp(props.size + step))
      break
    case 'Home':
      emit('change', props.min)
      break
    case 'End':
      emit('change', props.max)
      break
    case 'Enter':
      emit('change')
      break
    default:
      return
  }
  event.preventDefault()
}

onBeforeUnmount(cancel)
</script>

<template>
  <!-- Crossing the divider from another tooltip must not skip the delay. -->
  <AppTooltipProvider :delay-duration="850" :skip-delay-duration="0">
    <AppTooltip
      :text="split ? t('拖动调整大小，双击均分') : t('拖动调整宽度，双击恢复默认')"
      :side="split === 'y' ? 'bottom' : 'right'"
      :disabled="!!drag"
    >
      <Separator
        v-bind="$attrs"
        class="resize-handle"
        :orientation="split === 'y' ? 'horizontal' : 'vertical'"
        :data-split="split"
        tabindex="0"
        :aria-valuemin="min"
        :aria-valuemax="max"
        :aria-valuenow="Math.round(size)"
        :aria-valuetext="t('{0} 像素', Math.round(size))"
        :data-dragging="drag ? '' : undefined"
        @pointerdown="start"
        @pointermove="resize"
        @pointerup="resize"
        @pointercancel="cancel"
        @lostpointercapture="cancel"
        @dblclick.prevent="emit('change')"
        @keydown="onKey"
      />
    </AppTooltip>
  </AppTooltipProvider>
</template>

<style scoped>
.resize-handle {
  position: relative;
  z-index: 1;
  flex: 0 0 8px;
  /* The scrollbar sits immediately inside this strip. Keep both targets distinct. */
  margin-inline: calc(-1 * var(--scrollbar-edge)) calc(var(--scrollbar-edge) - 8px);
  touch-action: none;
  cursor: col-resize;
  outline: none;
  --wails-draggable: no-drag;
}
.resize-handle[hidden] {
  display: none;
}
.resize-handle::before {
  content: '';
  position: absolute;
  inset: 0 auto 0 calc(var(--scrollbar-edge) - 1px);
  width: 2px;
  background: var(--accent);
  opacity: 0;
}
.resize-handle[data-split] {
  position: absolute;
  margin: 0;
}
.resize-handle[data-split]::before {
  inset: 0 auto 0 var(--split-line, 50%);
  width: 0;
  background: none;
  border-left: 1px solid var(--border);
  opacity: 1;
}
.resize-handle[data-split='y'] {
  cursor: row-resize;
}
.resize-handle[data-split='y']::before {
  inset: var(--split-line, 50%) 0 auto;
  width: auto;
  height: 0;
  border-left: 0;
  border-top: 1px solid var(--border);
}
.resize-handle[data-split]:is(:hover, :focus-visible, [data-dragging])::before {
  border-color: var(--accent);
  opacity: 1;
}
.resize-handle[data-state='delayed-open']::before {
  opacity: 0.55;
}
.resize-handle:is(:focus-visible, [data-dragging])::before {
  opacity: 1;
  transition: none;
}
@media (prefers-reduced-motion: no-preference) {
  .resize-handle::before {
    transition:
      opacity 120ms var(--ease),
      background-color 120ms var(--ease),
      border-color 120ms var(--ease);
  }
}
</style>
