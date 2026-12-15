<script setup lang="ts">
import { TooltipProvider } from 'reka-ui'

defineProps<{ delayDuration?: number; skipDelayDuration?: number }>()
</script>

<template>
  <TooltipProvider
    :delay-duration="delayDuration ?? 400"
    :skip-delay-duration="skipDelayDuration"
    ignore-non-keyboard-focus
    disable-hoverable-content
  >
    <slot />
  </TooltipProvider>
</template>
