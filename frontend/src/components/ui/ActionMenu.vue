<script setup lang="ts">
import { computed, shallowRef, useTemplateRef, type Component } from 'vue'
import { Ellipsis } from 'lucide-vue-next'
import {
  ContextMenuContent,
  ContextMenuItem,
  ContextMenuPortal,
  ContextMenuRoot,
  ContextMenuSeparator,
  ContextMenuTrigger,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuPortal,
  DropdownMenuRoot,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from 'reka-ui'
import AppTooltip from './AppTooltip.vue'
import ScrollArea from './ScrollArea.vue'

type Action = {
  label: string
  icon: Component
  disabled?: boolean
  danger?: boolean
  separatorBefore?: boolean
  run: () => void
}

const props = defineProps<{
  label: string
  items: Action[]
  standalone?: boolean
  nativeBackdrop?: boolean
  context?: boolean
}>()
const emit = defineEmits<{ closed: [] }>()
const open = defineModel<boolean>('open', { default: false })
const trigger = shallowRef<HTMLElement | null>(null)
const anchor = useTemplateRef('anchor')
const placement = computed(() => {
  if (props.context) return { sideOffset: 0, prioritizePosition: true }
  if (props.standalone)
    return { reference: anchor.value ?? undefined, align: 'center', sideOffset: 12 } as const
  return { align: 'end', sideOffset: 4 } as const
})

function rememberTrigger(event: MouseEvent) {
  const root = event.currentTarget as HTMLElement
  const target = event.target as Element
  trigger.value = target.closest('button') ?? root.querySelector('button')
}

function select(item: Action) {
  // A dialog opened by this action must return to the button, not the disappearing menu item.
  trigger.value?.focus({ preventScroll: true })
  item.run()
}
</script>

<template>
  <component :is="context ? ContextMenuRoot : DropdownMenuRoot" v-model:open="open" :modal="false">
    <!-- Reka cancels the native menu itself after checking the trigger event. -->
    <ContextMenuTrigger v-if="context" as-child @contextmenu.stop="rememberTrigger">
      <slot :open="open" />
    </ContextMenuTrigger>
    <div v-else-if="standalone" ref="anchor" class="menu-anchor" aria-hidden="true" />
    <AppTooltip v-else :text="label" :disabled="open" side="right">
      <DropdownMenuTrigger as-child>
        <button ref="trigger" type="button" class="icon-btn" :aria-label="label">
          <Ellipsis />
        </button>
      </DropdownMenuTrigger>
    </AppTooltip>
    <component :is="context ? ContextMenuPortal : DropdownMenuPortal">
      <component
        :is="context ? ContextMenuContent : DropdownMenuContent"
        class="action-menu popup"
        :class="{ standalone, 'native-backdrop': nativeBackdrop }"
        :aria-label="standalone || context ? label : undefined"
        :inert="!open"
        :loop="standalone || context"
        v-bind="placement"
        :avoid-collisions="!standalone"
        :collision-padding="10"
        @close-auto-focus="emit('closed')"
      >
        <ScrollArea class="menu-scroll" padding="var(--menu-padding)">
          <template v-for="item in items" :key="item.label">
            <component
              :is="context ? ContextMenuSeparator : DropdownMenuSeparator"
              v-if="item.separatorBefore"
              class="separator"
            />
            <component
              :is="context ? ContextMenuItem : DropdownMenuItem"
              class="item"
              :class="{ danger: item.danger }"
              :disabled="item.disabled"
              @select="select(item)"
            >
              <component :is="item.icon" />
              {{ item.label }}
            </component>
          </template>
        </ScrollArea>
      </component>
    </component>
  </component>
</template>

<style scoped>
/* The floating wrapper receives Vue's scope attribute, the menu itself is its child. */
:deep(.action-menu) {
  z-index: 5;
  min-width: 152px;
  max-height: var(--reka-popper-available-height);
  display: flex;
  flex-direction: column;
  overflow: clip;
  transform-origin: var(--reka-popper-transform-origin);
  outline: none;
  border: 1px solid var(--border);
  background: var(--panel);
  box-shadow: var(--menu-shadow);
  border-radius: 10px;
  --menu-inset: 5px;
  --popup-scale: 0.96;
  --popup-duration: 150ms;
}
.menu-scroll {
  --menu-padding: var(--menu-inset);
  --scrollbar-inset: 6px;
}
.menu-scroll:has(> .os-scrollbar-vertical.os-scrollbar-visible) {
  --menu-padding: var(--menu-inset) var(--scrollbar-space) var(--menu-inset) var(--menu-inset);
}
@supports (backdrop-filter: blur(1px)) {
  @media not (prefers-reduced-transparency: reduce) {
    :deep(.action-menu:not(.standalone)) {
      background: color-mix(in srgb, var(--search) 55%, transparent);
      backdrop-filter: blur(10px) saturate(120%);
    }
  }
}
.menu-anchor {
  width: 100%;
  height: 0;
}
/* The tray's transparent window leaves room for the animated menu shadow. */
:deep(.action-menu.standalone) {
  max-height: calc(100vh - 24px);
  transform-origin: center;
}
/* The desktop may be white. Keep dark contrast over the native blur. */
:deep(.action-menu.native-backdrop) {
  background: color-mix(in srgb, var(--panel) 85%, transparent);
}
.separator {
  height: 1px;
  margin: 4px 8px;
  background: #ffffff1c;
}
.item {
  display: flex;
  align-items: center;
  gap: 10px;
  min-height: 32px;
  font-size: 13px;
  padding-inline: 10px;
  border-radius: 7px;
  cursor: pointer;
}
.item:not(.danger, [data-disabled]) :deep(svg) {
  color: var(--label);
}
.item[data-highlighted] {
  background: var(--item-highlight, #ffffff14);
}
.item[data-disabled] {
  color: var(--muted);
  opacity: 0.72;
  cursor: default;
}
.danger {
  --item-highlight: var(--danger-soft);
  color: var(--error);
}
/* A system-tray click is outside the WebView, so it can retain keyboard modality. */
.standalone .item:hover {
  outline: none;
}
</style>
