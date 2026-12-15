<script setup lang="ts">
import { RadioGroupItem, RadioGroupRoot } from 'reka-ui'

defineProps<{ label: string; items: readonly { value: string; label: string }[] }>()
const value = defineModel<string>({ required: true })
</script>

<template>
  <RadioGroupRoot v-model="value" class="segments" :aria-label="label" orientation="horizontal">
    <RadioGroupItem v-for="item in items" :key="item.value" class="segment" :value="item.value">
      {{ item.label }}
    </RadioGroupItem>
  </RadioGroupRoot>
</template>

<style scoped>
.segments {
  display: flex;
  gap: 3px;
  padding: 3px;
  background: var(--input);
  border: 1px solid var(--border);
  border-radius: var(--control-radius);
}
.segment {
  flex: 1;
  min-height: 28px;
  border-radius: 5px;
  color: var(--muted);
}
.segment:enabled:hover {
  color: var(--ink);
  background: var(--hover);
}
.segment[data-state='checked'],
.segment[data-state='checked']:enabled:hover {
  background: var(--highlight);
  color: var(--ink);
  font-weight: 550;
}
</style>
