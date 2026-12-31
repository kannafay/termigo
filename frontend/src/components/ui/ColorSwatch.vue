<script setup lang="ts">
import { t } from '../../i18n.ts'
import { computed, shallowRef, useTemplateRef, watch } from 'vue'
import { Pipette } from 'lucide-vue-next'
import {
  PopoverContent,
  PopoverPortal,
  PopoverRoot,
  PopoverTrigger,
  type PointerDownOutsideEvent,
} from 'reka-ui'
import { clamp01, hexToHsv, hsvToHex, normalizeHexInput } from '../../color'
import AppTooltip from './AppTooltip.vue'
import { useOverlayZIndex } from './dialogLayer'

type ScreenEyeDropper = { open: () => Promise<{ sRGBHex: string }> }
type EyeDropperWindow = Window & { EyeDropper?: new () => ScreenEyeDropper }

const props = withDefaults(
  defineProps<{
    label: string
    color: string
    variant?: 'row' | 'dot'
  }>(),
  { variant: 'dot' },
)
const emit = defineEmits<{ change: [color: string] }>()

const open = shallowRef(false)
const overlayZ = useOverlayZIndex(5)
const padEl = useTemplateRef('padEl')
const hueEl = useTemplateRef('hueEl')

const hue = shallowRef(0)
const sat = shallowRef(0)
const val = shallowRef(0)
const hexDraft = shallowRef('')
const editingHex = shallowRef(false)
const hexInvalid = shallowRef(false)
const hasEyeDropper = typeof window !== 'undefined' && typeof (window as EyeDropperWindow).EyeDropper === 'function'

let activeDrag: 'pad' | 'hue' | null = null
let dragPointerId = -1

const displayHex = computed(() => (normalizeHexInput(props.color) ?? props.color).toUpperCase())
const currentHex = computed(() => hsvToHex({ h: hue.value, s: sat.value, v: val.value }))
const pureHue = computed(() => hsvToHex({ h: hue.value, s: 1, v: 1 }))
const padThumbStyle = computed(() => ({
  left: `${sat.value * 100}%`,
  top: `${(1 - val.value) * 100}%`,
  backgroundColor: currentHex.value,
}))
const hueThumbStyle = computed(() => ({
  '--hue-pos': String(clamp01(hue.value / 360)),
  backgroundColor: pureHue.value,
}))

function syncFromColor(hex: string, preserveHue: boolean) {
  const normalized = normalizeHexInput(hex) ?? '#000000'
  const hsv = hexToHsv(normalized)
  if (!preserveHue || (hsv.s > 0 && hsv.v > 0)) hue.value = hsv.h
  sat.value = hsv.s
  val.value = hsv.v
  if (!editingHex.value) {
    hexDraft.value = normalized.toUpperCase()
    hexInvalid.value = false
  }
}

watch(
  () => props.color,
  (next) => {
    const normalized = normalizeHexInput(next)
    if (normalized && normalized === currentHex.value) {
      if (!editingHex.value) hexDraft.value = normalized.toUpperCase()
      return
    }
    syncFromColor(next, open.value)
  },
  { immediate: true },
)

watch(open, (isOpen) => {
  if (!isOpen) {
    activeDrag = null
    dragPointerId = -1
    editingHex.value = false
    hexInvalid.value = false
    return
  }
  editingHex.value = false
  hexInvalid.value = false
  syncFromColor(props.color, false)
})

function emitHsv() {
  const next = currentHex.value
  hexDraft.value = next.toUpperCase()
  hexInvalid.value = false
  if (next !== (normalizeHexInput(props.color) ?? props.color.toLowerCase())) {
    emit('change', next)
  }
}

function updatePad(clientX: number, clientY: number) {
  const el = padEl.value
  if (!el) return
  const rect = el.getBoundingClientRect()
  if (rect.width <= 0 || rect.height <= 0) return
  sat.value = clamp01((clientX - rect.left) / rect.width)
  val.value = clamp01(1 - (clientY - rect.top) / rect.height)
  emitHsv()
}

function updateHue(clientX: number) {
  const el = hueEl.value
  if (!el) return
  const rect = el.getBoundingClientRect()
  if (rect.width <= 0) return
  const ratio = clamp01((clientX - rect.left) / rect.width)
  hue.value = ratio >= 1 ? 359.99 : ratio * 360
  emitHsv()
}

function grabPad(event: PointerEvent) {
  if (!event.isPrimary || event.button !== 0) return
  event.preventDefault()
  const el = event.currentTarget as HTMLElement
  activeDrag = 'pad'
  dragPointerId = event.pointerId
  el.setPointerCapture(event.pointerId)
  el.focus({ preventScroll: true })
  updatePad(event.clientX, event.clientY)
}

function movePad(event: PointerEvent) {
  if (activeDrag !== 'pad' || event.pointerId !== dragPointerId) return
  updatePad(event.clientX, event.clientY)
}

function grabHue(event: PointerEvent) {
  if (!event.isPrimary || event.button !== 0) return
  event.preventDefault()
  const el = event.currentTarget as HTMLElement
  activeDrag = 'hue'
  dragPointerId = event.pointerId
  el.setPointerCapture(event.pointerId)
  el.focus({ preventScroll: true })
  updateHue(event.clientX)
}

function moveHue(event: PointerEvent) {
  if (activeDrag !== 'hue' || event.pointerId !== dragPointerId) return
  updateHue(event.clientX)
}

function releaseDrag(event: PointerEvent) {
  if (event.pointerId !== dragPointerId) return
  activeDrag = null
  dragPointerId = -1
}

function onPadKeydown(event: KeyboardEvent) {
  const step = event.shiftKey ? 0.08 : 0.02
  if (event.key === 'ArrowLeft') sat.value = clamp01(sat.value - step)
  else if (event.key === 'ArrowRight') sat.value = clamp01(sat.value + step)
  else if (event.key === 'ArrowUp') val.value = clamp01(val.value + step)
  else if (event.key === 'ArrowDown') val.value = clamp01(val.value - step)
  else return
  event.preventDefault()
  emitHsv()
}

function onHueKeydown(event: KeyboardEvent) {
  const step = event.shiftKey ? 15 : 3
  if (event.key === 'ArrowLeft' || event.key === 'ArrowDown') hue.value = Math.max(0, hue.value - step)
  else if (event.key === 'ArrowRight' || event.key === 'ArrowUp') hue.value = Math.min(359.99, hue.value + step)
  else return
  event.preventDefault()
  emitHsv()
}

function onHexInput(event: Event) {
  const raw = (event.target as HTMLInputElement).value
  hexDraft.value = raw
  const stripped = raw.trim().replace(/^#/, '')
  if (!stripped) {
    hexInvalid.value = false
    return
  }
  if (!/^[0-9a-f]{0,6}$/i.test(stripped)) {
    hexInvalid.value = true
    return
  }
  hexInvalid.value = false
  if (stripped.length === 6) {
    const parsed = normalizeHexInput(stripped)
    if (parsed) {
      syncFromColor(parsed, true)
      if (parsed !== (normalizeHexInput(props.color) ?? props.color.toLowerCase())) {
        emit('change', parsed)
      }
    }
  }
}

function commitHex() {
  editingHex.value = false
  const parsed = normalizeHexInput(hexDraft.value)
  if (parsed) {
    syncFromColor(parsed, true)
    hexDraft.value = parsed.toUpperCase()
    hexInvalid.value = false
    if (parsed !== (normalizeHexInput(props.color) ?? props.color.toLowerCase())) {
      emit('change', parsed)
    }
  } else {
    hexDraft.value = currentHex.value.toUpperCase()
    hexInvalid.value = false
  }
}

function onHexKeydown(event: KeyboardEvent) {
  if (event.key === 'Enter') {
    event.preventDefault()
    commitHex()
  } else if (event.key === 'Escape') {
    hexDraft.value = currentHex.value.toUpperCase()
    hexInvalid.value = false
  }
}

function preserveOnTextMenu(event: PointerDownOutsideEvent) {
  const target = event.detail.originalEvent.target
  if (target instanceof Element && target.closest('.text-context-menu')) event.preventDefault()
}

async function pickFromScreen() {
  const EyeDropperCtor = (window as EyeDropperWindow).EyeDropper
  if (!EyeDropperCtor) return
  try {
    const { sRGBHex } = await new EyeDropperCtor().open()
    const parsed = normalizeHexInput(sRGBHex)
    if (!parsed) return
    editingHex.value = false
    syncFromColor(parsed, false)
    emit('change', parsed)
  } catch {
    // User cancelled or screen sampling was unavailable.
  }
}
</script>

<template>
  <PopoverRoot v-model:open="open" modal>
    <PopoverTrigger v-if="variant === 'row'" as-child>
      <button type="button" class="swatch-row" :aria-label="label + ' ' + displayHex">
        <span class="row-name truncate">{{ label }}</span>
        <span class="row-value">
          <span class="row-hex">{{ displayHex }}</span>
          <span class="swatch-dot" :style="{ backgroundColor: color }" aria-hidden="true" />
        </span>
      </button>
    </PopoverTrigger>
    <AppTooltip v-else :text="label + ' ' + displayHex" :disabled="open" side="top">
      <PopoverTrigger as-child>
        <button
          type="button"
          class="dot-trigger"
          :style="{ backgroundColor: color }"
          :aria-label="label + ' ' + displayHex"
        />
      </PopoverTrigger>
    </AppTooltip>
    <PopoverPortal>
      <PopoverContent
        class="color-popover popup popup-surface"
        :style="{ zIndex: overlayZ }"
        side="bottom"
        align="end"
        :side-offset="8"
        :collision-padding="12"
        @pointer-down-outside="preserveOnTextMenu"
      >
        <div class="picker-head">
          <span class="picker-title truncate">{{ label }}</span>
          <span class="picker-hex">{{ currentHex.toUpperCase() }}</span>
        </div>
        <div
          ref="padEl"
          class="sv-pad"
          role="slider"
          tabindex="0"
          :aria-label="t('饱和度与明度')"
          :aria-valuetext="currentHex.toUpperCase()"
          :style="{ backgroundColor: pureHue }"
          @pointerdown="grabPad"
          @pointermove="movePad"
          @pointerup="releaseDrag"
          @pointercancel="releaseDrag"
          @lostpointercapture="releaseDrag"
          @keydown="onPadKeydown"
        >
          <span class="sv-thumb" :style="padThumbStyle" aria-hidden="true" />
        </div>
        <div
          ref="hueEl"
          class="hue-bar"
          role="slider"
          tabindex="0"
          :aria-label="t('色相')"
          :aria-valuemin="0"
          :aria-valuemax="360"
          :aria-valuenow="Math.round(hue)"
          @pointerdown="grabHue"
          @pointermove="moveHue"
          @pointerup="releaseDrag"
          @pointercancel="releaseDrag"
          @lostpointercapture="releaseDrag"
          @keydown="onHueKeydown"
        >
          <span class="hue-thumb" :style="hueThumbStyle" aria-hidden="true" />
        </div>
        <div class="hex-row">
          <div class="hex-field" :data-invalid="hexInvalid || undefined">
            <span class="live-dot" :style="{ backgroundColor: currentHex }" aria-hidden="true" />
            <input
              class="hex-input"
              type="text"
              autocomplete="off"
              spellcheck="false"
              maxlength="7"
              :aria-label="t('十六进制色值')"
              :aria-invalid="hexInvalid"
              :value="hexDraft"
              @focus="editingHex = true"
              @blur="commitHex"
              @input="onHexInput"
              @keydown="onHexKeydown"
            />
          </div>
          <button
            v-if="hasEyeDropper"
            type="button"
            class="icon-btn eyedropper"
            :aria-label="t('屏幕取色')"
            @click="pickFromScreen"
          >
            <Pipette :size="14" aria-hidden="true" />
          </button>
        </div>
      </PopoverContent>
    </PopoverPortal>
  </PopoverRoot>
</template>

<style scoped>
.swatch-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  width: 100%;
  min-width: 0;
  min-height: 46px;
  padding: 8px 14px;
  text-align: left;
  color: var(--ink);
}
.swatch-row:hover {
  background: var(--hover);
}
.swatch-row[data-state='open'] {
  background: var(--accent-soft);
}
.row-name {
  font-size: 13.5px;
  color: var(--ink);
}
.row-value {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  flex: none;
}
.row-hex {
  font: 12px/1 var(--mono);
  font-variant-numeric: tabular-nums;
  color: var(--muted);
}
.swatch-dot {
  width: 18px;
  height: 18px;
  border-radius: 999px;
  flex: none;
  box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--ink) 16%, transparent);
}
.swatch-row[data-state='open'] .swatch-dot {
  box-shadow:
    inset 0 0 0 1px color-mix(in srgb, var(--ink) 16%, transparent),
    0 0 0 2px var(--group-surface),
    0 0 0 3.5px var(--accent);
}
.dot-trigger {
  width: 22px;
  height: 22px;
  border-radius: 999px;
  flex: none;
  box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--ink) 16%, transparent);
}
.dot-trigger:hover,
.dot-trigger[data-state='open'],
.dot-trigger:focus-visible {
  outline: none;
  box-shadow:
    inset 0 0 0 1px color-mix(in srgb, var(--ink) 16%, transparent),
    0 0 0 2px var(--group-surface),
    0 0 0 3.5px var(--accent);
}
:deep(.color-popover) {
  width: 232px;
  padding: 12px;
  display: grid;
  gap: 10px;
  outline: none;
  transform-origin: var(--reka-popover-content-transform-origin);
  --popup-scale: 0.96;
}
.picker-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}
.picker-title {
  font-size: 12.5px;
  font-weight: 500;
  color: var(--ink);
}
.picker-hex {
  font: 11.5px/1 var(--mono);
  font-variant-numeric: tabular-nums;
  color: var(--muted);
}
.sv-pad {
  position: relative;
  height: 142px;
  border-radius: 8px;
  cursor: crosshair;
  touch-action: none;
  outline: none;
  background-image:
    linear-gradient(to top, #000000, transparent),
    linear-gradient(to right, #ffffff, transparent);
  box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--ink) 14%, transparent);
}
.sv-pad:focus-visible {
  box-shadow:
    inset 0 0 0 1px color-mix(in srgb, var(--ink) 14%, transparent),
    0 0 0 2px var(--accent);
}
.sv-thumb {
  position: absolute;
  width: 14px;
  height: 14px;
  border-radius: 999px;
  translate: -50% -50%;
  border: 2px solid #ffffff;
  box-shadow: 0 0 0 1px #0000004d;
  pointer-events: none;
}
.hue-bar {
  position: relative;
  height: 12px;
  border-radius: 999px;
  cursor: ew-resize;
  touch-action: none;
  outline: none;
  background: linear-gradient(
    to right,
    #ff0000 0%,
    #ffff00 17%,
    #00ff00 33%,
    #00ffff 50%,
    #0000ff 67%,
    #ff00ff 83%,
    #ff0000 100%
  );
  box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--ink) 12%, transparent);
}
.hue-bar:focus-visible {
  box-shadow:
    inset 0 0 0 1px color-mix(in srgb, var(--ink) 12%, transparent),
    0 0 0 2px var(--accent);
}
.hue-thumb {
  position: absolute;
  top: 50%;
  left: calc(6px + (100% - 12px) * var(--hue-pos, 0));
  width: 14px;
  height: 14px;
  border-radius: 999px;
  translate: -50% -50%;
  border: 2px solid #ffffff;
  box-shadow: 0 0 0 1px #0000004d;
  pointer-events: none;
}
.hex-row {
  display: flex;
  align-items: center;
  gap: 6px;
}
.hex-field {
  flex: 1;
  min-width: 0;
  display: flex;
  align-items: center;
  gap: 8px;
  height: 32px;
  padding: 0 9px;
  border: 1px solid var(--input-border);
  border-radius: 7px;
  background: var(--field-surface);
}
.hex-field:focus-within {
  border-color: var(--accent);
  box-shadow: var(--focus-ring);
}
.hex-field[data-invalid='true'] {
  border-color: var(--error);
}
.hex-field[data-invalid='true']:focus-within {
  box-shadow: 0 0 0 1px var(--error);
}
.live-dot {
  width: 15px;
  height: 15px;
  border-radius: 999px;
  flex: none;
  box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--ink) 16%, transparent);
}
.hex-input {
  flex: 1;
  min-width: 0;
  width: 100%;
  height: 100%;
  border: 0;
  background: transparent;
  padding: 0;
  color: var(--ink);
  font: 12.5px/1 var(--mono);
  font-variant-numeric: tabular-nums;
  text-transform: uppercase;
  outline: none;
}
.eyedropper {
  width: var(--control-height-sm);
  height: var(--control-height-sm);
  border: 1px solid var(--input-border);
  border-radius: var(--control-radius-sm);
  background: var(--field-surface);
  color: var(--label);
}
.eyedropper:enabled:hover {
  background: var(--field-hover);
  border-color: var(--input-border-hover);
  color: var(--ink);
}
@media (prefers-reduced-motion: no-preference) {
  .swatch-dot,
  .dot-trigger {
    transition: box-shadow 120ms var(--ease);
  }
  .hex-field {
    transition:
      border-color 90ms var(--focus-ease),
      box-shadow 120ms var(--focus-ease);
  }
}
</style>
