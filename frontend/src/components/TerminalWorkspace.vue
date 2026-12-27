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
import { confirmCloseTab, setConfirmCloseTab, splitActions } from '../composables/useTabActions'
import { useBroadcastContext } from '../composables/useBroadcast'
import { nextSftpDock, parseSftpDock, sftpDockStorageKey, type SftpDock } from '../terminal/dock'
import {
  FILES_PANE_KEY,
  type PaneDropTarget,
  type PaneLayout,
} from '../terminal/layout'
import { serverMonitorEnabled, setServerMonitor, toggleServerMonitor } from '../terminal/monitor'
import { localShellName } from '../terminal/shells'
import { toast } from '../toast'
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
const area = useTemplateRef('area')
const panes = useTemplateRef('panes')
const paneStates = reactive<Record<number, PaneState>>({})

const sftpMounted = shallowRef(false)
const sftpDock = shallowRef<SftpDock>(readDock())
const sftpFollow = shallowRef(readFollow())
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

const focusedState = computed<PaneState>(
  () => paneStates[props.layout.current] ?? { sessionId: '', connected: false, canMonitor: false, cwd: '', wslDistro: '' },
)
const monitorSession = computed(() => {
  // Prefer a stable connected pane so switching focus between split panes of the
  // same host never resets or re-polls the shared monitor bar.
  for (const pane of props.layout.geometry.panes) {
    if (pane.key < 0) continue
    const state = paneStates[pane.key]
    if (state?.canMonitor && state.sessionId) return state
  }
  return undefined
})
const monitorSessionId = computed(() => monitorSession.value?.sessionId ?? '')
const canShowMonitor = computed(() => !props.host || !!monitorSessionId.value)
const showMonitorBar = computed(() => serverMonitorEnabled.value && canShowMonitor.value)
const drawerWslDistro = computed(() => focusedState.value.wslDistro || monitorSession.value?.wslDistro || '')
const drawerTitleLabel = computed(() =>
  props.host ? t('远程文件') : drawerWslDistro.value ? t('WSL 文件') : t('本地文件'),
)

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
  return terminalCount.value > 1 ? t('分屏 {0}', paneDisplayIndex.value.get(key) ?? key + 1) : t('终端')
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

const contextLabel = computed(() =>
  props.host ? formatTarget(props.host, false) : localShellName(props.shell),
)
const broadcasting = computed(() => broadcast.isTabBroadcasting(props.tabKey))
const broadcastLabel = computed(() =>
  broadcast.mode.value === 'tab'
    ? t('广播中 · 当前页签 {0} 屏', broadcast.activeCount.value)
    : t('广播中 · {0} 个会话', broadcast.activeCount.value),
)

const canSplitX = computed(() => props.layout.canSplit('x', props.layout.current))
const canSplitY = computed(() => props.layout.canSplit('y', props.layout.current))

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
  sftpMounted.value = true
  props.layout.attachPane(FILES_PANE_KEY, sftpDock.value)
}

function openSftpAtCwd() {
  sftpMounted.value = true
  if (!sftpOpen.value) props.layout.attachPane(FILES_PANE_KEY, sftpDock.value)
  if (focusedState.value.cwd) {
    drawerForceSync.value = { path: focusedState.value.cwd, seq: ++drawerForceSeq }
  }
}

function toggleSftpDock() {
  const next = nextSftpDock(sftpDock.value)
  saveDockPref(next)
  if (sftpOpen.value) props.layout.attachPane(FILES_PANE_KEY, next)
}

function toggleSftpFollow() {
  sftpFollow.value = !sftpFollow.value
  try {
    localStorage.setItem(followStorageKey, String(sftpFollow.value))
  } catch {
    // Ignore storage write errors.
  }
}

function syncTerminalToPath(path: string) {
  const result = focusedPaneRef()?.changeDirectory(path) ?? 'disconnected'
  if (result === 'ok') return
  toast.warning(
    result === 'unsupported'
      ? t('当前终端不支持切换到该目录')
      : t('当前终端未连接，无法切换目录'),
  )
}

function measureArea() {
  const el = area.value
  if (!el?.clientWidth || !el.clientHeight) return
  const { width, height } = props.layout.bounds
  if (el.clientWidth !== width || el.clientHeight !== height)
    props.layout.bounds = { x: 0, y: 0, width: el.clientWidth, height: el.clientHeight }
}

const areaObserver = new ResizeObserver(measureArea)
onMounted(() => {
  measureArea()
  if (area.value) areaObserver.observe(area.value)
})
onBeforeUnmount(() => {
  areaObserver.disconnect()
})

function position(box: { x: number; y: number; width: number; height: number }) {
  return { left: box.x + 'px', top: box.y + 'px', width: box.width + 'px', height: box.height + 'px' }
}

const pendingClosePane = shallowRef<number | null>(null)

function close(key: number, force = false) {
  if (key === FILES_PANE_KEY) {
    props.layout.detachPane(FILES_PANE_KEY)
    return
  }
  if (!force && confirmCloseTab.value && terminalCount.value > 1 && paneStates[key]?.connected) {
    pendingClosePane.value = key
    return
  }
  pendingClosePane.value = null
  delete paneStates[key]
  if (terminalCount.value === 1) emit('close')
  else props.layout.close(key)
}

function confirmClosePane(dontAsk = false) {
  if (pendingClosePane.value === null) return
  if (dontAsk) {
    setConfirmCloseTab(false)
    toast.info(t('已关闭确认提示，可在「设置 → 通用」中重新开启'))
  }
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
          v-if="canShowMonitor"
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

    <div class="workspace-body">
      <div class="terminal-column">
        <div ref="area" class="terminals">
          <TerminalPane
            v-for="pane in renderedTerminalPanes"
            :key="pane.key"
            ref="panes"
            :style="position(pane)"
            :tab-key="tabKey"
            :pane-key="pane.key"
            :pane-index="paneDisplayIndex.get(pane.key)"
            :pane-count="terminalCount"
            :show-header="totalPaneCount > 1"
            :title="title"
            :host="host"
            :shell="shell"
            :initial-path="pane.key === 0 ? initialPath : undefined"
            :active="active"
            :focused="layout.current === pane.key"
            :dragging="draggingPaneKey === pane.key"
            :skip-forwards="skipForwards || pane.key !== 0"
            :pane-actions="() => splitActions(layout, pane.key, undefined, close)"
            :auto-reconnect="autoReconnect"
            :class="{ selected: layout.current === pane.key && hasSplits }"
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

          <TerminalSftpDrawer
            v-if="sftpMounted"
            v-show="!!filesPane"
            :style="filesPane ? position(filesPane) : undefined"
            :host="host"
            :wsl-distro="drawerWslDistro || undefined"
            :active="active && !!filesPane"
            :dock="sftpDock"
            :dragging="draggingPaneKey === FILES_PANE_KEY"
            :follow-cwd="sftpFollow"
            :cwd="focusedState.cwd"
            :force-sync="drawerForceSync"
            @toggle-dock="toggleSftpDock"
            @toggle-follow="toggleSftpFollow"
            @popout="(path) => host && emit('openSftp', host, path)"
            @open-project="(project) => host && emit('openProjectDirect', host, project)"
            @open-editor="(file, conn) => emit('openEditor', host, file, conn)"
            @sync-to-terminal="syncTerminalToPath"
            @dock-drag-start="onPaneDragStart(FILES_PANE_KEY, $event)"
            @dock-drag-move="onPaneDragMove(FILES_PANE_KEY, $event)"
            @dock-drag-end="onPaneDragEnd(FILES_PANE_KEY, $event)"
            @dock-drag-cancel="onPaneDragCancel"
            @edits="emit('edits', $event)"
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
          v-if="showMonitorBar"
          class="shared-monitor"
          :session-id="monitorSessionId"
          :active="active"
          :local="!host"
          :wsl="!!drawerWslDistro"
          @close="setServerMonitor(false)"
        />
      </div>
    </div>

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
