<script setup lang="ts">
import { refreshLanguage, t } from './i18n.ts'
import { refreshBindings } from './shortcuts'
import { refreshTerminalPreferences } from './terminal/preferences'
import { refreshTerminalHighlights } from './terminal/highlights'
import { refreshServerMonitor } from './terminal/monitor'
import { loadLocalShells, refreshLocalShell } from './terminal/shells'
import { refreshSessionPresets } from './workspace/presets'
import { fileOpenMode, refreshFileOpenMode, type FileOpenMode } from './editor/preferences'
import type { Backup, ResetScope } from './configuration'
import { computed, defineAsyncComponent, nextTick, onBeforeUnmount, onMounted, shallowRef, useTemplateRef, watch } from 'vue'
import { Events, System } from '@wailsio/runtime'
import { FolderInput, FolderPlus, Pencil, Server, Settings2, Trash2 } from 'lucide-vue-next'
import { activeTheme, refreshTheme } from './appearance'
import { loadCredentialEncryption } from './credentials'
import { loadGlobalProxy, loadProxyNodes, loadSystemProxy } from './proxy'
import TitleBar from './components/TitleBar.vue'
import ExitDialog from './components/ExitDialog.vue'
import HostLibrary from './components/HostLibrary.vue'
import HomeView from './components/HomeView.vue'
import HostEditor from './components/HostEditor.vue'
import GroupEditor from './components/GroupEditor.vue'
import Preferences from './components/Preferences.vue'
import ConfigurationTransfer from './components/ConfigurationTransfer.vue'
import SSHConfigImportDialog from './components/SSHConfigImportDialog.vue'
import SessionPresetsDialog from './components/SessionPresetsDialog.vue'
import RecentConnections from './components/RecentConnections.vue'
import BroadcastDialog from './components/BroadcastDialog.vue'
import CommandPalette from './components/CommandPalette.vue'
import { clearSettingsTarget, openSettingsSection, parseSettingsPage, settingsTarget } from './settingsNav'
import AppDialog from './components/ui/AppDialog.vue'
import AppToaster from './components/ui/AppToaster.vue'
import ConfirmDialog from './components/ui/ConfirmDialog.vue'
import ResizeHandle from './components/ui/ResizeHandle.vue'
import TextContextMenu from './components/ui/TextContextMenu.vue'
import { useCoveredByDialog } from './components/ui/dialogLayer'
import { toast } from './toast'
import { useHosts } from './composables/useHosts'
import { useSidebar } from './composables/useSidebar'
import { beginSidebarFold, endSidebarFold } from './composables/sidebarMotion'
import { useRecentConnections } from './composables/useRecentConnections'
import { listTabSavedHosts, resolveTabPaneTarget, useTabs } from './composables/useTabs'
import type { ExternalHostDrag } from './composables/useHostDrag'
import { useAppDialogs } from './composables/useAppDialogs'
import { useAppLifecycle } from './composables/useAppLifecycle'
import { useAppShortcuts } from './composables/useAppShortcuts'
import { discardOpenDrafts, refreshDraftRecovery } from './composables/useDraftRecovery'
import { refreshConfirmCloseTab } from './composables/useTabActions'
import { provideBroadcast } from './composables/useBroadcast'
import { provideHostStatus } from './composables/useHostStatus'
import { groupTabsByHost } from './hosts/sessions'
import type { SftpConnection } from './composables/sftpConnection'
import {
  buildTabTransfer,
  collectEditorRefs,
  collectTransferSessionIds,
  tabTransferBlockReason,
  type TransferablePane,
} from './composables/tabTransfer'
import { EditorWindows, Hosts, Sessions, message, type Host, type TabTransfer } from './desktop'

const TerminalWorkspace = defineAsyncComponent(() => import('./components/TerminalWorkspace.vue'))
const SftpWorkspace = defineAsyncComponent(() => import('./components/SftpWorkspace.vue'))
const RemoteFileWorkspace = defineAsyncComponent(() => import('./components/RemoteFileWorkspace.vue'))
const {
  active,
  tabs,
  workspaces,
  open,
  openOrFocusHost,
  syncHosts,
  files,
  openSftpAt,
  openTerminalAt,
  restorePreset,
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
const hostStore = useHosts(Hosts)
const { hosts, load, groups, restore, reorderGroups, reorderHosts, busy, error, loadError } = hostStore
const home = useTemplateRef('home')
const titlebar = useTemplateRef('titlebar')
const recent = useRecentConnections(hosts)
const library = useTemplateRef('library')
const paneRefs = new Map<number, TransferablePane>()
const paneRefsVersion = shallowRef(0)
function setPaneRef(key: number, el: unknown) {
  if (el) paneRefs.set(key, el as TransferablePane)
  else paneRefs.delete(key)
  paneRefsVersion.value++
}
const { sidebar, width, minWidth, maxWidth, preview, setWidth } = useSidebar()
const autoReconnect = shallowRef(localStorage.getItem('autoReconnect') === 'true')
const activeTab = computed(() => tabs.value.find((t) => t.key === active.value))
const selected = computed(() => {
  const tab = activeTab.value
  if (!tab) return undefined
  if (tab.kind === 'terminal') {
    return resolveTabPaneTarget(tab, tab.layout.current).host?.id
  }
  return tab.host?.id
})
const canSplitInActiveTab = computed(() => activeTab.value?.kind === 'terminal')

function splitHostInActiveTab(host: Host, axis: 'x' | 'y') {
  const tab = activeTab.value
  if (!tab || tab.kind !== 'terminal') {
    openHost(host, false)
    return
  }
  paneRefs.get(tab.key)?.splitHost?.(axis, host)
}

const hostExternalDrag: ExternalHostDrag = {
  canDrop: () => activeTab.value?.kind === 'terminal',
  move: (host, point) => {
    const tab = activeTab.value
    if (!tab || tab.kind !== 'terminal') return false
    return paneRefs.get(tab.key)?.previewExternalHostDrop?.(host, point) ?? false
  },
  drop: (host, point) => {
    const tab = activeTab.value
    if (!tab || tab.kind !== 'terminal') return false
    return paneRefs.get(tab.key)?.commitExternalHostDrop?.(host, point) ?? false
  },
  end: () => {
    for (const pane of paneRefs.values()) pane.clearExternalHostDrop?.()
  },
}

const hostSessions = computed(() =>
  groupTabsByHost(
    tabs.value.map((tab) => ({
      key: tab.key,
      kind: tab.kind,
      host: tab.host,
      hosts: listTabSavedHosts(tab),
      title: tab.title,
      panes: tab.kind === 'terminal' ? tab.layout.terminalCount : 1,
    })),
    active.value,
  ),
)
const broadcast = provideBroadcast()
const hostStatus = provideHostStatus()
const sshImportOpen = shallowRef(false)
const presetsOpen = shallowRef(false)
const paletteOpen = shallowRef(false)
const activeTerminalConnected = computed(() => {
  void paneRefsVersion.value
  return activeTab.value?.kind === 'terminal' && !!paneRefs.get(activeTab.value.key)?.isConnected?.()
})
const activeTerminalCanForward = computed(() => {
  void paneRefsVersion.value
  return activeTab.value?.kind === 'terminal' && !!paneRefs.get(activeTab.value.key)?.canForward?.()
})
const {
  modal,
  draft,
  multiTargets,
  groupTarget,
  show,
  openMoveMany,
  openDeleteMany,
  openRenameGroup,
  openDeleteGroup,
  dismiss,
  saveHost,
  saveGroup,
  confirmDeleteGroup,
  confirmDeleteMany,
  toggleFavorite,
  toggleFavoritesMany,
  deleteHost,
} = useAppDialogs(hostStore, library, sidebar)
const deleteGroupCount = computed(
  () => hosts.value?.filter((host) => host.group === groupTarget.value).length ?? 0,
)
const { profile, mode, initError, loadProfile, updates, exit } = useAppLifecycle(
  tabs,
  busy,
  () =>
    !!modal.value ||
    broadcast.dialogOpen.value ||
    sshImportOpen.value ||
    presetsOpen.value ||
    paletteOpen.value,
)

function onSshImported(items: Host[], group: string, added: number) {
  restore(items)
  sshImportOpen.value = false
  if (added > 0) {
    sidebar.value = true
    library.value?.reveal(group)
    toast.success(t('已导入 {0} 台主机', added))
  }
}

function imported(items: Host[], prefs?: Backup['preferences']) {
  restore(items)
  if (!prefs) return
  refreshTheme()
  refreshLanguage()
  refreshBindings()
  refreshTerminalPreferences()
  refreshTerminalHighlights()
  refreshLocalShell()
  refreshSessionPresets()
  refreshFileOpenMode()
  sidebar.value = prefs.sidebar !== 'hidden'
  setWidth(prefs.sidebarWidth)
  autoReconnect.value = prefs.autoReconnect
  recent.enabled.value = prefs.rememberConnections
}

function onReset(scope: ResetScope) {
  if (scope.preferences) {
    refreshTheme()
    refreshLanguage()
    refreshBindings()
    refreshTerminalPreferences()
    refreshTerminalHighlights()
    refreshLocalShell()
    refreshServerMonitor()
    refreshConfirmCloseTab()
    refreshDraftRecovery()
    refreshFileOpenMode()
    sidebar.value = true
    setWidth(undefined)
    autoReconnect.value = false
    recent.setEnabled(true)
    updates.resetPreferences()
    library.value?.resetCollapsed()
  }
  if (scope.hosts) {
    discardOpenDrafts()
    restore([])
    library.value?.resetCollapsed()
    void loadCredentialEncryption()
  } else if (scope.preferences && hosts.value) {
    restore(hosts.value)
  }
  if (scope.snippets) {
    refreshSessionPresets()
  }
  if (scope.history) {
    recent.clear()
  }
}

function openHost(host: Host, forceNew = false) {
  const switched = openOrFocusHost(host, forceNew)
  if (switched) void nextTick(() => paneRefs.get(active.value)?.focus?.())
}

function openManyHosts(items: Host[]) {
  for (const host of items) {
    openOrFocusHost(host, false)
  }
  void nextTick(() => paneRefs.get(active.value)?.focus?.())
}

function selectTab(key: number) {
  if (key && key === active.value) paneRefs.get(active.value)?.focus?.()
  active.value = key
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

async function detachTab(tabKey: number, live?: { tabGrabX: number; tabGrabY: number }) {
  if (detachingTabs.has(tabKey)) return
  const tab = tabs.value.find((item) => item.key === tabKey)
  if (!tab || !System.IsDesktop()) return
  const reason = tabTransferBlockReason(tab)
  if (reason) {
    toast.warning(reason)
    return
  }
  detachingTabs.add(tabKey)
  if (live) pendingLiveDetachKey = tabKey
  const transfer = buildTabTransfer(tab, paneRefs.get(tabKey))
  try {
    await EditorWindows.DetachTab({
      sourceWindowId: 'main',
      tab: transfer,
      liveDrag: !!live,
      tabGrabX: live?.tabGrabX ?? 0,
      tabGrabY: live?.tabGrabY ?? 0,
      light: activeTheme.value === 'light',
      closeSource: false,
    })
    if (!live || pendingLiveDetachKey === tabKey) {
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

watch(
  () => collectEditorRefs(tabs.value),
  (editors) => {
    if (!System.IsDesktop()) return
    void EditorWindows.SyncMainEditors(editors).catch(() => {})
  },
  { immediate: true },
)

onBeforeUnmount(
  Events.On('window:receive-tab', ({ data }) => {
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
    if (!payload || payload.windowId !== 'main' || !payload.tab) return
    if (payload.liveDrag && pendingLiveDetachKey !== null) {
      const staleKey = pendingLiveDetachKey
      pendingLiveDetachKey = null
      close(staleKey)
    }
    const index = titlebar.value?.resolveInsertIndex(payload.localX ?? -1) ?? tabs.value.length
    const { key, created } = insertTransferredTab(payload.tab, index, payload.activate !== false)
    if (!created) {
      for (const sid of collectTransferSessionIds(payload.tab)) {
        void Sessions.Close(sid)
      }
    }
    if (payload.liveDrag) {
      titlebar.value?.startDockedDrag(key, payload.localX ?? -1, payload.tabGrabX ?? 80, payload.tabGrabY ?? 22)
    } else {
      void nextTick(() => paneRefs.get(active.value)?.focus?.())
    }
  }),
)

onBeforeUnmount(
  Events.On('window:focus-editor', ({ data }) => {
    const payload = data as { windowId?: string; host?: Host | null; path?: string; name?: string } | undefined
    if (!payload || payload.windowId !== 'main' || !payload.path || !payload.name) return
    focusEditorFile(payload.host ?? null, payload.path, payload.name)
    void nextTick(() => paneRefs.get(active.value)?.focus?.())
  }),
)

onBeforeUnmount(
  Events.On('editor:open-sftp', ({ data }) => {
    const payload = data as { host?: Host; path?: string } | undefined
    if (payload?.host) openSftpAt(payload.host, payload.path ?? '')
  }),
)

onBeforeUnmount(
  Events.On('window:open-settings', ({ data }) => {
    const payload = data as { page?: unknown; focus?: unknown } | undefined
    const page = parseSettingsPage(payload?.page)
    if (!page) return
    openSettingsSection(page, typeof payload?.focus === 'string' && payload.focus ? payload.focus : undefined)
  }),
)

const dialogOpen = useCoveredByDialog()

watch(settingsTarget, (target) => {
  if (!target) return
  show('settings')
  if (modal.value !== 'settings') clearSettingsTarget()
})

function closeSettings() {
  clearSettingsTarget()
  dismiss()
}

watch(hosts, (items) => {
  if (!items) return
  syncHosts(items)
  try {
    localStorage.setItem('termigo.hostsRevision', String(Date.now()))
  } catch {
    // Ignore storage quota errors.
  }
})

watch(selected, (hostId) => {
  if (!hostId || !sidebar.value) return
  const live = hosts.value?.find((item) => item.id === hostId)
  library.value?.revealHost(hostId, live?.group ?? '')
})

function reopen(host: Host) {
  dismiss()
  open(host)
}

function focusQuick() {
  dismiss()
  void nextTick(() => home.value?.focus())
}

function openLocal(shell?: string) {
  open(null, undefined, false, shell)
}

useAppShortcuts(
  () =>
    dialogOpen.value ||
    !!modal.value ||
    !!exit.pending.value ||
    broadcast.dialogOpen.value ||
    sshImportOpen.value ||
    presetsOpen.value ||
    paletteOpen.value,
  {
  palette: () => {
    paletteOpen.value = true
  },
  local: () => openLocal(),
  newHost() {
    if (active.value) show('editor')
    else home.value?.create()
  },
  sidebar() {
    sidebar.value = !sidebar.value
  },
  findHost() {
    sidebar.value = true
    void nextTick(() => library.value?.focus())
  },
  quick() {
    active.value = 0
    void nextTick(() => home.value?.focus())
  },
  settings: () => show('settings'),
})

watch(autoReconnect, (value) => localStorage.setItem('autoReconnect', String(value)))
watch(sidebar, () => beginSidebarFold(), { flush: 'sync' })
onBeforeUnmount(endSidebarFold)
onMounted(async () => {
  void loadLocalShells(() => Sessions.LocalShells())
  void loadCredentialEncryption()
  void loadGlobalProxy()
  void loadProxyNodes()
  void loadSystemProxy()
  const prewarm = () => {
    void import('./components/TerminalWorkspace.vue').catch(() => {})
  }
  if (typeof requestIdleCallback === 'function') {
    requestIdleCallback(prewarm, { timeout: 800 })
  } else {
    window.setTimeout(prewarm, 300)
  }
  await loadProfile()
  await load()
})
</script>

<template>
  <div class="contents" :style="{ '--rail': width + 'px' }">
    <TitleBar
      ref="titlebar"
      :tabs="tabs"
      :active="active"
      :sidebar="sidebar"
      :hosts="hosts"
      @select="selectTab"
      @local="openLocal"
      @duplicate="duplicate"
      @popout="detachTab"
      @live-detach="(key, gx, gy) => detachTab(key, { tabGrabX: gx, tabGrabY: gy })"
      @rename="rename"
      @files="files"
      @move="move"
      @close="close"
      @close-pane="(tabKey, paneKey) => paneRefs.get(tabKey)?.closePane?.(paneKey)"
      @presets="presetsOpen = true"
      @toggle="sidebar = !sidebar"
    />
    <div class="workspace">
      <HostLibrary
        id="host-library"
        ref="library"
        :inert="!sidebar"
        :hosts="hosts"
        :groups="groups"
        :selected="selected"
        :statuses="hostStatus.statuses.value"
        :sessions="hostSessions"
        :mode="mode"
        :busy="busy"
        :update-available="!!updates.offered.value"
        :error="loadError || (!modal ? error : '')"
        :can-split-host="canSplitInActiveTab"
        :external-drag="hostExternalDrag"
        @connect="openHost($event, false)"
        @connect-many="openManyHosts"
        @new-session="openHost($event, true)"
        @split-host="splitHostInActiveTab"
        @files="files"
        @create="show('editor', $event)"
        @create-group="show('group')"
        @rename-group="openRenameGroup"
        @delete-group="openDeleteGroup"
        @reorder-groups="reorderGroups"
        @reorder-hosts="reorderHosts"
        @move="show('group', $event)"
        @move-many="openMoveMany"
        @edit="show('editor', $event)"
        @remove="show('delete', $event)"
        @remove-many="openDeleteMany"
        @favorite="toggleFavorite"
        @favorite-many="toggleFavoritesMany"
        @import-ssh="sshImportOpen = true"
        @palette="paletteOpen = true"
        @settings="show('settings')"
        @reload="load"
      />
      <ResizeHandle
        :hidden="!sidebar"
        :inert="!sidebar"
        :aria-label="t('调整主机栏宽度')"
        aria-controls="host-library"
        :size="width"
        :min="minWidth"
        :max="maxWidth"
        @preview="preview = $event"
        @change="setWidth"
      />
      <main>
        <HomeView
          v-show="!active"
          ref="home"
          @connect="open"
          @files="files"
          @local="openLocal"
          @recent="show('recent')"
          @create="show('editor', $event)"
        />
        <template v-for="tab in workspaces" :key="tab.key">
          <RemoteFileWorkspace
            v-if="tab.kind === 'editor'"
            :ref="(el) => setPaneRef(tab.key, el)"
            :host="tab.host"
            :file="tab.file"
            :connection="tab.connection"
            :leased-session-id="tab.leasedSessionId"
            :owns-lease="!!tab.leasedSessionId"
            :initial-draft="tab.initialDraft"
            :initial-language="tab.initialLanguage"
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
            :hosts="hosts ?? []"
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
            :hosts="hosts ?? []"
            :shell="tab.shell"
            :custom-title="tab.customTitle"
            :initial-path="tab.initialPath"
            :adopted-panes="tab.adoptedPanes"
            :adopted-drawer="tab.adoptedDrawer"
            :skip-forwards="tab.skipForwards"
            :auto-reconnect="autoReconnect"
            :active="active === tab.key"
            @connected="recent.record"
            @open-sftp="(h, p) => openSftpAt(h, p, tab.key)"
            @open-editor="(h, f, c, mode) => openFileEditor(h, f, c, tab.key, mode)"
            @edits="tab.activity.edits = $event"
            @transfers="tab.activity.transfers = $event"
            @hosts-updated="restore"
            @close="titlebar ? titlebar.closeTab(tab.key) : close(tab.key)"
          />
        </template>
      </main>
    </div>
  </div>
  <AppDialog
    :open="modal === 'editor'"
    :title="draft.id ? t('编辑主机') : t('新建主机')"
    :icon="draft.id ? Pencil : Server"
    :width="720"
    flush
    :busy="busy"
    @close="dismiss"
  >
    <HostEditor
      :open="modal === 'editor'"
      :error="error"
      :initial="draft"
      :hosts="hosts ?? []"
      :groups="groups"
      :busy="busy"
      @save="saveHost"
      @cancel="dismiss"
    />
  </AppDialog>
  <AppDialog
    :open="modal === 'group' || modal === 'moveMany' || modal === 'renameGroup'"
    :title="
      modal === 'renameGroup'
        ? t('重命名分组')
        : modal === 'moveMany'
          ? t('移动 {0} 台主机', multiTargets.length)
          : draft.id
            ? t('移动到分组')
            : t('新建分组')
    "
    :icon="modal === 'renameGroup' ? Pencil : draft.id || modal === 'moveMany' ? FolderInput : FolderPlus"
    :busy="busy"
    :error="error"
    @close="dismiss"
  >
    <GroupEditor
      :host="draft"
      :renaming="modal === 'renameGroup' ? groupTarget : undefined"
      :multi-count="modal === 'moveMany' ? multiTargets.length : undefined"
      :groups="groups"
      :busy="busy"
      @save="saveGroup"
      @cancel="dismiss"
    />
  </AppDialog>
  <ConfirmDialog
    :open="modal === 'delete' || modal === 'deleteMany'"
    :title="t('删除主机')"
    :icon="Trash2"
    :description="
      modal === 'deleteMany'
        ? t('从主机库删除已选的 {0} 台主机？', multiTargets.length)
        : t('从主机库删除「{0}」？', draft.name)
    "
    :confirm-label="t('删除')"
    :busy="busy"
    :error="error"
    @confirm="modal === 'deleteMany' ? confirmDeleteMany() : deleteHost()"
    @close="dismiss"
  />
  <ConfirmDialog
    :open="modal === 'deleteGroup'"
    :title="t('删除分组')"
    :icon="Trash2"
    :description="t('删除分组「{0}」？该分组下的 {1} 台主机将移至「未分组」，不会被删除。', groupTarget, deleteGroupCount)"
    :confirm-label="t('删除')"
    :busy="busy"
    :error="error"
    @confirm="confirmDeleteGroup"
    @close="dismiss"
  />
  <RecentConnections
    :open="modal === 'recent'"
    :recent="recent"
    @connect="reopen"
    @quick="focusQuick"
    @close="dismiss"
  />
  <AppDialog
    :open="modal === 'settings'"
    :title="t('设置')"
    :icon="Settings2"
    :width="740"
    flush
    :busy="busy"
    @close="closeSettings"
  >
    <Preferences
      v-if="profile"
      v-model:auto-reconnect="autoReconnect"
      :profile="profile"
      :hosts="hosts ?? []"
      :updates="updates"
      :saving="exit.impact.value.blocked"
      @install="exit.request('update')"
    >
      <ConfigurationTransfer
        v-model:busy="busy"
        :hosts="hosts"
        :groups="groups"
        @imported="imported"
        @import-ssh="sshImportOpen = true"
        @reset="onReset"
      />
    </Preferences>
    <p v-else class="loading-prefs">{{ initError || t('正在读取配置…') }}</p>
  </AppDialog>
  <SSHConfigImportDialog
    :open="sshImportOpen"
    :groups="groups"
    @close="sshImportOpen = false"
    @imported="onSshImported"
  />
  <SessionPresetsDialog
    :open="presetsOpen"
    :tabs="tabs"
    :hosts="hosts ?? []"
    @close="presetsOpen = false"
    @restore="restorePreset($event, hosts ?? [])"
  />
  <BroadcastDialog />
  <CommandPalette
    :open="paletteOpen"
    :tabs="tabs"
    :active-tab="active"
    :hosts="hosts ?? []"
    :active-terminal-connected="activeTerminalConnected"
    :active-terminal-can-forward="activeTerminalCanForward"
    @close="paletteOpen = false"
    @select-tab="selectTab"
    @connect-host="openHost"
    @open-sftp="files"
    @open-local="openLocal()"
    @new-host="show('editor')"
    @toggle-sidebar="sidebar = !sidebar"
    @open-home="selectTab(0)"
    @open-settings="(page) => (page ? openSettingsSection(parseSettingsPage(page) ?? 'general') : show('settings'))"
    @open-presets="presetsOpen = true"
    @open-import-ssh="sshImportOpen = true"
    @restore-preset="restorePreset($event, hosts ?? [])"
    @terminal-search="activeTab && paneRefs.get(activeTab.key)?.search?.()"
    @terminal-snippets="activeTab && paneRefs.get(activeTab.key)?.openSnippets?.()"
    @terminal-broadcast="activeTab && broadcast.openDialog(activeTab.key)"
    @terminal-toggle-sftp="activeTab && paneRefs.get(activeTab.key)?.toggleSftp?.()"
    @terminal-forwards="activeTab && paneRefs.get(activeTab.key)?.openForwards?.()"
    @run-snippet="(text, exec) => activeTab && paneRefs.get(activeTab.key)?.pasteSnippet?.(text, exec)"
  />
  <ExitDialog :exit="exit" :version="updates.offered.value" />
  <TextContextMenu />
  <AppToaster />
</template>
