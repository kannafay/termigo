<script setup lang="ts" generic="T extends string">
import { computed, nextTick, onBeforeUnmount, onMounted, shallowRef, useTemplateRef, watch, type Component } from 'vue'
import { TabsContent, TabsIndicator, TabsList, TabsRoot, TabsTrigger } from 'reka-ui'
import ScrollArea from './ScrollArea.vue'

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
const direction = shallowRef<1 | -1>(1)
const compact = shallowRef(false)
const indicatorReady = shallowRef(false)
const rootEl = useTemplateRef('rootEl')
const bar = useTemplateRef('bar')
const panels = useTemplateRef('panels')

watch(
  activeIndex,
  (next, prev) => {
    if (prev !== undefined && next >= 0 && prev >= 0 && next !== prev) {
      direction.value = next > prev ? 1 : -1
    }
  },
  { flush: 'sync' },
)

const isRail = computed(() => props.variant === 'rail')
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
  // Enable indicator gliding only after the initial active tab position is measured.
  requestAnimationFrame(() => {
    requestAnimationFrame(() => {
      indicatorReady.value = true
    })
  })
})
onBeforeUnmount(() => {
  resizeObserver?.disconnect()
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
          <TabsIndicator class="indicator" />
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
        <div ref="panels" class="panels" :style="{ '--tab-dir': direction }">
          <TabsContent
            v-for="(item, index) in items"
            :key="item.value"
            :as="item.scroll === false ? 'div' : ScrollArea"
            :padding="
              item.scroll === false
                ? undefined
                : padding ??
                  (isRail
                    ? '20px 24px 24px'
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

/* Vertical two-column sidebar rail variant (Settings, HostEditor) */
.rail-tabs {
  flex-direction: row;
}
.rail-tabs .bar {
  flex: none;
  width: 172px;
  padding: 0;
  box-shadow: none;
  background: color-mix(in srgb, var(--sidebar) 76%, transparent);
  border-right: 1px solid var(--separator);
  align-items: stretch;
}
.rail-tabs .tabs-list {
  flex: 1;
  flex-direction: column;
  align-items: stretch;
  gap: 3px;
  margin-right: 0;
  padding: 12px 10px;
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
  background: transparent;
}
.rail-tabs .indicator {
  top: 0;
  bottom: auto;
  left: 10px;
  width: var(--reka-tabs-indicator-thickness);
  height: var(--reka-tabs-indicator-size);
  transform: translateY(var(--reka-tabs-indicator-position));
  border-radius: 8px;
  background: var(--accent-soft);
}
.rail-tabs:not(.rail-compact) .indicator::before {
  content: '';
  position: absolute;
  left: 0;
  top: 9px;
  bottom: 9px;
  width: 3px;
  border-radius: 0 3px 3px 0;
  background: var(--accent);
}
.rail-tabs .viewport {
  margin-inline-end: 0;
}

/* Compact narrow-container fallback for rail tabs */
.rail-tabs.rail-compact {
  flex-direction: column;
}
.rail-tabs.rail-compact .bar {
  width: auto;
  border-right: 0;
  border-bottom: 1px solid var(--separator);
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
.rail-tabs.rail-compact .indicator {
  top: 8px;
  left: 0;
  width: var(--reka-tabs-indicator-size);
  height: var(--reka-tabs-indicator-thickness);
  transform: translateX(var(--reka-tabs-indicator-position));
}

@media (prefers-reduced-motion: no-preference) {
  .trigger {
    transition:
      color 150ms var(--motion-tab-ease),
      background-color 140ms var(--motion-tab-ease);
  }
  .trigger svg {
    transition:
      color 150ms var(--motion-tab-ease),
      fill 150ms var(--motion-tab-ease);
  }
  .indicator-ready .indicator {
    transition:
      transform var(--motion-tab) var(--motion-tab-ease),
      width var(--motion-tab) var(--motion-tab-ease),
      height var(--motion-tab) var(--motion-tab-ease);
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

  /* Vertical rail tabs: crisp directional micro-glide + cross-fade */
  .rail-tabs .panel[data-state='active'] {
    animation: rail-tab-in var(--motion-tab) var(--motion-tab-ease) both;
  }
  .rail-tabs .panel[data-state='inactive']:not([hidden]) {
    pointer-events: none;
    animation: rail-tab-out var(--motion-tab-out) var(--motion-dialog-ease-out) both;
  }
  .rail-tabs.rail-compact .panel[data-state='active'] {
    animation-name: rail-tab-in-x;
  }
  .rail-tabs.rail-compact .panel[data-state='inactive']:not([hidden]) {
    animation-name: rail-tab-out-x;
  }
  @keyframes rail-tab-in {
    from {
      opacity: 0;
      transform: translateY(calc(var(--tab-dir, 1) * 10px));
    }
    to {
      opacity: 1;
      transform: translateY(0);
    }
  }
  @keyframes rail-tab-out {
    from {
      opacity: 1;
      transform: translateY(0);
    }
    to {
      opacity: 0;
      transform: translateY(calc(var(--tab-dir, 1) * -8px));
    }
  }
  @keyframes rail-tab-in-x {
    from {
      opacity: 0;
      transform: translateX(calc(var(--tab-dir, 1) * 14px));
    }
    to {
      opacity: 1;
      transform: translateX(0);
    }
  }
  @keyframes rail-tab-out-x {
    from {
      opacity: 1;
      transform: translateX(0);
    }
    to {
      opacity: 0;
      transform: translateX(calc(var(--tab-dir, 1) * -10px));
    }
  }
}
</style>
