<script setup lang="ts">
import { language, t } from '../i18n.ts'
import { computed, defineAsyncComponent, nextTick, onBeforeUnmount, onMounted, onUnmounted, shallowRef, useTemplateRef, watch, watchEffect } from 'vue'
import {
  Activity,
  CircleDot,
  CircleStop,
  ClipboardPaste,
  Copy,
  Download,
  FileText,
  FolderOpen,
  GripVertical,
  Highlighter,
  LoaderCircle,
  Network,
  Radio,
  RotateCw,
  Search,
  SquareDashed,
  SquareTerminal,
  X,
} from 'lucide-vue-next'
import { Browser, Clipboard, System } from '@wailsio/runtime'
import { FitAddon } from '@xterm/addon-fit'
import { Terminal } from '@xterm/xterm'
import '@xterm/xterm/css/xterm.css'
import { Sessions, type Host, type Login, type OpenResult, type TerminalPaneTransfer } from '../desktop'
import { message, rawMessage } from '../errors'
import { toast } from '../toast'
import { findProxyNode, globalProxy, isLocalTargetHost, systemProxy } from '../proxy'
import { shortcutLabel, type ShortcutId } from '../shortcuts'
import { activeTheme } from '../appearance'
import { terminalFont, terminalColors } from '../terminal/preferences'
import { extractTerminalText, serializeTerminalBuffer } from '../terminal/buffer'
import { attachTerminalHighlights, highlightRules, highlightsEnabled } from '../terminal/highlights'
import { useReconnect } from '../composables/useReconnect'
import { beginSession } from '../composables/sessionAttempt'
import { useBroadcastContext } from '../composables/useBroadcast'
import { sidebarFolding } from '../composables/sidebarMotion'
import { useHostStatus } from '../composables/useHostStatus'
import { useWindowSession } from '../composables/windowSession'
import { formatTarget } from '../composables/useHosts'
import { hostIconColorStyle } from '../hosts/appearance'
import { mergeLogin } from '../hosts/jumpChain'
import { dismissPasswordPrompt, isPasswordPromptDismissed } from '../hosts/passwordPrompt'
import { bindTerminalInput, selectText } from '../terminal/input'
import { createPasswordCapture } from '../terminal/passwordCapture'
import { createStartupRunner } from '../terminal/startup'
import {
  combineStartupCommands,
  localCdCommand,
  parseGitBashTitlePath,
  parseOsc7Path,
  parseOsc99Path,
  parseTerminalPromptPath,
  parseTitlePath,
  parseWindowsOsc7Path,
  shellCdCommand,
  type PromptLine,
  type PromptShellKind,
} from '../terminal/cwd'
import { serverMonitorEnabled, toggleServerMonitor } from '../terminal/monitor'
import { stabilizeTerminalCellMetrics } from '../terminal/cellMetrics'
import { createTerminalLinkProvider } from '../terminal/links'
import {
  commandNotifyEnabled,
  createCommandNotifier,
  notifyCommandComplete,
  requestNotificationPermissionIfNeeded,
} from '../terminal/notify'
import { createTerminalResizer } from '../terminal/resize'
import { ScrollbarAddon } from '../terminal/scrollbar'
import { hostIconComponent } from './hostAppearance'
import { shellIcon } from './shellIcon'
import ActionMenu, { type Action } from './ui/ActionMenu.vue'
import AppTooltip from './ui/AppTooltip.vue'
import ScrollArea from './ui/ScrollArea.vue'

const TerminalSearch = defineAsyncComponent(() => import('./TerminalSearch.vue'))
const CommandSnippets = defineAsyncComponent(() => import('./CommandSnippets.vue'))
const HighlightRules = defineAsyncComponent(() => import('./HighlightRules.vue'))
const SavePasswordDialog = defineAsyncComponent(() => import('./SavePasswordDialog.vue'))
const SessionLogin = defineAsyncComponent(() => import('./SessionLogin.vue'))

const props = defineProps<{
  tabKey: number
  paneKey: number
  paneIndex?: number
  paneCount: number
  showHeader?: boolean
  mixedHosts?: boolean
  title: string
  host: Host | null
  shell?: string
  initialPath?: string
  adopted?: TerminalPaneTransfer
  active: boolean
  focused: boolean
  dragging?: boolean
  skipForwards: boolean
  paneActions: () => (Action & { command?: ShortcutId })[]
  autoReconnect: boolean
}>()
const emit = defineEmits<{
  close: []
  connected: [host: Host]
  openSftp: [host: Host, path: string]
  openForwards: []
  hostsUpdated: [hosts: Host[]]
  paneDragStart: [point: { x: number; y: number }]
  paneDragMove: [point: { x: number; y: number }]
  paneDragEnd: [point: { x: number; y: number }]
  paneDragCancel: []
  state: [info: { sessionId: string; connected: boolean; canMonitor: boolean; canForward: boolean; cwd: string; wslDistro: string }]
}>()
const broadcast = useBroadcastContext()
const hostStatus = useHostStatus()
const windowSession = useWindowSession()
const paneId = `${props.tabKey}:${props.paneKey}`
const statusKey = `terminal:${paneId}`
const targetDetail = computed(() => (props.host ? formatTarget(props.host) : ''))
const paneHeadIcon = computed(() =>
  props.host
    ? props.host.icon
      ? hostIconComponent(props.host.icon)
      : SquareTerminal
    : shellIcon(props.shell, props.title),
)
const paneHeadIconStyle = computed(() =>
  props.host ? hostIconColorStyle(props.host.color, props.host.icon) : undefined,
)
const broadcasting = computed(() => broadcast.isTargetActive(paneId))
let unregisterBroadcast: (() => void) | undefined
const surface = useTemplateRef('surface')
const searchBox = useTemplateRef('searchBox')
const searching = shallowRef(false)
const hasSelection = shallowRef(false)
let rectangular = false

function onSurfacePointerDown(event: PointerEvent) {
  if ((event.target as Element | null)?.closest('.terminal-scroll')) return
  searching.value = false
}

function startSelection(event: MouseEvent) {
  if ((event.target as Element | null)?.closest('.terminal-scroll')) return
  rectangular = event.altKey
  // Let xterm finish its native drag (including auto-scroll) before refining it.
  window.addEventListener('mouseup', finishSelection, { once: true })
}
function finishSelection() {
  const range = terminal.getSelectionPosition()
  if (range) {
    if (!rectangular) selectText(terminal, range)
    else if (!terminal.getSelection().trim()) terminal.clearSelection()
  }
  hasSelection.value = terminal.hasSelection()
}
const ended = shallowRef('')
const opening = shallowRef(false)
const awaitingOutput = shallowRef(false)
const prompt = shallowRef<OpenResult>()
const pendingSavePassword = shallowRef('')
let passwordSavedThisPane = false
let login: Login = {}
let connecting: ReturnType<typeof beginSession> | undefined
let lastJump: Login['jump']
let lastJumps: Login['jumps']
const { seconds, pending, schedule, reset, stop } = useReconnect(
  () => props.autoReconnect && !!(props.host?.hasSecret || props.host?.keyId),
  () => void start(true),
  () => {
    ended.value = '已取消自动重连'
    connecting?.cancel()
  },
)
const logPath = shallowRef('')
const hoveredLink = shallowRef('')
const highlightOpen = shallowRef(false)
const highlightMounted = shallowRef(false)
const snippetsMounted = shallowRef(false)
const loginMounted = shallowRef(false)
const savePasswordMounted = shallowRef(false)
watch(highlightOpen, (open) => {
  if (open) highlightMounted.value = true
})
watch(prompt, (value) => {
  if (value) loginMounted.value = true
})
watch(pendingSavePassword, (value) => {
  if (value) savePasswordMounted.value = true
})
let terminal: Terminal
let fit: FitAddon
let observer: ResizeObserver
const id = shallowRef('')
const canMonitor = shallowRef(false)
const canForward = shallowRef(false)
const wslDistro = shallowRef('')
const currentCwd = shallowRef(props.initialPath ?? '')
const snippetSession = shallowRef('')
watch(snippetSession, (value) => {
  if (value) snippetsMounted.value = true
})
let input: ReturnType<typeof bindTerminalInput>
let highlighter: ReturnType<typeof attachTerminalHighlights> | undefined
let linkDisposable: { dispose(): void } | undefined
let commandNotifier: ReturnType<typeof createCommandNotifier> | undefined
let startupRunner: ReturnType<typeof createStartupRunner> | undefined
let passwordCapture: ReturnType<typeof createPasswordCapture> | undefined
let sessionConpty = props.adopted?.conpty ?? !(props.host?.hasSecret || props.host?.keyId)
let pendingAdopted: TerminalPaneTransfer | undefined = props.adopted?.sessionId ? props.adopted : undefined
let running = false
let pendingStart = false
let disposed = false
let hasOscCwd = false
let promptScanTimer: ReturnType<typeof setTimeout> | undefined
let inputQueue = Promise.resolve()

function promptShellKind(): PromptShellKind {
  if (props.host || wslDistro.value || props.shell === 'wsl' || props.shell?.startsWith('wsl:')) return 'posix'
  if (props.shell === 'cmd') return 'cmd'
  if (props.shell === 'gitbash') return 'gitbash'
  return 'powershell'
}

function clearPromptScan() {
  if (promptScanTimer !== undefined) {
    clearTimeout(promptScanTimer)
    promptScanTimer = undefined
  }
}

function scanPromptCwd() {
  promptScanTimer = undefined
  if (disposed || !id.value || hasOscCwd) return
  const buffer = terminal.buffer.active
  if (buffer.type !== 'normal') return
  const cursorRow = buffer.baseY + buffer.cursorY
  const startRow = Math.max(0, cursorRow - 4)
  const rows: PromptLine[] = []
  for (let r = startRow; r <= cursorRow; r++) {
    const line = buffer.getLine(r)
    if (!line) continue
    rows.push({
      raw: line.translateToString(false),
      trimmed: line.translateToString(true),
      wrapped: line.isWrapped,
    })
  }
  const dir = parseTerminalPromptPath(rows, {
    kind: promptShellKind(),
    cols: terminal.cols,
    wsl: !props.host && (!!wslDistro.value || props.shell === 'wsl' || !!props.shell?.startsWith('wsl:')),
  })
  if (dir && dir !== currentCwd.value) currentCwd.value = dir
}

function schedulePromptCwdScan() {
  if (disposed || hasOscCwd) return
  clearPromptScan()
  promptScanTimer = setTimeout(scanPromptCwd, 60)
}

// ConPTY emits a short DEC private mode preamble (\x1b[?9001h\x1b[?1004h)
// before its full-screen initialization burst. Never clear expectRepaint() on
// that preamble or an early resize can push blank lines into scrollback.
function isConptyModeInitOnly(bytes: Uint8Array): boolean {
  if (!bytes.length || bytes.length > 64) return false
  let text = ''
  for (let i = 0; i < bytes.length; i++) {
    const b = bytes[i]!
    if (b > 0x7f) return false
    text += String.fromCharCode(b)
  }
  return /^(?:\x1b\[\?[0-9;]*[hl])+$/.test(text)
}

// FitAddon.fit() calls _renderService.clear() before terminal.resize(), which
// empties every xterm 6 DOM row for a full paint frame and causes a visible
// flicker/shake on every resize (e.g. toggling the monitor bar). Resize directly
// via proposeDimensions() so existing rows stay painted until refreshed in place.
function resizeToFit() {
  const dims = fit.proposeDimensions()
  if (!dims || Number.isNaN(dims.cols) || Number.isNaN(dims.rows)) return
  if (terminal.cols === dims.cols && terminal.rows === dims.rows) return
  terminal.resize(dims.cols, dims.rows)
}

// xterm drops its selection on a row-count change. Anchor the selection to the
// logical line so resizes (e.g. toggling the monitor bar) do not silently clear
// selected text or make the search addon jump to the last hit.
function fitPane() {
  const range = terminal.getSelectionPosition()
  const buffer = terminal.buffer.active
  if (!range || buffer.type !== 'normal') return resizeToFit()
  const { start, end } = range
  const text = terminal.getSelection()
  let line = start.y
  while (line > 0 && buffer.getLine(line)?.isWrapped) line--
  const offset = (start.y - line) * terminal.cols + start.x
  const length = (end.y - start.y) * terminal.cols + end.x - start.x
  const anchor = terminal.registerMarker(line - buffer.baseY - buffer.cursorY)
  try {
    resizeToFit()
    if (anchor.isDisposed || terminal.getSelection() === text) return
    const row = anchor.line + Math.floor(offset / terminal.cols)
    if (!buffer.getLine(row)) return
    terminal.select(offset % terminal.cols, row, length)
    if (terminal.getSelection() !== text) terminal.clearSelection()
  } finally {
    anchor.dispose()
  }
}

const resizer = createTerminalResizer({
  conpty: () => sessionConpty,
  canFit: () =>
    !disposed &&
    props.active &&
    !(running && !id.value) &&
    !!surface.value?.clientWidth &&
    !!surface.value.clientHeight,
  session: () => id.value,
  size: () => ({ cols: terminal.cols, rows: terminal.rows }),
  fit: fitPane,
  sendResize: (key, cols, rows) => Sessions.Resize(key, cols, rows),
  onError: handleIOError,
})
function focusActivePane() {
  if (
    disposed ||
    !props.active ||
    !props.focused ||
    prompt.value ||
    pendingSavePassword.value ||
    !surface.value?.clientWidth
  )
    return
  if (searching.value) searchBox.value?.focus()
  else terminal.focus()
}

function search() {
  if (searching.value) searchBox.value?.focus()
  else searching.value = true
}

function closeSearch() {
  searching.value = false
  focusActivePane()
}

function openSnippets() {
  searching.value = false
  snippetSession.value = id.value
}
async function insertSnippet(text: string, execute = false) {
  const target = snippetSession.value
  snippetSession.value = ''
  await nextTick()
  if (disposed || !target || target !== id.value || !props.active || !props.focused) return
  terminal.focus()
  input.paste(text, execute)
}

async function startLog() {
  const key = id.value
  if (!key) return
  try {
    const path = await Sessions.StartLog(key, props.title, language.value === 'en')
    if (path && key === id.value) logPath.value = path
  } catch (e) {
    warn(rawMessage(e))
  }
}

async function stopLog() {
  const key = id.value
  logPath.value = ''
  if (!key) return
  try {
    await Sessions.StopLog(key)
    notify(t('已停止记录日志'))
  } catch (e) {
    warn(rawMessage(e))
  }
}

async function exportLog() {
  const content = extractTerminalText(terminal)
  if (!content) return toast.info(t('当前终端没有可导出的输出'))
  try {
    const path = await Sessions.ExportLog(props.title, content, language.value === 'en')
    if (path) toast.success(t('已导出终端输出'))
  } catch (e) {
    warn(rawMessage(e))
  }
}

function actions(): Action[] {
  const tabBroadcastActive =
    broadcast.mode.value === 'tab' && broadcast.scopeTabKey.value === props.tabKey
  return [
    { label: t('复制'), icon: Copy, shortcut: shortcutLabel('copy'), disabled: !hasSelection.value, run: input.copy },
    { label: t('粘贴'), icon: ClipboardPaste, shortcut: shortcutLabel('paste'), disabled: !id.value, run: input.paste },
    { label: t('全选'), icon: SquareDashed, shortcut: shortcutLabel('selectOutput'), run: input.selectAll },
    { label: t('搜索终端'), icon: Search, shortcut: shortcutLabel('findOutput'), separatorBefore: true, run: search },
    { label: t('命令片段'), icon: SquareTerminal, shortcut: shortcutLabel('snippets'), disabled: !id.value, run: openSnippets },
    ...(props.paneCount > 1
      ? [
          {
            label: t('广播到当前页签分屏'),
            icon: Radio,
            checked: tabBroadcastActive,
            disabled: !id.value,
            run: () => broadcast.toggleTabBroadcast(props.tabKey),
          },
        ]
      : []),
    {
      label: t('广播输入'),
      icon: Radio,
      shortcut: shortcutLabel('broadcast'),
      checked: broadcasting.value && !tabBroadcastActive,
      disabled: !id.value,
      run: () => broadcast.openDialog(props.tabKey),
    },
    logPath.value
      ? { label: t('停止记录日志'), icon: CircleStop, checked: true, separatorBefore: true, run: stopLog }
      : { label: t('开始记录日志'), icon: FileText, disabled: !id.value, separatorBefore: true, run: startLog },
    { label: t('导出终端输出'), icon: Download, run: exportLog },
    {
      label: t('关键词高亮'),
      icon: Highlighter,
      checked: highlightsEnabled.value,
      run: () => {
        highlightOpen.value = true
      },
    },
    ...(canMonitor.value
      ? [
          {
            label: t('资源监控栏'),
            icon: Activity,
            checked: serverMonitorEnabled.value,
            run: toggleServerMonitor,
          },
        ]
      : []),
    ...(canForward.value
      ? [
          {
            label: t('端口转发'),
            icon: Network,
            run: () => emit('openForwards'),
          },
        ]
      : []),
    ...(props.host
      ? [
          {
            label: t('在 SFTP 中打开'),
            icon: FolderOpen,
            run: () => emit('openSftp', props.host!, currentCwd.value),
          },
        ]
      : []),
    ...props.paneActions().map((action, index) => ({ ...action, separatorBefore: index === 0 })),
  ]
}

function fail(error: unknown) {
  if (!disposed && !ended.value) ended.value = rawMessage(error)
}
function closeSession(sid: string) {
  if (!sid) return
  if (windowSession) windowSession.release(sid)
  else void Sessions.Close(sid).catch(fail)
}

function finish() {
  const old = id.value
  clearPromptScan()
  commandNotifier?.reset()
  hoveredLink.value = ''
  startupRunner?.cancel()
  startupRunner = undefined
  passwordCapture?.cancel()
  passwordCapture = undefined
  input?.cancelPaste()
  snippetSession.value = ''
  logPath.value = ''
  canMonitor.value = false
  canForward.value = false
  wslDistro.value = ''
  id.value = ''
  resizer.resetSession()
  closeSession(old)
}

function handleIOError(key: string, e: unknown) {
  if (id.value !== key) return
  // A transport failure can race a resize or keystroke. Let Read drain the
  // authenticated session and report the final exit reason in that case.
  if (props.host?.hasSecret || props.host?.keyId) return warn(rawMessage(e))
  fail(e)
  finish()
}

function warn(text: string) {
  if (disposed || !props.active) return
  toast.error(message(text))
}

function notify(text: string) {
  if (disposed || !props.active) return
  toast.info(text)
}

function writeSession(key: string, text: string) {
  inputQueue = inputQueue
    .then(async () => {
      if (id.value === key) await Sessions.Write(key, text)
    })
    .catch((e) => handleIOError(key, e))
}

function openTerminalUrl(url: string) {
  hoveredLink.value = ''
  if (System.IsDesktop()) {
    void Browser.OpenURL(url).catch((e) => warn(rawMessage(e)))
  } else {
    window.open(url, '_blank', 'noopener,noreferrer')
  }
}

function send(key: string, text: string) {
  startupRunner?.onUserInput()
  passwordCapture?.onInput(text)
  if (commandNotifyEnabled.value && (text.includes('\r') || text.includes('\n'))) {
    requestNotificationPermissionIfNeeded()
  }
  commandNotifier?.onUserInput(text, terminal.buffer.active.type === 'alternate')
  broadcast.dispatch(paneId, text, () => writeSession(key, text))
}

function dismissSavePassword() {
  pendingSavePassword.value = ''
  void nextTick(focusActivePane)
}

function neverSavePassword() {
  if (props.host?.id) dismissPasswordPrompt(props.host.id)
  pendingSavePassword.value = ''
  toast.info(t('已记住选择，之后不再提示保存此主机密码'))
  void nextTick(focusActivePane)
}

function onPasswordSaved(updated: Host[]) {
  passwordSavedThisPane = true
  pendingSavePassword.value = ''
  emit('hostsUpdated', updated)
  toast.success(t('已保存密码'))
  void nextTick(focusActivePane)
}

const localStarting = shallowRef(false)
let localStartingTimer: ReturnType<typeof setTimeout> | undefined

function clearLocalStartingTimer() {
  if (localStartingTimer !== undefined) {
    clearTimeout(localStartingTimer)
    localStartingTimer = undefined
  }
}

watch(
  () => !props.host && !ended.value && (opening.value || awaitingOutput.value),
  (waiting) => {
    clearLocalStartingTimer()
    if (!waiting) {
      localStarting.value = false
      return
    }
    localStartingTimer = setTimeout(() => {
      localStartingTimer = undefined
      if (!disposed && !props.host && !ended.value && (opening.value || awaitingOutput.value)) {
        localStarting.value = true
      }
    }, 250)
  },
)

const isConnecting = computed(
  () => (!!props.host && !ended.value && !prompt.value && (opening.value || awaitingOutput.value)) || localStarting.value,
)
const waitingAuth = computed(() => !!props.host && !ended.value && !!prompt.value)
const statusVisible = computed(() => !!(ended.value || pending.value || isConnecting.value || waitingAuth.value))

watchEffect(() => {
  const hostId = props.host?.id
  if (!hostId) {
    hostStatus?.clear(statusKey)
    return
  }
  if (isConnecting.value || pending.value || waitingAuth.value) {
    hostStatus?.report(statusKey, hostId, 'connecting')
  } else if (id.value && !ended.value) {
    hostStatus?.report(statusKey, hostId, 'connected')
  } else {
    hostStatus?.clear(statusKey)
  }
})
const connectingText = computed(() => {
  const host = props.host
  if (!host) return t('正在启动 {0}…', props.title)
  const target = targetDetail.value
  if (host.jumpIds?.length || host.jumpId) return t('正在通过跳板机连接 {0}…', target)
  if (host.proxy?.type === 'node') {
    const node = findProxyNode(host.proxy.nodeId)
    return node
      ? t('正在通过代理节点「{0}」连接 {1}…', node.name, target)
      : t('正在通过代理节点连接 {0}…', target)
  }
  if (host.proxy?.type === 'http' || host.proxy?.type === 'socks5') {
    return t('正在通过 {0} 代理连接 {1}…', host.proxy.type.toUpperCase(), target)
  }
  if (
    host.proxy?.type === 'global' &&
    globalProxy.value.type &&
    globalProxy.value.applySsh &&
    !(globalProxy.value.bypassLocal && isLocalTargetHost(host.address))
  ) {
    if (globalProxy.value.type === 'system') {
      if (systemProxy.value.enabled) {
        return t('正在通过系统代理连接 {0}…', target)
      }
      return t('正在连接 {0}…', target)
    }
    if (globalProxy.value.type === 'node') {
      const node = findProxyNode(globalProxy.value.nodeId)
      return node
        ? t('正在通过全局代理节点「{0}」连接 {1}…', node.name, target)
        : t('正在通过全局代理节点连接 {0}…', target)
    }
    return t('正在通过全局 {0} 代理连接 {1}…', globalProxy.value.type.toUpperCase(), target)
  }
  return t('正在连接 {0}…', target)
})

const endedTone = computed<'warn' | 'error' | 'idle'>(() => {
  if (seconds.value || waitingAuth.value) return 'warn'
  if (ended.value && ended.value !== '会话已结束' && ended.value !== '已取消连接' && ended.value !== '已取消自动重连')
    return 'error'
  return 'idle'
})

function cancelConnect() {
  pendingStart = false
  if (seconds.value || pending.value) {
    stop()
    return
  }
  ended.value = '已取消连接'
  opening.value = false
  awaitingOutput.value = false
  connecting?.cancel()
  finish()
}

function cancelLogin() {
  prompt.value = undefined
  login = {}
  ended.value = '已取消连接'
}

function resume(reply: Login) {
  login = mergeLogin(login, prompt.value, reply, lastJumps, lastJump)
  void start()
}

async function start(automatic = false) {
  if (disposed) return
  if (running) {
    if (!automatic) {
      pendingStart = true
      reset()
      ended.value = ''
      connecting?.cancel()
    }
    return
  }
  pendingStart = false
  if (!automatic) reset()
  running = true
  const nextConpty = !(props.host?.hasSecret || props.host?.keyId)
  if (nextConpty !== sessionConpty) {
    sessionConpty = nextConpty
    terminal.options.windowsPty = nextConpty ? { backend: 'conpty' } : undefined
  }
  opening.value = true
  awaitingOutput.value = false
  pendingSavePassword.value = ''
  prompt.value = undefined
  ended.value = ''
  resizer.cancel()
  resizeToFit()
  const openCols = terminal.cols
  const openRows = terminal.rows
  const origin = document.activeElement
  try {
    // Confirmations and temporary passwords are never carried into a new login.
    const request: Login = automatic ? {} : { ...login }
    if (!props.host && props.shell) request.shell = props.shell
    if (props.skipForwards && props.host) request.skipForwards = true
    if (lastJumps?.length) request.jumps = lastJumps
    if (lastJump) request.jump = lastJump
    connecting = beginSession(Sessions, request, (input) =>
      Sessions.Open(props.host, openCols, openRows, input),
    )
    const result = await connecting.result
    connecting = undefined
    opening.value = false
    if (disposed || pendingStart || ended.value || (automatic && !pending.value)) {
      if (result.id) await Sessions.Close(result.id)
      return
    }
    pending.value = false
    if (result.offline) {
      login = {}
      ended.value = result.offline
      if (automatic) schedule()
      return
    }
    if (result.step) {
      if (automatic) ended.value = '需要重新验证，请手动连接'
      else prompt.value = result
      return
    }
    login = {}
    lastJump = result.jump
    lastJumps = result.jumps?.length ? result.jumps : undefined
    const key = result.id
    windowSession?.register(key)
    hasOscCwd = false
    clearPromptScan()
    currentCwd.value = props.initialPath ?? ''
    canMonitor.value = !!result.canMonitor
    canForward.value = !!result.canForward
    wslDistro.value = result.wslDistro ?? ''
    id.value = key
    awaitingOutput.value = true
    if (key && props.host) emit('connected', props.host)
    const connectedAt = performance.now()
    searching.value = false
    hasSelection.value = false
    hoveredLink.value = ''
    commandNotifier?.reset()
    terminal.reset()
    resizer.resetSession(key, openCols, openRows)
    resizer.expectRepaint()
    resizer.schedule()
    const startupCommand = props.host
      ? combineStartupCommands(props.initialPath, props.host.startupCommand)
      : props.initialPath
        ? localCdCommand(props.initialPath, props.shell)
        : ''
    const shouldCapturePassword =
      !!props.host?.id &&
      !props.host.hasSecret &&
      !props.host.keyId &&
      props.host.auth !== 'key' &&
      !passwordSavedThisPane &&
      !isPasswordPromptDismissed(props.host.id)
    const outputDecoder = startupCommand || shouldCapturePassword ? new TextDecoder('utf-8') : undefined
    startupRunner?.cancel()
    startupRunner = startupCommand
      ? createStartupRunner({
          command: startupCommand,
          authenticated: !props.host || !!(props.host.hasSecret || props.host.keyId),
          send: (payload) => {
            if (!disposed && id.value === key) writeSession(key, payload)
          },
        })
      : undefined
    passwordCapture?.cancel()
    passwordCapture = shouldCapturePassword
      ? createPasswordCapture({
          onSuccess: (secret) => {
            if (
              disposed ||
              key !== id.value ||
              !props.host?.id ||
              passwordSavedThisPane ||
              isPasswordPromptDismissed(props.host.id)
            )
              return
            pendingSavePassword.value = secret
          },
        })
      : undefined
    if (document.activeElement === origin || document.activeElement === document.body) focusActivePane()
    while (!disposed) {
      const { data, disconnected, handoff } = await Sessions.Read(key)
      if (disposed || key !== id.value) return
      if (handoff) return
      if (!data) {
        awaitingOutput.value = false
        passwordCapture?.cancel()
        passwordCapture = undefined
        ended.value = disconnected ? '连接已中断' : '会话已结束'
        if (disconnected) {
          if (performance.now() - connectedAt >= 30000) reset()
          schedule()
        }
        return
      }
      const bytes = Uint8Array.from(atob(data), (c) => c.charCodeAt(0))
      const modeInitOnly = isConptyModeInitOnly(bytes)
      if (!modeInitOnly) awaitingOutput.value = false
      await new Promise<void>((resolve) => terminal.write(bytes, resolve))
      if (!modeInitOnly) resizer.onOutput()
      commandNotifier?.onOutput(terminal.buffer.active.type === 'alternate')
      schedulePromptCwdScan()
      if (outputDecoder && (startupRunner || passwordCapture)) {
        const text = outputDecoder.decode(bytes, { stream: true })
        startupRunner?.onOutput(text)
        passwordCapture?.onOutput(text)
      }
    }
  } catch (e) {
    login = {}
    fail(e)
  } finally {
    opening.value = false
    awaitingOutput.value = false
    pending.value = false
    connecting = undefined
    finish()
    running = false
    if (pendingStart && !disposed) {
      pendingStart = false
      void start(false)
    }
  }
}

async function adopt(saved: TerminalPaneTransfer) {
  const key = saved.sessionId ?? ''
  if (!key || disposed) {
    void start()
    return
  }
  running = true
  ended.value = ''
  opening.value = false
  awaitingOutput.value = false
  hasOscCwd = false
  clearPromptScan()
  currentCwd.value = saved.cwd || props.initialPath || ''
  canMonitor.value = !!saved.canMonitor
  canForward.value = !!saved.canForward
  wslDistro.value = saved.wslDistro || ''
  logPath.value = saved.logPath || ''
  id.value = key
  const connectedAt = performance.now()
  try {
    resizeToFit()
    if (saved.snapshot) {
      await new Promise<void>((resolve) => terminal.write(saved.snapshot!, resolve))
    }
    pendingAdopted = undefined
    resizer.resetSession(key, 0, 0)
    resizer.immediate()
    if (props.active && props.focused) focusActivePane()
    while (!disposed) {
      const { data, disconnected, handoff } = await Sessions.Read(key)
      if (disposed || key !== id.value) return
      if (handoff) return
      if (!data) {
        ended.value = disconnected ? '连接已中断' : '会话已结束'
        if (disconnected) {
          if (performance.now() - connectedAt >= 30000) reset()
          schedule()
        }
        return
      }
      const bytes = Uint8Array.from(atob(data), (c) => c.charCodeAt(0))
      await new Promise<void>((resolve) => terminal.write(bytes, resolve))
      if (!isConptyModeInitOnly(bytes)) resizer.onOutput()
      commandNotifier?.onOutput(terminal.buffer.active.type === 'alternate')
      schedulePromptCwdScan()
    }
  } catch (e) {
    fail(e)
  } finally {
    opening.value = false
    awaitingOutput.value = false
    pending.value = false
    connecting = undefined
    finish()
    running = false
    if (pendingStart && !disposed) {
      pendingStart = false
      void start(false)
    }
  }
}

function getTransferPayload(): TerminalPaneTransfer {
  if (pendingAdopted) {
    return {
      ...pendingAdopted,
      paneKey: props.paneKey,
      host: props.host ?? undefined,
      shell: props.host ? undefined : props.shell,
      skipForwards: props.skipForwards,
    }
  }
  const snap = terminal ? serializeTerminalBuffer(terminal) : undefined
  return {
    paneKey: props.paneKey,
    host: props.host ?? undefined,
    shell: props.host ? undefined : props.shell,
    sessionId: id.value,
    snapshot: snap?.snapshot || '',
    altScreen: snap?.altScreen || false,
    cursorX: snap?.cursorX || 0,
    cursorY: snap?.cursorY || 0,
    cwd: currentCwd.value,
    canMonitor: canMonitor.value,
    canForward: canForward.value,
    wslDistro: wslDistro.value,
    logPath: logPath.value,
    conpty: sessionConpty,
    skipForwards: props.skipForwards,
  }
}

watch(terminalColors, (colors) => {
  terminal.options.theme = colors
})

function connectionKey(host: Host | null): string {
  if (!host) return ''
  return JSON.stringify({
    address: host.address,
    port: host.port,
    user: host.user,
    auth: host.auth,
    hasSecret: !!host.hasSecret,
    keyId: host.keyId ?? '',
    keyFingerprint: host.keyFingerprint ?? '',
    identityFile: host.identityFile ?? '',
    agentForward: !!host.agentForward,
    proxy: host.proxy ?? null,
    jumpId: host.jumpId ?? '',
    jumpIds: host.jumpIds ?? null,
    forwards: host.forwards ?? null,
    startupCommand: host.startupCommand ?? '',
  })
}

watch(
  () => connectionKey(props.host),
  (next, prev) => {
    if (!prev || next === prev) return
    // Host connection settings changed while this tab is open: clear stale
    // login/jump state and cancel automatic reconnect so a manual reconnect
    // cleanly uses the updated settings without reusing an old challenge.
    const wasWaiting = !!prompt.value
    prompt.value = undefined
    login = {}
    lastJump = undefined
    lastJumps = undefined
    stop()
    if (wasWaiting && !id.value && !running && !ended.value) {
      ended.value = '已取消连接'
    }
  },
)

function changeDirectory(path: string): 'ok' | 'disconnected' | 'unsupported' {
  if (!id.value) return 'disconnected'
  const cmd = props.host ? shellCdCommand(path) : localCdCommand(path, props.shell, wslDistro.value)
  if (!cmd) return 'unsupported'
  writeSession(id.value, `${cmd}\r`)
  focusActivePane()
  return 'ok'
}

watch(
  [id, canMonitor, canForward, currentCwd, wslDistro],
  ([sessionId, monitor, forward, cwd, distro]) => {
    emit('state', { sessionId, connected: !!sessionId, canMonitor: monitor, canForward: forward, cwd, wslDistro: distro })
  },
  { immediate: true },
)

defineExpose({
  focus: focusActivePane,
  fitNow: () => resizer.immediate(),
  search,
  openSnippets: () => {
    if (id.value) openSnippets()
  },
  pasteSnippet: (text: string, execute = false) => {
    if (disposed || !id.value) return false
    terminal.focus()
    input.paste(text, execute)
    return true
  },
  changeDirectory,
  getTransferPayload,
})
onMounted(() => {
  terminal = new Terminal({
    ...terminalFont.value,
    lineHeight: 1.2,
    cursorBlink: true,
    cursorStyle: 'bar',
    scrollback: 5000,
    windowsPty: sessionConpty ? { backend: 'conpty' } : undefined,
    // The search addon uses xterm's decoration API to highlight matches.
    allowProposedApi: true,
    theme: terminalColors.value,
  })
  fit = new FitAddon()
  terminal.loadAddon(fit)
  terminal.open(surface.value!)
  stabilizeTerminalCellMetrics(terminal as never)
  terminal.loadAddon(new ScrollbarAddon())
  terminal.parser.registerOscHandler(7, (data) => {
    const dir = props.host || wslDistro.value ? parseOsc7Path(data) : parseWindowsOsc7Path(data, props.shell)
    if (dir) {
      hasOscCwd = true
      clearPromptScan()
      currentCwd.value = dir
    }
    return false
  })
  terminal.parser.registerOscHandler(9, (data) => {
    if (props.host || wslDistro.value) return false
    const dir = parseOsc99Path(data)
    if (dir) {
      hasOscCwd = true
      clearPromptScan()
      currentCwd.value = dir
    }
    return false
  })
  terminal.onTitleChange((title) => {
    if (hasOscCwd) return
    const dir =
      props.host || wslDistro.value
        ? parseTitlePath(title, { allowTilde: true, wsl: !!wslDistro.value })
        : props.shell === 'gitbash'
          ? parseGitBashTitlePath(title)
          : null
    if (dir) currentCwd.value = dir
  })
  highlighter = attachTerminalHighlights(
    terminal,
    () => (highlightsEnabled.value ? highlightRules.value : []),
    () => activeTheme.value,
  )
  linkDisposable = terminal.registerLinkProvider(
    createTerminalLinkProvider(terminal, {
      onOpen: openTerminalUrl,
      onHover: (url) => {
        hoveredLink.value = url
      },
      onLeave: () => {
        hoveredLink.value = ''
      },
    }),
  )
  terminal.onScroll(() => {
    if (hoveredLink.value) hoveredLink.value = ''
  })
  commandNotifier = createCommandNotifier({
    isEnabled: () => commandNotifyEnabled.value,
    isBackground: () =>
      !props.active || !props.focused || (typeof document !== 'undefined' && document.hidden),
    onNotify: (durationMs, exitCode) => notifyCommandComplete(props.title, durationMs, exitCode),
  })
  terminal.parser.registerOscHandler(133, (data) => {
    commandNotifier?.onOsc133(data)
    return false
  })
  input = bindTerminalInput(terminal, {
    session: () => id.value,
    send,
    warn,
    search,
    clipboard: Clipboard,
    snippets: () => {
      if (id.value) openSnippets()
    },
    broadcast: () => {
      if (id.value) broadcast.openDialog(props.tabKey)
    },
    split: (direction) => {
      const action = props.paneActions().find((item) => item.command === direction)
      if (action && !action.disabled) action.run?.()
    },
  })
  terminal.onSelectionChange(() => (hasSelection.value = terminal.hasSelection()))
  observer = new ResizeObserver(() => {
    if (!props.active) return
    if (sidebarFolding.value) {
      deferredFit = true
      return
    }
    resizer.schedule()
  })
  observer.observe(surface.value!)
  unregisterBroadcast = broadcast.register({
    id: paneId,
    tabKey: props.tabKey,
    paneKey: props.paneKey,
    title: props.title,
    detail: targetDetail.value,
    ready: () => !!id.value && !disposed,
    write: (text) => {
      const key = id.value
      if (!key) return
      startupRunner?.onUserInput()
      writeSession(key, text)
    },
    paste: (rawText) => {
      const key = id.value
      if (!key || !rawText) return
      startupRunner?.onUserInput()
      const payload = terminal.modes.bracketedPasteMode ? `\x1b[200~${rawText}\x1b[201~` : rawText
      writeSession(key, payload)
    },
  })
  focusActivePane()
  if (props.adopted?.sessionId) void adopt(props.adopted)
  else void start()
})
watch([() => props.title, targetDetail], ([title, detail]) => {
  broadcast.updateTarget(paneId, { title, detail })
})
let deferredFit = false
watch(
  () => props.active,
  (active) => {
    resizer.cancel()
    if (!active) {
      hoveredLink.value = ''
      return
    }
    if (sidebarFolding.value) {
      deferredFit = true
      return
    }
    deferredFit = false
    // Fit the incoming tab before its first paint.
    resizer.immediate()
  },
  { flush: 'post' },
)
watch(sidebarFolding, (folding) => {
  if (folding) {
    resizer.cancel()
    return
  }
  if (!deferredFit) return
  deferredFit = false
  if (props.active) resizer.immediate()
})
watch(
  () => props.active && props.focused,
  (focused) => {
    if (focused) focusActivePane()
  },
  { flush: 'post' },
)
watch([highlightsEnabled, highlightRules, activeTheme], () => {
  highlighter?.refresh()
})
watch(terminalFont, (font) => {
  terminal.options = font
  resizer.schedule()
})
let paneDrag:
  | { id: number; handle: HTMLElement; startX: number; startY: number; moved: boolean }
  | undefined

function onPaneDragEscape(event: KeyboardEvent) {
  if (event.key !== 'Escape') return
  event.stopPropagation()
  cancelPaneDrag()
}

function cancelPaneDrag() {
  const current = paneDrag
  if (!current) return
  paneDrag = undefined
  window.removeEventListener('blur', cancelPaneDrag)
  window.removeEventListener('keydown', onPaneDragEscape, true)
  if (current.handle.hasPointerCapture(current.id)) current.handle.releasePointerCapture(current.id)
  if (current.moved) emit('paneDragCancel')
}

function startPaneDrag(event: PointerEvent) {
  if (!event.isPrimary || event.button !== 0 || paneDrag || !props.showHeader) return
  if ((event.target as Element | null)?.closest('.pane-head-actions')) return
  event.preventDefault()
  const handle = event.currentTarget as HTMLElement
  handle.setPointerCapture(event.pointerId)
  paneDrag = {
    id: event.pointerId,
    handle,
    startX: event.clientX,
    startY: event.clientY,
    moved: false,
  }
  window.addEventListener('blur', cancelPaneDrag)
  window.addEventListener('keydown', onPaneDragEscape, true)
}

function movePaneDrag(event: PointerEvent) {
  const current = paneDrag
  if (!current || event.pointerId !== current.id) return
  if (!current.moved) {
    if (Math.hypot(event.clientX - current.startX, event.clientY - current.startY) < 6) return
    current.moved = true
    emit('paneDragStart', { x: event.clientX, y: event.clientY })
    return
  }
  emit('paneDragMove', { x: event.clientX, y: event.clientY })
}

function endPaneDrag(event: PointerEvent) {
  const current = paneDrag
  if (!current || event.pointerId !== current.id) return
  paneDrag = undefined
  window.removeEventListener('blur', cancelPaneDrag)
  window.removeEventListener('keydown', onPaneDragEscape, true)
  if (current.handle.hasPointerCapture(current.id)) current.handle.releasePointerCapture(current.id)
  if (current.moved) emit('paneDragEnd', { x: event.clientX, y: event.clientY })
}

watch(
  () => props.showHeader,
  (show) => {
    if (!show) cancelPaneDrag()
  },
)

onBeforeUnmount(() => {
  disposed = true
  clearLocalStartingTimer()
  cancelPaneDrag()
  hostStatus?.clear(statusKey)
  unregisterBroadcast?.()
  linkDisposable?.dispose()
  commandNotifier?.dispose()
  hoveredLink.value = ''
  highlighter?.dispose()
  input?.dispose()
  window.removeEventListener('mouseup', finishSelection)
  pendingSavePassword.value = ''
  login = {}
  connecting?.cancel()
  resizer.dispose()
  observer?.disconnect()
  finish()
})
onUnmounted(() => terminal?.dispose())
</script>

<template>
  <div
    class="pane"
    :class="{ broadcasting, dragging }"
    :style="{ backgroundColor: terminalColors.background }"
    @mousedown.left.self.prevent="focusActivePane"
  >
    <div
      v-if="showHeader"
      class="pane-head"
      :class="{ focused, dragging }"
      @pointerdown="startPaneDrag"
      @pointermove="movePaneDrag"
      @pointerup="endPaneDrag"
      @pointercancel="cancelPaneDrag"
      @lostpointercapture="cancelPaneDrag"
    >
      <div class="pane-head-title">
        <GripVertical :size="12" class="pane-grip" aria-hidden="true" />
        <span class="pane-dot" :data-connected="id && !ended ? '' : undefined" aria-hidden="true" />
        <component
          :is="paneHeadIcon"
          v-if="mixedHosts"
          :size="12"
          class="pane-host-icon"
          :style="paneHeadIconStyle"
          aria-hidden="true"
        />
        <span class="pane-name truncate">
          {{ mixedHosts ? title : paneCount > 1 ? t('分屏 {0}', paneIndex ?? paneKey + 1) : t('终端') }}
        </span>
        <span v-if="currentCwd" class="pane-cwd truncate">{{ currentCwd }}</span>
      </div>
      <div v-if="paneCount > 1" class="pane-head-actions">
        <button
          type="button"
          class="pane-close-btn"
          :aria-label="t('关闭当前分屏')"
          @click.stop="emit('close')"
        >
          <X :size="12" aria-hidden="true" />
        </button>
      </div>
    </div>
    <div class="screen" @mousedown.left.self.prevent="focusActivePane">
      <ActionMenu context :label="t('终端操作')" :items="actions">
        <div
          ref="surface"
          class="surface"
          @pointerdown.left="onSurfacePointerDown"
          @mousedown.capture.left="startSelection"
        />
      </ActionMenu>
      <TerminalSearch v-if="searching" ref="searchBox" :terminal="terminal" @close="closeSearch" />
      <div v-if="hoveredLink" class="link-hint popup popup-surface" data-state="open" aria-hidden="true">
        <span class="link-hint-key">{{ t('Ctrl + 点击打开') }}</span>
        <span class="link-hint-url truncate">{{ hoveredLink }}</span>
      </div>
      <div v-if="logPath" class="log-pill popup popup-surface" data-state="open" role="status">
        <AppTooltip :text="logPath" side="top">
          <span class="log-status">
            <CircleDot class="log-dot" :size="13" aria-hidden="true" />
            {{ t('记录日志中') }}
          </span>
        </AppTooltip>
        <button type="button" class="log-stop" @click="stopLog">{{ t('停止') }}</button>
      </div>
    </div>
    <CommandSnippets v-if="snippetsMounted" :open="!!snippetSession" @close="snippetSession = ''" @insert="insertSnippet" />
    <HighlightRules v-if="highlightMounted" :open="highlightOpen" @close="highlightOpen = false" />
    <div v-if="statusVisible" class="ended" role="status">
      <div class="ended-message">
        <LoaderCircle v-if="pending || isConnecting" :size="14" class="status-spin loading-spin" aria-hidden="true" />
        <span v-else class="status-dot" :data-tone="endedTone" aria-hidden="true" />
        <ScrollArea class="reason" padding="0">
          <template v-if="pending">{{ t('正在重新连接…') }}</template>
          <template v-else-if="isConnecting">{{ connectingText }}</template>
          <template v-else-if="waitingAuth">{{ t('等待验证 · {0}', targetDetail) }}</template>
          <template v-else-if="seconds">{{ t('连接已中断，{0} 秒后重连', seconds) }}</template>
          <template v-else>{{ message(ended) }}</template>
        </ScrollArea>
      </div>
      <div class="ended-actions">
        <span class="ended-divider" aria-hidden="true" />
        <button v-if="seconds || pending || isConnecting" type="button" class="ended-btn" @click="cancelConnect">
          {{ t('取消') }}
        </button>
        <button v-if="!pending && !isConnecting && !waitingAuth" type="button" class="ended-btn primary" @click="start()">
          <RotateCw :size="13" aria-hidden="true" />
          {{ seconds ? t('立即重连') : host ? t('重新连接') : t('重新打开') }}
        </button>
        <button type="button" class="icon-btn ended-close" :aria-label="t('关闭会话')" @click="$emit('close')">
          <X :size="14" />
        </button>
      </div>
    </div>
    <SessionLogin
      v-if="host && loginMounted"
      :open="active && focused && !!prompt"
      :host="host"
      :prompt="prompt"
      @submit="resume"
      @close="cancelLogin"
    />
    <SavePasswordDialog
      v-if="host && savePasswordMounted"
      :open="active && focused && !!pendingSavePassword && !prompt"
      :host="host"
      :secret="pendingSavePassword"
      @saved="onPasswordSaved"
      @dismiss="dismissSavePassword"
      @never="neverSavePassword"
    />
  </div>
</template>

<style scoped>
.pane {
  position: absolute;
  display: flex;
  flex-direction: column;
  overflow: clip;
  container-type: inline-size;
  padding-bottom: 10px;
}
.pane.dragging {
  opacity: 0.52;
}
.pane-head {
  flex: none;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  height: 28px;
  padding: 0 6px 0 8px;
  background: color-mix(in srgb, var(--panel) 55%, var(--canvas));
  border-bottom: 1px solid var(--group-divider);
  cursor: grab;
  touch-action: none;
}
.pane-head.dragging {
  cursor: grabbing;
}
.pane-head-title {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  min-width: 0;
  color: var(--muted);
  font-size: 11.5px;
}
.pane-head.focused .pane-head-title {
  color: var(--ink);
}
.pane-grip {
  flex: none;
  color: var(--placeholder);
}
.pane-head:hover .pane-grip,
.pane-head.dragging .pane-grip {
  color: var(--muted);
}
.pane-dot {
  flex: none;
  width: 5px;
  height: 5px;
  border-radius: 999px;
  background: var(--muted);
}
.pane-dot[data-connected] {
  background: var(--status-connected);
}
.pane-host-icon {
  flex: none;
  color: var(--muted);
}
.pane-name {
  font-weight: 540;
  white-space: nowrap;
}
.pane-cwd {
  color: var(--muted);
  font: 11px/1.2 var(--mono);
  min-width: 0;
}
.pane-head-actions {
  flex: none;
  display: inline-flex;
  align-items: center;
  cursor: default;
}
.pane-close-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 20px;
  height: 20px;
  border-radius: 5px;
  color: var(--muted);
}
.pane-close-btn:hover {
  background: var(--hover);
  color: var(--ink);
}
.pane.broadcasting::after {
  content: '';
  position: absolute;
  top: 0;
  left: 0;
  right: 0;
  height: 0;
  border-top: 2px solid var(--broadcast);
  pointer-events: none;
  z-index: 4;
}
.screen {
  position: relative;
  flex: 1;
  min-height: 0;
  /* FitAddon already leaves space at the right edge for the floating thumb. */
  padding: 12px 0 0 18px;
}
.surface {
  height: 100%;
  isolation: isolate;
  overflow: hidden;
  user-select: text;
}
/* xterm's DOM renderer already highlights selected text cells. Its separate
   rectangle fills unused columns and rows even while the mouse is moving. */
.surface :deep(.xterm-selection) {
  display: none;
}
.link-hint {
  position: absolute;
  bottom: 8px;
  left: 18px;
  z-index: 3;
  display: inline-flex;
  align-items: center;
  gap: 8px;
  max-width: min(440px, calc(100% - 140px));
  padding: 4px 10px;
  font-size: 12px;
  pointer-events: none;
}
.link-hint-key {
  flex: none;
  color: var(--accent);
  font-weight: 500;
}
.link-hint-url {
  color: var(--muted);
  font: 11.5px/1.3 var(--mono);
  min-width: 0;
}
.log-pill {
  position: absolute;
  bottom: 8px;
  right: var(--scrollbar-space);
  z-index: 3;
  display: inline-flex;
  align-items: center;
  gap: 8px;
  padding: 4px 6px 4px 10px;
  font-size: 12px;
}
.log-status {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  color: var(--ink);
}
.log-dot {
  color: var(--error);
}
.log-stop {
  padding: 2px 8px;
  border-radius: 5px;
  font-size: 12px;
  color: var(--label);
  background: var(--button);
}
.log-stop:hover {
  color: var(--ink);
  background: var(--button-hover);
}
.ended {
  align-self: center;
  display: inline-flex;
  align-items: center;
  gap: 10px;
  width: fit-content;
  max-width: min(640px, calc(100% - 32px));
  margin: 6px 16px 4px;
  padding: 6px 6px 6px 14px;
  border: 1px solid var(--separator);
  border-radius: 10px;
  background: var(--panel);
  box-shadow: var(--menu-shadow);
}
.ended-message {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  flex: 1 1 auto;
}
.status-dot {
  flex: none;
  width: 7px;
  height: 7px;
  border-radius: 999px;
  background: var(--muted);
}
.status-dot[data-tone='warn'] {
  background: var(--broadcast);
}
.status-dot[data-tone='error'] {
  background: var(--error);
}
.status-spin {
  flex: none;
  color: var(--accent);
}
.reason {
  min-width: 0;
  color: var(--ink);
  font-size: 13px;
  line-height: 1.45;
  max-height: 4.5em;
  overflow-wrap: anywhere;
  user-select: text;
}
.ended-actions {
  flex: none;
  display: inline-flex;
  align-items: center;
  gap: 4px;
}
.ended-divider {
  width: 0;
  height: 14px;
  margin-inline: 2px 4px;
  border-left: 1px solid var(--group-divider);
}
.ended-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  height: 28px;
  padding: 0 10px;
  border-radius: 7px;
  font-size: 12.5px;
  font-weight: 500;
  color: var(--label);
  white-space: nowrap;
}
.ended-btn:hover {
  background: var(--hover);
  color: var(--ink);
}
.ended-btn.primary {
  background: var(--accent-soft);
  color: var(--accent);
}
.ended-btn.primary:hover {
  background: color-mix(in srgb, var(--accent) 22%, transparent);
  color: var(--accent-hover);
}
.ended-close {
  border-radius: 7px;
}
@container (width < 380px) {
  .ended {
    width: calc(100% - 24px);
    max-width: none;
    flex-wrap: wrap;
    padding: 8px 8px 8px 12px;
    gap: 8px;
  }
  .ended-message {
    flex-basis: 100%;
  }
  .reason {
    max-height: 3em;
  }
  .ended-actions {
    width: 100%;
    justify-content: flex-end;
  }
  .ended-divider {
    display: none;
  }
}
@media (prefers-reduced-motion: no-preference) {
  .ended {
    animation: ended-in 160ms var(--ease);
  }
  @keyframes ended-in {
    from {
      opacity: 0;
      transform: translateY(4px);
    }
  }
}
</style>
