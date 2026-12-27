<script setup lang="ts">
import { computed, shallowRef, useTemplateRef, type Component } from 'vue'
import { Check, Ellipsis } from 'lucide-vue-next'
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
import { useOverlayZIndex } from './dialogLayer'

export type Action = {
  label: string
  icon: Component
  shortcut?: string
  checked?: boolean
  disabled?: boolean
  danger?: boolean
  separatorBefore?: boolean
  run: () => void
}

const props = defineProps<{
  label: string
  tooltip?: string
  tooltipSide?: 'top' | 'right' | 'bottom' | 'left'
  align?: 'start' | 'center' | 'end'
  items: Action[] | (() => Action[])
  standalone?: boolean
  nativeBackdrop?: boolean
  context?: boolean
}>()
const emit = defineEmits<{ closed: [] }>()
const open = defineModel<boolean>('open', { default: false })
const trigger = shallowRef<HTMLElement | null>(null)
const anchor = useTemplateRef('anchor')
const overlayZ = useOverlayZIndex(5)
const placement = computed(() => {
  if (props.context) return { sideOffset: 0, prioritizePosition: true }
  if (props.standalone)
    return { reference: anchor.value ?? undefined, align: 'center', sideOffset: 12 } as const
  return { align: props.align ?? 'end', sideOffset: 4 } as const
})

function rememberTrigger(event: Event) {
  const root = event.currentTarget as HTMLElement
  const target = event.target as Element
  trigger.value =
    target.closest<HTMLElement>('button, [role="listbox"], [role="tree"]') ??
    root.querySelector<HTMLElement>('button, textarea')
}

let itemSelected = false

function select(item: Action) {
  itemSelected = true
  // A dialog opened by this action must return to the button, not the disappearing menu item.
  trigger.value?.focus({ preventScroll: true })
  item.run()
}

function onCloseAutoFocus(event: Event) {
  const selected = itemSelected
  itemSelected = false
  if (selected) {
    const active = document.activeElement
    if (
      active instanceof HTMLElement &&
      active !== document.body &&
      active !== trigger.value &&
      !active.closest('.action-menu')
    ) {
      event.preventDefault()
    }
  }
  emit('closed')
}
</script>

<template>
  <component :is="context ? ContextMenuRoot : DropdownMenuRoot" v-model:open="open" :modal="false">
    <!-- Reka cancels the native menu itself after checking the trigger event. -->
    <ContextMenuTrigger v-if="context" as-child @contextmenu.stop="rememberTrigger">
      <slot :open="open" />
    </ContextMenuTrigger>
    <div v-else-if="standalone" ref="anchor" class="menu-anchor" aria-hidden="true" />
    <AppTooltip v-else :text="tooltip ?? ''" :disabled="!tooltip || open" :side="tooltipSide ?? 'right'">
      <DropdownMenuTrigger as-child @pointerdown="rememberTrigger" @keydown="rememberTrigger">
        <slot name="trigger" :open="open">
          <button ref="trigger" type="button" class="icon-btn" :aria-label="label">
            <Ellipsis />
          </button>
        </slot>
      </DropdownMenuTrigger>
    </AppTooltip>
    <component :is="context ? ContextMenuPortal : DropdownMenuPortal">
      <component
        :is="context ? ContextMenuContent : DropdownMenuContent"
        class="action-menu popup popup-surface"
        :class="{ standalone, 'native-backdrop': nativeBackdrop }"
        :style="{ zIndex: overlayZ }"
        :aria-label="standalone || context ? label : undefined"
        :inert="!open"
        :loop="standalone || context"
        v-bind="placement"
        :avoid-collisions="!standalone"
        :collision-padding="10"
        @close-auto-focus="onCloseAutoFocus"
      >
        <ScrollArea class="menu-scroll" padding="var(--menu-padding)">
          <template v-for="item in typeof items === 'function' ? items() : items" :key="item.label">
            <component
              :is="context ? ContextMenuSeparator : DropdownMenuSeparator"
              v-if="item.separatorBefore"
              class="separator"
            />
            <component
              :is="context ? ContextMenuItem : DropdownMenuItem"
              class="menu-item"
              :class="{ danger: item.danger, checked: item.checked }"
              :disabled="item.disabled"
              @select="select(item)"
            >
              <component :is="item.icon" />
              <span class="item-label">{{ item.label }}</span>
              <Check v-if="item.checked" class="item-check" :size="14" aria-hidden="true" />
              <span v-else-if="item.shortcut" class="shortcut" aria-hidden="true">{{ item.shortcut }}</span>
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
  --popup-scale: 0.96;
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
/* Tint the native desktop blur using the active menu surface. */
:deep(.action-menu.native-backdrop) {
  background: color-mix(in srgb, var(--panel) var(--popup-tint-opacity), transparent);
}
.separator {
  height: 0;
  margin: 4px 8px;
  border-top: 1px solid var(--separator);
}
.menu-item:not(.danger, [data-disabled]) :deep(svg) {
  color: var(--label);
}
.item-label {
  flex: 1;
  min-width: 0;
}
.item-check {
  margin-inline-start: 10px;
  color: var(--accent);
}
.menu-item.checked {
  color: var(--accent);
}
.menu-item.checked :deep(svg) {
  color: var(--accent);
}
.shortcut {
  margin-inline-start: auto;
  padding-inline-start: 14px;
  font-size: 12px;
  color: var(--muted);
}
.menu-item[data-disabled] {
  color: var(--muted);
  opacity: 0.72;
  cursor: default;
}
.danger {
  --item-highlight: var(--danger-soft);
  color: var(--error);
}
/* The terminal textarea and tray can retain :focus-visible during pointer use. */
.menu-item:hover {
  outline: none;
}
</style>
