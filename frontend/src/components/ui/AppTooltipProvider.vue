<script setup lang="ts">
import { TooltipProvider } from 'reka-ui'

defineProps<{ delayDuration?: number; skipDelayDuration?: number }>()
</script>

<template>
  <TooltipProvider
    :delay-duration="delayDuration ?? 750"
    :skip-delay-duration="skipDelayDuration ?? 0"
    ignore-non-keyboard-focus
    disable-hoverable-content
  >
    <slot />
  </TooltipProvider>
</template>
