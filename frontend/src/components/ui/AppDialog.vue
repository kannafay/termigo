<script setup lang="ts">
import { nextTick, useId, useTemplateRef, watch, watchPostEffect } from 'vue'
import { X } from 'lucide-vue-next'
import { DialogClose, DialogContent, DialogOverlay, DialogPortal, DialogRoot, DialogTitle } from 'reka-ui'

const props = defineProps<{
  open: boolean
  title: string
  description?: string
  busy?: boolean
  error?: string
}>()
const emit = defineEmits<{ close: [] }>()
const descriptionId = useId()
const body = useTemplateRef('body')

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
    body.value?.querySelector<HTMLElement>('[data-autofocus]')?.focus({ preventScroll: true })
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
        class="dialog popup"
        :aria-describedby="description ? descriptionId : undefined"
        :aria-busy="busy"
        :inert="!open"
      >
        <div class="heading">
          <DialogTitle class="title">{{ title }}</DialogTitle>
          <DialogClose class="icon-btn" :disabled="busy" aria-label="关闭" title="关闭 (Esc)">
            <X />
          </DialogClose>
        </div>
        <div ref="body">
          <p v-if="description" :id="descriptionId" class="description">{{ description }}</p>
          <slot />
          <p v-if="error" class="warning" role="alert" tabindex="-1">{{ error }}</p>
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
  overflow: auto;
  padding: 24px;
  border: 1px solid var(--border);
  background: var(--panel);
  box-shadow: var(--shadow);
  border-radius: 14px;
  outline: none;
  --popup-scale: 0.975;
  --popup-offset: 6px;
}
.heading {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 20px;
}
.title {
  font-size: 17px;
  font-weight: 600;
}
.description {
  overflow-wrap: anywhere;
}
.warning {
  margin-top: 12px;
}
@media (max-height: 540px) {
  .heading {
    margin-bottom: 12px;
  }
}
</style>
