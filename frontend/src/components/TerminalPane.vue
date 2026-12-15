<script setup lang="ts">
import { nextTick, onBeforeUnmount, onMounted, shallowRef, useTemplateRef, watch } from 'vue'
import { RotateCw, X } from 'lucide-vue-next'
import { FitAddon } from '@xterm/addon-fit'
import { Terminal } from '@xterm/xterm'
import '@xterm/xterm/css/xterm.css'
import { message, Sessions, type Host } from '../desktop'

const props = defineProps<{ host: Host | null; size: number; active: boolean }>()
defineEmits<{ close: [] }>()
const surface = useTemplateRef('surface')
const ended = shallowRef('')
let terminal: Terminal
let fit: FitAddon
let observer: ResizeObserver
let id = ''
let running = false
let disposed = false
let inputQueue = Promise.resolve()

function resize() {
  if (!disposed && props.active && surface.value?.clientWidth) fit.fit()
}
function focusActivePane() {
  if (!disposed && props.active && surface.value?.clientWidth) terminal.focus()
}
defineExpose({ focus: focusActivePane })
function fail(error: unknown) {
  if (!disposed && !ended.value) ended.value = message(error)
}
function finish() {
  const old = id
  id = ''
  if (old) void Sessions.Close(old).catch(fail)
}

async function start() {
  if (running || disposed) return
  running = true
  ended.value = ''
  terminal.reset()
  resize()
  const origin = document.activeElement
  try {
    const key = await Sessions.Open(props.host, terminal.cols, terminal.rows)
    if (disposed) {
      await Sessions.Close(key)
      return
    }
    id = key
    if (document.activeElement === origin || document.activeElement === document.body) focusActivePane()
    while (!disposed) {
      const data = await Sessions.Read(key)
      if (!data || disposed) break
      const bytes = Uint8Array.from(atob(data), (c) => c.charCodeAt(0))
      await new Promise<void>((resolve) => terminal.write(bytes, resolve))
    }
    if (!disposed && !ended.value) ended.value = '会话已结束'
  } catch (e) {
    fail(e)
  } finally {
    finish()
    running = false
  }
}

onMounted(() => {
  const theme = getComputedStyle(document.documentElement)
  terminal = new Terminal({
    fontFamily: theme.getPropertyValue('--mono').trim(),
    fontSize: props.size,
    lineHeight: 1.2,
    cursorBlink: true,
    cursorStyle: 'bar',
    scrollback: 5000,
    allowProposedApi: false,
    theme: {
      background: theme.getPropertyValue('--canvas').trim(),
      foreground: '#e7e7f1',
      selectionBackground: '#8274af73',
      cursor: '#c4acff',
      blue: '#87b9ff',
      green: '#71dcb3',
      red: '#ff808c',
      yellow: '#f4c578',
      magenta: '#c3a4ff',
      cyan: '#74daec',
    },
  })
  fit = new FitAddon()
  terminal.loadAddon(fit)
  terminal.open(surface.value!)
  terminal.onData((text) => {
    const key = id
    if (!key) return
    inputQueue = inputQueue
      .then(async () => {
        if (id === key) await Sessions.Write(key, text)
      })
      .catch((e) => {
        if (id === key) {
          fail(e)
          finish()
        }
      })
  })
  terminal.onResize(({ cols, rows }) => {
    const key = id
    if (key)
      void Sessions.Resize(key, cols, rows).catch((e) => {
        if (id === key) {
          fail(e)
          finish()
        }
      })
  })
  observer = new ResizeObserver(resize)
  observer.observe(surface.value!)
  void start()
})
watch(
  () => props.active,
  async (active) => {
    if (active) {
      await nextTick()
      resize()
      focusActivePane()
    }
  },
)
watch(
  () => props.size,
  (size) => {
    terminal.options.fontSize = size
    resize()
  },
)
onBeforeUnmount(() => {
  disposed = true
  observer?.disconnect()
  finish()
  terminal?.dispose()
})
</script>

<template>
  <div class="pane">
    <div ref="surface" class="surface" />
    <div v-if="ended" class="ended" role="status">
      <span>{{ ended }}</span>
      <button class="button primary" @click="start">
        <RotateCw :size="14" />
        {{ host ? '重新连接' : '重新打开' }}
      </button>
      <button class="icon-btn" title="关闭会话" aria-label="关闭会话" @click="$emit('close')"><X /></button>
    </div>
  </div>
</template>

<style scoped>
.pane {
  height: 100%;
  width: 100%;
  display: flex;
  flex-direction: column;
  padding: 18px 12px 10px 21px;
}
.surface {
  flex: 1;
  min-height: 0;
  overflow: hidden;
  user-select: text;
}
.ended {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 10px 12px;
  border: 1px solid var(--border);
  border-radius: var(--control-radius);
  background: var(--panel);
}
.ended span {
  flex: 1;
  color: var(--label);
  max-height: 6em;
  overflow: auto;
  overflow-wrap: anywhere;
  user-select: text;
}
</style>
