<script setup lang="ts">
import { t } from '../i18n.ts'
import { computed, defineAsyncComponent, nextTick, onBeforeUnmount, onMounted, reactive, shallowRef, useTemplateRef, watch } from 'vue'
import {
  Activity,
  ArrowLeftRight,
  Columns2,
  FileText,
  Folder,
  FolderOpen,
  Network,
  PanelBottom,
  PanelLeft,
  PanelRight,
  PanelTop,
  Radio,
  Search,
  SquareTerminal,
  X,
} from 'lucide-vue-next'
import { Sessions, type Host, type TabTransfer, type TerminalDrawerTransfer, type TerminalPaneTransfer } from '../desktop'
import type { SftpConnection } from '../composables/sftpConnection'
import type { FileOpenMode } from '../editor/preferences'
import { formatTarget } from '../composables/useHosts'
import { paneTargetIdentity, type PaneTarget } from '../composables/useTabs'
import { confirmCloseTab, setConfirmCloseTab, splitActions } from '../composables/useTabActions'
import { useBroadcastContext } from '../composables/useBroadcast'
import { sidebarFolding } from '../composables/sidebarMotion'
import { parseSftpDock, sftpDockStorageKey, type SftpDock } from '../terminal/dock'
import {
  FILES_PANE_KEY,
  type Axis,
  type DockEdge,
  type PaneDropTarget,
  type PaneLayout,
} from '../terminal/layout'
import { serverMonitorEnabled, setServerMonitor, toggleServerMonitor } from '../terminal/monitor'
import { defaultLocalShell, localShellName } from '../terminal/shells'
import { toast } from '../toast'
import TerminalPane from './TerminalPane.vue'
import ActionMenu from './ui/ActionMenu.vue'
import AppTooltip from './ui/AppTooltip.vue'
import ConfirmDialog from './ui/ConfirmDialog.vue'
import ResizeHandle from './ui/ResizeHandle.vue'

const ServerMonitorBar = defineAsyncComponent(() => import('./ServerMonitorBar.vue'))
const SplitHostDialog = defineAsyncComponent(() => import('./SplitHostDialog.vue'))
const PortForwardsDialog = defineAsyncComponent(() => import('./PortForwardsDialog.vue'))
const TerminalSftpDrawer = defineAsyncComponent(() => import('./TerminalSftpDrawer.vue'))

type PaneState = { sessionId: string; connected: boolean; canMonitor: boolean; canForward: boolean; cwd: string; wslDistro: string }

const followStorageKey = 'terminalSftpFollow'

function readDock(): SftpDock {
  try {
    return parseSftpDock(localStorage.getItem(sftpDockStorageKey))
  } catch {
    return 'right'
  }
}

function readFollow(): boolean {
  try {
    return localStorage.getItem(followStorageKey) !== 'false'
  } catch {
    return true
  }
}

const props = defineProps<{
  tabKey: number
  title: string
  layout: PaneLayout
  paneTargets: Record<number, PaneTarget>
  host: Host | null
  hosts?: Host[]
  shell?: string
  customTitle?: boolean
  initialPath?: string
  adoptedPanes?: Record<number, TerminalPaneTransfer>
  adoptedDrawer?: TerminalDrawerTransfer
  active: boolean
  skipForwards: boolean
  autoReconnect: boolean
}>()
const emit = defineEmits<{
  close: []
  connected: [host: Host]
  openSftp: [host: Host, path: string]
  openEditor: [host: Host | null, file: { path: string; name: string }, connection?: SftpConnection, mode?: FileOpenMode]
  transfers: [count: number]
  hostsUpdated: [hosts: Host[]]
}>()

const broadcast = useBroadcastContext()
const area = useTemplateRef('area')
const panes = useTemplateRef('panes')
const drawerRef = useTemplateRef('drawerRef')
const paneStates = reactive<Record<number, PaneState>>({})

const sftpMounted = shallowRef(!!props.adoptedDrawer?.open || props.layout.hasPane(FILES_PANE_KEY))
const sftpDock = shallowRef<SftpDock>(
  props.adoptedDrawer?.dock ? parseSftpDock(props.adoptedDrawer.dock) : readDock(),
)
const sftpFollow = shallowRef(props.adoptedDrawer ? props.adoptedDrawer.follow : readFollow())
const drawerForceSync = shallowRef<{ path: string; seq: number }>()
let drawerForceSeq = 0

const filesPane = computed(() =>
  props.layout.bounds.width ? props.layout.geometry.panes.find((p) => p.key === FILES_PANE_KEY) : undefined,
)
const sftpOpen = computed(() => props.layout.hasPane(FILES_PANE_KEY))
const totalPaneCount = computed(() => props.layout.geometry.panes.length)
const terminalCount = computed(() => props.layout.terminalCount)
const hasSplits = computed(() => terminalCount.value > 1)

// Keep DOM order stable by pane key so rearranging splits never remounts live terminals.
const renderedTerminalPanes = computed(() =>
  props.layout.bounds.width
    ? props.layout.geometry.panes.filter((p) => p.key >= 0).sort((a, b) => a.key - b.key)
    : [],
)
const paneDisplayIndex = computed(() => {
  const map = new Map<number, number>()
  let idx = 1
  for (const pane of props.layout.geometry.panes) {
    if (pane.key >= 0) map.set(pane.key, idx++)
  }
  return map
})

const hostById = computed(() => new Map((props.hosts ?? []).map((item) => [item.id, item])))

function resolvePaneTarget(paneKey: number): PaneTarget {
  const override = props.paneTargets[paneKey]
  const rawHost = override !== undefined ? override.host : props.host
  const liveHost = rawHost?.id && hostById.value.get(rawHost.id) ? hostById.value.get(rawHost.id)! : rawHost
  const shell = override !== undefined ? override.shell : props.shell
  const skipForwards = override?.skipForwards ?? (props.skipForwards || paneKey !== 0)
  return { host: liveHost, shell, skipForwards }
}

function paneTargetTitle(paneKey: number): string {
  const target = resolvePaneTarget(paneKey)
  if (target.host) return target.host.name
  if (paneKey === 0 && !props.host && props.customTitle) return props.title
  return localShellName(target.shell)
}

const hasMixedHosts = computed(() => {
  const ids = new Set<string>()
  for (const pane of renderedTerminalPanes.value) {
    const target = resolvePaneTarget(pane.key)
    ids.add(paneTargetIdentity(target.host, target.shell))
    if (ids.size > 1) return true
  }
  return false
})

const focusedTarget = computed(() => resolvePaneTarget(props.layout.current))
const focusedIdentity = computed(() => paneTargetIdentity(focusedTarget.value.host, focusedTarget.value.shell))
const focusedState = computed<PaneState>(
  () => paneStates[props.layout.current] ?? { sessionId: '', connected: false, canMonitor: false, canForward: false, cwd: '', wslDistro: '' },
)
const forwardsOpen = shallowRef(false)
const forwardsMounted = shallowRef(false)
watch(forwardsOpen, (open) => {
  if (open) forwardsMounted.value = true
})
const activeForwardCounts = reactive<Record<string, number>>({})
const activeForwardCount = computed(() => activeForwardCounts[focusedState.value.sessionId] ?? 0)

watch(
  () => [focusedState.value.sessionId, focusedState.value.canForward] as const,
  async ([sid, canForward]) => {
    if (!sid || !canForward) return
    try {
      const list = (await Sessions.ListForwards(sid)) ?? []
      activeForwardCounts[sid] = list.filter((item) => item.status === 'active').length
    } catch {
      // Ignore transient errors during teardown.
    }
  },
  { immediate: true },
)

const monitorPaneKey = computed<number | undefined>(() => {
  const focused = paneStates[props.layout.current]
  if (focused?.canMonitor && focused.sessionId) return props.layout.current
  // Prefer another connected pane on the same server so switching focus within
  // the same host does not reset the monitor bar, while switching to another
  // server tracks that server's own session.
  for (const pane of props.layout.geometry.panes) {
    if (pane.key < 0) continue
    const state = paneStates[pane.key]
    if (!state?.canMonitor || !state.sessionId) continue
    const target = resolvePaneTarget(pane.key)
    if (paneTargetIdentity(target.host, target.shell) === focusedIdentity.value) return pane.key
  }
  return undefined
})
const monitorSession = computed(() =>
  monitorPaneKey.value !== undefined ? paneStates[monitorPaneKey.value] : undefined,
)
const monitorTarget = computed(() =>
  monitorPaneKey.value !== undefined ? resolvePaneTarget(monitorPaneKey.value) : focusedTarget.value,
)
const monitorSessionId = computed(() => monitorSession.value?.sessionId ?? '')
const canShowMonitor = computed(() => !!monitorSessionId.value)
const showMonitorBar = computed(() => serverMonitorEnabled.value && canShowMonitor.value)
const monitorMounted = shallowRef(showMonitorBar.value)

const pendingAdoptedDrawer = shallowRef<TerminalDrawerTransfer | undefined>(props.adoptedDrawer)
const drawerTarget = shallowRef<PaneTarget | null>(
  props.adoptedDrawer
    ? props.adoptedDrawer.host
      ? { host: props.adoptedDrawer.host, shell: undefined }
      : { host: null, shell: props.shell }
    : null,
)
const activeDrawerTarget = computed<PaneTarget>(() => {
  const bound = drawerTarget.value
  if (!bound) return focusedTarget.value
  const liveHost = bound.host?.id && hostById.value.get(bound.host.id) ? hostById.value.get(bound.host.id)! : bound.host
  return { host: liveHost, shell: bound.shell }
})
const activeDrawerIdentity = computed(() =>
  paneTargetIdentity(activeDrawerTarget.value.host, activeDrawerTarget.value.shell),
)
const adoptedDrawerIdentity = props.adoptedDrawer
  ? paneTargetIdentity(props.adoptedDrawer.host ?? null, props.adoptedDrawer.host ? undefined : props.shell)
  : ''
const activeInitialDrawer = computed(() =>
  pendingAdoptedDrawer.value && activeDrawerIdentity.value === adoptedDrawerIdentity
    ? pendingAdoptedDrawer.value
    : undefined,
)
watch(activeDrawerIdentity, (next) => {
  if (pendingAdoptedDrawer.value && next !== adoptedDrawerIdentity) {
    pendingAdoptedDrawer.value = undefined
  }
})
const drawerMatchesFocused = computed(() => activeDrawerIdentity.value === focusedIdentity.value)
const drawerWslDistro = computed(() => {
  if (drawerMatchesFocused.value) {
    return focusedState.value.wslDistro || monitorSession.value?.wslDistro || ''
  }
  for (const pane of props.layout.geometry.panes) {
    if (pane.key < 0) continue
    const target = resolvePaneTarget(pane.key)
    if (paneTargetIdentity(target.host, target.shell) === activeDrawerIdentity.value) {
      const distro = paneStates[pane.key]?.wslDistro
      if (distro) return distro
    }
  }
  return ''
})
const drawerTitleLabel = computed(() =>
  activeDrawerTarget.value.host
    ? hasMixedHosts.value
      ? activeDrawerTarget.value.host.name
      : t('远程文件')
    : drawerWslDistro.value
      ? t('WSL 文件')
      : t('本地文件'),
)

watch(renderedTerminalPanes, (list) => {
  if (!drawerTarget.value || !list.length) return
  const boundId = activeDrawerIdentity.value
  const stillPresent = list.some((pane) => {
    const target = resolvePaneTarget(pane.key)
    return paneTargetIdentity(target.host, target.shell) === boundId
  })
  if (!stillPresent) {
    drawerTarget.value = { host: focusedTarget.value.host, shell: focusedTarget.value.shell }
  }
})

const splitPickerOpen = shallowRef(false)
const splitPickerMounted = shallowRef(false)
watch(splitPickerOpen, (open) => {
  if (open) splitPickerMounted.value = true
})
const splitPickerAxis = shallowRef<Axis>('x')
const splitPickerSourceKey = shallowRef<number | null>(null)
const externalDrop = shallowRef<{ host: Host; target: PaneDropTarget } | null>(null)

const draggingPaneKey = shallowRef<number | null>(null)
const paneDropTarget = shallowRef<PaneDropTarget | null>(null)
const paneGhostPoint = shallowRef<{ x: number; y: number } | null>(null)

function resolvePaneDrag(sourceKey: number, point: { x: number; y: number }) {
  const rect = area.value?.getBoundingClientRect()
  if (!rect) return null
  return props.layout.resolveDrop({ x: point.x - rect.left, y: point.y - rect.top }, sourceKey)
}

function onPaneDragStart(paneKey: number, point: { x: number; y: number }) {
  draggingPaneKey.value = paneKey
  paneGhostPoint.value = point
  paneDropTarget.value = resolvePaneDrag(paneKey, point)
}

function onPaneDragMove(paneKey: number, point: { x: number; y: number }) {
  if (draggingPaneKey.value !== paneKey) return
  paneGhostPoint.value = point
  paneDropTarget.value = resolvePaneDrag(paneKey, point)
}

function saveDockPref(next: SftpDock) {
  sftpDock.value = next
  try {
    localStorage.setItem(sftpDockStorageKey, next)
  } catch {
    // Ignore storage write errors.
  }
}

function onPaneDragEnd(paneKey: number, point: { x: number; y: number }) {
  if (draggingPaneKey.value !== paneKey) return
  const target = resolvePaneDrag(paneKey, point) ?? paneDropTarget.value
  draggingPaneKey.value = null
  paneDropTarget.value = null
  paneGhostPoint.value = null
  if (!target) return
  props.layout.movePane(paneKey, target.targetKey, target.position)
  if (paneKey === FILES_PANE_KEY && target.position !== 'swap') {
    saveDockPref(target.position)
  }
}

function onPaneDragCancel() {
  draggingPaneKey.value = null
  paneDropTarget.value = null
  paneGhostPoint.value = null
}

const paneDropLabel = computed(() => {
  const target = paneDropTarget.value
  if (!target) return ''
  if (target.position === 'swap') return t('交换位置')
  if (target.targetKey === null) {
    if (target.position === 'left') return t('停靠到左侧')
    if (target.position === 'right') return t('停靠到右侧')
    if (target.position === 'top') return t('停靠到顶部')
    return t('停靠到底部')
  }
  if (target.position === 'left') return t('移到左侧')
  if (target.position === 'right') return t('移到右侧')
  if (target.position === 'top') return t('移到上方')
  return t('移到下方')
})

const paneGhostLabel = computed(() => {
  const key = draggingPaneKey.value
  if (key === null) return ''
  if (key === FILES_PANE_KEY) return drawerTitleLabel.value
  if (hasMixedHosts.value) return paneTargetTitle(key)
  return terminalCount.value > 1 ? t('分屏 {0}', paneDisplayIndex.value.get(key) ?? key + 1) : t('终端')
})

const externalDropLabel = computed(() => {
  const current = externalDrop.value
  if (!current) return ''
  const name = current.host.name
  if (current.target.position === 'left') return t('在左侧分屏连接 {0}', name)
  if (current.target.position === 'right') return t('在右侧分屏连接 {0}', name)
  if (current.target.position === 'top') return t('在上方分屏连接 {0}', name)
  return t('在下方分屏连接 {0}', name)
})

const paneGhostStyle = computed<Record<string, string>>(() => {
  const pt = paneGhostPoint.value
  if (!pt) return {}
  const vw = window.innerWidth
  const vh = window.innerHeight
  const flipX = pt.x + 150 > vw
  const flipY = pt.y + 48 > vh
  return {
    ...(flipX
      ? { right: `${Math.round(Math.max(8, vw - (pt.x - 14)))}px` }
      : { left: `${Math.round(Math.max(8, pt.x + 14))}px` }),
    ...(flipY
      ? { bottom: `${Math.round(Math.max(8, vh - (pt.y - 14)))}px` }
      : { top: `${Math.round(Math.max(8, pt.y + 14))}px` }),
  }
})

watch(
  [() => props.active, totalPaneCount],
  ([active, count]) => {
    if (!active || count <= 1) onPaneDragCancel()
  },
)

watch(
  () => props.layout.geometry.panes.filter((p) => p.key >= 0).map((p) => p.key),
  (keys) => {
    const alive = new Set(keys)
    for (const key of Object.keys(paneStates)) {
      if (!alive.has(Number(key))) delete paneStates[Number(key)]
    }
  },
)

const contextEndpoint = computed(() =>
  focusedTarget.value.host ? formatTarget(focusedTarget.value.host, false) : '',
)
const contextLocalLabel = computed(() => localShellName(focusedTarget.value.shell))
const broadcasting = computed(() => broadcast.isTabBroadcasting(props.tabKey))
const broadcastLabel = computed(() =>
  broadcast.mode.value === 'tab'
    ? t('广播中 · 当前页签 {0} 屏', broadcast.activeCount.value)
    : t('广播中 · {0} 个会话', broadcast.activeCount.value),
)

const canSplitX = computed(() => props.layout.canSplit('x', props.layout.current))
const canSplitY = computed(() => props.layout.canSplit('y', props.layout.current))

function hostAlreadyInTab(host: Host | null): boolean {
  if (!host?.id) return false
  return renderedTerminalPanes.value.some((pane) => resolvePaneTarget(pane.key).host?.id === host.id)
}

function splitSame(axis: Axis, sourceKey = props.layout.current): boolean {
  const source = resolvePaneTarget(sourceKey)
  const newKey = props.layout.split(axis, sourceKey)
  if (newKey === undefined) return false
  props.paneTargets[newKey] = {
    host: source.host,
    shell: source.host ? undefined : source.shell || defaultLocalShell.value.id,
    skipForwards: true,
  }
  return true
}

function splitHost(
  axis: Axis,
  host: Host | null,
  shell?: string,
  sourceKey = props.layout.current,
): boolean {
  const skipForwards = hostAlreadyInTab(host)
  const newKey = props.layout.split(axis, sourceKey)
  if (newKey === undefined) {
    toast.warning(t('当前区域空间不足，无法继续分屏'))
    return false
  }
  props.paneTargets[newKey] = {
    host,
    shell: host ? undefined : shell || defaultLocalShell.value.id,
    skipForwards,
  }
  return true
}

function splitHostAt(targetKey: number | null, position: DockEdge, host: Host | null, shell?: string): boolean {
  const skipForwards = hostAlreadyInTab(host)
  const newKey = props.layout.splitAt(targetKey, position)
  if (newKey === undefined) {
    toast.warning(t('当前区域空间不足，无法继续分屏'))
    return false
  }
  props.paneTargets[newKey] = {
    host,
    shell: host ? undefined : shell || defaultLocalShell.value.id,
    skipForwards,
  }
  return true
}

function openSplitPicker(axis: Axis = 'x', sourceKey = props.layout.current) {
  if (!props.layout.canSplit('x', sourceKey) && !props.layout.canSplit('y', sourceKey)) {
    toast.warning(t('当前区域空间不足，无法继续分屏'))
    return
  }
  splitPickerAxis.value = axis
  splitPickerSourceKey.value = sourceKey
  splitPickerOpen.value = true
}

function onSplitPickerSelect(payload: { axis: Axis; host: Host | null; shell?: string }) {
  const sourceKey = splitPickerSourceKey.value ?? props.layout.current
  splitPickerOpen.value = false
  splitPickerSourceKey.value = null
  splitHost(payload.axis, payload.host, payload.shell, sourceKey)
}

function resolveExternalHostDrop(point: { x: number; y: number }): PaneDropTarget | null {
  const rect = area.value?.getBoundingClientRect()
  if (!rect) return null
  if (point.x < rect.left || point.x > rect.right || point.y < rect.top || point.y > rect.bottom) {
    return null
  }
  return props.layout.resolveExternalDrop({ x: point.x - rect.left, y: point.y - rect.top })
}

function previewExternalHostDrop(host: Host, point: { x: number; y: number }): boolean {
  if (!props.active) {
    externalDrop.value = null
    return false
  }
  const target = resolveExternalHostDrop(point)
  externalDrop.value = target ? { host, target } : null
  return !!target
}

function commitExternalHostDrop(host: Host, point: { x: number; y: number }): boolean {
  const resolved = resolveExternalHostDrop(point) ?? externalDrop.value?.target ?? null
  externalDrop.value = null
  if (!resolved || resolved.position === 'swap') return false
  return splitHostAt(resolved.targetKey, resolved.position, host)
}

function clearExternalHostDrop() {
  externalDrop.value = null
}

function paneMenuActions(paneKey: number) {
  return splitActions(props.layout, paneKey, undefined, close, {
    onSplit: splitSame,
    onSplitWithHost: openSplitPicker,
  })
}

const splitMenuItems = computed(() =>
  splitActions(props.layout, props.layout.current, undefined, close, {
    onSplit: splitSame,
    onSplitWithHost: openSplitPicker,
  }),
)

function focusedPaneRef() {
  return panes.value?.find((pane) => pane?.$props.paneKey === props.layout.current)
}

function updatePaneState(paneKey: number, state: PaneState) {
  paneStates[paneKey] = state
}

function toggleSftpDrawer() {
  if (sftpOpen.value) {
    props.layout.detachPane(FILES_PANE_KEY)
    return
  }
  drawerTarget.value = { host: focusedTarget.value.host, shell: focusedTarget.value.shell }
  sftpMounted.value = true
  props.layout.attachPane(FILES_PANE_KEY, sftpDock.value)
}

function switchDrawerToFocused() {
  drawerTarget.value = { host: focusedTarget.value.host, shell: focusedTarget.value.shell }
  if (focusedState.value.cwd) {
    drawerForceSync.value = { path: focusedState.value.cwd, seq: ++drawerForceSeq }
  }
}

function openSftpAtCwd() {
  drawerTarget.value = { host: focusedTarget.value.host, shell: focusedTarget.value.shell }
  sftpMounted.value = true
  if (!sftpOpen.value) props.layout.attachPane(FILES_PANE_KEY, sftpDock.value)
  if (focusedState.value.cwd) {
    drawerForceSync.value = { path: focusedState.value.cwd, seq: ++drawerForceSeq }
  }
}

function setSftpDock(next: SftpDock) {
  saveDockPref(next)
  if (sftpOpen.value) props.layout.attachPane(FILES_PANE_KEY, next)
}

function toggleSftpFollow() {
  if (!drawerMatchesFocused.value) return
  sftpFollow.value = !sftpFollow.value
  try {
    localStorage.setItem(followStorageKey, String(sftpFollow.value))
  } catch {
    // Ignore storage write errors.
  }
}

function drawerMatchingPaneRef() {
  if (drawerMatchesFocused.value) return focusedPaneRef()
  for (const pane of panes.value ?? []) {
    if (!pane) continue
    const key = pane.$props.paneKey
    const target = resolvePaneTarget(key)
    if (paneTargetIdentity(target.host, target.shell) === activeDrawerIdentity.value && paneStates[key]?.connected) {
      return pane
    }
  }
  return undefined
}

function syncTerminalToPath(path: string) {
  const targetPane = drawerMatchingPaneRef()
  const result = targetPane?.changeDirectory(path) ?? 'disconnected'
  if (result === 'ok') return
  toast.warning(
    result === 'unsupported'
      ? t('当前终端不支持切换到该目录')
      : t('当前终端未连接，无法切换目录'),
  )
}

let deferredMeasure = false

function measureArea() {
  const el = area.value
  if (!el?.clientWidth || !el.clientHeight) return
  deferredMeasure = false
  const { width, height } = props.layout.bounds
  if (el.clientWidth !== width || el.clientHeight !== height)
    props.layout.bounds = { x: 0, y: 0, width: el.clientWidth, height: el.clientHeight }
}

const areaObserver = new ResizeObserver(() => {
  if (!props.active) return
  if (sidebarFolding.value && totalPaneCount.value === 1) {
    deferredMeasure = true
    return
  }
  measureArea()
})
watch(
  () => props.active,
  (active) => {
    if (active) measureArea()
  },
  { flush: 'post' },
)
watch(sidebarFolding, (folding) => {
  if (!folding && deferredMeasure && props.active) measureArea()
})
watch(
  showMonitorBar,
  (shown) => {
    if (shown) monitorMounted.value = true
  },
  { flush: 'sync' },
)
watch(
  showMonitorBar,
  async () => {
    if (!props.active) return
    measureArea()
    await nextTick()
    if (!props.active) return
    for (const pane of panes.value ?? []) pane?.fitNow()
  },
  { flush: 'post' },
)
onMounted(() => {
  measureArea()
  if (area.value) areaObserver.observe(area.value)
})
onBeforeUnmount(() => {
  areaObserver.disconnect()
})

function position(box: { x: number; y: number; width: number; height: number }, singleFill = false) {
  if (singleFill) return { inset: '0' }
  const { width, height } = props.layout.bounds
  const fullX = width > 0 && box.x === 0 && box.width === width
  const fullY = height > 0 && box.y === 0 && box.height === height
  return {
    ...(fullX ? { left: '0', right: '0' } : { left: box.x + 'px', width: box.width + 'px' }),
    ...(fullY ? { top: '0', bottom: '0' } : { top: box.y + 'px', height: box.height + 'px' }),
  }
}

const pendingClosePane = shallowRef<number | null>(null)

function close(key: number, force = false) {
  if (key === FILES_PANE_KEY) {
    props.layout.detachPane(FILES_PANE_KEY)
    return
  }
  if (terminalCount.value === 1) {
    pendingClosePane.value = null
    emit('close')
    return
  }
  if (!force && confirmCloseTab.value && paneStates[key]?.connected) {
    pendingClosePane.value = key
    return
  }
  pendingClosePane.value = null
  delete paneStates[key]
  delete props.paneTargets[key]
  props.layout.close(key)
}

function confirmClosePane(dontAsk = false) {
  if (pendingClosePane.value === null) return
  if (dontAsk) {
    setConfirmCloseTab(false)
    toast.info(t('已关闭确认提示，可在「设置 → 通用」中重新开启'))
  }
  close(pendingClosePane.value, true)
}

function getTransferPayload(): TabTransfer {
  const paneList: TerminalPaneTransfer[] = []
  for (const pane of panes.value ?? []) {
    if (pane?.getTransferPayload) paneList.push(pane.getTransferPayload())
  }
  const drawer = sftpOpen.value
    ? (drawerRef.value?.getTransferPayload() ?? {
        open: true,
        dock: sftpDock.value,
        follow: sftpFollow.value,
        host: activeDrawerTarget.value.host ?? undefined,
        path: drawerMatchesFocused.value ? focusedState.value.cwd : '',
      })
    : undefined
  return {
    kind: 'terminal',
    host: props.host ?? undefined,
    title: props.title,
    shell: props.shell,
    customTitle: !!props.customTitle,
    initialPath: props.initialPath,
    skipForwards: props.skipForwards,
    layout: props.layout.snapshotWithKeys(),
    focusedPaneKey: props.layout.current,
    panes: paneList,
    drawer,
  }
}

defineExpose({
  focus: () => panes.value?.find((pane) => pane?.$props.focused)?.focus(),
  closePane: (paneKey: number) => close(paneKey),
  getTransferPayload,
  splitHost,
  openSplitPicker,
  canSplit: (axis: Axis) => props.layout.canSplit(axis, props.layout.current),
  previewExternalHostDrop,
  commitExternalHostDrop,
  clearExternalHostDrop,
  search: () => focusedPaneRef()?.search(),
  openSnippets: () => focusedPaneRef()?.openSnippets(),
  pasteSnippet: (text: string, execute = false) => focusedPaneRef()?.pasteSnippet(text, execute) ?? false,
  toggleSftp: toggleSftpDrawer,
  openForwards: () => {
    if (focusedState.value.canForward && focusedState.value.sessionId) forwardsOpen.value = true
  },
  isConnected: () => focusedState.value.connected,
  canForward: () => focusedState.value.canForward && !!focusedState.value.sessionId,
})
</script>

<template>
  <div class="terminal-workspace" :class="{ ready: !!layout.bounds.width }" :inert="!active">
    <div class="workspace-bar" role="toolbar" :aria-label="t('终端快捷操作')">
      <div class="bar-context">
        <span
          class="bar-dot"
          :data-connected="focusedState.connected ? '' : undefined"
          aria-hidden="true"
        />
        <span v-if="focusedTarget.host && hasMixedHosts" class="bar-target truncate">
          {{ focusedTarget.host.name }} · <span class="bar-endpoint">{{ contextEndpoint }}</span>
        </span>
        <span v-else-if="focusedTarget.host" class="bar-target bar-endpoint truncate">{{ contextEndpoint }}</span>
        <span v-else class="bar-target truncate">{{ contextLocalLabel }}</span>
        <AppTooltip v-if="focusedState.cwd" :text="t('点击在文件栏打开 {0}', focusedState.cwd)" side="bottom">
          <button type="button" class="cwd-pill" @click="openSftpAtCwd">
            <Folder :size="12" aria-hidden="true" />
            <span class="truncate">{{ focusedState.cwd }}</span>
          </button>
        </AppTooltip>
      </div>
      <div class="bar-actions">
        <AppTooltip :text="focusedTarget.host ? t('远程文件') : t('本地文件')" side="bottom">
          <button
            type="button"
            class="bar-icon"
            :class="{ active: sftpOpen }"
            :aria-pressed="sftpOpen"
            :aria-label="focusedTarget.host ? t('切换内嵌 SFTP 文件栏') : t('切换本地文件栏')"
            @click="toggleSftpDrawer"
          >
            <FolderOpen :size="14" aria-hidden="true" />
          </button>
        </AppTooltip>
        <AppTooltip v-if="canShowMonitor" :text="t('资源监控栏')" side="bottom">
          <button
            type="button"
            class="bar-icon"
            :class="{ active: serverMonitorEnabled }"
            :aria-pressed="serverMonitorEnabled"
            :aria-label="t('资源监控栏')"
            @click="toggleServerMonitor()"
          >
            <Activity :size="14" aria-hidden="true" />
          </button>
        </AppTooltip>
        <AppTooltip v-if="focusedState.canForward" :text="t('端口转发')" side="bottom">
          <button
            type="button"
            class="bar-icon forward-btn"
            :class="{ active: activeForwardCount > 0 }"
            :aria-label="t('端口转发')"
            @click="forwardsOpen = true"
          >
            <Network :size="14" aria-hidden="true" />
            <span v-if="activeForwardCount > 0" class="forward-count">{{ activeForwardCount }}</span>
          </button>
        </AppTooltip>
        <AppTooltip :text="t('命令片段')" side="bottom">
          <button
            type="button"
            class="bar-icon"
            :disabled="!focusedState.connected"
            :aria-label="t('命令片段')"
            @click="focusedPaneRef()?.openSnippets()"
          >
            <FileText :size="14" aria-hidden="true" />
          </button>
        </AppTooltip>
        <span class="bar-sep" aria-hidden="true" />
        <ActionMenu
          :label="t('分屏')"
          :tooltip="t('分屏')"
          tooltip-side="bottom"
          align="end"
          :items="splitMenuItems"
        >
          <template #trigger>
            <button
              type="button"
              class="bar-icon"
              :disabled="!canSplitX && !canSplitY && !hasSplits"
              :aria-label="t('分屏')"
            >
              <Columns2 :size="14" aria-hidden="true" />
            </button>
          </template>
        </ActionMenu>
        <AppTooltip :text="t('广播输入')" side="bottom">
          <button
            type="button"
            class="bar-icon"
            :class="{ warn: broadcasting }"
            :aria-pressed="broadcasting"
            :aria-label="t('广播输入')"
            @click="broadcast.openDialog(tabKey)"
          >
            <Radio :size="14" aria-hidden="true" />
          </button>
        </AppTooltip>
        <AppTooltip :text="t('搜索终端')" side="bottom">
          <button
            type="button"
            class="bar-icon"
            :aria-label="t('搜索终端')"
            @click="focusedPaneRef()?.search()"
          >
            <Search :size="14" aria-hidden="true" />
          </button>
        </AppTooltip>
      </div>
    </div>

    <div v-if="broadcasting" class="broadcast-bar" role="status">
      <Radio class="broadcast-icon" :size="14" aria-hidden="true" />
      <span class="broadcast-label">{{ broadcastLabel }}</span>
      <button type="button" class="pill-btn" @click="broadcast.openDialog(tabKey)">{{ t('管理') }}</button>
      <AppTooltip :text="t('停止广播')" side="bottom">
        <button type="button" class="icon-btn pill-close" :aria-label="t('停止广播')" @click="broadcast.stop()">
          <X :size="14" />
        </button>
      </AppTooltip>
    </div>

    <div class="workspace-body">
      <div class="terminal-column">
        <div ref="area" class="terminals">
          <TerminalPane
            v-for="pane in renderedTerminalPanes"
            :key="pane.key"
            ref="panes"
            :style="position(pane, totalPaneCount === 1)"
            :tab-key="tabKey"
            :pane-key="pane.key"
            :pane-index="paneDisplayIndex.get(pane.key)"
            :pane-count="terminalCount"
            :show-header="totalPaneCount > 1"
            :mixed-hosts="hasMixedHosts"
            :title="paneTargetTitle(pane.key)"
            :host="resolvePaneTarget(pane.key).host"
            :shell="resolvePaneTarget(pane.key).shell"
            :initial-path="pane.key === 0 ? initialPath : undefined"
            :adopted="adoptedPanes?.[pane.key]"
            :active="active"
            :focused="layout.current === pane.key"
            :dragging="draggingPaneKey === pane.key"
            :skip-forwards="!!resolvePaneTarget(pane.key).skipForwards"
            :pane-actions="() => paneMenuActions(pane.key)"
            :auto-reconnect="autoReconnect"
            :class="{ selected: layout.current === pane.key && hasSplits }"
            @pointerdown.capture="layout.current = pane.key"
            @focusin="layout.current = pane.key"
            @connected="emit('connected', $event)"
            @open-sftp="(h, p) => emit('openSftp', h, p)"
            @open-forwards="forwardsOpen = true"
            @hosts-updated="emit('hostsUpdated', $event)"
            @pane-drag-start="onPaneDragStart(pane.key, $event)"
            @pane-drag-move="onPaneDragMove(pane.key, $event)"
            @pane-drag-end="onPaneDragEnd(pane.key, $event)"
            @pane-drag-cancel="onPaneDragCancel"
            @state="updatePaneState(pane.key, $event)"
            @close="close(pane.key)"
          />

          <TerminalSftpDrawer
            v-if="sftpMounted"
            v-show="!!filesPane"
            :key="activeDrawerIdentity"
            ref="drawerRef"
            :style="filesPane ? position(filesPane) : undefined"
            :host="activeDrawerTarget.host"
            :host-label="hasMixedHosts ? drawerTitleLabel : undefined"
            :can-switch-to-focused="hasMixedHosts && !drawerMatchesFocused"
            :focused-host-label="paneTargetTitle(layout.current)"
            :wsl-distro="drawerWslDistro || undefined"
            :active="active && !!filesPane"
            :dock="sftpDock"
            :dragging="draggingPaneKey === FILES_PANE_KEY"
            :follow-cwd="sftpFollow && drawerMatchesFocused"
            :can-follow="drawerMatchesFocused"
            :cwd="drawerMatchesFocused ? focusedState.cwd : ''"
            :force-sync="drawerForceSync"
            :initial-drawer="activeInitialDrawer"
            @set-dock="setSftpDock"
            @toggle-follow="toggleSftpFollow"
            @switch-to-focused="switchDrawerToFocused"
            @popout="(path) => activeDrawerTarget.host && emit('openSftp', activeDrawerTarget.host, path)"
            @open-editor="(file, conn, mode) => emit('openEditor', activeDrawerTarget.host, file, conn, mode)"
            @sync-to-terminal="syncTerminalToPath"
            @dock-drag-start="onPaneDragStart(FILES_PANE_KEY, $event)"
            @dock-drag-move="onPaneDragMove(FILES_PANE_KEY, $event)"
            @dock-drag-end="onPaneDragEnd(FILES_PANE_KEY, $event)"
            @dock-drag-cancel="onPaneDragCancel"
            @transfers="emit('transfers', $event)"
            @close="close(FILES_PANE_KEY)"
          />

          <ResizeHandle
            v-for="divider in layout.geometry.dividers"
            :key="'split-' + divider.split.key"
            class="split-resize"
            :split="divider.split.axis"
            :style="position(divider)"
            :size="divider.size"
            :min="divider.min"
            :max="divider.max"
            :aria-label="divider.split.axis === 'x' ? t('调整左右分屏') : t('调整上下分屏')"
            @preview="layout.preview = $event === undefined ? undefined : { key: divider.split.key, size: $event }"
            @change="layout.resize(divider, $event)"
          />

          <div
            v-if="(draggingPaneKey !== null && paneDropTarget) || externalDrop"
            class="dock-preview"
            :style="position(externalDrop ? externalDrop.target.preview : paneDropTarget!.preview)"
            aria-hidden="true"
          >
            <span class="dock-preview-badge">
              <template v-if="externalDrop">
                <PanelLeft v-if="externalDrop.target.position === 'left'" :size="14" aria-hidden="true" />
                <PanelRight v-else-if="externalDrop.target.position === 'right'" :size="14" aria-hidden="true" />
                <PanelTop v-else-if="externalDrop.target.position === 'top'" :size="14" aria-hidden="true" />
                <PanelBottom v-else :size="14" aria-hidden="true" />
                {{ externalDropLabel }}
              </template>
              <template v-else>
                <ArrowLeftRight v-if="paneDropTarget!.position === 'swap'" :size="14" aria-hidden="true" />
                <PanelLeft v-else-if="paneDropTarget!.position === 'left'" :size="14" aria-hidden="true" />
                <PanelRight v-else-if="paneDropTarget!.position === 'right'" :size="14" aria-hidden="true" />
                <PanelTop v-else-if="paneDropTarget!.position === 'top'" :size="14" aria-hidden="true" />
                <PanelBottom v-else :size="14" aria-hidden="true" />
                {{ paneDropLabel }}
              </template>
            </span>
          </div>

          <Teleport to="body">
            <div
              v-if="draggingPaneKey !== null && paneGhostPoint"
              class="dock-ghost popup-surface"
              :style="paneGhostStyle"
              aria-hidden="true"
            >
              <FolderOpen v-if="draggingPaneKey === FILES_PANE_KEY" :size="13" aria-hidden="true" />
              <SquareTerminal v-else :size="13" aria-hidden="true" />
              <span>{{ paneGhostLabel }}</span>
            </div>
          </Teleport>
        </div>

        <ServerMonitorBar
          v-if="monitorMounted && canShowMonitor"
          v-show="showMonitorBar"
          class="shared-monitor"
          :session-id="monitorSessionId"
          :active="active && showMonitorBar"
          :local="!monitorTarget.host"
          :wsl="!!monitorSession?.wslDistro"
          @close="setServerMonitor(false)"
        />
      </div>
    </div>

    <SplitHostDialog
      v-if="splitPickerMounted"
      :open="splitPickerOpen"
      :hosts="hosts ?? []"
      :initial-axis="splitPickerAxis"
      :can-split-x="layout.canSplit('x', splitPickerSourceKey ?? layout.current)"
      :can-split-y="layout.canSplit('y', splitPickerSourceKey ?? layout.current)"
      @close="splitPickerOpen = false"
      @select="onSplitPickerSelect"
    />

    <PortForwardsDialog
      v-if="forwardsMounted"
      :open="forwardsOpen && focusedState.canForward && !!focusedState.sessionId"
      :session-id="focusedState.sessionId"
      :host="focusedTarget.host"
      @close="forwardsOpen = false"
      @hosts-updated="emit('hostsUpdated', $event)"
      @active-count="(count) => focusedState.sessionId && (activeForwardCounts[focusedState.sessionId] = count)"
    />

    <ConfirmDialog
      :open="pendingClosePane !== null"
      :title="t('关闭当前分屏')"
      :description="t('关闭该分屏？将断开当前终端会话。')"
      :confirm-label="t('关闭当前分屏')"
      :dont-ask-label="t('不再提醒')"
      @close="pendingClosePane = null"
      @confirm="confirmClosePane"
    />
  </div>
</template>

<style scoped>
.terminal-workspace {
  position: absolute;
  inset: 0;
  display: flex;
  flex-direction: column;
  overflow: clip;
}
.terminal-workspace[inert] {
  visibility: hidden;
}
.terminal-workspace[inert].ready {
  content-visibility: hidden;
}
.workspace-bar {
  flex: none;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  height: 34px;
  padding: 0 10px 0 16px;
  background: var(--canvas);
  border-bottom: 1px solid var(--group-divider);
  container-type: inline-size;
}
.bar-context {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  flex: 1 1 auto;
}
.bar-dot {
  flex: none;
  width: 6px;
  height: 6px;
  border-radius: 999px;
  background: var(--muted);
}
.bar-dot[data-connected] {
  background: var(--status-connected);
}
.bar-target {
  color: var(--muted);
  font: 12.5px/1.2 var(--font);
  min-width: 0;
}
.bar-endpoint {
  font: 12px/1.2 var(--mono);
}
.cwd-pill {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  min-width: 0;
  max-width: 260px;
  height: 22px;
  padding: 0 8px;
  border-radius: 6px;
  background: var(--group-surface);
  color: var(--label);
  font: 11.5px/1 var(--mono);
}
.cwd-pill:hover {
  background: var(--hover);
  color: var(--ink);
}
.cwd-pill svg {
  flex: none;
  color: var(--muted);
}
.bar-actions {
  flex: none;
  display: inline-flex;
  align-items: center;
  gap: 2px;
}
.bar-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 26px;
  height: 26px;
  border-radius: 6px;
  color: var(--muted);
  white-space: nowrap;
}
.bar-icon:not(.active, .warn):enabled:hover,
.bar-icon:not(.active, .warn)[data-state='open'] {
  background: var(--hover);
  color: var(--ink);
}
.bar-icon.active {
  background: var(--accent-soft);
  color: var(--accent);
}
.bar-icon.warn {
  background: var(--broadcast-soft);
  color: var(--broadcast);
}
.forward-btn {
  width: auto;
  min-width: 26px;
  padding: 0 5px;
  gap: 3px;
}
.forward-count {
  font-size: 11px;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
}
.bar-sep {
  width: 0;
  height: 14px;
  margin-inline: 4px;
  border-left: 1px solid var(--group-divider);
}
@container (width < 460px) {
  .cwd-pill {
    display: none;
  }
}
.workspace-body {
  position: relative;
  flex: 1;
  min-height: 0;
  display: flex;
  overflow: hidden;
}
.terminal-column {
  flex: 1;
  min-width: 0;
  min-height: 0;
  display: flex;
  flex-direction: column;
  container-type: inline-size;
  overflow: hidden;
}
.terminals {
  position: relative;
  flex: 1;
  min-width: 0;
  min-height: 0;
  overflow: clip;
}
.split-resize {
  z-index: 5;
}
.dock-preview {
  position: absolute;
  z-index: 20;
  display: grid;
  place-items: center;
  border-radius: 8px;
  border: 2px solid var(--accent);
  background: color-mix(in srgb, var(--accent) 14%, transparent);
  pointer-events: none;
}
.dock-preview-badge {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 6px 12px;
  border-radius: 8px;
  background: var(--panel);
  border: 1px solid var(--border);
  box-shadow: var(--menu-shadow);
  color: var(--ink);
  font-size: 12.5px;
  font-weight: 550;
}
.dock-preview-badge svg {
  color: var(--accent);
}
:global(.dock-ghost) {
  position: fixed;
  z-index: 90;
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 28px;
  padding: 0 10px;
  border-radius: 7px;
  color: var(--ink);
  font-size: 12px;
  font-weight: 550;
  width: max-content;
  white-space: nowrap;
  pointer-events: none;
  opacity: 0.94;
}
:global(.dock-ghost svg) {
  color: var(--accent);
}
.shared-monitor {
  margin-top: 0;
}
.selected::before {
  content: '';
  position: absolute;
  top: 0;
  left: 0;
  right: 0;
  height: 0;
  border-top: 2px solid var(--accent);
  pointer-events: none;
  z-index: 3;
}
.broadcast-bar {
  flex: none;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  height: 32px;
  padding-inline: 12px;
  background: color-mix(in srgb, var(--broadcast-soft) 72%, var(--panel));
  border-bottom: 1px solid color-mix(in srgb, var(--broadcast) 40%, var(--border));
  font-size: 12px;
  white-space: nowrap;
}
.broadcast-icon {
  color: var(--broadcast);
}
.broadcast-label {
  color: var(--ink);
  font-weight: 500;
}
.pill-btn {
  padding: 2px 8px;
  border-radius: 5px;
  font-size: 12px;
  color: var(--broadcast);
  background: var(--broadcast-soft);
}
.pill-btn:hover {
  background: color-mix(in srgb, var(--broadcast) 26%, transparent);
}
.pill-close {
  width: 22px;
  height: 22px;
}
@media (prefers-reduced-motion: no-preference) {
  .bar-btn,
  .bar-icon,
  .cwd-pill {
    transition:
      background-color 110ms var(--ease),
      color 110ms var(--ease);
  }
  .pane {
    transition:
      box-shadow 120ms var(--ease),
      opacity 120ms var(--ease);
  }
  @starting-style {
    .pane {
      opacity: 0;
    }
  }
}
</style>
