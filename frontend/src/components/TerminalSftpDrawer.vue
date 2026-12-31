<script setup lang="ts">
import { t } from '../i18n.ts'
import { computed, onBeforeUnmount, provide, shallowRef, useTemplateRef, watch } from 'vue'
import {
  ArrowLeftRight,
  CornerDownRight,
  ExternalLink,
  Files,
  FolderOpen,
  GripVertical,
  Link2,
  PanelBottom,
  PanelLeft,
  PanelRight,
  PanelTop,
  Upload,
  X,
} from 'lucide-vue-next'
import type { SftpConnection } from '../composables/sftpConnection'
import type { FileOpenMode } from '../editor/preferences'
import { transferKey, useTransfers } from '../composables/useTransfers'
import { Sessions, type Host, type TerminalDrawerTransfer } from '../desktop'
import { type SftpDock } from '../terminal/dock'
import { resolveHomeTildePath, wslUncPath } from '../terminal/cwd'
import ActionMenu, { type Action } from './ui/ActionMenu.vue'
import AppDialog from './ui/AppDialog.vue'
import AppTooltip from './ui/AppTooltip.vue'
import DirectoryPane from './DirectoryPane.vue'
import SftpRemote from './SftpRemote.vue'
import TransferQueue from './TransferQueue.vue'

const props = defineProps<{
  host: Host | null
  hostLabel?: string
  canSwitchToFocused?: boolean
  focusedHostLabel?: string
  wslDistro?: string
  active: boolean
  dock: SftpDock
  dragging?: boolean
  followCwd: boolean
  canFollow?: boolean
  cwd: string
  forceSync?: { path: string; seq: number }
  initialDrawer?: TerminalDrawerTransfer
}>()
const emit = defineEmits<{
  setDock: [dock: SftpDock]
  toggleFollow: []
  switchToFocused: []
  popout: [path: string]
  openEditor: [file: { path: string; name: string }, connection?: SftpConnection, mode?: FileOpenMode]
  syncToTerminal: [path: string]
  dockDragStart: [point: { x: number; y: number }]
  dockDragMove: [point: { x: number; y: number }]
  dockDragEnd: [point: { x: number; y: number }]
  dockDragCancel: []
  transfers: [count: number]
  close: []
}>()

const transfers = useTransfers(Sessions, () => props.active)
provide(transferKey, transfers)
watch(transfers.pending, (count) => emit('transfers', count), { flush: 'sync' })
const { prompt, answer } = transfers
const promptView = computed<typeof prompt.value>((prev) => prompt.value ?? prev)

const homePath = shallowRef('')
let localHomeRequested = false
let remoteHomeRequested = false

function isSamePath(a: string, b: string): boolean {
  if (!a || !b) return a === b
  return !props.host && !props.wslDistro ? a.toLowerCase() === b.toLowerCase() : a === b
}

function ensureLocalHome() {
  if (props.host || props.wslDistro || homePath.value || localHomeRequested) return
  localHomeRequested = true
  void Sessions.LocalDirectory('')
    .then((dir) => {
      if (dir.path && dir.path !== '此电脑') homePath.value = dir.path
    })
    .catch(() => {
      localHomeRequested = false
    })
}

function ensureRemoteHome() {
  if (!props.host || homePath.value || remoteHomeRequested) return
  const sid = remoteRef.value?.getTransferPayload().sessionId
  if (!sid) return
  remoteHomeRequested = true
  void Sessions.RemoteDirectory(sid, '')
    .then((dir) => {
      if (dir.path) homePath.value = dir.path
    })
    .catch(() => {
      remoteHomeRequested = false
    })
}

function resolveDrawerPath(cwd: string): string {
  if (!cwd) return ''
  if (props.host) {
    if ((cwd === '~' || cwd.startsWith('~/')) && !homePath.value) {
      ensureRemoteHome()
      return ''
    }
    return resolveHomeTildePath(cwd, homePath.value, false)
  }
  if (props.wslDistro) {
    if (cwd.startsWith('/')) return wslUncPath(props.wslDistro, cwd)
    if (cwd === '~' || cwd.startsWith('~/')) return ''
    return cwd || wslUncPath(props.wslDistro)
  }
  if (cwd === '~' || cwd.startsWith('~/')) {
    if (!homePath.value) {
      ensureLocalHome()
      return ''
    }
    return resolveHomeTildePath(cwd, homePath.value, true)
  }
  return cwd
}

const remoteRef = useTemplateRef('remoteRef')
const initialPath = props.initialDrawer?.path || resolveDrawerPath(props.cwd || '')
const currentRemotePath = shallowRef(initialPath)
const syncPath = shallowRef<{ path: string; seq: number }>()
let syncSeq = 0
let lastSyncedCwd = initialPath
const canSyncToTerminal = computed(() => !!currentRemotePath.value && currentRemotePath.value !== '此电脑')

function getTransferPayload(): TerminalDrawerTransfer {
  const remotePayload = remoteRef.value?.getTransferPayload()
  return {
    open: true,
    dock: props.dock,
    follow: props.followCwd,
    host: props.host ?? undefined,
    path: remotePayload?.path || currentRemotePath.value || '',
    sessionId: props.host ? (remotePayload?.sessionId || '') : '',
  }
}
defineExpose({ getTransferPayload })

watch(
  [() => props.cwd, () => props.wslDistro, () => props.followCwd, () => props.active, homePath],
  ([cwd, , follow, active], [, , prevFollow]) => {
    const resolved = resolveDrawerPath(cwd)
    if (!follow || !active || !resolved) return
    const toggledOn = follow && prevFollow === false
    if (!toggledOn && isSamePath(resolved, lastSyncedCwd)) return
    lastSyncedCwd = resolved
    if (!isSamePath(resolved, currentRemotePath.value)) {
      syncPath.value = { path: resolved, seq: ++syncSeq }
    }
  },
  { immediate: true },
)

watch(
  () => props.forceSync?.seq,
  () => {
    const resolved = resolveDrawerPath(props.forceSync?.path ?? '')
    if (!resolved) return
    lastSyncedCwd = resolved
    syncPath.value = { path: resolved, seq: ++syncSeq }
  },
)

function onNavigate(path: string) {
  if (!homePath.value && !initialPath && path && path !== '此电脑') {
    homePath.value = path
  } else if (props.host && !homePath.value && (props.cwd === '~' || props.cwd.startsWith('~/'))) {
    ensureRemoteHome()
  }
  currentRemotePath.value = path
  const resolved = resolveDrawerPath(props.cwd)
  if (resolved && isSamePath(path, resolved)) lastSyncedCwd = resolved
}

const drawerLabel = computed(() =>
  props.hostLabel || (props.host ? t('远程文件') : props.wslDistro ? t('WSL 文件') : t('本地文件')),
)

const dockItems = computed<Action[]>(() => [
  {
    label: t('停靠到左侧'),
    icon: PanelLeft,
    checked: props.dock === 'left',
    run: () => emit('setDock', 'left'),
  },
  {
    label: t('停靠到右侧'),
    icon: PanelRight,
    checked: props.dock === 'right',
    run: () => emit('setDock', 'right'),
  },
  {
    label: t('停靠到顶部'),
    icon: PanelTop,
    checked: props.dock === 'top',
    run: () => emit('setDock', 'top'),
  },
  {
    label: t('停靠到底部'),
    icon: PanelBottom,
    checked: props.dock === 'bottom',
    run: () => emit('setDock', 'bottom'),
  },
])
const followTitle = computed(() =>
  props.followCwd ? t('跟随终端目录 (已开启)') : t('跟随终端目录 (已关闭)'),
)

let dragSession:
  | { id: number; handle: HTMLElement; startX: number; startY: number; moved: boolean }
  | undefined

function onDragEscape(event: KeyboardEvent) {
  if (event.key !== 'Escape') return
  event.stopPropagation()
  cancelDrag()
}

function cancelDrag() {
  const current = dragSession
  if (!current) return
  dragSession = undefined
  window.removeEventListener('blur', cancelDrag)
  window.removeEventListener('keydown', onDragEscape, true)
  if (current.handle.hasPointerCapture(current.id)) current.handle.releasePointerCapture(current.id)
  if (current.moved) emit('dockDragCancel')
}

function startHeaderDrag(event: PointerEvent) {
  if (!event.isPrimary || event.button !== 0 || dragSession) return
  if ((event.target as Element | null)?.closest('.drawer-actions')) return
  event.preventDefault()
  const handle = event.currentTarget as HTMLElement
  handle.setPointerCapture(event.pointerId)
  dragSession = {
    id: event.pointerId,
    handle,
    startX: event.clientX,
    startY: event.clientY,
    moved: false,
  }
  window.addEventListener('blur', cancelDrag)
  window.addEventListener('keydown', onDragEscape, true)
}

function moveHeaderDrag(event: PointerEvent) {
  const current = dragSession
  if (!current || event.pointerId !== current.id) return
  if (!current.moved) {
    if (Math.hypot(event.clientX - current.startX, event.clientY - current.startY) < 6) return
    current.moved = true
    emit('dockDragStart', { x: event.clientX, y: event.clientY })
    return
  }
  emit('dockDragMove', { x: event.clientX, y: event.clientY })
}

function endHeaderDrag(event: PointerEvent) {
  const current = dragSession
  if (!current || event.pointerId !== current.id) return
  dragSession = undefined
  window.removeEventListener('blur', cancelDrag)
  window.removeEventListener('keydown', onDragEscape, true)
  if (current.handle.hasPointerCapture(current.id)) current.handle.releasePointerCapture(current.id)
  if (current.moved) emit('dockDragEnd', { x: event.clientX, y: event.clientY })
}

onBeforeUnmount(cancelDrag)
</script>

<template>
  <aside class="sftp-drawer" :class="{ dragging }" :data-dock="dock" :aria-label="drawerLabel">
    <div
      class="drawer-head"
      :class="{ dragging }"
      @pointerdown="startHeaderDrag"
      @pointermove="moveHeaderDrag"
      @pointerup="endHeaderDrag"
      @pointercancel="cancelDrag"
      @lostpointercapture="cancelDrag"
    >
      <div class="drawer-title">
        <GripVertical :size="12" class="drawer-grip" aria-hidden="true" />
        <FolderOpen :size="14" class="drawer-icon" aria-hidden="true" />
        <span class="truncate">{{ drawerLabel }}</span>
      </div>
      <div class="drawer-actions">
        <AppTooltip
          v-if="canSwitchToFocused"
          :text="focusedHostLabel ? t('切换到 {0}', focusedHostLabel) : t('切换到当前分屏主机')"
          side="bottom"
        >
          <button
            type="button"
            class="drawer-btn"
            :aria-label="focusedHostLabel ? t('切换到 {0}', focusedHostLabel) : t('切换到当前分屏主机')"
            @click="emit('switchToFocused')"
          >
            <ArrowLeftRight :size="13" aria-hidden="true" />
          </button>
        </AppTooltip>
        <AppTooltip :text="followTitle" side="bottom">
          <button
            type="button"
            class="drawer-btn"
            :class="{ active: followCwd }"
            :aria-pressed="followCwd"
            :disabled="canFollow === false"
            :aria-label="t('目录跟随')"
            @click="canFollow !== false && emit('toggleFollow')"
          >
            <Link2 :size="13" aria-hidden="true" />
          </button>
        </AppTooltip>
        <AppTooltip :text="t('终端切换到当前目录')" side="bottom">
          <button
            type="button"
            class="drawer-btn"
            :disabled="!canSyncToTerminal"
            :aria-label="t('终端切换到当前目录')"
            @click="canSyncToTerminal && emit('syncToTerminal', currentRemotePath)"
          >
            <CornerDownRight :size="13" aria-hidden="true" />
          </button>
        </AppTooltip>
        <ActionMenu
          :label="t('停靠位置')"
          :tooltip="t('停靠位置')"
          tooltip-side="bottom"
          align="end"
          :items="dockItems"
        >
          <template #trigger>
            <button type="button" class="drawer-btn" :aria-label="t('停靠位置')">
              <PanelBottom v-if="dock === 'bottom'" :size="13" aria-hidden="true" />
              <PanelLeft v-else-if="dock === 'left'" :size="13" aria-hidden="true" />
              <PanelTop v-else-if="dock === 'top'" :size="13" aria-hidden="true" />
              <PanelRight v-else :size="13" aria-hidden="true" />
            </button>
          </template>
        </ActionMenu>
        <AppTooltip v-if="host" :text="t('在独立 SFTP 页签中打开')" side="bottom">
          <button
            type="button"
            class="drawer-btn"
            :aria-label="t('在独立 SFTP 页签中打开')"
            @click="emit('popout', currentRemotePath || cwd)"
          >
            <ExternalLink :size="13" aria-hidden="true" />
          </button>
        </AppTooltip>
        <AppTooltip :text="t('收起文件栏')" side="bottom">
          <button type="button" class="drawer-btn" :aria-label="t('收起文件栏')" @click="emit('close')">
            <X :size="13" aria-hidden="true" />
          </button>
        </AppTooltip>
      </div>
    </div>
    <div class="drawer-body">
      <SftpRemote
        v-if="host"
        ref="remoteRef"
        :host="host"
        :active="active"
        :initial-path="initialPath"
        :leased-session-id="initialDrawer?.sessionId || undefined"
        :sync-path="syncPath"
        embedded
        @open-editor="(file, conn, mode) => emit('openEditor', file, conn, mode)"
        @open-terminal="(_, path) => emit('syncToTerminal', path)"
        @navigate="onNavigate"
      />
      <DirectoryPane
        v-else
        :wsl-distro="wslDistro"
        :initial-path="initialPath"
        :sync-path="syncPath"
        :active="active"
        embedded
        terminal-action="sync"
        @navigate="onNavigate"
        @open-terminal="emit('syncToTerminal', $event)"
        @edit-text="(target, mode) => emit('openEditor', { path: target.path, name: target.name }, undefined, mode)"
      />
    </div>
    <TransferQueue />
    <AppDialog
      :open="active && !!prompt"
      :width="460"
      :title="promptView?.title ?? ''"
      :description="promptView?.description"
      :icon="promptView?.external ? Upload : Files"
      @close="answer('cancel')"
    >
      <div class="actions">
        <template v-if="promptView?.external">
          <button class="button" data-autofocus @click="answer('cancel')">{{ t('取消') }}</button>
          <button class="button primary" @click="answer('upload')">{{ t('上传') }}</button>
        </template>
        <template v-else>
          <button class="button" data-autofocus @click="answer('skip')">{{ t('跳过') }}</button>
          <button v-if="promptView?.canReplace" class="button delete" @click="answer('replace')">{{ t('替换') }}</button>
          <button class="button primary" @click="answer('keep')">{{ t('保留两者') }}</button>
        </template>
      </div>
    </AppDialog>
  </aside>
</template>

<style scoped>
.sftp-drawer {
  position: absolute;
  display: flex;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
  background: var(--canvas);
  overflow: hidden;
  container-type: size;
}
.sftp-drawer.dragging {
  opacity: 0.52;
}
.drawer-head {
  flex: none;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 4px;
  height: 28px;
  padding: 0 4px 0 6px;
  border-bottom: 1px solid var(--group-divider);
  background: color-mix(in srgb, var(--panel) 55%, var(--canvas));
  cursor: grab;
  touch-action: none;
}
.drawer-head.dragging {
  cursor: grabbing;
}
.drawer-title {
  flex: 1 1 auto;
  display: inline-flex;
  align-items: center;
  gap: 4px;
  min-width: 0;
  color: var(--ink);
  font-size: 12px;
  font-weight: 550;
  white-space: nowrap;
}
.drawer-grip {
  flex: none;
  color: var(--placeholder);
}
.drawer-head:hover .drawer-grip,
.drawer-head.dragging .drawer-grip {
  color: var(--muted);
}
.drawer-icon {
  flex: none;
  color: var(--muted);
}
.drawer-actions {
  display: inline-flex;
  align-items: center;
  gap: 1px;
  flex: none;
  cursor: default;
}
.drawer-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 22px;
  height: 22px;
  border-radius: 5px;
  color: var(--muted);
}
@container (width < 200px) {
  .drawer-icon {
    display: none;
  }
}
.drawer-btn:not(.active):enabled:hover,
.drawer-btn:not(.active)[data-state='open'] {
  background: var(--hover);
  color: var(--ink);
}
.drawer-btn.active {
  background: var(--accent-soft);
  color: var(--accent);
}
.drawer-body {
  position: relative;
  flex: 1;
  min-height: 0;
  display: grid;
  grid-template: minmax(0, 1fr) / minmax(0, 1fr);
  overflow: hidden;
}
.drawer-body :deep(section.directory) {
  padding-top: 6px;
}
</style>
