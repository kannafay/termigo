<script setup lang="ts">
import { t } from '../../i18n.ts'
import { nextTick, provide, shallowRef, useTemplateRef, watch, type Component } from 'vue'
import { System, Window } from '@wailsio/runtime'
import { X } from 'lucide-vue-next'
import {
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogOverlay,
  DialogPortal,
  DialogRoot,
  DialogTitle,
  type PointerDownOutsideEvent,
} from 'reka-ui'
import ScrollArea from './ScrollArea.vue'
import { dialogRailHeaderKey, useDialogLayer, type DialogRailHeader } from './dialogLayer'

const props = defineProps<{
  open: boolean
  title: string
  icon?: Component
  description?: string
  wide?: boolean
  width?: number
  flush?: boolean
  busy?: boolean
  error?: string
}>()
defineSlots<{ default?(): unknown; actions?(): unknown }>()
const emit = defineEmits<{ close: [] }>()
const body = useTemplateRef('body')
const railHeader = shallowRef<DialogRailHeader | null>(null)
provide(dialogRailHeaderKey, railHeader)
const { depth, covered } = useDialogLayer(() => props.open)

// Restore focus when the layer becomes inert, even if it reopens before unmount.
watch(
  () => props.open,
  (open, _, onCleanup) => {
    const opener = document.activeElement
    if (!open || !(opener instanceof HTMLElement)) return
    // Reopening during the exit animation reuses the mounted focus scope.
    if (body.value) void nextTick(focusInitial)
    onCleanup(async () => {
      await nextTick()
      const active = document.activeElement
      if (!props.open && (active === document.body || active?.closest('.dialog[inert]'))) {
        opener.focus({ preventScroll: true })
      }
    })
  },
)

// Wait until Reka pauses the parent dialog's focus trap before focusing a nested form.
function focusInitial() {
  if (!props.open) return
  const dialog = body.value?.closest<HTMLElement>('[role="dialog"]')
  const target = dialog?.querySelector<HTMLElement>('[data-autofocus]') ?? dialog
  target?.focus({ preventScroll: true })
}

watch(
  () => props.error,
  (error) => {
    if (props.open && error) body.value?.querySelector<HTMLElement>('[role="alert"][tabindex]')?.focus()
  },
  { flush: 'post' },
)

// Dragging the dimmed title bar or clicking window controls (- / □ / ×) or the text edit menu must not dismiss the dialog.
function preserveOnWindowChrome(event: PointerDownOutsideEvent) {
  const target = event.detail.originalEvent.target
  if (target instanceof Element && target.closest('.window-buttons, .veil-caption, .text-context-menu'))
    event.preventDefault()
}

function toggleWindowMaximise() {
  if (System.IsDesktop()) void Window.ToggleMaximise()
}

function requestClose(open: boolean) {
  if (!open && !props.busy) emit('close')
}
</script>

<template>
  <DialogRoot :open="open" @update:open="requestClose">
    <DialogPortal>
      <DialogOverlay class="veil dialog-veil" :style="{ '--dialog-depth': depth }">
        <div class="veil-caption" @dblclick.left="toggleWindowMaximise" />
      </DialogOverlay>
      <DialogContent
        class="dialog dialog-panel popup-surface"
        :class="{ wide, flush, covered }"
        :style="{
          '--dialog-depth': depth,
          ...(width ? { '--dialog-width': width + 'px' } : {}),
        }"
        v-bind="description ? {} : { 'aria-describedby': undefined }"
        :aria-busy="busy"
        :inert="!open"
        @pointer-down-outside="preserveOnWindowChrome"
        @open-auto-focus.prevent="focusInitial"
      >
        <div class="heading" :class="{ 'rail-head': flush && !!railHeader }">
          <DialogTitle class="title">
            <component :is="icon" v-if="icon" :size="17" aria-hidden="true" />
            {{ title }}
          </DialogTitle>
          <div v-if="flush && railHeader" class="rail-heading-slot">
            <Transition name="rail-title" mode="out-in">
              <span :key="railHeader.label" class="rail-heading">
                <component :is="railHeader.icon" v-if="railHeader.icon" :size="16" aria-hidden="true" />
                <span class="truncate">{{ railHeader.label }}</span>
              </span>
            </Transition>
          </div>
          <DialogClose class="icon-btn" :disabled="busy" :aria-label="t('关闭')">
            <X />
          </DialogClose>
        </div>
        <div v-if="flush" ref="body" class="dialog-flush">
          <slot />
          <p v-if="error" class="warning flush-warning" role="alert" tabindex="-1">{{ error }}</p>
        </div>
        <ScrollArea
          v-else
          class="dialog-scroll"
          :padding="
            $slots.actions
              ? 'var(--field-gap) var(--dialog-inset)'
              : 'var(--field-gap) var(--dialog-inset) var(--dialog-inset)'
          "
          fade
        >
          <div ref="body">
            <DialogDescription v-if="description" class="description">{{ description }}</DialogDescription>
            <slot />
            <p v-if="error" class="warning" role="alert" tabindex="-1">{{ error }}</p>
          </div>
        </ScrollArea>
        <div v-if="$slots.actions" class="actions dialog-actions">
          <slot name="actions" />
        </div>
      </DialogContent>
    </DialogPortal>
  </DialogRoot>
</template>

<style scoped>
.veil {
  position: fixed;
  inset: 0;
  background: var(--overlay);
  pointer-events: auto;
  z-index: calc(20 + var(--dialog-depth, 0) * 10);
}
.veil-caption {
  position: absolute;
  inset: 0 0 auto 0;
  height: var(--titlebar-height);
  --wails-draggable: drag;
}
.veil[data-state='closed'] .veil-caption {
  pointer-events: none;
  --wails-draggable: no-drag;
}
.dialog {
  position: fixed;
  z-index: calc(21 + var(--dialog-depth, 0) * 10);
  /* Center with layout rather than translate(-50%) to avoid fractional-pixel border shimmer at 125% DPI. */
  inset: 0;
  margin: auto;
  height: fit-content;
  width: min(var(--dialog-width, 480px), 94vw);
  max-height: calc(100vh - 2 * var(--titlebar-height));
  display: flex;
  flex-direction: column;
  overflow: clip;
  outline: none;
  border-radius: 14px;
  background: var(--panel);
  backdrop-filter: none;
  box-shadow: var(--dialog-shadow);
  --dialog-inset: 24px;
  --dialog-rail-width: 172px;
  --field-gap: 16px;
  --label-gap: 6px;
}
.dialog.covered {
  scale: 0.985;
  filter: brightness(0.92);
}
.dialog.wide {
  width: min(940px, 92vw);
}
.dialog-flush {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
}
.flush-warning {
  margin: 0 var(--dialog-inset) var(--field-gap);
}
.dialog-scroll {
  --scrollbar-inset: 8px;
}
.dialog-actions {
  flex: none;
  margin: 0 var(--dialog-inset) var(--dialog-inset);
}
.dialog.flush .dialog-actions {
  margin: 0;
  padding: 14px var(--dialog-inset);
  background: var(--sidebar);
}
.heading {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 18px var(--dialog-inset) 4px;
}
.dialog.flush .heading {
  padding: 14px var(--dialog-inset);
  background: var(--sidebar);
}
.dialog.flush .heading.rail-head {
  justify-content: flex-start;
  padding: 14px 16px 10px 0;
  background: linear-gradient(
    to right,
    var(--sidebar) var(--dialog-rail-width),
    var(--panel) var(--dialog-rail-width)
  );
}
.dialog.flush .heading.rail-head .title {
  width: var(--dialog-rail-width);
  flex: none;
  padding-inline: 22px 12px;
}
.rail-heading-slot {
  flex: 1;
  min-width: 0;
}
.rail-heading {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  padding-inline: 24px 12px;
  text-align: left;
  font-size: 16px;
  font-weight: 600;
  color: var(--strong);
  line-height: 1.3;
}
.rail-heading :deep(svg) {
  color: var(--label);
}
@media (prefers-reduced-motion: no-preference) {
  .rail-title-leave-active {
    transition: opacity 75ms cubic-bezier(0.4, 0, 1, 1);
  }
  .rail-title-enter-active {
    transition: opacity 110ms cubic-bezier(0.16, 1, 0.3, 1);
  }
  .rail-title-enter-from,
  .rail-title-leave-to {
    opacity: 0;
  }
}
.title {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 17px;
  font-weight: 600;
}
.title :deep(svg) {
  color: var(--label);
}
.description {
  color: var(--label);
  overflow-wrap: anywhere;
}
.description:has(+ :not(.actions)) {
  margin-bottom: var(--field-gap);
}
.warning {
  margin-top: 12px;
}
@media (max-height: 540px) {
  .dialog {
    --dialog-inset: 16px;
    --field-gap: 12px;
    --label-gap: 4px;
  }
}
</style>
