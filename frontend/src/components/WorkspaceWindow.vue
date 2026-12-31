<script setup lang="ts">
import { t } from '../i18n.ts'
import { ariaShortcuts, matchShortcut, shortcutHint } from '../shortcuts'
import {
  computed,
  defineAsyncComponent,
  nextTick,
  onBeforeUnmount,
  onMounted,
  onUpdated,
  shallowRef,
  useTemplateRef,
  watch,
} from 'vue'
import { Events, System, Window } from '@wailsio/runtime'
import {
  ChevronDown,
  Copy,
  FileWarning,
  LoaderCircle,
  Minus,
  PanelTop,
  Plus,
  Radio,
  Square,
  X,
} from 'lucide-vue-next'
import { activeTheme, themeColor } from '../appearance'
import {
  EditorWindows,
  Hosts,
  Sessions,
  message,
  type Host,
  type TabTransfer,
} from '../desktop'
import { fileOpenMode, type FileOpenMode } from '../editor/preferences'
import { loadCredentialEncryption } from '../credentials'
import { loadLocalShells, localShells } from '../terminal/shells'
import { toast } from '../toast'
import type { SftpConnection } from '../composables/sftpConnection'
import { useAppShortcuts } from '../composables/useAppShortcuts'
import { provideBroadcast } from '../composables/useBroadcast'
import { discardOpenDrafts } from '../composables/useDraftRecovery'
import { closeImpact } from '../composables/useExitProtection'
import { provideHostStatus } from '../composables/useHostStatus'
import { confirmCloseTab, setConfirmCloseTab, useTabActions } from '../composables/useTabActions'
import { useTabDrag } from '../composables/useTabDrag'
import { useTabs } from '../composables/useTabs'
import { useTabScroll } from '../composables/useTabScroll'
import { provideWindowSession } from '../composables/windowSession'
import {
  buildTabTransfer,
  collectEditorRefs,
  collectTransferSessionIds,
  tabTransferBlockReason,
  type TransferablePane,
} from '../composables/tabTransfer'
import { buildLocalShellMenuActions } from './shellIcon'
import { buildTabLabels } from './tabLabels'
import BroadcastDialog from './BroadcastDialog.vue'
import ActionMenu from './ui/ActionMenu.vue'
import AppToaster from './ui/AppToaster.vue'
import AppTooltip from './ui/AppTooltip.vue'
import ConfirmDialog from './ui/ConfirmDialog.vue'
import TextContextMenu from './ui/TextContextMenu.vue'
import { useCoveredByDialog } from './ui/dialogLayer'

const TerminalWorkspace = defineAsyncComponent(() => import('./TerminalWorkspace.vue'))
const SftpWorkspace = defineAsyncComponent(() => import('./SftpWorkspace.vue'))
const RemoteFileWorkspace = defineAsyncComponent(() => import('./RemoteFileWorkspace.vue'))

const props = defineProps<{ windowId: string; standbyToken?: string }>()

const activeWindowId = shallowRef(props.windowId)
const windowSession = provideWindowSession(activeWindowId)
const broadcast = provideBroadcast()
provideHostStatus()

const {
  active,
  tabs,
  workspaces,
  open,
  syncHosts,
  files,
  openSftpAt,
  openTerminalAt,
  openRemoteFile,
  focusEditorFile,
  insertTransferredTab,
  setTarget,
  setSftpPath,
  rename,
  close,
  duplicate,
  move,
} = useTabs()

const hosts = shallowRef<Host[]>([])
const autoReconnect = shallowRef(localStorage.getItem('autoReconnect') === 'true')
const initialized = shallowRef(false)
const loadError = shallowRef('')
const windowCloseConfirm = shallowRef(false)
const dockingAll = shallowRef(false)
const maximised = shallowRef(false)
const windowHover = shallowRef(false)
const dialogOpen = useCoveredByDialog()

const paneRefs = new Map<number, TransferablePane>()
function setPaneRef(key: number, el: unknown) {
  if (el) paneRefs.set(key, el as TransferablePane)
  else paneRefs.delete(key)
}

const list = useTemplateRef('list')
const track = useTemplateRef('track')
const renameInput = useTemplateRef<HTMLInputElement[]>('renameInput')
const editingKey = shallowRef<number | null>(null)
const editingName = shallowRef('')
let pendingRename: number | null = null

const maximiseLabel = computed(() => (maximised.value ? t('还原') : t('最大化')))
const shellActions = computed(() => buildLocalShellMenuActions((shellId) => openLocal(shellId)))

const windowImpact = computed(() => closeImpact(tabs.value))
const hasConfirmableSessions = computed(
  () => confirmCloseTab.value && tabs.value.some((tab) => tab.kind !== 'editor'),
)
const windowCloseDescription = computed(() => {
  const base =
    tabs.value.length <= 1
      ? t('关闭当前窗口？')
      : t('关闭当前窗口中的 {0} 个标签页？', tabs.value.length)
  return windowImpact.value.describe(base)
})

const dockAllDisabled = computed(
  () =>
    dockingAll.value ||
    tabs.value.length === 0 ||
    tabs.value.some((tab) => !!tabTransferBlockReason(tab)),
)
const dockButtonTooltip = computed(() =>
  tabs.value.length > 1 ? t('全部移回主窗口') : t('移回主窗口'),
)

const { onWheel, updateEdges, stop, edge } = useTabScroll(list, track, () => active.value)
const { dragging, start, update, release, afterDrag, startDockedDrag, resolveInsertIndex } = useTabDrag(
  list,
  track,
  () => tabs.value,
  (key, index) => move(key, index),
  {
    windowId: activeWindowId,
    allowWindowDrag: true,
    onSelect(key) {
      if (active.value !== key) selectTab(key)
    },
    blockReason(key) {
      const tab = tabs.value.find((item) => item.key === key)
      return tab ? tabTransferBlockReason(tab) : undefined
    },
    onBlocked(reason) {
      toast.warning(reason)
    },
    async onLiveDetach(key, tabGrabX, tabGrabY) {
      if (tabs.value.length <= 1 && activeWindowId.value) {
        const tab = tabs.value.find((item) => item.key === key)
        await EditorWindows.BeginWindowDrag({
          windowId: activeWindowId.value,
          tabGrabX,
          tabGrabY,
          clientWidth: window.innerWidth,
          canMerge: !(tab && tabTransferBlockReason(tab)),
        })
        return
      }
      await detachTab(key, { tabGrabX, tabGrabY })
    },
  },
)

const { actions, confirming, request, impact, description, closeOne, confirmClose } = useTabActions(
  () => tabs.value,
  closeTabs,
  (key) => selectTab(key),
  (key) => duplicate(key),
  (host) => files(host),
  queueRename,
  undefined,
  System.IsDesktop() ? (key) => void detachTab(key) : undefined,
  {
    canPopout: () => tabs.value.length > 1,
    dockToMain: (key) => void transferTabTo(key, 'main', -1, tabs.value.length <= 1),
    dockAllToMain: () => void dockAllToMain(),
    closePane: (tabKey, paneKey) => paneRefs.get(tabKey)?.closePane?.(paneKey),
  },
)

useAppShortcuts(
  () => dialogOpen.value || windowCloseConfirm.value || confirming.value || broadcast.dialogOpen.value,
  {
    local: () => openLocal(),
  },
)

function closeTabs(keys: number | number[]) {
  close(keys)
}

function closeTab(key: number) {
  if (editingKey.value === key) editingKey.value = null
  closeOne(key, closeTabs)
}

function onConfirmTabClose(dontAsk: boolean) {
  const suppress = dontAsk && request.value.canSuppress && !impact.value.needsConfirmation
  confirmClose(dontAsk)
  if (suppress) {
    toast.info(t('已关闭确认提示，可在「设置 → 通用」中重新开启'))
  }
}

function selectTab(key: number) {
  if (key && key === active.value) paneRefs.get(active.value)?.focus?.()
  active.value = key
}

function openLocal(shell?: string) {
  open(null, undefined, false, shell)
}

function openFileEditor(
  host: Host | null,
  file: { path: string; name: string },
  connection?: SftpConnection,
  afterTabKey?: number,
  mode: FileOpenMode = fileOpenMode.value,
) {
  if (mode === 'window' && System.IsDesktop()) {
    void EditorWindows.Open({
      host: host ?? undefined,
      path: file.path,
      name: file.name,
      sessionId: connection?.id.value || '',
      light: activeTheme.value === 'light',
    }).catch((e) => toast.error(message(e)))
    return
  }
  openRemoteFile(host, file, connection, afterTabKey)
}

const detachingTabs = new Set<number>()
let pendingLiveDetachKey: number | null = null
let liveMerging = false

async function detachTab(tabKey: number, live?: { tabGrabX: number; tabGrabY: number }) {
  if (detachingTabs.has(tabKey)) return
  const tab = tabs.value.find((item) => item.key === tabKey)
  if (!tab || !System.IsDesktop() || !activeWindowId.value) return
  const reason = tabTransferBlockReason(tab)
  if (reason) {
    toast.warning(reason)
    return
  }
  detachingTabs.add(tabKey)
  const transfer = buildTabTransfer(tab, paneRefs.get(tabKey))
  const closeSource = tabs.value.length <= 1
  if (live && !closeSource) pendingLiveDetachKey = tabKey
  try {
    await EditorWindows.DetachTab({
      sourceWindowId: activeWindowId.value,
      tab: transfer,
      liveDrag: !!live,
      tabGrabX: live?.tabGrabX ?? 0,
      tabGrabY: live?.tabGrabY ?? 0,
      light: activeTheme.value === 'light',
      closeSource,
    })
    if (!closeSource && (!live || pendingLiveDetachKey === tabKey)) {
      if (pendingLiveDetachKey === tabKey) pendingLiveDetachKey = null
      close(tabKey)
    }
  } catch (e) {
    if (pendingLiveDetachKey === tabKey) pendingLiveDetachKey = null
    toast.error(message(e))
  } finally {
    detachingTabs.delete(tabKey)
  }
}

async function transferTabTo(
  tabKey: number,
  targetWindowId: string,
  localX: number,
  closeSource: boolean,
  live?: { tabGrabX: number; tabGrabY: number },
) {
  if (detachingTabs.has(tabKey) || dockingAll.value) return false
  const tab = tabs.value.find((item) => item.key === tabKey)
  if (!tab || !System.IsDesktop() || !activeWindowId.value) return false
  const reason = tabTransferBlockReason(tab)
  if (reason) {
    toast.warning(reason)
    return false
  }
  detachingTabs.add(tabKey)
  const transfer = buildTabTransfer(tab, paneRefs.get(tabKey))
  const shouldCloseSource = closeSource || tabs.value.length <= 1
  try {
    await EditorWindows.TransferTab({
      sourceWindowId: activeWindowId.value,
      targetWindowId,
      localX,
      tab: transfer,
      closeSource: shouldCloseSource,
      liveDrag: !!live,
      tabGrabX: live?.tabGrabX ?? 0,
      tabGrabY: live?.tabGrabY ?? 0,
    })
    if (!shouldCloseSource) close(tabKey)
    return true
  } catch (e) {
    toast.error(message(e))
    return false
  } finally {
    detachingTabs.delete(tabKey)
  }
}

async function dockAllToMain() {
  if (dockAllDisabled.value || detachingTabs.size > 0 || !System.IsDesktop() || !activeWindowId.value) return
  dockingAll.value = true
  try {
    const payloads = tabs.value.map((tab) => buildTabTransfer(tab, paneRefs.get(tab.key)))
    await EditorWindows.DockAllToMain(activeWindowId.value, payloads)
  } catch (e) {
    toast.error(message(e))
    dockingAll.value = false
  }
}

function confirmWindowClose(dontAsk = false) {
  if (windowImpact.value.blocked) return
  if (dontAsk && hasConfirmableSessions.value && !windowImpact.value.needsConfirmation) {
    setConfirmCloseTab(false)
    toast.info(t('已关闭确认提示，可在「设置 → 通用」中重新开启'))
  }
  discardOpenDrafts()
  windowCloseConfirm.value = false
  if (System.IsDesktop() && activeWindowId.value) {
    void EditorWindows.ForceClose(activeWindowId.value).catch(() => void Window.Close())
  }
}

function moveByKey(event: KeyboardEvent, key: number, index: number) {
  const command = matchShortcut(event, 'tabLeft', 'tabRight')
  if (!command) return
  event.preventDefault()
  const to = index + (command === 'tabLeft' ? -1 : 1)
  if (dragging.value || to < 0 || to >= tabs.value.length) return
  const button = event.currentTarget as HTMLElement
  move(key, to)
  void nextTick(() => {
    button.focus({ preventScroll: true })
    button.scrollIntoView({ block: 'nearest', inline: 'nearest' })
  })
}

const labels = computed(() =>
  buildTabLabels(tabs.value, hosts.value, (key) => broadcast.isTabBroadcasting(key)),
)

function startRename(key: number) {
  const tab = tabs.value.find((item) => item.key === key)
  if (!tab || tab.kind !== 'terminal' || tab.host) return
  editingKey.value = key
  editingName.value = tab.title
  void nextTick(() => {
    const input = renameInput.value?.[0]
    input?.focus({ preventScroll: true })
    input?.select()
  })
}
function queueRename(key: number) {
  pendingRename = key
}
function flushPendingRename() {
  if (pendingRename === null) return
  const key = pendingRename
  pendingRename = null
  void nextTick(() => startRename(key))
}
function commitRename() {
  const key = editingKey.value
  if (key === null) return
  const value = editingName.value
  editingKey.value = null
  rename(key, value)
}
function cancelRename() {
  editingKey.value = null
}
function onRenameKeydown(event: KeyboardEvent) {
  if (event.isComposing) return
  if (event.key === 'Enter') {
    event.preventDefault()
    commitRename()
  } else if (event.key === 'Escape') {
    event.preventDefault()
    cancelRename()
  }
}

function retireTab(tab: Element) {
  tab.setAttribute('inert', '')
  tab.removeAttribute('aria-current')
}

function measureSessions() {
  if (!track.value) return
  const items = Array.from(track.value.querySelectorAll<HTMLElement>('.session:not([inert])'), (tab) => ({
    tab,
    width: Math.ceil(tab.querySelector('.tab-body')!.getBoundingClientRect().width),
  }))
  for (const { tab, width } of items) {
    tab.style.setProperty('--session-width', `${width}px`)
  }
}

function onTitleDoubleClick(event: MouseEvent) {
  if (!System.IsDesktop() || event.defaultPrevented || !(event.target instanceof Element)) return
  if (getComputedStyle(event.target).getPropertyValue('--wails-draggable').trim() === 'drag') {
    void Window.ToggleMaximise()
  }
}

function clearWindowHover() {
  windowHover.value = false
}

// Keep native window background synced with active theme.
watch(
  activeTheme,
  () => {
    if (!System.IsDesktop()) return
    const rgb = parseInt(themeColor(getComputedStyle(document.documentElement), 'canvas').slice(1), 16)
    void Window.SetBackgroundColour(rgb >> 16, (rgb >> 8) & 255, rgb & 255, 255).catch(() => {})
  },
  { immediate: true },
)

// Report live status to Go coordinator (close protection, native title, MRU editor lookup).
watch(
  [
    tabs,
    active,
    confirmCloseTab,
    () =>
      tabs.value.map((tab) => [
        tab.key,
        tab.title,
        tab.activity.edits?.dirty ?? 0,
        tab.activity.edits?.saving ?? false,
        tab.activity.transfers,
      ]),
  ],
  () => {
    if (!initialized.value || !activeWindowId.value || !System.IsDesktop()) return
    if (tabs.value.length === 0) {
      void EditorWindows.ForceClose(activeWindowId.value).catch(() => void Window.Close())
      return
    }
    const current = tabs.value.find((tab) => tab.key === active.value) ?? tabs.value[0]
    let dirty = 0
    let saving = 0
    let transfers = 0
    for (const tab of tabs.value) {
      dirty += tab.activity.edits?.dirty ?? 0
      if (tab.activity.edits?.saving) saving++
      transfers += tab.activity.transfers
    }
    const activeTitle = current
      ? current.kind === 'editor'
        ? current.file.name
        : current.title
      : 'Termigo'
    void EditorWindows.UpdateWindowStatus(activeWindowId.value, {
      tabCount: tabs.value.length,
      dirty,
      saving,
      transfers,
      needsConfirm: confirmCloseTab.value && tabs.value.some((tab) => tab.kind !== 'editor'),
      activeTitle,
      hasDirtyActive: !!current?.activity.edits?.dirty,
      editors: collectEditorRefs(tabs.value),
    }).catch(() => {})
  },
  { deep: true },
)

watch(
  tabs,
  (listTabs) => {
    if (editingKey.value !== null && !listTabs.some((tab) => tab.key === editingKey.value)) {
      editingKey.value = null
    }
  },
)
watch([labels, editingKey, editingName], measureSessions, { flush: 'post' })

// Register window event listeners synchronously BEFORE initializing so zero
// standby activation or live tab-transfer events can be missed.
const stopMaximise = Events.On(Events.Types.Common.WindowMaximise, () => (maximised.value = true))
const stopRestore = Events.On(Events.Types.Common.WindowRestore, () => (maximised.value = false))
const stopCloseRequested = Events.On('window:close-requested', ({ data }) => {
  if (!activeWindowId.value || (data && data !== activeWindowId.value)) return
  windowCloseConfirm.value = true
})
function refreshHosts() {
  void Hosts.List()
    .then((items) => {
      hosts.value = items ?? []
      syncHosts(hosts.value)
    })
    .catch(() => {})
}

watch(hosts, (items) => {
  if (items.length) syncHosts(items)
})

const stopActivateStandby = Events.On('window:activate-standby', ({ data }) => {
  const payload = data as { token?: string; windowId?: string; tabs?: TabTransfer[] } | undefined
  if (!props.standbyToken || activeWindowId.value || !payload || payload.token !== props.standbyToken || !payload.windowId) {
    return
  }
  activeWindowId.value = payload.windowId
  refreshHosts()
  void loadCredentialEncryption()
  for (const tab of payload.tabs ?? []) {
    insertTransferredTab(tab, tabs.value.length, true)
  }
  initialized.value = true
  void nextTick(() => {
    measureSessions()
    if (System.IsDesktop()) {
      void EditorWindows.ConfirmStandbyMounted(payload.windowId!).catch(() => {})
    }
    paneRefs.get(active.value)?.focus?.()
  })
})
const stopLiveMerge = Events.On('tab-drag:live-merge', ({ data }) => {
  const payload = data as
    | { windowId?: string; targetWindowId?: string; localX?: number; tabGrabX?: number; tabGrabY?: number }
    | undefined
  if (!activeWindowId.value || !payload || payload.windowId !== activeWindowId.value || !payload.targetWindowId) {
    return
  }
  if (liveMerging) return
  const tab = tabs.value[0]
  if (!tab) {
    void EditorWindows.CancelDrag(activeWindowId.value).catch(() => {})
    return
  }
  liveMerging = true
  void transferTabTo(tab.key, payload.targetWindowId, payload.localX ?? -1, true, {
    tabGrabX: payload.tabGrabX ?? 80,
    tabGrabY: payload.tabGrabY ?? 22,
  }).then((ok) => {
    if (!ok) {
      liveMerging = false
      if (activeWindowId.value) {
        void EditorWindows.CancelDrag(activeWindowId.value).catch(() => {})
      }
    }
  })
})
const stopReceiveTab = Events.On('window:receive-tab', ({ data }) => {
  const payload = data as
    | {
        windowId?: string
        tab?: TabTransfer
        localX?: number
        activate?: boolean
        liveDrag?: boolean
        tabGrabX?: number
        tabGrabY?: number
      }
    | undefined
  if (!activeWindowId.value || !payload || payload.windowId !== activeWindowId.value || !payload.tab) return
  if (payload.liveDrag && pendingLiveDetachKey !== null) {
    const staleKey = pendingLiveDetachKey
    pendingLiveDetachKey = null
    close(staleKey)
  }
  const index = resolveInsertIndex(payload.localX ?? -1, tabs.value.length)
  const { key, created } = insertTransferredTab(payload.tab, index, payload.activate !== false)
  if (!created) {
    for (const sid of collectTransferSessionIds(payload.tab)) {
      windowSession.release(sid)
    }
  }
  if (payload.liveDrag) {
    startDockedDrag(key, payload.localX ?? -1, payload.tabGrabX ?? 80, payload.tabGrabY ?? 22)
  } else {
    void nextTick(() => paneRefs.get(active.value)?.focus?.())
  }
})
const stopFocusEditor = Events.On('window:focus-editor', ({ data }) => {
  const payload = data as { windowId?: string; host?: Host | null; path?: string; name?: string } | undefined
  if (!activeWindowId.value || !payload || payload.windowId !== activeWindowId.value || !payload.path || !payload.name) return
  focusEditorFile(payload.host ?? null, payload.path, payload.name)
  void nextTick(() => paneRefs.get(active.value)?.focus?.())
})

function onStorage(event: StorageEvent) {
  if (event.key === null || event.key === 'autoReconnect') {
    autoReconnect.value = localStorage.getItem('autoReconnect') === 'true'
  }
  if (event.key === null || event.key === 'termigo.hostsRevision') {
    refreshHosts()
  }
}

onMounted(async () => {
  void document.fonts?.ready.then(measureSessions)
  window.addEventListener('blur', clearWindowHover)
  window.addEventListener('storage', onStorage)
  if (System.IsDesktop()) maximised.value = await Window.IsMaximised().catch(() => false)
  void loadLocalShells(() => Sessions.LocalShells())
  void loadCredentialEncryption()
  refreshHosts()
  if (props.standbyToken && !activeWindowId.value) {
    // Pre-warm lightweight workspace chunks while idle without eagerly loading Monaco.
    void Promise.allSettled([
      import('./TerminalWorkspace.vue'),
      import('./SftpWorkspace.vue'),
    ]).finally(() => {
      if (System.IsDesktop() && props.standbyToken) {
        void EditorWindows.StandbyReady(props.standbyToken).catch(() => {})
      }
    })
    return
  }
  try {
    const init = await EditorWindows.InitWindow(activeWindowId.value)
    for (const tab of init.tabs ?? []) {
      insertTransferredTab(tab, tabs.value.length, true)
    }
    initialized.value = true
    await nextTick()
    measureSessions()
    if (System.IsDesktop() && activeWindowId.value) {
      void EditorWindows.ConfirmStandbyMounted(activeWindowId.value).catch(() => {})
    }
    paneRefs.get(active.value)?.focus?.()
  } catch (e) {
    loadError.value = message(e)
  }
})

onUpdated(measureSessions)

onBeforeUnmount(() => {
  stopMaximise()
  stopRestore()
  stopCloseRequested()
  stopActivateStandby()
  stopLiveMerge()
  stopReceiveTab()
  stopFocusEditor()
  window.removeEventListener('blur', clearWindowHover)
  window.removeEventListener('storage', onStorage)
})
</script>

<template>
  <div class="workspace-window">
    <header
      class="titlebar"
      :class="{ 'dialog-open': dialogOpen }"
      @dblclick.left="onTitleDoubleClick"
    >
      <div class="leading-actions">
        <AppTooltip v-if="tabs.length > 0" :text="dockButtonTooltip" side="bottom">
          <button
            type="button"
            class="icon-btn dock-btn"
            :disabled="dockAllDisabled"
            :aria-label="dockButtonTooltip"
            @click="dockAllToMain"
          >
            <PanelTop :size="15" aria-hidden="true" />
          </button>
        </AppTooltip>
      </div>
      <nav
        ref="list"
        class="tab-scroll"
        :aria-label="t('标签页')"
        :style="{ scrollPaddingInline: edge + 'px' }"
        @wheel="dragging ? $event.preventDefault() : onWheel($event)"
        @scroll.passive="updateEdges"
        @pointerdown="stop"
        @pointermove="update"
        @pointerup="release"
        @pointercancel="release"
        @lostpointercapture="release"
      >
        <div ref="track" class="tab-track" :class="{ sorting: dragging }">
          <TransitionGroup name="session" @before-leave="retireTab">
            <div
              v-for="(tab, index) in labels"
              :key="tab.key"
              :data-tab-key="tab.key"
              class="tab session"
              :aria-current="active === tab.key ? 'page' : undefined"
              @pointerdown="start($event, tab.key)"
              @click.capture="afterDrag"
              @contextmenu.capture="dragging && $event.preventDefault()"
              @mousedown.middle.prevent
              @auxclick.middle="closeTab(tab.key)"
            >
              <span class="tab-surface" aria-hidden="true" />
              <ActionMenu
                v-slot="{ open: menuOpen }"
                context
                :context-disabled="editingKey === tab.key"
                :label="t('{0} 会话操作', tab.detail)"
                :items="() => actions(tab.key, tab.detail, index)"
                @closed="flushPendingRename"
              >
                <div class="tab-clip">
                  <div class="tab-body">
                    <div v-if="editingKey === tab.key" class="tab-name editing">
                      <component :is="tab.icon" :style="tab.iconStyle" />
                      <span class="tab-rename-wrap" :data-value="editingName || tab.defaultTitle">
                        <input
                          ref="renameInput"
                          v-model="editingName"
                          type="text"
                          size="1"
                          class="tab-rename"
                          maxlength="60"
                          :placeholder="tab.defaultTitle"
                          :aria-label="t('重命名页签')"
                          @keydown.stop="onRenameKeydown"
                          @blur="commitRename"
                          @mousedown.stop
                          @click.stop
                        />
                      </span>
                    </div>
                    <AppTooltip
                      v-else
                      :text="tab.tooltip ?? tab.detail"
                      :when-truncated="(tab.tooltip ?? tab.detail) === tab.visibleTitle"
                      :disabled="menuOpen || dragging"
                    >
                      <button
                        class="tab-name"
                        :aria-label="tab.detail"
                        @click="selectTab(tab.key)"
                        @dblclick.left.stop="tab.canRename && startRename(tab.key)"
                        :aria-keyshortcuts="ariaShortcuts('tabLeft', 'tabRight')"
                        @keydown="moveByKey($event, tab.key, index)"
                      >
                        <component :is="tab.icon" :style="tab.iconStyle" />
                        <span class="tab-label-wrap">
                          <span class="truncate">{{ tab.label }}</span>
                          <span v-if="tab.badge" class="tab-number">{{ tab.badge }}</span>
                        </span>
                        <Radio
                          v-if="tab.broadcasting"
                          class="tab-broadcast"
                          :size="13"
                          :aria-label="t('广播输入')"
                        />
                      </button>
                    </AppTooltip>
                    <button
                      class="icon-btn tab-close"
                      :class="{ dirty: tab.dirty }"
                      :aria-label="t('关闭 {0}', tab.detail)"
                      @mousedown.left.prevent
                      @click="closeTab(tab.key)"
                    >
                      <span v-if="tab.dirty" class="dirty-dot" aria-hidden="true" />
                      <X class="close-icon" :size="14" />
                    </button>
                  </div>
                </div>
              </ActionMenu>
            </div>
          </TransitionGroup>
        </div>
      </nav>
      <div class="new-tab-group">
        <div class="split-new-tab" :class="{ single: localShells.length <= 1 }">
          <AppTooltip :text="shortcutHint('local')">
            <button type="button" class="icon-btn new-tab-btn" :aria-label="t('打开本地终端')" @click="openLocal()">
              <Plus :size="17" />
            </button>
          </AppTooltip>
          <ActionMenu
            v-if="localShells.length > 1"
            :label="t('选择本地终端')"
            :tooltip="t('选择本地终端')"
            align="start"
            tooltip-side="bottom"
            :items="shellActions"
          >
            <template #trigger>
              <button type="button" class="icon-btn shell-picker" :aria-label="t('选择本地终端')">
                <ChevronDown :size="13" />
              </button>
            </template>
          </ActionMenu>
        </div>
      </div>
      <div class="drag-space" />
      <div
        class="window-buttons"
        :class="{ 'hover-enabled': windowHover }"
        @pointermove="windowHover = true"
        @pointercancel="clearWindowHover"
        @mousedown.left.prevent
        @click.capture="clearWindowHover"
      >
        <button type="button" :aria-label="t('最小化')" @click="Window.Minimise()">
          <Minus :size="16" />
        </button>
        <button type="button" :aria-label="maximiseLabel" @click="Window.ToggleMaximise()">
          <Copy v-if="maximised" class="restore" :size="14" />
          <Square v-else :size="13" />
        </button>
        <button type="button" :aria-label="t('关闭')" @click="Window.Close()">
          <X :size="17" />
        </button>
      </div>
    </header>

    <main class="window-body">
      <template v-if="initialized">
        <template v-for="tab in workspaces" :key="tab.key">
          <RemoteFileWorkspace
            v-if="tab.kind === 'editor'"
            :ref="(el) => setPaneRef(tab.key, el)"
            :host="tab.host"
            :file="tab.file"
            :connection="tab.connection"
            :leased-session-id="tab.leasedSessionId"
            :initial-draft="tab.initialDraft"
            :initial-language="tab.initialLanguage"
            :hide-popout="tabs.length <= 1"
            :active="active === tab.key"
            @edits="tab.activity.edits = $event"
            @transfers="tab.activity.transfers = $event"
            @open-sftp="(h, p) => openSftpAt(h, p, tab.key)"
            @popout="() => detachTab(tab.key)"
          />
          <SftpWorkspace
            v-else-if="tab.kind === 'sftp'"
            :ref="(el) => setPaneRef(tab.key, el)"
            :host="tab.host"
            :hosts="hosts"
            :initial-path="tab.initialPath"
            :initial-local-path="tab.initialLocalPath"
            :leased-session-id="tab.leasedSessionId"
            :sync-path="tab.syncPath"
            :active="active === tab.key"
            @choose="setTarget(tab.key, $event)"
            @transfers="tab.activity.transfers = $event"
            @open-editor="(h, f, c, mode) => openFileEditor(h, f, c, tab.key, mode)"
            @open-terminal="(h, p) => openTerminalAt(h, p, tab.key)"
            @navigate="setSftpPath(tab.key, $event)"
          />
          <TerminalWorkspace
            v-else
            :ref="(el) => setPaneRef(tab.key, el)"
            :tab-key="tab.key"
            :title="tab.title"
            :layout="tab.layout"
            :pane-targets="tab.paneTargets"
            :host="tab.host"
            :hosts="hosts"
            :shell="tab.shell"
            :custom-title="tab.customTitle"
            :initial-path="tab.initialPath"
            :adopted-panes="tab.adoptedPanes"
            :adopted-drawer="tab.adoptedDrawer"
            :skip-forwards="tab.skipForwards"
            :auto-reconnect="autoReconnect"
            :active="active === tab.key"
            @open-sftp="(h, p) => openSftpAt(h, p, tab.key)"
            @open-editor="(h, f, c, mode) => openFileEditor(h, f, c, tab.key, mode)"
            @edits="tab.activity.edits = $event"
            @transfers="tab.activity.transfers = $event"
            @hosts-updated="hosts = $event"
            @close="closeTab(tab.key)"
          />
        </template>
      </template>
      <div v-else-if="loadError" class="window-state" role="alert">
        <FileWarning :size="26" class="state-warn" aria-hidden="true" />
        <p>{{ loadError }}</p>
        <button type="button" class="button" @click="Window.Close()">{{ t('关闭') }}</button>
      </div>
      <div v-else class="window-state" role="status">
        <LoaderCircle :size="22" class="loading-spin" aria-hidden="true" />
        <p>{{ t('正在读取…') }}</p>
      </div>
    </main>
  </div>

  <ConfirmDialog
    :open="confirming"
    :title="request.title"
    :description="description"
    :confirm-disabled="impact.blocked"
    :confirm-label="impact.dirty ? t('放弃修改并关闭') : request.confirmLabel || t('关闭会话')"
    :dont-ask-label="request.canSuppress && !impact.needsConfirmation ? t('不再提醒') : undefined"
    @close="confirming = false"
    @confirm="onConfirmTabClose"
  />
  <ConfirmDialog
    :open="windowCloseConfirm"
    :title="windowImpact.blocked ? t('操作进行中…') : t('关闭窗口')"
    :description="windowCloseDescription"
    :confirm-disabled="windowImpact.blocked"
    :confirm-label="windowImpact.dirty ? t('放弃修改并关闭') : t('关闭窗口')"
    :dont-ask-label="hasConfirmableSessions && !windowImpact.needsConfirmation ? t('不再提醒') : undefined"
    @close="windowCloseConfirm = false"
    @confirm="confirmWindowClose"
  />
  <BroadcastDialog />
  <TextContextMenu />
  <AppToaster />
</template>

<style scoped>
.workspace-window {
  display: flex;
  flex-direction: column;
  width: 100vw;
  height: 100vh;
  background: var(--canvas);
  overflow: hidden;
}
.titlebar,
nav,
.tab,
.tab-body,
.window-buttons,
.tab-name {
  display: flex;
  align-items: center;
}
.titlebar {
  position: relative;
  flex: none;
  --tab-height: 37px;
  --tab-radius: 9px;
  --tab-content-bottom: 2px;
  height: var(--titlebar-height);
  background: var(--bar);
  --wails-draggable: drag;
}
.titlebar.dialog-open {
  pointer-events: none;
}
.titlebar.dialog-open > .window-buttons {
  position: relative;
  z-index: 200;
  pointer-events: auto;
  app-region: no-drag;
  --wails-draggable: no-drag;
  color: var(--ink);
}
.titlebar:not(.dialog-open) .drag-space {
  app-region: drag;
}
.leading-actions {
  position: relative;
  z-index: 3;
  flex: none;
  display: inline-flex;
  align-items: center;
  padding: 0 10px 0 8px;
  app-region: no-drag;
  --wails-draggable: no-drag;
}
nav {
  position: relative;
  z-index: 2;
  height: 100%;
  min-width: 0;
  align-items: end;
  padding-inline: var(--tab-radius);
  margin-inline-start: calc(-1 * var(--tab-radius));
  pointer-events: none;
  --wails-draggable: no-drag;
}
.tab-track {
  --tab-fade: 140ms cubic-bezier(0.3, 0, 0.28, 1);
  display: flex;
  flex: none;
  position: relative;
  isolation: isolate;
  height: var(--tab-height);
  pointer-events: auto;
}
.new-tab-group {
  display: flex;
  align-items: center;
  gap: 6px;
  margin-inline-start: calc(7px - var(--tab-radius));
  app-region: no-drag;
  --wails-draggable: no-drag;
}
.split-new-tab {
  display: inline-flex;
  align-items: center;
  height: var(--icon-button-size);
  border-radius: 6px;
}
.split-new-tab:not(.single):is(:hover, :has([data-state='open'])) {
  background: var(--hover);
}
.split-new-tab .icon-btn {
  position: relative;
  height: 100%;
}
.split-new-tab .icon-btn:focus-visible {
  z-index: 1;
}
.split-new-tab:not(.single) .new-tab-btn {
  width: 26px;
  border-radius: 6px 0 0 6px;
}
.split-new-tab .shell-picker {
  width: 18px;
  border-radius: 0 6px 6px 0;
}
.split-new-tab:not(.single) .icon-btn:enabled:hover,
.split-new-tab:not(.single) .icon-btn[data-state='open'] {
  background: var(--control-hover);
}
.shell-picker[data-state='open'] svg {
  transform: rotate(180deg);
}
.drag-space {
  flex: 1;
  align-self: stretch;
  min-width: 28px;
}
.dock-btn {
  width: 28px;
  height: 28px;
  border-radius: 6px;
  color: var(--muted);
}
.dock-btn:enabled:hover {
  background: var(--hover);
  color: var(--ink);
}
.tab,
.tab-surface {
  height: 100%;
  border-radius: var(--tab-radius) var(--tab-radius) 0 0;
}
.tab {
  position: relative;
  flex: none;
  color: var(--muted);
  font-size: 13px;
  line-height: 1.2;
}
.session {
  width: var(--session-width, 0px);
  touch-action: none;
}
.session[aria-current] {
  z-index: 2;
}
.session[data-dragging] {
  z-index: 3;
}
.tab-clip {
  width: 100%;
  min-width: 0;
  height: 100%;
  overflow: clip;
}
.tab-body {
  width: max-content;
  min-width: 0;
  max-width: 206px;
  height: 100%;
  gap: 6px;
  padding: 0 7px var(--tab-content-bottom) 12px;
}
.tab-clip::before {
  content: '';
  position: absolute;
  inset: 0;
  z-index: -2;
  border-radius: var(--tab-radius) var(--tab-radius) 0 0;
  background-color: var(--tab-hover, transparent);
  pointer-events: none;
}
.tab:not([aria-current]):is(:hover, :has(.tab-clip[data-state='open'])) {
  --tab-hover: var(--tab-tint);
  color: var(--strong);
}
.tab[aria-current] {
  color: var(--tab-ink);
}
.tab-surface {
  position: absolute;
  bottom: 0;
  inset-inline: 0;
  z-index: -1;
  opacity: 0;
  pointer-events: none;
  background: var(--canvas);
}
.tab[aria-current] > .tab-surface {
  opacity: 1;
}
.tab-surface::before,
.tab-surface::after {
  content: '';
  position: absolute;
  bottom: 0;
  width: min(calc(var(--tab-radius) + 1px), 50%);
  height: var(--tab-radius);
  pointer-events: none;
  background: radial-gradient(
    circle var(--tab-radius) at top var(--corner, right),
    transparent calc(100% - 0.5px),
    var(--canvas) calc(100% + 0.5px)
  );
}
.tab-surface::before {
  --corner: left;
  right: calc(100% - 1px);
}
.tab-surface::after {
  left: calc(100% - 1px);
}
.tab[aria-current] .tab-name > svg:not(.tab-broadcast) {
  color: var(--accent);
}
.tab-name {
  height: 100%;
  min-width: 0;
  gap: 7px;
  border-radius: 6px;
  flex: 1;
  line-height: 1.2;
}
.tab-name.editing {
  cursor: default;
}
.tab-rename-wrap {
  position: relative;
  display: inline-flex;
  align-items: center;
  min-width: 18px;
  max-width: 144px;
}
.tab-rename-wrap::after {
  content: attr(data-value) '\200b';
  visibility: hidden;
  white-space: pre;
  overflow: hidden;
  pointer-events: none;
  font: inherit;
  font-size: 13px;
  line-height: 1.2;
  padding-inline-end: 10px;
}
.tab-rename {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  min-width: 0;
  padding: 0;
  border: 0;
  border-radius: 0;
  background: transparent;
  color: inherit;
  font: inherit;
  font-size: 13px;
  line-height: 1.2;
  outline: none;
  box-shadow: none;
  caret-color: var(--accent);
}
.tab-rename:focus {
  border: 0;
  box-shadow: none;
  outline: none;
}
.tab-label-wrap {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  min-width: 0;
}
.tab-label-wrap .truncate {
  min-width: 0;
}
.tab-broadcast {
  flex: none;
  color: var(--broadcast);
}
.tab-number {
  flex: none;
  color: var(--muted);
  font-size: 12px;
  font-variant-numeric: tabular-nums;
}
.tab .icon-btn {
  width: 22px;
  height: 22px;
}
.tab-close {
  position: relative;
}
.tab-close > * {
  grid-area: 1 / 1;
}
.tab-close .dirty-dot {
  width: 8px;
  height: 8px;
  border-radius: 999px;
  background: currentColor;
  transition:
    opacity 120ms var(--ease),
    scale 120ms var(--ease);
}
.tab-close.dirty {
  color: var(--label);
}
.tab[aria-current] .tab-close.dirty {
  color: var(--tab-ink);
}
.tab-close.dirty .close-icon {
  opacity: 0;
  scale: 0.72;
  transition:
    opacity 120ms var(--ease),
    scale 120ms var(--ease);
}
.tab-close.dirty:is(:hover, :focus-visible) .dirty-dot {
  opacity: 0;
  scale: 0.6;
}
.tab-close.dirty:is(:hover, :focus-visible) .close-icon {
  opacity: 1;
  scale: 1;
}
.window-buttons {
  height: 100%;
  color: var(--window-control);
  app-region: no-drag;
  --wails-draggable: no-drag;
}
.window-buttons button {
  display: grid;
  place-items: center;
  width: 44px;
  height: 100%;
}
.restore {
  scale: -1 1;
}
.window-buttons:not(.hover-enabled) button {
  transition: none;
}
.window-buttons.hover-enabled button:hover {
  background: var(--control-hover);
}
.window-buttons.hover-enabled button:last-child:hover {
  background: #c63448;
  color: white;
}
.window-body {
  position: relative;
  flex: 1;
  min-height: 0;
}
.window-state {
  position: absolute;
  inset: 0;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 10px;
  color: var(--muted);
  font-size: 13px;
}
.state-warn {
  color: var(--broadcast);
}
@media (prefers-reduced-motion: no-preference) {
  .tab-surface,
  .tab-number,
  .tab-body {
    transition: opacity var(--tab-fade);
  }
  .session {
    --tab-duration: 200ms;
    --tab-motion: var(--tab-duration) cubic-bezier(0.32, 0.04, 0.32, 1);
    transition: width var(--tab-motion);
  }
  .session[inert] {
    --tab-duration: 180ms;
  }
  .sorting .session {
    transition: translate 160ms cubic-bezier(0.2, 0, 0, 1);
  }
  .sorting .session[data-dragging],
  .sorting .session[data-dragging] > .tab-surface,
  .sorting .session[data-dragging] .tab-body {
    transition: none;
  }
  .session-enter-active .tab-clip,
  .session-leave-active .tab-clip {
    margin-inline-end: 7px;
  }
  .session-leave-active {
    width: 0;
  }
  .session-leave-active .tab-body {
    opacity: 0;
    transition-duration: var(--tab-duration);
  }
  .tab-clip::before {
    transition: background-color var(--tab-fade);
  }
  .tab-name,
  .tab-name > svg {
    transition: color var(--tab-fade);
  }
  .session-enter-from[aria-current] > .tab-surface,
  .session-enter-from .tab-body {
    opacity: 0;
  }
}
</style>
