<script setup lang="ts" generic="T extends string">
import { computed, inject, nextTick, onBeforeUnmount, onMounted, shallowRef, useTemplateRef, watchEffect, type Component } from 'vue'
import { TabsContent, TabsIndicator, TabsList, TabsRoot, TabsTrigger } from 'reka-ui'
import ScrollArea from './ScrollArea.vue'
import { dialogRailHeaderKey } from './dialogLayer'

const props = defineProps<{
  label: string
  variant?: 'form' | 'rail'
  keepMounted?: boolean
  padding?: string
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
const compact = shallowRef(false)
const indicatorReady = shallowRef(false)
const rootEl = useTemplateRef('rootEl')
const bar = useTemplateRef('bar')
const panels = useTemplateRef('panels')

const isRail = computed(() => props.variant === 'rail')
const dialogRailHeader = inject(dialogRailHeaderKey, null)
watchEffect(() => {
  if (!dialogRailHeader || !isRail.value) return
  if (compact.value) {
    dialogRailHeader.value = null
    return
  }
  const current = props.items.find((item) => item.value === active.value)
  dialogRailHeader.value = current ? { label: current.label, icon: current.icon } : null
})
const orientation = computed<'vertical' | 'horizontal'>(() =>
  isRail.value && !compact.value ? 'vertical' : 'horizontal',
)
const keepAlive = computed(() => props.keepMounted || props.variant === 'form')

let resizeObserver: ResizeObserver | undefined
onMounted(() => {
  if (isRail.value && rootEl.value && typeof ResizeObserver !== 'undefined') {
    compact.value = rootEl.value.clientWidth > 0 && rootEl.value.clientWidth <= 560
    resizeObserver = new ResizeObserver(([entry]) => {
      if (!entry) return
      const width = entry.contentRect.width
      if (width > 0) compact.value = width <= 560
    })
    resizeObserver.observe(rootEl.value)
  }
  requestAnimationFrame(() => {
    requestAnimationFrame(() => {
      indicatorReady.value = true
    })
  })
})
onBeforeUnmount(() => {
  resizeObserver?.disconnect()
  if (dialogRailHeader && isRail.value) dialogRailHeader.value = null
})

function focus() {
  bar.value?.querySelector<HTMLElement>('[role="tab"][aria-selected="true"]')?.focus({ preventScroll: true })
}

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
  <div ref="rootEl" class="tabs-shell" :class="{ 'rail-shell': isRail }">
    <TabsRoot
      v-model="active"
      :orientation="orientation"
      class="tabs"
      :class="{
        'form-tabs': variant === 'form',
        'rail-tabs': isRail,
        'rail-compact': isRail && compact,
        'indicator-ready': indicatorReady,
      }"
      :unmount-on-hide="!keepAlive"
    >
      <div ref="bar" class="bar">
        <TabsList class="tabs-list" :aria-label="label">
          <TabsIndicator v-if="!isRail" class="indicator" />
          <TabsTrigger v-for="item in items" :key="item.value" class="trigger" :value="item.value">
            <component
              :is="item.icon"
              v-if="item.icon"
              :size="isRail ? 16 : 15"
              :style="{ '--active-icon-color': item.activeIconColor, '--active-icon-fill': item.activeIconFill }"
              aria-hidden="true"
            />
            <span>{{ item.label }}</span>
          </TabsTrigger>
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
              item.scroll === false
                ? undefined
                : padding ??
                  (isRail
                    ? '10px 24px 24px'
                    : variant === 'form'
                      ? 'var(--field-gap) var(--scrollbar-space) var(--field-gap) 2px'
                      : undefined)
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
  </div>
</template>

<style scoped>
.tabs-shell {
  display: flex;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
  flex: 1;
}
.tabs-shell.rail-shell {
  flex: 0 1 auto;
}
.tabs {
  container-type: inline-size;
  display: flex;
  flex-direction: column;
  min-width: 0;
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
  position: relative;
  z-index: 1;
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
.form-tabs :deep(.scroll-content),
.rail-tabs :deep(.scroll-content) {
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
  .tabs:not(.rail-tabs) .bar,
  .tabs:not(.rail-tabs) .tabs-list {
    gap: 0;
  }
  .tabs:not(.rail-tabs) .bar {
    padding-right: 0;
  }
  .tabs:not(.rail-tabs) .tabs-list {
    --tab-padding: 4px;
  }
  .tabs:not(.rail-tabs) .trigger {
    font-size: 13px;
    gap: 3px;
  }
  .tabs:not(.rail-tabs) .trigger svg {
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
  z-index: 0;
}
.viewport {
  flex: 1;
  min-width: 0;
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
.panel[hidden] {
  display: none !important;
}

/* Vertical two-column sidebar rail variant (Settings, HostEditor): clean fade only, instant content swap */
.rail-tabs {
  flex-direction: row;
}
.rail-tabs .bar {
  position: relative;
  z-index: 1;
  flex: none;
  width: var(--dialog-rail-width, 172px);
  padding: 0;
  box-shadow: none;
  background: var(--sidebar);
  align-items: stretch;
}
.rail-tabs .tabs-list {
  flex: 1;
  flex-direction: column;
  align-items: stretch;
  gap: 3px;
  margin-right: 0;
  padding: 6px 10px 12px;
}
.rail-tabs .trigger {
  justify-content: flex-start;
  gap: 10px;
  height: 36px;
  padding: 0 12px;
  border-radius: 8px;
  font-size: 13.5px;
  font-weight: 500;
  line-height: 1.2;
  color: var(--muted);
  text-align: left;
}
.rail-tabs .trigger:hover:not([data-state='active']) {
  color: var(--ink);
  background: var(--hover);
}
.rail-tabs .trigger[data-state='active'] {
  color: var(--strong);
  background: var(--accent-soft);
}
.rail-tabs .viewport {
  margin-inline-end: 0;
  contain: paint;
}

/* Compact narrow-container fallback for rail tabs */
.rail-tabs.rail-compact {
  flex-direction: column;
}
.rail-tabs.rail-compact .bar {
  width: auto;
}
.rail-tabs.rail-compact .tabs-list {
  flex-direction: row;
  overflow-x: auto;
  padding: 8px 12px;
  gap: 4px;
}
.rail-tabs.rail-compact .trigger {
  height: 32px;
  padding: 0 10px;
  font-size: 13px;
}

@media (forced-colors: active) {
  .rail-tabs .trigger[data-state='active'] {
    outline: 2px solid Highlight;
    outline-offset: -2px;
  }
}

@media (prefers-reduced-motion: no-preference) {
  .trigger {
    transition:
      color 140ms var(--motion-tab-ease),
      background-color 140ms var(--motion-tab-ease);
  }
  .rail-tabs .trigger {
    transition:
      color 180ms var(--ease),
      background-color 180ms var(--ease);
  }
  .trigger svg {
    transition:
      color 140ms var(--motion-tab-ease),
      fill 140ms var(--motion-tab-ease);
  }
  .rail-tabs .trigger svg {
    transition:
      color 180ms var(--ease),
      fill 180ms var(--ease);
  }
  .indicator-ready .indicator {
    transition:
      transform var(--motion-tab) var(--motion-tab-ease),
      width var(--motion-tab) var(--motion-tab-ease);
  }
  .rail-tabs.indicator-ready .panel[data-state='active'] {
    animation: rail-panel-in 125ms cubic-bezier(0.16, 1, 0.3, 1) 60ms backwards;
  }
  .rail-tabs.indicator-ready .panel[data-state='inactive']:not([hidden]) {
    pointer-events: none;
    animation: rail-panel-out 85ms cubic-bezier(0.4, 0, 1, 1) forwards;
  }
  @keyframes rail-panel-in {
    from {
      opacity: 0;
      transform: translateY(3px);
    }
  }
  @keyframes rail-panel-out {
    from {
      opacity: 1;
    }
    to {
      opacity: 0;
    }
  }
  /* Horizontal tabs: directional horizontal slide across the viewport */
  .tabs:not(.rail-tabs) .panel {
    transition:
      transform var(--motion-tab) var(--motion-tab-ease),
      opacity var(--motion-tab) ease-out;
  }
  .tabs:not(.rail-tabs) .panel[inert]:not([hidden]) ~ .panel:not([inert]) {
    --enter-offset: 100%;
  }
  @starting-style {
    .tabs:not(.rail-tabs) .panels:has(> .panel[inert]:not([hidden])) > .panel:not([inert]) {
      transform: translateX(var(--enter-offset, -100%));
      opacity: 0;
    }
  }
  .tabs:not(.rail-tabs) .panel[data-state='inactive']:not([hidden]) {
    transform: translateX(var(--exit-offset));
    opacity: 0;
    transition-timing-function: var(--motion-tab-ease), ease-in;
    animation: slide-out var(--motion-tab);
  }
  @keyframes slide-out {
    to {
      visibility: hidden;
    }
  }
}
</style>
