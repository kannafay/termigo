<script setup lang="ts">
import AppTooltip from './AppTooltip.vue'

defineProps<{
  label: string
  color: string
  variant?: 'tile' | 'chip'
}>()
defineEmits<{ change: [color: string] }>()
</script>

<template>
  <label v-if="variant === 'chip'" class="chip">
    <span class="chip-swatch" :style="{ backgroundColor: color }" aria-hidden="true" />
    <span class="chip-meta">
      <span class="chip-label truncate">{{ label }}</span>
      <span class="chip-hex">{{ color.toUpperCase() }}</span>
    </span>
    <input
      type="color"
      class="native-picker"
      :aria-label="label"
      :value="color"
      @input="$emit('change', ($event.target as HTMLInputElement).value)"
    />
  </label>
  <AppTooltip v-else :text="label + ' ' + color.toUpperCase()" side="top">
    <label class="tile" :style="{ backgroundColor: color }">
      <input
        type="color"
        class="native-picker"
        :aria-label="label"
        :value="color"
        @input="$emit('change', ($event.target as HTMLInputElement).value)"
      />
    </label>
  </AppTooltip>
</template>

<style scoped>
.chip {
  position: relative;
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  padding: 7px 9px;
  border-radius: var(--control-radius);
  border: 1px solid var(--separator);
  background: var(--field-surface);
  cursor: pointer;
}
.chip:hover {
  border-color: color-mix(in srgb, var(--input-border) 70%, var(--muted));
}
.chip:has(:focus-visible) {
  border-color: var(--accent);
  box-shadow: var(--focus-ring);
}
.chip-swatch {
  flex: none;
  width: 22px;
  height: 22px;
  border-radius: 6px;
  box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--ink) 16%, transparent);
}
.chip-meta {
  display: grid;
  min-width: 0;
  gap: 1px;
}
.chip-label {
  font-size: 12.5px;
  font-weight: 500;
  line-height: 1.2;
  color: var(--ink);
}
.chip-hex {
  font: 11px/1.2 var(--mono);
  font-variant-numeric: tabular-nums;
  color: var(--muted);
}
.tile {
  position: relative;
  display: block;
  width: 100%;
  min-width: 0;
  height: 24px;
  border-radius: 5px;
  box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--ink) 15%, transparent);
  cursor: pointer;
}
.tile:hover {
  z-index: 2;
  outline: 2px solid var(--accent);
  outline-offset: 1px;
}
.tile:has(:focus-visible) {
  z-index: 3;
  outline: 2px solid var(--accent);
  outline-offset: 1px;
}
.native-picker {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  opacity: 0;
  cursor: pointer;
}
@media (prefers-reduced-motion: no-preference) {
  .chip {
    transition:
      border-color 110ms var(--focus-ease),
      box-shadow 120ms var(--focus-ease);
  }
  .tile {
    transition: outline-color 110ms var(--ease);
  }
}
</style>
