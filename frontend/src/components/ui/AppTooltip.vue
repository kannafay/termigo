<script setup lang="ts">
import { shallowRef, watchEffect } from 'vue'
import { TooltipContent, TooltipPortal, TooltipRoot, TooltipTrigger } from 'reka-ui'
import { useCoveredByDialog, useOverlayZIndex } from './dialogLayer'

const props = defineProps<{
  text: string
  side?: 'top' | 'right' | 'bottom' | 'left'
  sideOffset?: number
  disabled?: boolean
}>()
const open = shallowRef(false)
const covered = useCoveredByDialog()
const overlayZ = useOverlayZIndex(6)

// A WebView hidden in the tray may never receive pointerleave.
watchEffect((onCleanup) => {
  if (!open.value) return
  const close = () => {
    open.value = false
  }
  if (props.disabled || covered.value || !document.hasFocus()) return close()
  window.addEventListener('blur', close)
  onCleanup(() => window.removeEventListener('blur', close))
})
</script>

<template>
  <TooltipRoot v-model:open="open" :disabled="disabled || covered">
    <TooltipTrigger as-child>
      <slot />
    </TooltipTrigger>
    <TooltipPortal>
      <TooltipContent
        class="app-tooltip"
        :style="{ zIndex: overlayZ }"
        :aria-label="text"
        :side="side ?? 'bottom'"
        :side-offset="sideOffset ?? 6"
        :collision-padding="10"
        hide-when-detached
      >
        {{ text }}
      </TooltipContent>
    </TooltipPortal>
  </TooltipRoot>
</template>

<style scoped>
:deep(.app-tooltip) {
  max-width: min(420px, 90vw);
  white-space: pre-line;
  overflow-wrap: anywhere;
  background: var(--panel);
  color: var(--ink);
  border: 1px solid var(--border);
  border-radius: var(--control-radius);
  box-shadow: var(--menu-shadow);
  font-size: 12px;
  padding: 6px 10px;
  z-index: 12;
}
@media (prefers-reduced-motion: no-preference) {
  :deep(.app-tooltip) {
    transition: opacity 100ms var(--ease);
  }
  @starting-style {
    :deep(.app-tooltip) {
      opacity: 0;
    }
  }
}
</style>
