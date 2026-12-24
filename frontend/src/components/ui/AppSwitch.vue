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
  background: var(--button-hover);
  box-shadow: inset 0 0 0 1px var(--separator);
}
.thumb {
  width: 16px;
  height: 16px;
  margin-left: 3px;
  background: #ffffff;
  box-shadow: 0 1px 2px #00000038;
}
.switch[aria-checked='true']::before {
  background: var(--accent-fill);
  box-shadow: none;
}
.switch[aria-checked='true'] .thumb {
  background: var(--accent-ink);
  transform: translateX(16px);
}
.switch:enabled:hover::before {
  background: color-mix(in srgb, var(--button-hover) 75%, var(--muted));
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
