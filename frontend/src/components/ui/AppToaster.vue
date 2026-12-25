<script setup lang="ts">
import { t } from '../../i18n.ts'
import { CheckCircle2, CircleAlert, Info, TriangleAlert, X } from 'lucide-vue-next'
import { toast, type ToastTone } from '../../toast'

const icons: Record<ToastTone, typeof Info> = {
  info: Info,
  success: CheckCircle2,
  warning: TriangleAlert,
  error: CircleAlert,
}
</script>

<template>
  <Teleport to="body">
    <div class="app-toaster" aria-live="polite" aria-atomic="false">
      <TransitionGroup name="toast">
        <div
          v-for="item in toast.items.value"
          :key="item.id"
          class="toast-card"
          :data-tone="item.tone"
          :role="item.tone === 'error' ? 'alert' : 'status'"
          @mouseenter="toast.pause(item.id)"
          @mouseleave="toast.resume(item.id)"
        >
          <component :is="icons[item.tone]" class="toast-icon" :size="15" aria-hidden="true" />
          <span class="toast-text">{{ item.text }}</span>
          <button
            type="button"
            class="icon-btn toast-close"
            :aria-label="t('关闭')"
            @click="toast.dismiss(item.id)"
          >
            <X :size="13" />
          </button>
        </div>
      </TransitionGroup>
    </div>
  </Teleport>
</template>

<style scoped>
.app-toaster {
  position: fixed;
  top: calc(var(--titlebar-height) + 10px);
  left: 50%;
  transform: translateX(-50%);
  z-index: 300;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 8px;
  pointer-events: none;
  width: max-content;
  max-width: min(440px, calc(100vw - 32px));
}
.toast-card {
  pointer-events: auto;
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 36px;
  max-width: 100%;
  padding: 7px 6px 7px 12px;
  border-radius: 10px;
  border: 1px solid var(--border);
  background: var(--panel);
  box-shadow: var(--menu-shadow);
  color: var(--ink);
  font-size: 13px;
  line-height: 1.4;
}
.toast-icon {
  flex: none;
  color: var(--accent);
}
.toast-card[data-tone='success'] .toast-icon {
  color: var(--status-connected);
}
.toast-card[data-tone='warning'] .toast-icon {
  color: var(--broadcast);
}
.toast-card[data-tone='error'] .toast-icon {
  color: var(--error);
}
.toast-text {
  min-width: 0;
  overflow-wrap: anywhere;
  user-select: text;
}
.toast-close {
  flex: none;
  width: 22px;
  height: 22px;
  border-radius: 6px;
  color: var(--muted);
}
.toast-close:hover {
  color: var(--ink);
}
@media (prefers-reduced-motion: no-preference) {
  .toast-enter-active {
    transition:
      opacity 150ms cubic-bezier(0.16, 1, 0.3, 1),
      transform 150ms cubic-bezier(0.16, 1, 0.3, 1);
  }
  .toast-leave-active {
    transition:
      opacity 110ms cubic-bezier(0.4, 0, 1, 1),
      transform 110ms cubic-bezier(0.4, 0, 1, 1);
  }
  .toast-move {
    transition: transform 150ms var(--ease);
  }
  .toast-enter-from {
    opacity: 0;
    transform: translateY(-6px);
  }
  .toast-leave-to {
    opacity: 0;
    transform: translateY(-4px);
  }
}
</style>
