<script setup lang="ts">
import { nextTick, useTemplateRef, watch, watchPostEffect, type Component } from 'vue'
import { X } from 'lucide-vue-next'
import {
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogOverlay,
  DialogPortal,
  DialogRoot,
  DialogTitle,
} from 'reka-ui'
import AppTooltip from './AppTooltip.vue'
import ScrollArea from './ScrollArea.vue'
import { useDialogLayer } from './dialogLayer'

const props = defineProps<{
  open: boolean
  title: string
  icon?: Component
  description?: string
  busy?: boolean
  error?: string
}>()
const emit = defineEmits<{ close: [] }>()
const body = useTemplateRef('body')
useDialogLayer(() => props.open)

// Restore focus when the layer becomes inert, even if it reopens before unmount.
watch(
  () => props.open,
  (open, _, onCleanup) => {
    const opener = document.activeElement
    if (!open || !(opener instanceof HTMLElement)) return
    onCleanup(async () => {
      await nextTick()
      const active = document.activeElement
      if (!props.open && (active === document.body || active?.closest('.dialog[inert]'))) {
        opener.focus({ preventScroll: true })
      }
    })
  },
)

watchPostEffect(() => {
  if (!props.open) return
  if (props.error) {
    body.value?.querySelector<HTMLElement>('[role="alert"]')?.focus()
  } else {
    const target =
      body.value?.querySelector<HTMLElement>('[data-autofocus]') ??
      body.value?.closest<HTMLElement>('[role="dialog"]')
    target?.focus({ preventScroll: true })
  }
})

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
        v-bind="description ? {} : { 'aria-describedby': undefined }"
        :aria-busy="busy"
        :inert="!open"
        @open-auto-focus.prevent
      >
        <div class="heading">
          <DialogTitle class="title">
            <component :is="icon" v-if="icon" :size="17" aria-hidden="true" />
            {{ title }}
          </DialogTitle>
          <AppTooltip text="关闭 (Esc)" side="top">
            <DialogClose class="icon-btn" :disabled="busy" aria-label="关闭">
              <X />
            </DialogClose>
          </AppTooltip>
        </div>
        <ScrollArea class="dialog-scroll" padding="var(--dialog-padding, 16px 20px 18px)" fade>
          <div ref="body">
            <DialogDescription v-if="description" class="description">{{ description }}</DialogDescription>
            <slot />
            <p v-if="error" class="warning" role="alert" tabindex="-1">{{ error }}</p>
          </div>
        </ScrollArea>
      </DialogContent>
    </DialogPortal>
  </DialogRoot>
</template>

<style scoped>
.veil {
  position: fixed;
  inset: 0;
  background: var(--overlay);
  z-index: 10;
}
.dialog {
  position: fixed;
  z-index: 11;
  top: 50%;
  left: 50%;
  translate: -50% -50%;
  width: min(430px, 94vw);
  max-height: 94vh;
  display: flex;
  flex-direction: column;
  overflow: clip;
  outline: none;
  --popup-scale: 0.975;
}
.dialog-scroll {
  --scrollbar-inset: 8px;
}
.heading {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-inline: 20px;
  padding-block: 12px;
  border-bottom: 1px solid var(--separator);
}
.heading .icon-btn {
  margin-right: -6px;
}
.title {
  display: flex;
  align-items: center;
  gap: 10px;
  font-size: 16px;
  font-weight: 600;
}
.title :deep(svg) {
  color: var(--label);
}
.description {
  color: var(--label);
  overflow-wrap: anywhere;
}
.warning {
  margin-top: 12px;
}
@media (max-height: 540px) {
  .dialog-scroll {
    --dialog-padding: 12px 20px;
  }
  .heading {
    padding-block: 8px;
  }
}
</style>
