<script setup lang="ts">
import { onBeforeUnmount, onMounted, shallowRef, useTemplateRef, watch } from 'vue'
import { Fingerprint, RotateCw, X } from 'lucide-vue-next'
import { FitAddon } from '@xterm/addon-fit'
import { Terminal } from '@xterm/xterm'
import '@xterm/xterm/css/xterm.css'
import { message, Sessions, type Host } from '../desktop'
import { formatTarget } from '../composables/useHosts'
import { bindTerminalInput } from '../terminal/input'
import { ScrollbarAddon } from '../terminal/scrollbar'
import AppTooltip from './ui/AppTooltip.vue'
import AppDialog from './ui/AppDialog.vue'
import VaultDialog from './VaultDialog.vue'
import ScrollArea from './ui/ScrollArea.vue'

const props = defineProps<{ host: Host | null; size: number; active: boolean }>()
defineEmits<{ close: [] }>()
const surface = useTemplateRef('surface')
const ended = shallowRef('')
const locked = shallowRef(false)
const fingerprint = shallowRef('')
let connecting: ReturnType<typeof Sessions.OpenSecure> | undefined
const clipboardError = shallowRef('')
let terminal: Terminal
let fit: FitAddon
let observer: ResizeObserver
let id = ''
let running = false
let disposed = false
let inputQueue = Promise.resolve()
let clipboardTimer: number | undefined
let resizeTimer: number | undefined
let resizing = false
let repaintUntil = 0

// Open and Resize can return before Read delivers the new screen. A quiet
// process must also be able to resize if no repaint is sent.
function expectRepaint() {
  repaintUntil = performance.now() + 500
}

// ConPTY repaints the full screen on resize. If we shrink xterm before an
// earlier repaint arrives, its trailing rows push the prompt into scrollback.
function scheduleResize() {
  window.clearTimeout(resizeTimer)
  if (disposed || !props.active) return
  resizeTimer = window.setTimeout(resize, 80)
}

async function resize() {
  if (disposed || !props.active || (running && !id)) return
  if (!surface.value?.clientWidth || !surface.value.clientHeight) return
  if (resizing || performance.now() < repaintUntil) return scheduleResize()
  const key = id
  const { cols, rows } = terminal
  fit.fit()
  if (!key || (terminal.cols === cols && terminal.rows === rows)) return
  resizing = true
  expectRepaint()
  try {
    await Sessions.Resize(key, terminal.cols, terminal.rows)
  } catch (e) {
    if (id === key) {
      fail(e)
      finish()
    }
  } finally {
    resizing = false
  }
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
  repaintUntil = 0
  if (old) void Sessions.Close(old).catch(fail)
}

function warnClipboard(text: string) {
  if (disposed || !props.active) return
  clipboardError.value = text
  window.clearTimeout(clipboardTimer)
  clipboardTimer = window.setTimeout(() => (clipboardError.value = ''), 2500)
}

function send(key: string, text: string) {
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
}

function cancelLogin() {
  locked.value = false
  fingerprint.value = ''
  ended.value = '已取消连接'
}

async function start(confirmed = '') {
  if (running || disposed) return
  running = true
  locked.value = false
  fingerprint.value = ''
  ended.value = ''
  window.clearTimeout(resizeTimer)
  terminal.reset()
  fit.fit()
  const origin = document.activeElement
  try {
    let key: string
    if (props.host?.hasSecret) {
      connecting = Sessions.OpenSecure(props.host, terminal.cols, terminal.rows, confirmed)
      const result = await connecting
      connecting = undefined
      if (result.locked || result.fingerprint) {
        locked.value = result.locked
        fingerprint.value = result.fingerprint
        return
      }
      key = result.id
    } else {
      key = await Sessions.Open(props.host, terminal.cols, terminal.rows)
    }
    if (disposed) {
      await Sessions.Close(key)
      return
    }
    id = key
    expectRepaint()
    scheduleResize()
    if (document.activeElement === origin || document.activeElement === document.body) focusActivePane()
    while (!disposed) {
      const data = await Sessions.Read(key)
      if (!data || disposed) break
      const bytes = Uint8Array.from(atob(data), (c) => c.charCodeAt(0))
      await new Promise<void>((resolve) => terminal.write(bytes, resolve))
      repaintUntil = 0
    }
    if (!disposed && !ended.value) ended.value = '会话已结束'
  } catch (e) {
    fail(e)
  } finally {
    connecting = undefined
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
    windowsPty: props.host?.hasSecret ? undefined : { backend: 'conpty' },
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
  terminal.loadAddon(new ScrollbarAddon())
  bindTerminalInput(terminal, { session: () => id, send, warn: warnClipboard })
  observer = new ResizeObserver(scheduleResize)
  observer.observe(surface.value!)
  void start()
})
watch(
  () => props.active,
  (active) => {
    window.clearTimeout(resizeTimer)
    if (!active) return
    // Fit the incoming tab before its first paint. Only live drags need coalescing.
    void resize()
    focusActivePane()
  },
  { flush: 'post' },
)
watch(
  () => props.size,
  (size) => {
    terminal.options.fontSize = size
    scheduleResize()
  },
)
onBeforeUnmount(() => {
  disposed = true
  void connecting?.cancel()
  window.clearTimeout(resizeTimer)
  window.clearTimeout(clipboardTimer)
  observer?.disconnect()
  finish()
  terminal?.dispose()
})
</script>

<template>
  <div class="pane">
    <div ref="surface" class="surface" />
    <div v-if="clipboardError" class="clipboard-error warning" role="status">{{ clipboardError }}</div>
    <div v-if="ended" class="ended" role="status">
      <ScrollArea class="reason">{{ ended }}</ScrollArea>
      <button class="button primary" @click="start()">
        <RotateCw :size="14" />
        {{ host ? '重新连接' : '重新打开' }}
      </button>
      <AppTooltip text="关闭会话" side="top">
        <button class="icon-btn" aria-label="关闭会话" @click="$emit('close')"><X /></button>
      </AppTooltip>
    </div>
    <VaultDialog v-if="active && locked" @unlocked="start()" @close="cancelLogin" />
    <AppDialog
      v-if="active && host && fingerprint"
      open
      :icon="Fingerprint"
      title="确认主机指纹"
      :description="'首次连接 ' + formatTarget(host) + '，请先核对指纹。'"
      @close="cancelLogin"
    >
      <code class="fingerprint">{{ fingerprint }}</code>
      <div class="actions">
        <button class="button" data-autofocus @click="cancelLogin">取消</button>
        <button class="button primary" @click="start(fingerprint)">信任并连接</button>
      </div>
    </AppDialog>
  </div>
</template>

<style scoped>
.fingerprint {
  display: block;
  margin-top: 12px;
  font: 13px/1.5 var(--mono);
  color: var(--ink);
  overflow-wrap: anywhere;
  user-select: text;
}
.pane {
  position: absolute;
  inset: 0;
  display: flex;
  flex-direction: column;
  /* FitAddon already leaves space at the right edge for the floating thumb. */
  padding: 18px 0 10px 21px;
}
/* Keep the terminal grid measurable when the tab is in the background. */
.pane[inert] {
  visibility: hidden;
}
.surface {
  flex: 1;
  min-height: 0;
  overflow: hidden;
  user-select: text;
}
.clipboard-error {
  position: absolute;
  bottom: 16px;
  right: 20px;
  padding: 6px 10px;
  background: var(--panel);
  border: 1px solid var(--border);
  border-radius: var(--control-radius);
  pointer-events: none;
}
.ended {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-right: 12px;
  padding: 10px 12px;
  border: 1px solid var(--border);
  border-radius: var(--control-radius);
  background: var(--panel);
}
.reason {
  flex: 1;
  color: var(--label);
  max-height: 6em;
  overflow-wrap: anywhere;
  user-select: text;
}
</style>
