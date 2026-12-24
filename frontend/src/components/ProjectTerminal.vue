<script setup lang="ts">
import { t } from '../i18n.ts'
import { nextTick, onBeforeUnmount, onMounted, shallowRef, useTemplateRef, watch } from 'vue'
import {
  ChevronDown,
  ClipboardPaste,
  Copy,
  CornerDownRight,
  FolderSync,
  LoaderCircle,
  RotateCw,
  Search,
  SquareDashed,
  SquareTerminal,
  X,
} from 'lucide-vue-next'
import { Clipboard } from '@wailsio/runtime'
import { FitAddon } from '@xterm/addon-fit'
import { Terminal } from '@xterm/xterm'
import '@xterm/xterm/css/xterm.css'
import { Sessions, type Host } from '../desktop'
import { message, rawMessage } from '../errors'
import { shortcutLabel } from '../shortcuts'
import { activeTheme } from '../appearance'
import { terminalColors, terminalFont } from '../terminal/preferences'
import { attachTerminalHighlights, highlightRules, highlightsEnabled } from '../terminal/highlights'
import { bindTerminalInput } from '../terminal/input'
import { createStartupRunner } from '../terminal/startup'
import { isPathInsideRoot, parseOsc7Path, parseTitlePath, shellCdCommand } from '../terminal/cwd'
import { ScrollbarAddon } from '../terminal/scrollbar'
import ActionMenu, { type Action } from './ui/ActionMenu.vue'
import AppTooltip from './ui/AppTooltip.vue'
import TerminalSearch from './TerminalSearch.vue'
import CommandSnippets from './CommandSnippets.vue'

const props = defineProps<{
  session: string
  host: Host
  root: string
  currentDir: string
  active: boolean
  visible: boolean
}>()
const emit = defineEmits<{ hide: []; close: []; cwd: [path: string] }>()

const surface = useTemplateRef('surface')
const searchBox = useTemplateRef('searchBox')
const followDir = shallowRef(true)
const terminalCwd = shallowRef(props.currentDir || props.root)
const id = shallowRef('')
const opening = shallowRef(false)
const ended = shallowRef('')
const warning = shallowRef('')
const searching = shallowRef(false)
const hasSelection = shallowRef(false)
const snippetOpen = shallowRef(false)

let terminal: Terminal
let fit: FitAddon
let observer: ResizeObserver
let input: ReturnType<typeof bindTerminalInput>
let highlighter: ReturnType<typeof attachTerminalHighlights> | undefined
let startupRunner: ReturnType<typeof createStartupRunner> | undefined
let disposed = false
let running = false
let inputQueue = Promise.resolve()
let resizeTimer: number | undefined
let warningTimer: number | undefined
let lastSyncedDir = props.currentDir || props.root

function focus() {
  if (disposed || !props.active || !props.visible || !surface.value?.clientWidth) return
  if (searching.value) searchBox.value?.focus()
  else terminal?.focus()
}
defineExpose({ focus })

function warn(text: string) {
  if (disposed) return
  warning.value = text
  window.clearTimeout(warningTimer)
  warningTimer = window.setTimeout(() => (warning.value = ''), 2500)
}

function writeSession(key: string, text: string) {
  inputQueue = inputQueue
    .then(async () => {
      if (id.value === key) await Sessions.Write(key, text)
    })
    .catch((e) => {
      if (id.value === key) warn(rawMessage(e))
    })
}

function send(key: string, text: string) {
  startupRunner?.onUserInput()
  writeSession(key, text)
}

function syncDirToTerminal(dir: string) {
  const key = id.value
  if (!key || !dir) return
  const cmd = shellCdCommand(dir)
  if (!cmd) return
  lastSyncedDir = dir
  terminalCwd.value = dir
  writeSession(key, cmd + '\r')
}

function handleTerminalCwd(nextPath: string | null) {
  if (!nextPath || nextPath === terminalCwd.value) return
  terminalCwd.value = nextPath
  lastSyncedDir = nextPath
  if (followDir.value && isPathInsideRoot(nextPath, props.root) && nextPath !== props.currentDir) {
    emit('cwd', nextPath)
  }
}

function scheduleResize() {
  window.clearTimeout(resizeTimer)
  if (disposed || !props.active || !props.visible) return
  resizeTimer = window.setTimeout(() => void resize(), 60)
}

async function resize() {
  if (disposed || !props.active || !props.visible) return
  if (!surface.value?.clientWidth || !surface.value.clientHeight) return
  const key = id.value
  const { cols, rows } = terminal
  fit.fit()
  if (!key || (terminal.cols === cols && terminal.rows === rows)) return
  try {
    await Sessions.Resize(key, terminal.cols, terminal.rows)
  } catch (e) {
    if (id.value === key) warn(rawMessage(e))
  }
}

function finish() {
  const old = id.value
  startupRunner?.cancel()
  startupRunner = undefined
  input?.cancelPaste()
  snippetOpen.value = false
  id.value = ''
  if (old) void Sessions.Close(old).catch(() => {})
}

async function start() {
  if (running || disposed || !props.session) return
  running = true
  opening.value = true
  ended.value = ''
  window.clearTimeout(resizeTimer)
  if (surface.value?.clientWidth && surface.value.clientHeight) fit.fit()
  try {
    const key = await Sessions.OpenWorkspaceTerminal(props.session, terminal.cols || 80, terminal.rows || 14)
    opening.value = false
    if (disposed || !props.session) {
      if (key) await Sessions.Close(key)
      return
    }
    id.value = key
    terminal.reset()
    scheduleResize()
    const targetDir = props.currentDir || props.root
    lastSyncedDir = targetDir
    terminalCwd.value = targetDir
    const initialCd = shellCdCommand(targetDir)
    const decoder = initialCd ? new TextDecoder('utf-8') : undefined
    startupRunner?.cancel()
    startupRunner = initialCd
      ? createStartupRunner({
          command: initialCd,
          authenticated: true,
          send: (payload) => {
            if (!disposed && id.value === key) writeSession(key, payload)
          },
        })
      : undefined
    while (!disposed) {
      const { data } = await Sessions.Read(key)
      if (disposed || key !== id.value) return
      if (!data) {
        ended.value = '会话已结束'
        return
      }
      const bytes = Uint8Array.from(atob(data), (c) => c.charCodeAt(0))
      await new Promise<void>((resolve) => terminal.write(bytes, resolve))
      if (startupRunner && decoder) {
        startupRunner.onOutput(decoder.decode(bytes, { stream: true }))
      }
    }
  } catch (e) {
    if (!disposed) ended.value = rawMessage(e)
  } finally {
    opening.value = false
    finish()
    running = false
  }
}

async function restart() {
  finish()
  await nextTick()
  void start()
}

function actions(): Action[] {
  return [
    { label: t('复制'), icon: Copy, shortcut: shortcutLabel('copy'), disabled: !hasSelection.value, run: input.copy },
    { label: t('粘贴'), icon: ClipboardPaste, shortcut: shortcutLabel('paste'), disabled: !id.value, run: input.paste },
    { label: t('全选'), icon: SquareDashed, shortcut: shortcutLabel('selectOutput'), run: input.selectAll },
    {
      label: t('搜索终端'),
      icon: Search,
      shortcut: shortcutLabel('findOutput'),
      separatorBefore: true,
      run: () => (searching.value ? searchBox.value?.focus() : (searching.value = true)),
    },
    {
      label: t('命令片段'),
      icon: SquareTerminal,
      shortcut: shortcutLabel('snippets'),
      disabled: !id.value,
      run: () => {
        searching.value = false
        snippetOpen.value = true
      },
    },
    {
      label: t('切换到当前目录'),
      icon: CornerDownRight,
      separatorBefore: true,
      disabled: !id.value || !props.currentDir,
      run: () => syncDirToTerminal(props.currentDir),
    },
  ]
}

async function insertSnippet(text: string, execute = false) {
  snippetOpen.value = false
  await nextTick()
  if (disposed || !id.value) return
  terminal.focus()
  input.paste(text, execute)
}

onMounted(() => {
  terminal = new Terminal({
    ...terminalFont.value,
    lineHeight: 1.2,
    cursorBlink: true,
    cursorStyle: 'bar',
    scrollback: 5000,
    allowProposedApi: true,
    theme: terminalColors.value,
  })
  fit = new FitAddon()
  terminal.loadAddon(fit)
  terminal.open(surface.value!)
  terminal.loadAddon(new ScrollbarAddon())
  terminal.parser.registerOscHandler(7, (data) => {
    handleTerminalCwd(parseOsc7Path(data))
    return false
  })
  terminal.onTitleChange((title) => handleTerminalCwd(parseTitlePath(title)))
  highlighter = attachTerminalHighlights(
    terminal,
    () => (highlightsEnabled.value ? highlightRules.value : []),
    () => activeTheme.value,
  )
  input = bindTerminalInput(terminal, {
    session: () => id.value,
    send,
    warn,
    search: () => (searching.value ? searchBox.value?.focus() : (searching.value = true)),
    snippets: () => {
      if (id.value) snippetOpen.value = true
    },
    split: () => {},
    clipboard: Clipboard,
  })
  terminal.onSelectionChange(() => (hasSelection.value = terminal.hasSelection()))
  observer = new ResizeObserver(scheduleResize)
  observer.observe(surface.value!)
  void start()
})

watch(
  () => props.currentDir,
  (dir) => {
    if (!dir || !followDir.value || !id.value || dir === lastSyncedDir) return
    syncDirToTerminal(dir)
  },
)

watch(
  () => props.session,
  (session, prev) => {
    if (!session) {
      finish()
      ended.value = 'SFTP 连接已断开'
    } else if (!prev && !id.value && !running) {
      void start()
    }
  },
)

watch([() => props.active, () => props.visible], ([active, visible]) => {
  if (active && visible) {
    void nextTick(() => {
      void resize()
      focus()
    })
  }
})

watch(terminalColors, (colors) => {
  if (terminal) terminal.options.theme = colors
})
watch([highlightsEnabled, highlightRules, activeTheme], () => highlighter?.refresh())
watch(terminalFont, (font) => {
  if (!terminal) return
  terminal.options = font
  scheduleResize()
})

onBeforeUnmount(() => {
  disposed = true
  highlighter?.dispose()
  input?.dispose()
  window.clearTimeout(resizeTimer)
  window.clearTimeout(warningTimer)
  observer?.disconnect()
  finish()
  terminal?.dispose()
})
</script>

<template>
  <section class="project-terminal" :style="{ backgroundColor: terminalColors.background }" @keydown.stop>
    <header class="pt-header">
      <SquareTerminal :size="14" class="pt-icon" aria-hidden="true" />
      <span class="pt-title">{{ t('终端') }}</span>
      <AppTooltip :text="terminalCwd" side="top">
        <span class="pt-cwd truncate">{{ terminalCwd }}</span>
      </AppTooltip>
      <div class="pt-actions">
        <AppTooltip :text="t('目录跟随')" side="top">
          <button
            type="button"
            class="pt-btn"
            :aria-label="t('目录跟随')"
            :aria-pressed="followDir"
            @click="followDir = !followDir"
          >
            <FolderSync :size="14" aria-hidden="true" />
          </button>
        </AppTooltip>
        <AppTooltip :text="t('切换到当前目录')" side="top">
          <button
            type="button"
            class="pt-btn"
            :aria-label="t('切换到当前目录')"
            :disabled="!id || !currentDir"
            @click="syncDirToTerminal(currentDir)"
          >
            <CornerDownRight :size="14" aria-hidden="true" />
          </button>
        </AppTooltip>
        <AppTooltip :text="t('重启终端')" side="top">
          <button type="button" class="pt-btn" :aria-label="t('重启终端')" :disabled="!session" @click="restart">
            <RotateCw :size="13" aria-hidden="true" />
          </button>
        </AppTooltip>
        <AppTooltip :text="t('收起终端')" side="top">
          <button type="button" class="pt-btn" :aria-label="t('收起终端')" @click="emit('hide')">
            <ChevronDown :size="14" aria-hidden="true" />
          </button>
        </AppTooltip>
        <AppTooltip :text="t('关闭终端')" side="top">
          <button type="button" class="pt-btn" :aria-label="t('关闭终端')" @click="emit('close')">
            <X :size="14" aria-hidden="true" />
          </button>
        </AppTooltip>
      </div>
    </header>
    <div class="pt-body">
      <ActionMenu context :label="t('终端操作')" :items="actions">
        <div
          ref="surface"
          class="pt-surface"
          @pointerdown.left="searching = false"
          @mouseup="hasSelection = terminal.hasSelection()"
        />
      </ActionMenu>
      <TerminalSearch
        v-if="searching"
        ref="searchBox"
        :terminal="terminal"
        @close="searching = false; focus()"
      />
      <div v-if="warning" class="pt-warning warning" role="status">{{ message(warning) }}</div>
      <div v-if="(ended || opening) && !id" class="pt-ended" role="status">
        <LoaderCircle v-if="opening" :size="13" class="pt-spin loading-spin" aria-hidden="true" />
        <span v-else class="pt-dot" :data-error="ended !== '会话已结束' ? '' : undefined" aria-hidden="true" />
        <span class="pt-ended-text truncate">{{ opening ? t('正在打开终端…') : message(ended) }}</span>
        <button v-if="session && !opening" type="button" class="pt-retry" @click="start()">
          <RotateCw :size="12" aria-hidden="true" />
          {{ t('重新连接') }}
        </button>
      </div>
    </div>
    <CommandSnippets :open="snippetOpen" @close="snippetOpen = false" @insert="insertSnippet" />
  </section>
</template>

<style scoped>
.project-terminal {
  display: flex;
  flex-direction: column;
  min-height: 0;
  border-top: 1px solid var(--border);
  overflow: clip;
}
.pt-header {
  flex: none;
  display: flex;
  align-items: center;
  gap: 7px;
  height: 30px;
  padding: 0 8px 0 12px;
  background: var(--panel);
  border-bottom: 1px solid var(--separator);
  font-size: 12px;
}
.pt-icon {
  color: var(--accent);
  flex-shrink: 0;
}
.pt-title {
  color: var(--ink);
  font-weight: 500;
  flex-shrink: 0;
}
.pt-cwd {
  flex: 1;
  min-width: 0;
  color: var(--muted);
  font: 11.5px/1.3 var(--mono);
}
.pt-actions {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  flex-shrink: 0;
}
.pt-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 24px;
  height: 24px;
  border-radius: 5px;
  color: var(--muted);
}
.pt-btn:hover:not(:disabled) {
  background: var(--hover);
  color: var(--ink);
}
.pt-btn[aria-pressed='true'] {
  color: var(--accent);
  background: var(--accent-soft);
}
.pt-btn:disabled {
  opacity: 0.4;
}
.pt-body {
  position: relative;
  flex: 1;
  min-height: 0;
  padding: 8px 0 4px 12px;
}
.pt-surface {
  height: 100%;
  isolation: isolate;
  overflow: hidden;
  user-select: text;
}
.pt-surface :deep(.xterm-selection) {
  display: none;
}
.pt-warning {
  position: absolute;
  bottom: 10px;
  right: 14px;
  padding: 5px 10px;
  background: var(--panel);
  border: 1px solid var(--border);
  border-radius: var(--control-radius);
  z-index: 4;
}
.pt-ended {
  position: absolute;
  bottom: 10px;
  left: 50%;
  translate: -50% 0;
  display: inline-flex;
  align-items: center;
  gap: 8px;
  max-width: calc(100% - 24px);
  padding: 5px 6px 5px 12px;
  border: 1px solid var(--separator);
  border-radius: 9px;
  background: var(--panel);
  box-shadow: var(--menu-shadow);
  color: var(--ink);
  font-size: 12.5px;
  z-index: 3;
}
.pt-dot {
  flex: none;
  width: 6px;
  height: 6px;
  border-radius: 999px;
  background: var(--muted);
}
.pt-dot[data-error] {
  background: var(--error);
}
.pt-spin {
  flex: none;
  color: var(--accent);
}
.pt-ended-text {
  min-width: 0;
}
.pt-retry {
  flex: none;
  display: inline-flex;
  align-items: center;
  gap: 5px;
  height: 26px;
  padding: 0 9px;
  border-radius: 6px;
  background: var(--accent-soft);
  color: var(--accent);
  font-size: 12px;
  font-weight: 500;
  white-space: nowrap;
}
.pt-retry:hover {
  background: color-mix(in srgb, var(--accent) 22%, transparent);
  color: var(--accent-hover);
}
</style>
