<script setup lang="ts">
import AppTooltip from './AppTooltip.vue'

defineProps<{ label: string; color: string }>()
defineEmits<{ change: [color: string] }>()
</script>

<template>
  <AppTooltip :text="label + ' ' + color.toUpperCase()">
    <input
      type="color"
      class="swatch"
      :aria-label="label"
      :value="color"
      @input="$emit('change', ($event.target as HTMLInputElement).value)"
    />
  </AppTooltip>
</template>

<style scoped>
.swatch {
  appearance: none;
  display: block;
  width: 100%;
  min-width: 0;
  height: 24px;
  padding: 0;
  background: transparent;
  border-radius: 6px;
  cursor: pointer;
}
.swatch::-webkit-color-swatch-wrapper {
  padding: 0;
}
.swatch::-webkit-color-swatch {
  border: 1px solid var(--separator);
  border-radius: inherit;
}
.swatch:hover,
.swatch:focus-visible {
  outline: 2px solid var(--accent);
  outline-offset: 2px;
}
@media (prefers-reduced-motion: no-preference) {
  .swatch {
    transition: outline-color 120ms var(--ease);
  }
}
</style>
