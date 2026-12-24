<script setup lang="ts">
import { Check } from 'lucide-vue-next'
import { CheckboxIndicator, CheckboxRoot } from 'reka-ui'

const checked = defineModel<boolean>({ required: true })
</script>

<template>
  <CheckboxRoot
    class="checkbox"
    type="button"
    :model-value="checked"
    @update:model-value="checked = $event === true"
  >
    <span class="box">
      <CheckboxIndicator class="mark" force-mount><Check :size="13" /></CheckboxIndicator>
    </span>
    <slot />
  </CheckboxRoot>
</template>

<style scoped>
.checkbox {
  min-width: 28px;
  min-height: 28px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  color: var(--label);
  font-size: 13px;
  border-radius: 6px;
}
.box {
  display: grid;
  place-items: center;
  width: 16px;
  height: 16px;
  border-radius: 5px;
  border: 1px solid var(--button-hover);
  background: var(--field-surface);
  color: var(--accent-ink);
}
.mark {
  opacity: 0;
}
.mark svg {
  stroke-width: 3;
}
.checkbox:enabled:hover .box {
  border-color: var(--accent-hover);
}
.checkbox[aria-checked='true'] .box {
  background: var(--accent-fill);
  border-color: var(--accent-fill);
}
.checkbox[aria-checked='true'] .mark {
  opacity: 1;
}
.checkbox:enabled[aria-checked='true']:hover .box {
  background: var(--accent-fill-hover);
  border-color: var(--accent-fill-hover);
}
@media (prefers-reduced-motion: no-preference) {
  .box {
    transition:
      background-color 100ms var(--ease),
      border-color 100ms var(--ease);
  }
  .mark {
    transition: opacity 100ms var(--ease);
  }
}
</style>
