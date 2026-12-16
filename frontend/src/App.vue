<script setup lang="ts">
import { refreshLanguage, t } from './i18n.ts'
import { matchShortcut, refreshBindings } from './shortcuts'
import { refreshTerminalPreferences } from './terminal/preferences'
import type { Backup } from './configuration'
import {
  computed,
  defineAsyncComponent,
  nextTick,
  onBeforeUnmount,
  onMounted,
  shallowRef,
  useTemplateRef,
  watch,
} from 'vue'
import { Application, Events, Window } from '@wailsio/runtime'
import { FolderInput, FolderPlus, Pencil, Power, RotateCw, Server, Settings2, Trash2 } from 'lucide-vue-next'
import { activeTheme, refreshTheme, themeColor } from './appearance'
import TitleBar from './components/TitleBar.vue'
import HostLibrary from './components/HostLibrary.vue'
import HomeView from './components/HomeView.vue'
import HostEditor from './components/HostEditor.vue'
import GroupEditor from './components/GroupEditor.vue'
import Preferences from './components/Preferences.vue'
import ConfigurationTransfer from './components/ConfigurationTransfer.vue'
import RecentConnections from './components/RecentConnections.vue'
import AppDialog from './components/ui/AppDialog.vue'
import ConfirmDialog from './components/ui/ConfirmDialog.vue'
import ResizeHandle from './components/ui/ResizeHandle.vue'
import { emptyHost, useHosts } from './composables/useHosts'
import { useSidebar } from './composables/useSidebar'
import { useRecentConnections } from './composables/useRecentConnections'
import { useTabs } from './composables/useTabs'
import { useExitProtection, type ExitAction } from './composables/useExitProtection'
import { useUpdates } from './composables/useUpdates'
import { Config, Updates, message, type CredentialEdit, type Host, type Profile } from './desktop'

type Modal = 'editor' | 'group' | 'delete' | 'settings' | 'recent'
const TerminalWorkspace = defineAsyncComponent(() => import('./components/TerminalWorkspace.vue'))
const SftpWorkspace = defineAsyncComponent(() => import('./components/SftpWorkspace.vue'))
const {
  active,
  tabs,
  workspaces,
  open,
  files,
  chooseProject,
  openProject,
  setTarget,
  close,
  duplicate,
  move,
} = useTabs()
const { hosts, load, save, remove, groups, createGroup, removeEmptyGroup, restore, busy, error, loadError } =
  useHosts()
const home = useTemplateRef('home')
const recent = useRecentConnections(hosts)
const library = useTemplateRef('library')
const panes = useTemplateRef('panes')
const profile = shallowRef<Profile>()
const initError = shallowRef('')
const modal = shallowRef<Modal>()
const { pending: confirmExit, impact, description, request, confirm } = useExitProtection(
  () => tabs.value,
  () => busy.value,
  () => !!modal.value,
  finish,
)
const updates = useUpdates(Updates, localStorage, () => impact.value.blocked)
const exitTitle = computed(() => {
  if (confirmExit.value === 'update') return t('更新到 v{0}？', updates.offered.value)
  return confirmExit.value === 'quit' ? t('退出 Termigo') : t('重启 Termigo')
})
const exitLabel = computed(() => {
  if (confirmExit.value === 'update') return t('重启并更新')
  return confirmExit.value === 'quit' ? t('退出') : t('重启')
})
onBeforeUnmount(Events.On('wails:updater:download-progress', ({ data }) => updates.progress(data)))
const draft = shallowRef<Host>(emptyHost())
const { sidebar, width, minWidth, maxWidth, preview, setWidth } = useSidebar()
const autoReconnect = shallowRef(localStorage.getItem('autoReconnect') === 'true')
const selected = computed(() => tabs.value.find((t) => t.key === active.value)?.host?.id)
const mode = computed(() => (profile.value ? (profile.value.portable ? t('便携版') : t('标准版')) : ''))

function imported(items: Host[], prefs?: Backup['preferences']) {
  restore(items)
  if (!prefs) return
  refreshTheme()
  refreshLanguage()
  refreshBindings()
  refreshTerminalPreferences()
  sidebar.value = prefs.sidebar !== 'hidden'
  setWidth(prefs.sidebarWidth)
  autoReconnect.value = prefs.autoReconnect
  recent.enabled.value = prefs.rememberConnections
}

function selectTab(key: number) {
  if (key && key === active.value) panes.value?.find((pane) => pane?.$props.active)?.focus()
  active.value = key
}

function show(dialog: Modal, item: Host = emptyHost()) {
  if (busy.value || modal.value) return
  error.value = ''
  draft.value = { ...item }
  modal.value = dialog
}

function dismiss() {
  if (busy.value) return
  error.value = ''
  modal.value = undefined
}

function reopen(host: Host) {
  dismiss()
  open(host)
}

function focusQuick() {
  dismiss()
  void nextTick(() => home.value?.focus())
}

async function saveHost(item: Host, edit?: CredentialEdit) {
  if (await save(item, edit)) {
    sidebar.value = true
    library.value?.reveal(item.group.trim(), item.favorite)
    dismiss()
    await nextTick()
    if (document.activeElement === document.body) library.value?.focus()
  }
}
function saveGroup(name: string) {
  if (draft.value.id) return saveHost({ ...draft.value, group: name })
  if (!createGroup(name)) return
  library.value?.reveal(name)
  dismiss()
}
function forgetGroup(name: string) {
  if (removeEmptyGroup(name)) library.value?.focus()
}
async function toggleFavorite(item: Host) {
  if (!(await save({ ...item, favorite: !item.favorite }))) return
  // Unstarring a host in the favorites view also removes its menu trigger.
  await nextTick()
  if (document.activeElement === document.body) library.value?.focus()
}
async function deleteHost() {
  if (!(await remove(draft.value.id))) return
  dismiss()
  // The menu trigger was removed along with the host.
  await nextTick()
  library.value?.focus()
}
function shortcuts(e: KeyboardEvent) {
  if (modal.value || confirmExit.value) return
  if (
    e.target instanceof Element &&
    e.target.closest('.pane, .project-editor, [role="menu"], [role="dialog"]')
  )
    return
  const command = matchShortcut(e, 'local', 'newHost', 'sidebar', 'findHost', 'quick', 'settings')
  if (!command) return
  e.preventDefault()
  e.stopPropagation()
  if (e.repeat) return
  switch (command) {
    case 'local':
      open(null)
      break
    case 'newHost':
      if (active.value) show('editor')
      else home.value?.create()
      break
    case 'sidebar':
      sidebar.value = !sidebar.value
      break
    case 'findHost':
      sidebar.value = true
      void nextTick(() => library.value?.focus())
      break
    case 'quick':
      active.value = 0
      void nextTick(() => home.value?.focus())
      break
    case 'settings':
      show('settings')
      break
  }
}

function finish(action: ExitAction) {
  if (action === 'update') void updates.install()
  else if (action === 'restart') void Events.Emit('app:restart')
  else void Application.Quit()
}

function requestExit(action: 'quit' | 'restart', sender?: string) {
  if (sender !== 'tray' || updates.phase.value === 'installing') return
  request(action)
  if (confirmExit.value) void Events.Emit('tray:show')
}
onBeforeUnmount(Events.On('tray:restart', ({ sender }) => requestExit('restart', sender)))
onBeforeUnmount(Events.On('tray:quit', ({ sender }) => requestExit('quit', sender)))

// Keep the native area exposed during a WebView resize in sync with the canvas.
watch(
  activeTheme,
  () => {
    const rgb = parseInt(themeColor(getComputedStyle(document.documentElement), 'canvas').slice(1), 16)
    void Window.SetBackgroundColour(rgb >> 16, (rgb >> 8) & 255, rgb & 255, 255).catch(() => {})
  },
  { immediate: true },
)

watch(autoReconnect, (value) => localStorage.setItem('autoReconnect', String(value)))
onMounted(async () => {
  window.addEventListener('keydown', shortcuts, true)
  try {
    profile.value = await Config.Current()
    updates.start(profile.value.version)
  } catch (e) {
    initError.value = message(e)
  }
  await load()
})
onBeforeUnmount(() => window.removeEventListener('keydown', shortcuts, true))
</script>

<template>
  <div class="contents" :style="{ '--rail': width + 'px' }">
    <TitleBar
      :tabs="tabs"
      :active="active"
      :sidebar="sidebar"
      @select="selectTab"
      @local="open(null)"
      @duplicate="duplicate"
      @files="files"
      @project="chooseProject"
      @move="move"
      @close="close"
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
        :mode="mode"
        :update-available="!!updates.offered.value"
        :error="loadError || (!modal ? error : '')"
        @connect="open"
        @files="files"
        @project="chooseProject"
        @create="show('editor', $event)"
        @create-group="show('group')"
        @remove-empty-group="forgetGroup"
        @move="show('group', $event)"
        @edit="show('editor', $event)"
        @remove="show('delete', $event)"
        @favorite="toggleFavorite"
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
          @local="open(null)"
          @recent="show('recent')"
          @create="show('editor', $event)"
        />
        <template v-for="tab in workspaces" :key="tab.key">
          <SftpWorkspace
            v-if="tab.kind !== 'terminal'"
            :project="tab.kind === 'project' ? tab.project : undefined"
            :host="tab.host"
            :hosts="hosts ?? []"
            :active="active === tab.key"
            @choose="setTarget(tab.key, $event)"
            @edits="tab.activity.edits = $event"
            @transfers="tab.activity.transfers = $event"
            @project="openProject(tab.key, $event)"
          />
          <TerminalWorkspace
            v-else
            ref="panes"
            :layout="tab.layout"
            :host="tab.host"
            :skip-forwards="tab.skipForwards"
            :auto-reconnect="autoReconnect"
            :active="active === tab.key"
            @connected="recent.record"
            @close="close(tab.key)"
          />
        </template>
      </main>
    </div>
  </div>
  <AppDialog
    :open="modal === 'editor'"
    :title="draft.id ? t('编辑主机') : t('新建主机')"
    :icon="draft.id ? Pencil : Server"
    :busy="busy"
    @close="dismiss"
  >
    <HostEditor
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
    :open="modal === 'group'"
    :title="draft.id ? t('移动到分组') : t('新建分组')"
    :icon="draft.id ? FolderInput : FolderPlus"
    :busy="busy"
    :error="error"
    @close="dismiss"
  >
    <GroupEditor :host="draft" :groups="groups" :busy="busy" @save="saveGroup" @cancel="dismiss" />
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
  <RecentConnections
    :open="modal === 'recent'"
    :recent="recent"
    @connect="reopen"
    @quick="focusQuick"
    @close="dismiss"
  />
  <AppDialog :open="modal === 'settings'" :title="t('设置')" :icon="Settings2" :width="500" :busy="busy" @close="dismiss">
    <Preferences
      v-if="profile"
      v-model:auto-reconnect="autoReconnect"
      :profile="profile"
      :updates="updates"
      :saving="impact.blocked"
      @install="request('update')"
    >
      <ConfigurationTransfer v-model:busy="busy" :hosts="hosts" :groups="groups" @imported="imported" />
    </Preferences>
    <p v-else>{{ initError || t('正在读取配置…') }}</p>
  </AppDialog>
  <ConfirmDialog
    :open="!!confirmExit"
    :title="exitTitle"
    :icon="confirmExit === 'quit' ? Power : RotateCw"
    :description="description"
    :confirm-label="exitLabel"
    :confirm-disabled="impact.blocked"
    :primary="confirmExit === 'update' && !impact.needsConfirmation"
    @confirm="confirm"
    @close="confirmExit = undefined"
  />
</template>
