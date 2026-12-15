<script setup lang="ts">
import { onBeforeUnmount, onMounted, shallowRef } from 'vue'
import { Application, Events, Window } from '@wailsio/runtime'
import { AppWindow, Power } from 'lucide-vue-next'
import ActionMenu from './ui/ActionMenu.vue'

const open = shallowRef(document.hasFocus())
const items = [
  { label: '显示 Termigo', icon: AppWindow, run: () => Events.Emit('tray:show') },
  { label: '退出 Termigo', icon: Power, danger: true, separatorBefore: true, run: () => Application.Quit() },
]

function dismiss() {
  open.value = false
}

function hideAfterClose() {
  // A second right-click can reverse the exit transition.
  if (!open.value) void Window.Hide()
}

const stop = Events.On('tray:open', () => {
  open.value = true
})
onMounted(() => window.addEventListener('blur', dismiss))
onBeforeUnmount(() => {
  stop()
  window.removeEventListener('blur', dismiss)
})
</script>

<template>
  <ActionMenu
    v-model:open="open"
    standalone
    label="Termigo 托盘菜单"
    :items="items"
    @closed="hideAfterClose"
  />
</template>
