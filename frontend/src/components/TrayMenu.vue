<script setup lang="ts">
import { refreshLanguage, t } from '../i18n.ts'
import { onBeforeUnmount, onMounted, shallowRef, watch } from 'vue'
import { Events, Window } from '@wailsio/runtime'
import { AppWindow, Power, RotateCw } from 'lucide-vue-next'
import { refreshTheme } from '../appearance'
import ActionMenu from './ui/ActionMenu.vue'

const open = shallowRef(document.hasFocus())
const nativeBackdrop = shallowRef(false)
const items = [
  { get label() { return t('显示 Termigo') }, icon: AppWindow, run: () => Events.Emit('tray:show') },
  { get label() { return t('重启 Termigo') }, icon: RotateCw, run: () => Events.Emit('tray:restart') },
  {
    get label() { return t('退出 Termigo') },
    icon: Power,
    danger: true,
    separatorBefore: true,
    run: () => Events.Emit('tray:quit'),
  },
]

// Use the actual CSS transition, including reversals and reduced motion, as
// the clock for the Windows backdrop. No work is scheduled while idle.
let frame = 0
function syncBackdrop() {
  cancelAnimationFrame(frame)
  if (!nativeBackdrop.value) return
  const update = () => {
    const menu = document.querySelector('.action-menu.standalone')
    const opacity = menu ? Number(getComputedStyle(menu).opacity) : 0
    void Events.Emit('tray:material', opacity)
    if (opacity !== Number(open.value)) frame = requestAnimationFrame(update)
  }
  frame = requestAnimationFrame(update)
}
watch(open, syncBackdrop, { flush: 'post' })

function dismiss() {
  open.value = false
}

function hideAfterClose() {
  // A second right-click can reverse the exit transition.
  if (!open.value) void Window.Hide()
}

const stop = Events.On('tray:open', (event) => {
  // A suspended tray WebView may not have received its storage event yet.
  refreshTheme()
  refreshLanguage()
  nativeBackdrop.value = event.data === true && !matchMedia('(prefers-reduced-transparency: reduce)').matches
  if (open.value) syncBackdrop()
  open.value = true
})
onMounted(() => {
  window.addEventListener('blur', dismiss)
  void Events.Emit('tray:ready')
})
onBeforeUnmount(() => {
  cancelAnimationFrame(frame)
  stop()
  window.removeEventListener('blur', dismiss)
})
</script>

<template>
  <ActionMenu
    v-model:open="open"
    standalone
    :native-backdrop="nativeBackdrop"
    :label="t('Termigo 托盘菜单')"
    :items="items"
    @closed="hideAfterClose"
  />
</template>
