<script setup lang="ts">
import { t } from '../i18n.ts'
import { computed, onBeforeUnmount, onMounted, reactive, shallowRef, useTemplateRef, watch } from 'vue'
import {
  Activity,
  ArrowLeftRight,
  Columns2,
  FileText,
  Folder,
  FolderCode,
  FolderOpen,
  PanelBottom,
  PanelLeft,
  PanelRight,
  PanelTop,
  Radio,
  Rows2,
  Search,
  SquareTerminal,
  SquareX,
  X,
} from 'lucide-vue-next'
import type { Host } from '../desktop'
import type { EditStatus } from '../composables/useExitProtection'
import type { Project, SftpConnection } from '../composables/sftpConnection'
import { formatTarget } from '../composables/useHosts'
import { confirmCloseTab, splitActions } from '../composables/useTabActions'
import { useBroadcastContext } from '../composables/useBroadcast'
import {
  nextSftpDock,
  parseSftpDock,
  resolveDockDropZone,
  sftpDockStorageKey,
  type SftpDock,
} from '../terminal/dock'
import {
  resolvePaneDropTarget,
  type PaneDropPosition,
  type PaneLayout,
  type Rect,
} from '../terminal/layout'
import { serverMonitorEnabled, setServerMonitor, toggleServerMonitor } from '../terminal/monitor'
import { localShellName } from '../terminal/shells'
import ServerMonitorBar from './ServerMonitorBar.vue'
import TerminalPane from './TerminalPane.vue'
import TerminalSftpDrawer from './TerminalSftpDrawer.vue'
import AppTooltip from './ui/AppTooltip.vue'
import ConfirmDialog from './ui/ConfirmDialog.vue'
import ResizeHandle from './ui/ResizeHandle.vue'

type PaneState = { sessionId: string; connected: boolean; canMonitor: boolean; cwd: string; wslDistro: string }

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
  host: Host | null
  shell?: string
  initialPath?: string
  active: boolean
  skipForwards: boolean
  autoReconnect: boolean
}>()
const emit = defineEmits<{
  close: []
  connected: [host: Host]
  openSftp: [host: Host, path: string]
  openProject: [host: Host]
  openProjectDirect: [host: Host, project: Project]
  openEditor: [host: Host | null, file: { path: string; name: string }, connection?: SftpConnection]
  edits: [status: EditStatus]
  transfers: [count: number]
  hostsUpdated: [hosts: Host[]]
}>()

const broadcast = useBroadcastContext()
const bodyEl = useTemplateRef('bodyEl')
const area = useTemplateRef('area')
const panes = useTemplateRef('panes')
const paneStates = reactive<Record<number, PaneState>>({})

const sftpMounted = shallowRef(false)
const sftpOpen = shallowRef(false)
const sftpDock = shallowRef<SftpDock>(readDock())
const sftpFollow = shallowRef(readFollow())
const bodyWidth = shallowRef(0)
const bodyHeight = shallowRef(0)
const drawerWidthPref = shallowRef(360)
const drawerHeightPref = shallowRef(260)
const drawerPreview = shallowRef<number>()

const focusedState = computed<PaneState>(
  () => paneStates[props.layout.current] ?? { sessionId: '', connected: false, canMonitor: false, cwd: '', wslDistro: '' },
)
const monitorSession = computed(() => {
  // Prefer a stable connected pane so switching focus between split panes of the
  // same host never resets or re-polls the shared monitor bar.
  for (const pane of props.layout.geometry.panes) {
    const state = paneStates[pane.key]
    if (state?.canMonitor && state.sessionId) return state
  }
  return undefined
})
const monitorSessionId = computed(() => monitorSession.value?.sessionId ?? '')
const drawerWslDistro = computed(() => focusedState.value.wslDistro || monitorSession.value?.wslDistro || '')
const drawerTitleLabel = computed(() =>
  props.host ? t('远程文件') : drawerWslDistro.value ? t('WSL 文件') : t('本地文件'),
)
const hasSplits = computed(() => props.layout.geometry.panes.length > 1)
// Keep DOM order stable by pane key so rearranging splits never remounts live terminals.
const renderedPanes = computed(() =>
  props.layout.bounds.width ? [...props.layout.geometry.panes].sort((a, b) => a.key - b.key) : [],
)
const paneDisplayIndex = computed(() => {
  const map = new Map<number, number>()
  props.layout.geometry.panes.forEach((pane, idx) => map.set(pane.key, idx + 1))
  return map
})

const draggingPaneKey = shallowRef<number | null>(null)
const paneDropTarget = shallowRef<{ targetKey: number; position: PaneDropPosition; preview: Rect } | null>(null)
const paneGhostPoint = shallowRef<{ x: number; y: number } | null>(null)

function resolvePaneDrag(sourceKey: number, point: { x: number; y: number }) {
  const rect = area.value?.getBoundingClientRect()
  if (!rect) return null
  return resolvePaneDropTarget(
    { x: point.x - rect.left, y: point.y - rect.top },
    props.layout.geometry.panes,
    sourceKey,
  )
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

function onPaneDragEnd(paneKey: number, point: { x: number; y: number }) {
  const target = resolvePaneDrag(paneKey, point) ?? paneDropTarget.value
  draggingPaneKey.value = null
  paneDropTarget.value = null
  paneGhostPoint.value = null
  if (target) props.layout.movePane(paneKey, target.targetKey, target.position)
}

function onPaneDragCancel() {
  draggingPaneKey.value = null
  paneDropTarget.value = null
  paneGhostPoint.value = null
}

const paneDropLabel = computed(() => {
  const pos = paneDropTarget.value?.position
  if (!pos) return ''
  if (pos === 'swap') return t('交换位置')
  if (pos === 'left') return t('移到左侧')
  if (pos === 'right') return t('移到右侧')
  if (pos === 'top') return t('移到上方')
  return t('移到下方')
})

watch(
  [() => props.active, hasSplits],
  ([active, splits]) => {
    if (!active || !splits) onPaneDragCancel()
  },
)

watch(
  () => props.layout.geometry.panes.map((p) => p.key),
  (keys) => {
    const alive = new Set(keys)
    for (const key of Object.keys(paneStates)) {
      if (!alive.has(Number(key))) delete paneStates[Number(key)]
    }
  },
)
const contextLabel = computed(() =>
  props.host ? formatTarget(props.host, false) : localShellName(props.shell),
)
const broadcasting = computed(() => broadcast.isTabBroadcasting(props.tabKey))
const broadcastLabel = computed(() =>
  broadcast.mode.value === 'tab'
    ? t('广播中 · 当前页签 {0} 屏', broadcast.activeCount.value)
    : t('广播中 · {0} 个会话', broadcast.activeCount.value),
)

const minDrawerWidth = 240
const maxDrawerWidth = computed(() => Math.max(minDrawerWidth, Math.floor(bodyWidth.value - 260)))
const drawerWidth = computed(() =>
  Math.min(maxDrawerWidth.value, Math.max(minDrawerWidth, drawerPreview.value ?? drawerWidthPref.value)),
)

const minDrawerHeight = 160
const maxDrawerHeight = computed(() => Math.max(minDrawerHeight, Math.floor(bodyHeight.value - 180)))
const drawerHeight = computed(() =>
  Math.min(maxDrawerHeight.value, Math.max(minDrawerHeight, drawerPreview.value ?? drawerHeightPref.value)),
)

const drawerStyle = computed(() =>
  sftpDock.value === 'bottom'
    ? { width: '100%', height: `${drawerHeight.value}px` }
    : { width: `${drawerWidth.value}px`, height: '100%' },
)

const drawerResizeStyle = computed(() => {
  if (sftpDock.value === 'bottom') {
    return { bottom: drawerHeight.value - 4 + 'px', left: '0', width: '100%', height: '8px' }
  }
  if (sftpDock.value === 'left') {
    return { left: drawerWidth.value - 4 + 'px', top: '0', width: '8px', height: '100%' }
  }
  return { right: drawerWidth.value - 4 + 'px', top: '0', width: '8px', height: '100%' }
})

const dockDragging = shallowRef(false)
const dockDropTarget = shallowRef<SftpDock | null>(null)
const dockGhostPoint = shallowRef<{ x: number; y: number } | null>(null)

function resolveDragTarget(point: { x: number; y: number }): SftpDock | null {
  const rect = bodyEl.value?.getBoundingClientRect()
  if (!rect) return null
  return resolveDockDropZone(point, rect)
}

function setSftpDock(next: SftpDock) {
  sftpDock.value = next
  drawerPreview.value = undefined
  try {
    localStorage.setItem(sftpDockStorageKey, sftpDock.value)
  } catch {
    // Ignore storage write errors.
  }
}

function onDockDragStart(point: { x: number; y: number }) {
  dockDragging.value = true
  dockGhostPoint.value = point
  dockDropTarget.value = resolveDragTarget(point)
}

function onDockDragMove(point: { x: number; y: number }) {
  if (!dockDragging.value) return
  dockGhostPoint.value = point
  dockDropTarget.value = resolveDragTarget(point)
}

function onDockDragEnd(point: { x: number; y: number }) {
  const target = resolveDragTarget(point) ?? dockDropTarget.value
  dockDragging.value = false
  dockDropTarget.value = null
  dockGhostPoint.value = null
  if (target && target !== sftpDock.value) setSftpDock(target)
}

function onDockDragCancel() {
  dockDragging.value = false
  dockDropTarget.value = null
  dockGhostPoint.value = null
}

watch([() => props.active, sftpOpen], ([active, open]) => {
  if (!active || !open) onDockDragCancel()
})

const dockPreviewStyle = computed(() => {
  const target = dockDropTarget.value
  if (!target) return {}
  if (target === 'bottom') {
    return {
      left: '6px',
      right: '6px',
      bottom: '6px',
      height: `${Math.max(140, drawerHeight.value - 12)}px`,
    }
  }
  const sideWidth = `${Math.max(200, drawerWidth.value - 12)}px`
  if (target === 'left') {
    return { top: '6px', bottom: '6px', left: '6px', width: sideWidth }
  }
  return { top: '6px', bottom: '6px', right: '6px', width: sideWidth }
})

const dockPreviewLabel = computed(() => {
  const target = dockDropTarget.value
  if (!target) return ''
  if (target === sftpDock.value) return t('当前位置')
  if (target === 'left') return t('停靠到左侧')
  if (target === 'bottom') return t('停靠到底部')
  return t('停靠到右侧')
})

const canSplitX = computed(() => props.layout.canSplit('x', props.layout.current))
const canSplitY = computed(() => props.layout.canSplit('y', props.layout.current))

function focusedPaneRef() {
  return panes.value?.find((pane) => pane?.$props.paneKey === props.layout.current)
}

function updatePaneState(paneKey: number, state: PaneState) {
  paneStates[paneKey] = state
}

function toggleSftpDrawer() {
  if (!sftpMounted.value) {
    sftpMounted.value = true
    sftpOpen.value = true
  } else {
    sftpOpen.value = !sftpOpen.value
  }
}

function openSftpAtCwd() {
  sftpMounted.value = true
  sftpOpen.value = true
}

function toggleSftpDock() {
  setSftpDock(nextSftpDock(sftpDock.value))
}

function toggleSftpFollow() {
  sftpFollow.value = !sftpFollow.value
  try {
    localStorage.setItem(followStorageKey, String(sftpFollow.value))
  } catch {
    // Ignore storage write errors.
  }
}

function changeDrawerSize(size?: number) {
  drawerPreview.value = undefined
  if (sftpDock.value === 'bottom') {
    drawerHeightPref.value = size ?? 260
  } else {
    drawerWidthPref.value = size ?? 360
  }
}

function syncTerminalToPath(path: string) {
  const pane = focusedPaneRef()
  if (pane?.changeDirectory(path)) return
  if (props.host) emit('openSftp', props.host, path)
}

function measureArea() {
  const el = area.value
  if (!el?.clientWidth || !el.clientHeight) return
  const { width, height } = props.layout.bounds
  if (el.clientWidth !== width || el.clientHeight !== height)
    props.layout.bounds = { x: 0, y: 0, width: el.clientWidth, height: el.clientHeight }
}

function measureBody() {
  const el = bodyEl.value
  if (!el) return
  bodyWidth.value = el.clientWidth
  bodyHeight.value = el.clientHeight
}

const areaObserver = new ResizeObserver(measureArea)
const bodyObserver = new ResizeObserver(measureBody)
onMounted(() => {
  measureBody()
  measureArea()
  if (bodyEl.value) bodyObserver.observe(bodyEl.value)
  if (area.value) areaObserver.observe(area.value)
})
onBeforeUnmount(() => {
  bodyObserver.disconnect()
  areaObserver.disconnect()
})

function position(box: { x: number; y: number; width: number; height: number }) {
  return { left: box.x + 'px', top: box.y + 'px', width: box.width + 'px', height: box.height + 'px' }
}

const pendingClosePane = shallowRef<number | null>(null)

function close(key: number, force = false) {
  if (!force && confirmCloseTab.value && props.layout.geometry.panes.length > 1 && paneStates[key]?.connected) {
    pendingClosePane.value = key
    return
  }
  pendingClosePane.value = null
  delete paneStates[key]
  if (props.layout.geometry.panes.length === 1) emit('close')
  else props.layout.close(key)
}

function confirmClosePane() {
  if (pendingClosePane.value === null) return
  close(pendingClosePane.value, true)
}

defineExpose({ focus: () => panes.value?.find((pane) => pane?.$props.focused)?.focus() })
</script>

<template>
  <div class="terminal-workspace" :inert="!active">
    <div class="workspace-bar" role="toolbar" :aria-label="t('终端快捷操作')">
      <div class="bar-context">
        <span
          class="bar-dot"
          :data-connected="focusedState.connected ? '' : undefined"
          aria-hidden="true"
        />
        <span class="bar-target truncate">{{ contextLabel }}</span>
        <AppTooltip v-if="focusedState.cwd" :text="t('点击在文件栏打开 {0}', focusedState.cwd)" side="bottom">
          <button type="button" class="cwd-pill" @click="openSftpAtCwd">
            <Folder :size="12" aria-hidden="true" />
            <span class="truncate">{{ focusedState.cwd }}</span>
          </button>
        </AppTooltip>
      </div>
      <div class="bar-actions">
        <button
          type="button"
          class="bar-btn"
          :class="{ active: sftpOpen }"
          :aria-pressed="sftpOpen"
          :aria-label="host ? t('切换内嵌 SFTP 文件栏') : t('切换本地文件栏')"
          @click="toggleSftpDrawer"
        >
          <FolderOpen :size="14" aria-hidden="true" />
          <span class="bar-label">{{ t('文件') }}</span>
        </button>
        <button
          v-if="host"
          type="button"
          class="bar-btn"
          :aria-label="t('打开远程项目')"
          @click="emit('openProject', host)"
        >
          <FolderCode :size="14" aria-hidden="true" />
          <span class="bar-label">{{ t('项目') }}</span>
        </button>
        <button
          type="button"
          class="bar-btn"
          :disabled="!focusedState.connected"
          :aria-label="t('命令片段')"
          @click="focusedPaneRef()?.openSnippets()"
        >
          <FileText :size="14" aria-hidden="true" />
          <span class="bar-label">{{ t('片段') }}</span>
        </button>
        <button
          v-if="monitorSessionId"
          type="button"
          class="bar-btn"
          :class="{ active: serverMonitorEnabled }"
          :aria-pressed="serverMonitorEnabled"
          :aria-label="t('资源监控栏')"
          @click="toggleServerMonitor()"
        >
          <Activity :size="14" aria-hidden="true" />
          <span class="bar-label">{{ t('监控') }}</span>
        </button>
        <span class="bar-sep" aria-hidden="true" />
        <AppTooltip :text="t('向右分屏')" side="bottom">
          <button
            type="button"
            class="bar-icon"
            :disabled="!canSplitX"
            :aria-label="t('向右分屏')"
            @click="layout.split('x', layout.current)"
          >
            <Columns2 :size="14" aria-hidden="true" />
          </button>
        </AppTooltip>
        <AppTooltip :text="t('向下分屏')" side="bottom">
          <button
            type="button"
            class="bar-icon"
            :disabled="!canSplitY"
            :aria-label="t('向下分屏')"
            @click="layout.split('y', layout.current)"
          >
            <Rows2 :size="14" aria-hidden="true" />
          </button>
        </AppTooltip>
        <AppTooltip v-if="hasSplits" :text="t('关闭当前分屏')" side="bottom">
          <button
            type="button"
            class="bar-icon"
            :aria-label="t('关闭当前分屏')"
            @click="close(layout.current)"
          >
            <SquareX :size="14" aria-hidden="true" />
          </button>
        </AppTooltip>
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

    <div ref="bodyEl" class="workspace-body" :data-dock="sftpDock">
      <div class="terminal-column">
        <div ref="area" class="terminals">
          <TerminalPane
            v-for="pane in renderedPanes"
            :key="pane.key"
            ref="panes"
            :style="position(pane)"
            :tab-key="tabKey"
            :pane-key="pane.key"
            :pane-index="paneDisplayIndex.get(pane.key)"
            :pane-count="layout.geometry.panes.length"
            :title="title"
            :host="host"
            :shell="shell"
            :initial-path="pane.key === 0 ? initialPath : undefined"
            :active="active"
            :focused="layout.current === pane.key"
            :dragging="draggingPaneKey === pane.key"
            :skip-forwards="skipForwards || pane.key !== 0"
            :pane-actions="() => splitActions(layout, pane.key)"
            :auto-reconnect="autoReconnect"
            :class="{ selected: layout.current === pane.key && layout.geometry.panes.length > 1 }"
            @pointerdown.capture="layout.current = pane.key"
            @focusin="layout.current = pane.key"
            @connected="emit('connected', $event)"
            @open-sftp="(h, p) => emit('openSftp', h, p)"
            @hosts-updated="emit('hostsUpdated', $event)"
            @pane-drag-start="onPaneDragStart(pane.key, $event)"
            @pane-drag-move="onPaneDragMove(pane.key, $event)"
            @pane-drag-end="onPaneDragEnd(pane.key, $event)"
            @pane-drag-cancel="onPaneDragCancel"
            @state="updatePaneState(pane.key, $event)"
            @close="close(pane.key)"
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
            v-if="draggingPaneKey !== null && paneDropTarget"
            class="dock-preview"
            :style="position(paneDropTarget.preview)"
            aria-hidden="true"
          >
            <span class="dock-preview-badge">
              <ArrowLeftRight v-if="paneDropTarget.position === 'swap'" :size="14" aria-hidden="true" />
              <PanelLeft v-else-if="paneDropTarget.position === 'left'" :size="14" aria-hidden="true" />
              <PanelRight v-else-if="paneDropTarget.position === 'right'" :size="14" aria-hidden="true" />
              <PanelTop v-else-if="paneDropTarget.position === 'top'" :size="14" aria-hidden="true" />
              <PanelBottom v-else :size="14" aria-hidden="true" />
              {{ paneDropLabel }}
            </span>
          </div>
          <Teleport to="body">
            <div
              v-if="draggingPaneKey !== null && paneGhostPoint"
              class="dock-ghost popup-surface"
              :style="{ left: paneGhostPoint.x + 14 + 'px', top: paneGhostPoint.y + 14 + 'px' }"
              aria-hidden="true"
            >
              <SquareTerminal :size="13" aria-hidden="true" />
              <span>{{ t('分屏 {0}', paneDisplayIndex.get(draggingPaneKey) ?? draggingPaneKey + 1) }}</span>
            </div>
          </Teleport>
        </div>
        <ServerMonitorBar
          v-if="serverMonitorEnabled && monitorSessionId"
          class="shared-monitor"
          :session-id="monitorSessionId"
          :active="active"
          :local="!host"
          :wsl="!!drawerWslDistro"
          @close="setServerMonitor(false)"
        />
      </div>

      <ResizeHandle
        v-if="sftpOpen"
        class="drawer-resize"
        :split="sftpDock === 'bottom' ? 'y' : 'x'"
        :reverse="sftpDock !== 'left'"
        :size="sftpDock === 'bottom' ? drawerHeight : drawerWidth"
        :min="sftpDock === 'bottom' ? minDrawerHeight : minDrawerWidth"
        :max="sftpDock === 'bottom' ? maxDrawerHeight : maxDrawerWidth"
        :style="drawerResizeStyle"
        :aria-label="t('调整文件栏大小')"
        @preview="drawerPreview = $event"
        @change="changeDrawerSize"
      />

      <TerminalSftpDrawer
        v-if="sftpMounted"
        v-show="sftpOpen"
        class="drawer-slot"
        :style="drawerStyle"
        :host="host"
        :wsl-distro="drawerWslDistro || undefined"
        :active="active && sftpOpen"
        :dock="sftpDock"
        :dragging="dockDragging"
        :follow-cwd="sftpFollow"
        :cwd="focusedState.cwd"
        @toggle-dock="toggleSftpDock"
        @toggle-follow="toggleSftpFollow"
        @popout="(path) => host && emit('openSftp', host, path)"
        @open-project="(project) => host && emit('openProjectDirect', host, project)"
        @open-editor="(file, conn) => emit('openEditor', host, file, conn)"
        @sync-to-terminal="syncTerminalToPath"
        @dock-drag-start="onDockDragStart"
        @dock-drag-move="onDockDragMove"
        @dock-drag-end="onDockDragEnd"
        @dock-drag-cancel="onDockDragCancel"
        @edits="emit('edits', $event)"
        @transfers="emit('transfers', $event)"
        @close="sftpOpen = false"
      />

      <div
        v-if="dockDragging && dockDropTarget"
        class="dock-preview"
        :class="{ same: dockDropTarget === sftpDock }"
        :style="dockPreviewStyle"
        aria-hidden="true"
      >
        <span class="dock-preview-badge">
          <PanelLeft v-if="dockDropTarget === 'left'" :size="14" aria-hidden="true" />
          <PanelBottom v-else-if="dockDropTarget === 'bottom'" :size="14" aria-hidden="true" />
          <PanelRight v-else :size="14" aria-hidden="true" />
          {{ dockPreviewLabel }}
        </span>
      </div>

      <Teleport to="body">
        <div
          v-if="dockDragging && dockGhostPoint"
          class="dock-ghost popup-surface"
          :style="{ left: dockGhostPoint.x + 14 + 'px', top: dockGhostPoint.y + 14 + 'px' }"
          aria-hidden="true"
        >
          <FolderOpen :size="13" aria-hidden="true" />
          <span>{{ drawerTitleLabel }}</span>
        </div>
      </Teleport>
    </div>
    <ConfirmDialog
      :open="pendingClosePane !== null"
      :title="t('关闭当前分屏')"
      :description="t('关闭该分屏？将断开当前终端会话。')"
      :confirm-label="t('关闭当前分屏')"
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
  font: 12px/1.2 var(--mono);
  min-width: 0;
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
.bar-btn,
.bar-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  height: 26px;
  border-radius: 6px;
  color: var(--label);
  font-size: 12px;
  white-space: nowrap;
}
.bar-btn {
  gap: 5px;
  padding: 0 8px;
}
.bar-icon {
  width: 26px;
  color: var(--muted);
}
.bar-btn:enabled:hover,
.bar-icon:enabled:hover {
  background: var(--hover);
  color: var(--ink);
}
.bar-btn.active,
.bar-icon.active {
  background: var(--accent-soft);
  color: var(--accent);
}
.bar-btn.active:enabled:hover,
.bar-icon.active:enabled:hover {
  background: color-mix(in srgb, var(--accent) 18%, transparent);
}
.bar-icon.warn {
  background: var(--broadcast-soft);
  color: var(--broadcast);
}
.bar-sep {
  width: 0;
  height: 14px;
  margin-inline: 4px;
  border-left: 1px solid var(--group-divider);
}
@container (width < 660px) {
  .bar-label {
    display: none;
  }
  .bar-btn {
    width: 26px;
    padding: 0;
  }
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
  flex-direction: row;
  overflow: hidden;
}
.workspace-body[data-dock='left'] {
  flex-direction: row-reverse;
}
.workspace-body[data-dock='bottom'] {
  flex-direction: column;
}
.drawer-resize {
  z-index: 4;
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
.dock-preview.same {
  border-style: dashed;
  border-color: color-mix(in srgb, var(--muted) 70%, transparent);
  background: color-mix(in srgb, var(--ink) 6%, transparent);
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
.dock-preview:not(.same) .dock-preview-badge svg {
  color: var(--accent);
}
.dock-preview.same .dock-preview-badge {
  color: var(--muted);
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
  pointer-events: none;
  opacity: 0.94;
}
:global(.dock-ghost svg) {
  color: var(--accent);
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
.shared-monitor {
  margin-top: 0;
}
.drawer-slot {
  flex: none;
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
