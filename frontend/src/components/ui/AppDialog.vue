<script setup lang="ts">
import { t } from '../../i18n.ts'
import { nextTick, useTemplateRef, watch, type Component } from 'vue'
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
import AppTooltip from './AppTooltip.vue'
import ScrollArea from './ScrollArea.vue'
import { useDialogLayer } from './dialogLayer'

const props = defineProps<{
  open: boolean
  title: string
  icon?: Component
  description?: string
  wide?: boolean
  width?: number
  busy?: boolean
  error?: string
}>()
defineSlots<{ default?(): unknown; actions?(): unknown }>()
const emit = defineEmits<{ close: [] }>()
const body = useTemplateRef('body')
useDialogLayer(() => props.open)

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

// Using the window caption must not dismiss the active dialog or discard its draft.
function preserveOnTitleBar(event: PointerDownOutsideEvent) {
  const target = event.detail.originalEvent.target
  if (target instanceof Element && target.closest('.titlebar')) event.preventDefault()
}

function requestClose(open: boolean) {
  if (!open && !props.busy) emit('close')
}
</script>

<template>
  <DialogRoot :open="open" @update:open="requestClose">
    <DialogPortal>
      <DialogOverlay class="veil popup" />
      <DialogContent
        class="dialog popup popup-surface"
        :class="{ wide }"
        :style="width ? { '--dialog-width': width + 'px' } : undefined"
        v-bind="description ? {} : { 'aria-describedby': undefined }"
        :aria-busy="busy"
        :inert="!open"
        @pointer-down-outside="preserveOnTitleBar"
        @open-auto-focus.prevent="focusInitial"
      >
        <div class="heading">
          <DialogTitle class="title">
            <component :is="icon" v-if="icon" :size="17" aria-hidden="true" />
            {{ title }}
          </DialogTitle>
          <AppTooltip :text="t('关闭 (Esc)')" side="top">
            <DialogClose class="icon-btn" :disabled="busy" :aria-label="t('关闭')">
              <X />
            </DialogClose>
          </AppTooltip>
        </div>
        <ScrollArea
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
  inset: var(--titlebar-height) 0 0;
  background: var(--overlay);
  z-index: 10;
}
.dialog {
  position: fixed;
  z-index: 11;
  top: 50%;
  left: 50%;
  /* Keep normal dialogs centered. Only shift down if the title bar would be covered. */
  translate: -50% max(-50%, calc(var(--titlebar-height) - 47vh));
  width: min(var(--dialog-width, 430px), 94vw);
  max-height: calc(94vh - var(--titlebar-height));
  display: flex;
  flex-direction: column;
  overflow: clip;
  outline: none;
  --popup-scale: 0.975;
  --dialog-inset: 24px;
  --field-gap: 16px;
  --label-gap: 6px;
}
.dialog.wide {
  width: min(940px, 92vw);
}
.dialog-scroll {
  --scrollbar-inset: 8px;
}
.dialog-actions {
  flex: none;
  margin: 0 var(--dialog-inset) var(--dialog-inset);
}
.heading {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-inline: var(--dialog-inset);
  padding-block: var(--dialog-inset) var(--field-gap);
  border-bottom: 1px solid var(--separator);
}
.dialog:has(:deep(.form-tabs)) .heading {
  padding-bottom: 0;
  border-bottom: 0;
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
