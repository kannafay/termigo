<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, shallowRef, useTemplateRef, watch, type Component } from 'vue'
import { RadioGroupItem, RadioGroupRoot } from 'reka-ui'

const props = withDefaults(
  defineProps<{
    label: string
    items: readonly { value: string; label: string; icon?: Component; disabled?: boolean }[]
    fit?: boolean
  }>(),
  { fit: true },
)
const value = defineModel<string>({ required: true })
const selected = computed(() => props.items.findIndex((item) => item.value === value.value))
const root = useTemplateRef<{ $el?: HTMLElement }>('root')
const metrics = shallowRef<{ left: number; width: number }[]>([])
const ready = shallowRef(false)
const preview = shallowRef<number>()
const position = computed(() => preview.value ?? selected.value)
const active = computed(() => Math.round(position.value))
let drag:
  | { id: number; x: number; start: number; step: number; rects?: { left: number; width: number }[] }
  | undefined
let observer: ResizeObserver | undefined
let readyFrame: number | undefined
let mounted = false

function trackEl() {
  return root.value?.$el instanceof HTMLElement ? root.value.$el : null
}

function cancelReady() {
  if (readyFrame !== undefined) {
    cancelAnimationFrame(readyFrame)
    readyFrame = undefined
  }
}

function enableReady() {
  if (ready.value || readyFrame !== undefined || !metrics.value.length) return
  readyFrame = requestAnimationFrame(() => {
    readyFrame = requestAnimationFrame(() => {
      readyFrame = undefined
      if (mounted && props.fit) ready.value = true
    })
  })
}

function measure() {
  if (!props.fit) return
  const track = trackEl()
  if (!track || track.offsetWidth === 0) return
  const buttons = Array.from(track.querySelectorAll<HTMLElement>('[role="radio"]'))
  if (!buttons.length) return
  const trackRect = track.getBoundingClientRect()
  const scaled = Math.abs(trackRect.width - track.offsetWidth) > 1
  metrics.value = buttons.map((button) => {
    if (scaled) return { left: button.offsetLeft, width: button.offsetWidth }
    const rect = button.getBoundingClientRect()
    return { left: rect.left - trackRect.left - track.clientLeft, width: rect.width }
  })
  enableReady()
}

function syncFit() {
  observer?.disconnect()
  observer = undefined
  cancelReady()
  if (!props.fit) {
    ready.value = false
    metrics.value = []
    return
  }
  const track = trackEl()
  if (!track) return
  measure()
  if (typeof ResizeObserver !== 'undefined') {
    observer = new ResizeObserver(measure)
    observer.observe(track)
  }
}

onMounted(() => {
  mounted = true
  syncFit()
  void document.fonts?.ready.then(() => {
    if (mounted && props.fit) measure()
  })
})
onBeforeUnmount(() => {
  mounted = false
  observer?.disconnect()
  cancelReady()
})
watch(
  () => props.fit,
  () => {
    if (mounted) void nextTick(syncFit)
  },
)
watch(
  () => props.items.map((item) => item.label),
  () => {
    if (mounted && props.fit) void nextTick(measure)
  },
  { flush: 'post' },
)
watch(
  selected,
  () => {
    if (mounted && props.fit) measure()
  },
  { flush: 'sync' },
)

const fitSliderStyle = computed(() => {
  if (!props.fit) return undefined
  const list = metrics.value
  if (!list.length || selected.value < 0) return { opacity: 0 }
  const pos = Math.max(0, Math.min(list.length - 1, position.value))
  const lo = Math.floor(pos)
  const hi = Math.min(list.length - 1, Math.ceil(pos))
  const t = pos - lo
  const a = list[lo]!
  const b = list[hi]!
  const left = a.left + (b.left - a.left) * t
  const width = a.width + (b.width - a.width) * t
  return { transform: `translateX(${left}px)`, width: `${width}px` }
})

// Commit on release so dragging across a segment never resets its form fields.
function grab(event: PointerEvent) {
  if (!event.isPrimary || event.button !== 0 || drag) return
  const item = (event.target as Element | null)?.closest<HTMLElement>('[role="radio"][aria-checked="true"]:enabled')
  if (!item) return
  const track = event.currentTarget as HTMLElement
  if (props.fit) {
    measure()
    drag = { id: event.pointerId, x: event.clientX, start: selected.value, step: 1, rects: metrics.value }
  } else {
    const step = item.getBoundingClientRect().width + parseFloat(getComputedStyle(track).columnGap)
    drag = { id: event.pointerId, x: event.clientX, start: selected.value, step }
  }
  track.setPointerCapture(event.pointerId)
}

function slide(event: PointerEvent) {
  if (drag?.id !== event.pointerId) return
  if (props.fit && drag.rects?.length) {
    const rects = drag.rects
    const startRect = rects[drag.start]
    if (!startRect) return
    const center = startRect.left + startRect.width / 2 + (event.clientX - drag.x)
    const centers = rects.map((r) => r.left + r.width / 2)
    if (center <= centers[0]!) {
      preview.value = 0
      return
    }
    const last = centers.length - 1
    if (center >= centers[last]!) {
      preview.value = last
      return
    }
    for (let i = 0; i < last; i++) {
      if (center >= centers[i]! && center <= centers[i + 1]!) {
        const span = centers[i + 1]! - centers[i]!
        preview.value = span > 0 ? i + (center - centers[i]!) / span : i
        return
      }
    }
    return
  }
  const next = drag.start + (event.clientX - drag.x) / drag.step
  preview.value = Math.max(0, Math.min(props.items.length - 1, next))
}

function release(event: PointerEvent) {
  if (drag?.id !== event.pointerId) return
  const index = active.value
  drag = undefined
  preview.value = undefined
  const item = props.items[index]
  if (event.type !== 'pointerup' || !item || item.disabled || index === selected.value) return
  value.value = item.value
  const track = event.currentTarget as HTMLElement
  track.querySelectorAll<HTMLElement>('[role="radio"]')[index]?.focus({ preventScroll: true })
}
</script>

<template>
  <RadioGroupRoot
    ref="root"
    v-model="value"
    class="segments"
    :class="{ fit, ready, dragging: preview !== undefined }"
    :style="{ '--count': items.length, '--index': position }"
    :aria-label="label"
    orientation="horizontal"
    @pointerdown="grab"
    @pointermove="slide"
    @pointerup="release"
    @lostpointercapture="release"
    @pointercancel="release"
  >
    <span v-if="selected >= 0" aria-hidden="true" class="slider" :style="fitSliderStyle" />
    <RadioGroupItem
      v-for="(item, index) in items"
      :key="item.value"
      class="segment"
      :class="{ active: index === active }"
      :value="item.value"
      :disabled="item.disabled"
    >
      <component :is="item.icon" v-if="item.icon" :size="14" aria-hidden="true" />
      <span>{{ item.label }}</span>
    </RadioGroupItem>
  </RadioGroupRoot>
</template>

<style scoped>
.segments {
  --segment-gap: 3px;
  display: grid;
  position: relative;
  grid-template-columns: repeat(var(--count), minmax(0, 1fr));
  grid-template-rows: minmax(0, 1fr);
  height: var(--control-height-sm);
  gap: var(--segment-gap);
  padding: 3px;
  background: var(--segment-track);
  border-radius: var(--control-radius-sm);
  touch-action: pan-y;
}
.segments.fit {
  display: inline-flex;
  align-items: stretch;
  width: fit-content;
  max-width: 100%;
  justify-self: start;
}
.slider {
  position: absolute;
  grid-area: 1 / 1 / 2 / 2;
  inset: 0;
  border-radius: 5px;
  background: var(--slider);
  box-shadow: var(--slider-shadow);
  transform: translateX(calc(var(--index) * (100% + var(--segment-gap))));
  pointer-events: none;
}
.segments.fit .slider {
  grid-area: auto;
  top: 3px;
  bottom: 3px;
  left: 0;
  right: auto;
  transform: none;
}
.segment {
  position: relative;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 5px;
  min-width: 0;
  padding-inline: 11px;
  border-radius: 5px;
  color: var(--muted);
  font: 500 13px/1.2 var(--font);
  white-space: nowrap;
}
.segments.fit .segment {
  flex: none;
}
.segments:not(.dragging) .segment:enabled:not(.active):hover {
  color: var(--label);
}
.segment.active {
  color: var(--strong);
}
.dragging,
.dragging .segment {
  cursor: grabbing;
}
@media (prefers-reduced-motion: no-preference) {
  .segments:not(.fit):not(.dragging) .slider {
    transition: transform var(--motion-tab) var(--motion-tab-ease);
  }
  .segments.fit.ready:not(.dragging) .slider {
    transition:
      transform var(--motion-tab) var(--motion-tab-ease),
      width var(--motion-tab) var(--motion-tab-ease);
  }
}
@media (forced-colors: active) {
  .segments {
    border: 1px solid CanvasText;
  }
  .slider {
    border: 2px solid Highlight;
  }
}
</style>
