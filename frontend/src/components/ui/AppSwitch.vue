<script setup lang="ts">
import { SwitchRoot, SwitchThumb } from 'reka-ui'
// A tooltip trigger may forward an undefined type. Never submit the parent form.
defineOptions({ inheritAttrs: false })
const checked = defineModel<boolean>({ required: true })
</script>

<template>
  <SwitchRoot v-bind="$attrs" v-model="checked" class="switch" type="button">
    <SwitchThumb class="thumb" />
  </SwitchRoot>
</template>

<style scoped>
.switch {
  display: grid;
  align-items: center;
  width: 38px;
  height: 28px;
}
.switch::before,
.thumb {
  grid-area: 1 / 1;
  border-radius: 999px;
}
.switch::before {
  content: '';
  height: 22px;
  background: color-mix(in srgb, var(--ink) 18%, transparent);
}
.thumb {
  width: 16px;
  height: 16px;
  margin-left: 3px;
  background: #ffffff;
}
.switch[aria-checked='true']::before {
  background: var(--accent-fill);
}
.switch[aria-checked='true'] .thumb {
  background: var(--accent-ink);
  transform: translateX(16px);
}
.switch:enabled:hover::before {
  background: color-mix(in srgb, var(--ink) 26%, transparent);
}
.switch[aria-checked='true']:enabled:hover::before {
  background: var(--accent-fill-hover);
}
.switch:focus-visible {
  outline-offset: 1px;
  border-radius: var(--control-radius);
}
@media (prefers-reduced-motion: no-preference) {
  .switch::before,
  .thumb {
    transition:
      background-color 140ms var(--ease),
      transform 140ms var(--ease);
  }
}
</style>
