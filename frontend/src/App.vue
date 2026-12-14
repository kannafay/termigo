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
import { X } from 'lucide-vue-next'
import { DialogRoot, DialogPortal, DialogOverlay, DialogContent, DialogTitle, DialogClose } from 'reka-ui'
import TitleBar from './components/TitleBar.vue'
import HostLibrary from './components/HostLibrary.vue'
import HomeView from './components/HomeView.vue'
import HostEditor from './components/HostEditor.vue'
import Preferences from './components/Preferences.vue'
import { emptyHost, useHosts } from './composables/useHosts'
import { useTabs } from './composables/useTabs'
import { Config, message, type Host, type Profile } from './desktop'

type Modal = 'editor' | 'delete' | 'settings'
const TerminalPane = defineAsyncComponent(() => import('./components/TerminalPane.vue'))
const { active, tabs, open, close } = useTabs()
const { hosts, load, save, remove, groups, busy, error } = useHosts()
const home = useTemplateRef('home')
const library = useTemplateRef('library')
const profile = shallowRef<Profile>()
const initError = shallowRef('')
const modal = shallowRef<Modal>()
const draft = shallowRef<Host>(emptyHost())
const sidebar = shallowRef(localStorage.getItem('sidebar') !== 'hidden')
const fontSize = shallowRef(Math.min(24, Math.max(11, Number(localStorage.getItem('fontSize')) || 15)))
const selected = computed(() => tabs.value.find((t) => t.key === active.value)?.host?.id)
const mode = computed(() => (profile.value ? (profile.value.portable ? '便携版' : '标准版') : ''))
const title = computed(() => {
  if (modal.value === 'settings') return '设置'
  if (modal.value === 'delete') return '删除主机'
  return draft.value.id ? '编辑主机' : '新建主机'
})

function show(dialog: Modal, item: Host = emptyHost()) {
  if (busy.value) return
  error.value = ''
  draft.value = item
  modal.value = dialog
}

async function saveHost(item: Host) {
  if (await save(item)) {
    sidebar.value = true
    library.value?.resetFilters()
    modal.value = undefined
  }
}
async function deleteHost() {
  if (await remove(draft.value.id)) modal.value = undefined
}
function shortcuts(e: KeyboardEvent) {
  if (modal.value || !e.ctrlKey || e.altKey || e.metaKey || e.shiftKey) return
  if (active.value && (e.target as Element)?.closest('.pane')) return
  switch (e.code) {
    case 'KeyT':
      open(null)
      break
    case 'KeyN':
      show('editor')
      break
    case 'KeyB':
      sidebar.value = !sidebar.value
      break
    case 'KeyF':
      sidebar.value = true
      void nextTick(() => library.value?.focus())
      break
    case 'KeyK':
      home.value?.focus()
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
    @select="active = $event"
    @local="open(null)"
    @close="close"
    @toggle="sidebar = !sidebar"
  />
  <div class="workspace">
    <HostLibrary
      v-show="sidebar"
      ref="library"
      :hosts="hosts"
      :selected="selected"
      :mode="mode"
      :error="!modal ? error : ''"
      @connect="open"
      @create="show('editor')"
      @edit="show('editor', $event)"
      @remove="show('delete', $event)"
      @favorite="save({ ...$event, favorite: !$event.favorite })"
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
        v-show="active === tab.key"
        :key="tab.key"
        :host="tab.host"
        :size="fontSize"
        :active="active === tab.key"
        @close="close(tab.key)"
      />
    </main>
  </div>
  <DialogRoot
    :open="!!modal"
    @update:open="
      (value) => {
        if (!value && !busy) modal = undefined
      }
    "
  >
    <DialogPortal>
      <DialogOverlay class="veil" />
      <DialogContent class="dialog" :aria-describedby="undefined">
        <div class="mb-5 flex items-center justify-between">
          <DialogTitle class="text-[17px] font-semibold">{{ title }}</DialogTitle>
          <DialogClose class="icon-btn" aria-label="关闭"><X /></DialogClose>
        </div>
        <HostEditor
          v-if="modal === 'editor'"
          :initial="draft"
          :groups="groups"
          :busy="busy"
          @save="saveHost"
          @cancel="modal = undefined"
        />
        <template v-else-if="modal === 'delete'">
          <p class="break-all text-sm">从主机库删除「{{ draft.name }}」？</p>
          <div class="actions">
            <DialogClose class="button">取消</DialogClose>
            <button class="button delete" :disabled="busy" @click="deleteHost">删除</button>
          </div>
        </template>
        <Preferences v-else-if="profile" v-model:size="fontSize" :profile="profile" />
        <p v-else>{{ initError || '正在读取配置…' }}</p>
        <p v-if="error" class="warning mt-3" role="alert">{{ error }}</p>
      </DialogContent>
    </DialogPortal>
  </DialogRoot>
</template>
