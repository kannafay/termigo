<script setup lang="ts">
import { computed, shallowRef } from 'vue'
import { RadioGroupItem, RadioGroupRoot } from 'reka-ui'

const props = defineProps<{ label: string; items: readonly { value: string; label: string }[] }>()
const value = defineModel<string>({ required: true })
const selected = computed(() => props.items.findIndex((item) => item.value === value.value))
const preview = shallowRef<number>()
const position = computed(() => preview.value ?? selected.value)
const active = computed(() => Math.round(position.value))
let drag: { id: number; x: number; start: number; step: number } | undefined

// Commit on release so dragging across a segment never resets its form fields.
function grab(event: PointerEvent) {
  if (!event.isPrimary || event.button !== 0 || drag) return
  const item = event.target as HTMLElement
  if (!item.matches('[role="radio"][aria-checked="true"]:enabled')) return
  const track = event.currentTarget as HTMLElement
  const step = item.getBoundingClientRect().width + parseFloat(getComputedStyle(track).columnGap)
  drag = { id: event.pointerId, x: event.clientX, start: selected.value, step }
  track.setPointerCapture(event.pointerId)
}

function slide(event: PointerEvent) {
  if (drag?.id !== event.pointerId) return
  const next = drag.start + (event.clientX - drag.x) / drag.step
  preview.value = Math.max(0, Math.min(props.items.length - 1, next))
}

function release(event: PointerEvent) {
  if (drag?.id !== event.pointerId) return
  const index = active.value
  drag = undefined
  preview.value = undefined
  const item = props.items[index]
  if (event.type !== 'pointerup' || !item || index === selected.value) return
  value.value = item.value
  const track = event.currentTarget as HTMLElement
  track.querySelectorAll<HTMLElement>('[role="radio"]')[index]?.focus({ preventScroll: true })
}
</script>

<template>
  <RadioGroupRoot
    v-model="value"
    class="segments"
    :class="{ dragging: preview !== undefined }"
    :style="{ '--count': items.length, '--index': position }"
    :aria-label="label"
    orientation="horizontal"
    @pointerdown="grab"
    @pointermove="slide"
    @pointerup="release"
    @lostpointercapture="release"
    @pointercancel="release"
  >
    <span v-if="selected >= 0" aria-hidden="true" class="slider" />
    <RadioGroupItem
      v-for="(item, index) in items"
      :key="item.value"
      class="segment"
      :class="{ active: index === active }"
      :value="item.value"
    >
      {{ item.label }}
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
  height: var(--control-height);
  gap: var(--segment-gap);
  padding: 3px;
  background: var(--field-surface);
  border: 1px solid var(--input-border);
  border-radius: var(--control-radius);
  touch-action: pan-y;
}
.slider {
  position: absolute;
  grid-area: 1 / 1 / 2 / 2;
  inset: 0;
  border-radius: 5px;
  background: color-mix(in srgb, var(--accent) 18%, var(--highlight));
  box-shadow:
    inset 0 0 0 1px #ffffff12,
    0 1px 3px #08091545;
  transform: translateX(calc(var(--index) * (100% + var(--segment-gap))));
  pointer-events: none;
}
.segment {
  position: relative;
  min-width: 0;
  border-radius: 5px;
  color: var(--muted);
  font: 500 14px/20px var(--font);
}
.segments:not(.dragging) .segment:enabled:hover,
.segment.active {
  color: var(--ink);
}
.dragging,
.dragging .segment {
  cursor: grabbing;
}
@media (prefers-reduced-motion: no-preference) {
  .segments:not(.dragging) .slider {
    transition: transform 180ms var(--ease);
  }
}
@media (forced-colors: active) {
  .slider {
    border: 2px solid Highlight;
  }
}
</style>
