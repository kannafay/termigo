<script setup lang="ts">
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
import TitleBar from './components/TitleBar.vue'
import HostLibrary from './components/HostLibrary.vue'
import HomeView from './components/HomeView.vue'
import HostEditor from './components/HostEditor.vue'
import Preferences from './components/Preferences.vue'
import AppDialog from './components/ui/AppDialog.vue'
import ConfirmDialog from './components/ui/ConfirmDialog.vue'
import { emptyHost, useHosts } from './composables/useHosts'
import { useTabs } from './composables/useTabs'
import { Config, message, type Host, type Profile } from './desktop'

type Modal = 'editor' | 'delete' | 'settings'
const TerminalPane = defineAsyncComponent(() => import('./components/TerminalPane.vue'))
const { active, tabs, open, close } = useTabs()
const { hosts, load, save, remove, groups, busy, error } = useHosts()
const home = useTemplateRef('home')
const library = useTemplateRef('library')
const panes = useTemplateRef('panes')
const profile = shallowRef<Profile>()
const initError = shallowRef('')
const modal = shallowRef<Modal>()
const draft = shallowRef<Host>(emptyHost())
const sidebar = shallowRef(localStorage.getItem('sidebar') !== 'hidden')
const fontSize = shallowRef(Math.min(24, Math.max(11, Number(localStorage.getItem('fontSize')) || 15)))
const selected = computed(() => tabs.value.find((t) => t.key === active.value)?.host?.id)
const mode = computed(() => (profile.value ? (profile.value.portable ? '便携版' : '标准版') : ''))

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

async function saveHost(item: Host) {
  if (await save(item)) {
    sidebar.value = true
    library.value?.resetFilters()
    dismiss()
  }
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
  if (modal.value || e.isComposing || !e.ctrlKey || e.altKey || e.metaKey || e.shiftKey) return
  if (e.target instanceof Element && e.target.closest('.pane, [role="menu"]')) return
  switch (e.code) {
    case 'KeyT':
      if (!e.repeat) open(null)
      break
    case 'KeyN':
      if (active.value) show('editor')
      else home.value?.create()
      break
    case 'KeyB':
      if (!e.repeat) sidebar.value = !sidebar.value
      break
    case 'KeyF':
      sidebar.value = true
      void nextTick(() => library.value?.focus())
      break
    case 'KeyK':
      active.value = 0
      void nextTick(() => home.value?.focus())
      break
    case 'Comma':
      show('settings')
      break
    default:
      return
  }
  e.preventDefault()
  e.stopPropagation()
}
watch(sidebar, (value) => localStorage.setItem('sidebar', value ? 'visible' : 'hidden'))
watch(fontSize, (value) => localStorage.setItem('fontSize', String(value)))
onMounted(async () => {
  window.addEventListener('keydown', shortcuts, true)
  try {
    profile.value = await Config.Current()
  } catch (e) {
    initError.value = message(e)
  }
  await load()
})
onBeforeUnmount(() => window.removeEventListener('keydown', shortcuts, true))
</script>

<template>
  <TitleBar
    :tabs="tabs"
    :active="active"
    :sidebar="sidebar"
    @select="selectTab"
    @local="open(null)"
    @close="close"
    @toggle="sidebar = !sidebar"
  />
  <div class="workspace">
    <HostLibrary
      ref="library"
      :inert="!sidebar"
      :hosts="hosts"
      :selected="selected"
      :mode="mode"
      :error="!modal ? error : ''"
      @connect="open"
      @create="show('editor')"
      @edit="show('editor', $event)"
      @remove="show('delete', $event)"
      @favorite="toggleFavorite"
      @settings="show('settings')"
      @reload="load"
    />
    <main>
      <HomeView
        v-show="!active"
        ref="home"
        @connect="open"
        @local="open(null)"
        @create="show('editor', $event)"
      />
      <TerminalPane
        v-for="tab in tabs"
        ref="panes"
        v-show="active === tab.key"
        :key="tab.key"
        :host="tab.host"
        :size="fontSize"
        :active="active === tab.key"
        @close="close(tab.key)"
      />
    </main>
  </div>
  <AppDialog
    :open="modal === 'editor'"
    :title="draft.id ? '编辑主机' : '新建主机'"
    :busy="busy"
    :error="error"
    @close="dismiss"
  >
    <HostEditor :initial="draft" :groups="groups" :busy="busy" @save="saveHost" @cancel="dismiss" />
  </AppDialog>
  <ConfirmDialog
    :open="modal === 'delete'"
    title="删除主机"
    :description="'从主机库删除「' + draft.name + '」？'"
    confirm-label="删除"
    :busy="busy"
    :error="error"
    @confirm="deleteHost"
    @close="dismiss"
  />
  <AppDialog :open="modal === 'settings'" title="设置" @close="dismiss">
    <Preferences v-if="profile" v-model:size="fontSize" :profile="profile" />
    <p v-else>{{ initError || '正在读取配置…' }}</p>
  </AppDialog>
</template>
