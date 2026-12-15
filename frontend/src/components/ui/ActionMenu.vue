<script setup lang="ts">
import { useTemplateRef, type Component } from 'vue'
import { Ellipsis } from 'lucide-vue-next'
import {
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuPortal,
  DropdownMenuRoot,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from 'reka-ui'

type Action = {
  label: string
  icon: Component
  danger?: boolean
  separatorBefore?: boolean
  run: () => void
}

defineProps<{ label: string; items: Action[]; standalone?: boolean }>()
const emit = defineEmits<{ closed: [] }>()
const open = defineModel<boolean>('open', { default: false })
const trigger = useTemplateRef('trigger')
const anchor = useTemplateRef('anchor')

function select(item: Action) {
  // A dialog opened by this action must return to the button, not the disappearing menu item.
  trigger.value?.focus({ preventScroll: true })
  item.run()
}
</script>

<template>
  <DropdownMenuRoot v-model:open="open" :modal="false">
    <div v-if="standalone" ref="anchor" class="menu-anchor" aria-hidden="true" />
    <DropdownMenuTrigger v-else as-child>
      <button ref="trigger" type="button" class="icon-btn" :aria-label="label" :title="label">
        <Ellipsis />
      </button>
    </DropdownMenuTrigger>
    <DropdownMenuPortal>
      <DropdownMenuContent
        class="action-menu popup"
        :class="{ standalone }"
        :aria-label="standalone ? label : undefined"
        :inert="!open"
        :reference="anchor ?? undefined"
        :loop="standalone"
        :align="standalone ? 'center' : 'end'"
        :side-offset="standalone ? 12 : 4"
        :avoid-collisions="!standalone"
        :collision-padding="10"
        @close-auto-focus="emit('closed')"
      >
        <template v-for="item in items" :key="item.label">
          <DropdownMenuSeparator v-if="item.separatorBefore" class="separator" />
          <DropdownMenuItem class="item" :class="{ danger: item.danger }" @select="select(item)">
            <component :is="item.icon" />
            {{ item.label }}
          </DropdownMenuItem>
        </template>
      </DropdownMenuContent>
    </DropdownMenuPortal>
  </DropdownMenuRoot>
</template>

<style scoped>
/* The floating wrapper receives Vue's scope attribute, the menu itself is its child. */
:deep(.action-menu) {
  z-index: 5;
  min-width: 152px;
  max-height: var(--reka-dropdown-menu-content-available-height);
  overflow-y: auto;
  transform-origin: var(--reka-dropdown-menu-content-transform-origin);
  outline: none;
  border: 1px solid var(--border);
  background: var(--panel);
  box-shadow: var(--shadow);
  border-radius: 9px;
  padding: 5px;
  --popup-scale: 0.96;
  --popup-duration: 150ms;
}
.menu-anchor {
  width: 100%;
  height: 0;
}
:deep(.action-menu.standalone) {
  --item-highlight: var(--selected);
  width: calc(100vw - 24px);
  max-height: calc(100vh - 20px);
  padding: 6px;
  border-radius: 12px;
  box-shadow: var(--menu-shadow);
  transform-origin: center;
}
.separator {
  height: 1px;
  margin: 5px 8px;
  background: var(--border);
}
.item {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: var(--control-height);
  padding-inline: 10px;
  border-radius: 6px;
  cursor: pointer;
}
.item[data-highlighted] {
  background: var(--item-highlight, var(--highlight));
}
.danger {
  --item-highlight: var(--danger-soft);
  color: var(--error);
}
.standalone .item {
  gap: 10px;
  padding-inline: 12px;
  border-radius: var(--control-radius);
}
.standalone .item:not(.danger) :deep(svg) {
  color: var(--accent);
}
/* A system-tray click is outside the WebView, so it can retain keyboard modality. */
.standalone .item:hover {
  outline: none;
}
</style>
