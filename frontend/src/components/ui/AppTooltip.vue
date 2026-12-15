<script setup lang="ts">
import { shallowRef } from 'vue'
import { TooltipContent, TooltipPortal, TooltipProvider, TooltipRoot, TooltipTrigger } from 'reka-ui'

defineProps<{ text: string }>()
const open = shallowRef(false)
</script>

<template>
  <TooltipProvider :delay-duration="400" ignore-non-keyboard-focus>
    <TooltipRoot v-model:open="open">
      <TooltipTrigger as-child @contextmenu.prevent="open = true">
        <slot />
      </TooltipTrigger>
      <TooltipPortal>
        <TooltipContent class="app-tooltip" side="bottom" :side-offset="6" :collision-padding="10">
          {{ text }}
        </TooltipContent>
      </TooltipPortal>
    </TooltipRoot>
  </TooltipProvider>
</template>

<style scoped>
:deep(.app-tooltip) {
  max-width: min(420px, 90vw);
  overflow-wrap: anywhere;
  background: var(--panel);
  color: var(--ink);
  border: 1px solid var(--border);
  border-radius: var(--control-radius);
  box-shadow: var(--shadow);
  font-size: 12px;
  padding: 6px 10px;
  z-index: 4;
}
</style>
