<script setup lang="ts">
import { refreshLanguage, t } from './i18n.ts'
import { refreshBindings } from './shortcuts'
import { refreshTerminalPreferences } from './terminal/preferences'
import { refreshTerminalHighlights } from './terminal/highlights'
import { refreshServerMonitor } from './terminal/monitor'
import { loadLocalShells, refreshLocalShell } from './terminal/shells'
import { refreshSessionPresets } from './workspace/presets'
import type { Backup, ResetScope } from './configuration'
import { computed, defineAsyncComponent, nextTick, onMounted, shallowRef, useTemplateRef, watch } from 'vue'
import { FolderInput, FolderPlus, Pencil, Server, Settings2, Trash2 } from 'lucide-vue-next'
import { refreshTheme } from './appearance'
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
import AppDialog from './components/ui/AppDialog.vue'
import AppToaster from './components/ui/AppToaster.vue'
import ConfirmDialog from './components/ui/ConfirmDialog.vue'
import ResizeHandle from './components/ui/ResizeHandle.vue'
import TextContextMenu from './components/ui/TextContextMenu.vue'
import { toast } from './toast'
import { useHosts } from './composables/useHosts'
import { useSidebar } from './composables/useSidebar'
import { useRecentConnections } from './composables/useRecentConnections'
import { useTabs } from './composables/useTabs'
import { useAppDialogs } from './composables/useAppDialogs'
import { useAppLifecycle } from './composables/useAppLifecycle'
import { useAppShortcuts } from './composables/useAppShortcuts'
import { discardOpenDrafts, refreshDraftRecovery } from './composables/useDraftRecovery'
import { refreshConfirmCloseTab } from './composables/useTabActions'
import { provideBroadcast } from './composables/useBroadcast'
import { provideHostStatus } from './composables/useHostStatus'
import { groupTabsByHost } from './hosts/sessions'
import { Hosts, Sessions, type Host } from './desktop'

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
  chooseProject,
  openProject,
  openProjectForHost,
  openRemoteFile,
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
const panes = useTemplateRef('panes')
const { sidebar, width, minWidth, maxWidth, preview, setWidth } = useSidebar()
const autoReconnect = shallowRef(localStorage.getItem('autoReconnect') === 'true')
const activeTab = computed(() => tabs.value.find((t) => t.key === active.value))
const selected = computed(() => activeTab.value?.host?.id)
const hostSessions = computed(() =>
  groupTabsByHost(
    tabs.value.map((tab) => ({
      key: tab.key,
      kind: tab.kind,
      host: tab.host,
      title: tab.title,
      panes: tab.kind === 'terminal' ? tab.layout.terminalCount : 1,
      projectRoot: tab.kind === 'project' ? tab.project.root : undefined,
    })),
    active.value,
  ),
)
const broadcast = provideBroadcast()
const hostStatus = provideHostStatus()
const sshImportOpen = shallowRef(false)
const presetsOpen = shallowRef(false)
const {
  modal,
  draft,
  groupTarget,
  show,
  openRenameGroup,
  openDeleteGroup,
  dismiss,
  saveHost,
  saveGroup,
  confirmDeleteGroup,
  toggleFavorite,
  deleteHost,
} = useAppDialogs(hostStore, library, sidebar)
const deleteGroupCount = computed(
  () => hosts.value?.filter((host) => host.group === groupTarget.value).length ?? 0,
)
const { profile, mode, initError, loadProfile, updates, exit } = useAppLifecycle(
  tabs,
  busy,
  () => !!modal.value || broadcast.dialogOpen.value || sshImportOpen.value || presetsOpen.value,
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
  if (switched) void nextTick(() => panes.value?.find((pane) => pane?.$props.active)?.focus())
}

function selectTab(key: number) {
  if (key && key === active.value) panes.value?.find((pane) => pane?.$props.active)?.focus()
  active.value = key
}

watch(hosts, (items) => {
  if (items) syncHosts(items)
})

watch(activeTab, (tab) => {
  const hostId = tab?.host?.id
  if (!hostId || !sidebar.value) return
  const live = hosts.value?.find((item) => item.id === hostId)
  library.value?.revealHost(hostId, live?.group ?? tab.host?.group ?? '')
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
  () => !!modal.value || !!exit.pending.value || broadcast.dialogOpen.value || sshImportOpen.value || presetsOpen.value,
  {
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
onMounted(async () => {
  void loadLocalShells(() => Sessions.LocalShells())
  void loadCredentialEncryption()
  void loadGlobalProxy()
  void loadProxyNodes()
  void loadSystemProxy()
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
      @rename="rename"
      @files="files"
      @project="chooseProject"
      @move="move"
      @close="close"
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
        @connect="openHost($event, false)"
        @new-session="openHost($event, true)"
        @files="files"
        @project="chooseProject"
        @create="show('editor', $event)"
        @create-group="show('group')"
        @rename-group="openRenameGroup"
        @delete-group="openDeleteGroup"
        @reorder-groups="reorderGroups"
        @reorder-hosts="reorderHosts"
        @move="show('group', $event)"
        @edit="show('editor', $event)"
        @remove="show('delete', $event)"
        @favorite="toggleFavorite"
        @import-ssh="sshImportOpen = true"
        @settings="show('settings')"
        @reload="load"
      />
      <ResizeHandle
        v-if="sidebar"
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
            ref="panes"
            :host="tab.host"
            :file="tab.file"
            :connection="tab.connection"
            :active="active === tab.key"
            @edits="tab.activity.edits = $event"
            @transfers="tab.activity.transfers = $event"
            @open-sftp="(h, p) => openSftpAt(h, p, tab.key)"
          />
          <SftpWorkspace
            v-else-if="tab.kind !== 'terminal'"
            ref="panes"
            :project="tab.kind === 'project' ? tab.project : undefined"
            :host="tab.host"
            :hosts="hosts ?? []"
            :initial-path="tab.kind === 'sftp' ? tab.initialPath : undefined"
            :sync-path="tab.kind === 'sftp' ? tab.syncPath : undefined"
            :active="active === tab.key"
            @choose="setTarget(tab.key, $event)"
            @edits="tab.activity.edits = $event"
            @transfers="tab.activity.transfers = $event"
            @project="openProject(tab.key, $event)"
            @open-editor="(h, f, c) => openRemoteFile(h, f, c, tab.key)"
            @open-terminal="(h, p) => openTerminalAt(h, p, tab.key)"
            @navigate="tab.kind === 'sftp' && setSftpPath(tab.key, $event)"
          />
          <TerminalWorkspace
            v-else
            ref="panes"
            :tab-key="tab.key"
            :title="tab.title"
            :layout="tab.layout"
            :host="tab.host"
            :shell="tab.shell"
            :initial-path="tab.initialPath"
            :skip-forwards="tab.skipForwards"
            :auto-reconnect="autoReconnect"
            :active="active === tab.key"
            @connected="recent.record"
            @open-sftp="(h, p) => openSftpAt(h, p, tab.key)"
            @open-project="chooseProject"
            @open-project-direct="(h, p) => openProjectForHost(h, p, tab.key)"
            @open-editor="(h, f, c) => openRemoteFile(h, f, c, tab.key)"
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
    :open="modal === 'group' || modal === 'renameGroup'"
    :title="modal === 'renameGroup' ? t('重命名分组') : draft.id ? t('移动到分组') : t('新建分组')"
    :icon="modal === 'renameGroup' ? Pencil : draft.id ? FolderInput : FolderPlus"
    :busy="busy"
    :error="error"
    @close="dismiss"
  >
    <GroupEditor
      :host="draft"
      :renaming="modal === 'renameGroup' ? groupTarget : undefined"
      :groups="groups"
      :busy="busy"
      @save="saveGroup"
      @cancel="dismiss"
    />
  </AppDialog>
  <ConfirmDialog
    :open="modal === 'delete'"
    :title="t('删除主机')"
    :icon="Trash2"
    :description="t('从主机库删除「{0}」？', draft.name)"
    :confirm-label="t('删除')"
    :busy="busy"
    :error="error"
    @confirm="deleteHost"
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
    @close="dismiss"
  >
    <Preferences
      v-if="profile"
      v-model:auto-reconnect="autoReconnect"
      :profile="profile"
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
  <ExitDialog :exit="exit" :version="updates.offered.value" />
  <TextContextMenu />
  <AppToaster />
</template>
