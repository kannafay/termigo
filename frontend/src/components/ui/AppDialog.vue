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
  flush?: boolean
  busy?: boolean
  error?: string
}>()
defineSlots<{ default?(): unknown; actions?(): unknown }>()
const emit = defineEmits<{ close: [] }>()
const body = useTemplateRef('body')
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
      <DialogOverlay class="veil dialog-veil" :style="{ '--dialog-depth': depth }" />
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
  inset: var(--titlebar-height) 0 0;
  background: var(--overlay);
  z-index: calc(20 + var(--dialog-depth, 0) * 10);
}
.dialog {
  position: fixed;
  z-index: calc(21 + var(--dialog-depth, 0) * 10);
  top: 50%;
  left: 50%;
  /* Keep normal dialogs centered. Only shift down if the title bar would be covered. */
  translate: -50% max(-50%, calc(var(--titlebar-height) - 47vh));
  width: min(var(--dialog-width, 480px), 94vw);
  max-height: calc(92vh - var(--titlebar-height));
  display: flex;
  flex-direction: column;
  overflow: clip;
  outline: none;
  border-radius: 14px;
  background: var(--panel);
  box-shadow: var(--dialog-shadow);
  --dialog-inset: 24px;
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
  background: color-mix(in srgb, var(--sidebar) 46%, transparent);
}
.heading {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-inline: var(--dialog-inset);
  padding-block: 18px 14px;
  border-bottom: 1px solid var(--separator);
}
.dialog.flush .heading {
  margin-inline: 0;
  padding-inline: var(--dialog-inset);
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
