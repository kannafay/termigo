<script setup lang="ts" generic="T extends string">
import { computed, nextTick, useTemplateRef, type Component } from 'vue'
import { TabsContent, TabsIndicator, TabsList, TabsRoot, TabsTrigger } from 'reka-ui'
import ScrollArea from './ScrollArea.vue'

const props = defineProps<{
  label: string
  variant?: 'form'
  items: readonly {
    value: T
    label: string
    icon?: Component
    activeIconColor?: string
    activeIconFill?: string
    scroll?: boolean
  }[]
}>()
const active = defineModel<T>({ required: true })
const activeIndex = computed(() => props.items.findIndex((item) => item.value === active.value))
const bar = useTemplateRef('bar')

function focus() {
  bar.value?.querySelector<HTMLElement>('[role="tab"][aria-selected="true"]')?.focus({ preventScroll: true })
}
const panels = useTemplateRef('panels')

// Reka reveals a previously hidden panel after the model update.
async function focusInvalid() {
  await nextTick()
  await new Promise(requestAnimationFrame)
  const panel = panels.value?.querySelector<HTMLElement>('[role="tabpanel"][data-state="active"]')
  const control =
    panel?.querySelector<HTMLElement>('[aria-invalid="true"]') ??
    panel?.querySelector<HTMLElement>('input, [role="radio"][aria-checked="true"]')
  control?.focus()
}
defineExpose({ focus, focusInvalid })
</script>

<template>
  <TabsRoot
    v-model="active"
    class="tabs"
    :class="{ 'form-tabs': variant === 'form' }"
    :unmount-on-hide="variant !== 'form'"
  >
    <div ref="bar" class="bar">
      <TabsList class="tabs-list" :aria-label="label">
        <TabsTrigger v-for="item in items" :key="item.value" class="trigger" :value="item.value">
          <component
            :is="item.icon"
            v-if="item.icon"
            :size="15"
            :style="{ '--active-icon-color': item.activeIconColor, '--active-icon-fill': item.activeIconFill }"
            aria-hidden="true"
          />
          {{ item.label }}
        </TabsTrigger>
        <TabsIndicator class="indicator" />
      </TabsList>
      <slot name="actions" />
    </div>
    <div class="viewport">
      <div ref="panels" class="panels">
        <TabsContent
          v-for="(item, index) in items"
          :key="item.value"
          :as="item.scroll === false ? 'div' : ScrollArea"
          :padding="
            variant === 'form' && item.scroll !== false ? 'var(--field-gap) var(--scrollbar-space) var(--field-gap) 2px' : undefined
          "
          :fade="item.scroll === false ? undefined : true"
          :value="item.value"
          :style="{ '--exit-offset': index < activeIndex ? '-100%' : '100%' }"
          :inert="item.value !== active"
          :aria-hidden="item.value !== active"
          class="panel"
          :tabindex="-1"
        >
          <slot :value="item.value" />
        </TabsContent>
      </div>
    </div>
  </TabsRoot>
</template>

<style scoped>
.tabs {
  container-type: inline-size;
  display: flex;
  flex-direction: column;
  min-height: 0;
  flex: 1;
}
.bar,
.tabs-list {
  display: flex;
  align-items: center;
  gap: 2px;
}
.bar {
  padding-right: 4px;
  box-shadow: inset 0 -1px var(--hover);
}
.tabs-list {
  --tab-padding: 7px;
  position: relative;
  margin-right: auto;
  padding-block: 4px;
}
.trigger {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  height: var(--control-height);
  padding: 0 var(--tab-padding);
  border-radius: var(--control-radius);
  color: var(--muted);
  font-weight: 600;
  white-space: nowrap;
}
.trigger:hover,
.trigger[data-state='active'] {
  color: var(--ink);
}
.trigger:hover {
  background: var(--hover);
}
/* Keep the icon independent of the label's hover and selection colors. */
.trigger svg {
  color: var(--muted);
  fill: transparent;
}
.trigger[data-state='active'] svg {
  color: var(--active-icon-color, var(--accent));
  fill: var(--active-icon-fill, transparent);
}
.form-tabs :deep(.scroll-content) {
  align-content: start;
}
.form-tabs .bar {
  padding-right: 0;
}
.form-tabs .tabs-list {
  --tab-padding: 5px;
  flex: 1;
  padding-top: 0;
}
.form-tabs .trigger {
  justify-content: center;
  flex: 1;
  gap: 6px;
  font-size: 13px;
}
.form-tabs .viewport {
  /* Keep keyboard focus rings inside the clipping boundary. */
  margin-inline-start: -2px;
}
@container (max-width: 231px) {
  .bar,
  .tabs-list {
    gap: 0;
  }
  .bar {
    padding-right: 0;
  }
  .tabs-list {
    --tab-padding: 4px;
  }
  .trigger {
    font-size: 13px;
    gap: 3px;
  }
  .trigger svg {
    width: 14px;
    height: 14px;
  }
}
.indicator {
  position: absolute;
  bottom: 0;
  left: var(--tab-padding);
  width: calc(var(--reka-tabs-indicator-size) - 2 * var(--tab-padding));
  transform: translateX(var(--reka-tabs-indicator-position));
  height: 2px;
  border-radius: 2px;
  background: var(--accent);
  pointer-events: none;
}
.viewport {
  flex: 1;
  min-height: 0;
  /* Float the track in the sidebar's existing right padding. */
  margin-inline-end: calc(-1 * var(--scrollbar-space));
  overflow: clip;
}
.panels {
  display: grid;
  grid-template: minmax(0, 1fr) / minmax(0, 1fr);
  height: 100%;
}
.panel {
  grid-area: 1 / 1;
  min-width: 0;
  min-height: 0;
  outline: none;
}
@media (prefers-reduced-motion: no-preference) {
  .tabs {
    --slide-duration: 190ms;
  }
  .trigger svg {
    transition:
      color 130ms var(--ease),
      fill 130ms var(--ease);
  }
  .indicator {
    transition:
      transform var(--slide-duration) var(--ease),
      width var(--slide-duration) var(--ease);
  }
  /* Only the two visible panels travel, even when skipping several tabs. */
  .panel {
    transition:
      transform var(--slide-duration) var(--ease),
      opacity var(--slide-duration) ease-out;
  }
  .panel[inert]:not([hidden]) ~ .panel:not([inert]) {
    --enter-offset: 100%;
  }
  @starting-style {
    .panels:has(> .panel[inert]:not([hidden])) > .panel:not([inert]) {
      transform: translateX(var(--enter-offset, -100%));
      opacity: 0;
    }
  }
  /* Keep the outgoing panel mounted in Reka until it finishes sliding. */
  .panel[data-state='inactive']:not([hidden]) {
    transform: translateX(var(--exit-offset));
    opacity: 0;
    transition-timing-function: var(--ease), ease-in;
    animation: slide-out var(--slide-duration);
  }
  @keyframes slide-out {
    to {
      visibility: hidden;
    }
  }
}
</style>
