<script setup lang="ts">
import { t } from '../i18n.ts'
import { matchShortcut, shortcutHint } from '../shortcuts'
import {
  computed,
  inject,
  nextTick,
  onBeforeUnmount,
  onMounted,
  shallowRef,
  useTemplateRef,
  watch,
  watchEffect,
} from 'vue'
import {
  ArrowLeft,
  ArrowRight,
  ArrowUp,
  FolderCode,
  FolderOpen,
  HardDrive,
  House,
  ListTree,
  Monitor,
  RefreshCw,
  Server,
  X,
} from 'lucide-vue-next'
import { Sessions, type Directory, type Entry, type Host } from '../desktop'
import type { Project } from '../composables/sftpConnection'
import { childPath, useDirectory } from '../composables/useDirectory'
import { openTarget, type FileAction, type FileEdit, type OpenItem, type OpenTarget } from '../composables/fileActions'
import type { TextTarget } from '../composables/useRemoteText'
import { transferKey } from '../composables/useTransfers'
import { formatTarget } from '../composables/useHosts'
import AppTooltip from './ui/AppTooltip.vue'
import DirectoryList from './DirectoryList.vue'
import ProjectPath from './ProjectPath.vue'
import type { ProjectFiles } from '../composables/useProjectFiles'
import ProjectEditor from './ProjectEditor.vue'
import ProjectGit from './ProjectGit.vue'
import ProjectSearch from './ProjectSearch.vue'
import ProjectTree from './ProjectTree.vue'
import ResizeHandle from './ui/ResizeHandle.vue'
import FileChangeDialog from './FileChangeDialog.vue'
import OpenWithDialog from './OpenWithDialog.vue'

const {
  remote,
  initialPath = '',
  project,
  projectWidth = 0,
  files,
  active = false,
} = defineProps<{
  remote?: { host: Host; id: string }
  initialPath?: string
  project?: Project
  projectWidth?: number
  files?: ProjectFiles
  active?: boolean
}>()
const emit = defineEmits<{
  navigate: [path: string]
  editText: [target: TextTarget]
  project: [directory: Directory]
}>()
const projectRoot = project?.root
const editor = useTemplateRef('editor')
function revealMatch() {
  compactTree.value = false
  void nextTick(() => editor.value?.focus())
}
const offline = computed(() => !!files && !remote?.id)
const selectedFile = computed(() => files?.selected.value)
const label = computed(() => (projectRoot ? t('项目') : remote ? t('远程') : t('本地')))
const editingPath = shallowRef(false)
const input = useTemplateRef('input')
const address = shallowRef(initialPath)
const displayedAddress = computed({
  get: () => !remote && address.value === '此电脑' ? t('此电脑') : address.value,
  set: (value: string) => (address.value = value),
})
const {
  current,
  loading,
  error,
  canBack,
  canForward,
  inspect,
  navigate,
  back,
  forward,
  up,
  refresh,
  retry,
  suspend,
} = useDirectory(
  (path) => (remote ? Sessions.RemoteDirectory(remote.id, path) : Sessions.LocalDirectory(path)),
  projectRoot,
  project?.takeInitial?.(),
)

const compact = computed(() => projectWidth < 520)
const wideTree = shallowRef(true)
const compactTree = shallowRef(false)
const showTree = computed(
  () => !!projectRoot && !offline.value && (compact.value ? compactTree.value : wideTree.value),
)
const treeLabel = computed(() => (showTree.value ? t('隐藏项目文件树') : t('显示项目文件树')))
const treeSize = shallowRef<number>()
const preview = shallowRef<number>()
const maxTreeWidth = computed(() => Math.min(420, projectWidth - 304))
const treeWidth = computed(() => Math.min(maxTreeWidth.value, preview.value ?? treeSize.value ?? 232))

function toggleTree() {
  if (compact.value) compactTree.value = !compactTree.value
  else wideTree.value = !wideTree.value
}

const transfers = inject(transferKey)!
const list = useTemplateRef('list')
const edit = shallowRef<FileEdit>()
const external = shallowRef<OpenTarget>()
function openWith(path: string | undefined, item: OpenItem) {
  if (!path || loading.value || edit.value || external.value || transfers.busy.value || files?.saving.value) return
  external.value = openTarget(path, item, remote?.id)
}

function beginEdit(action: FileAction, items: Entry[], index: number) {
  if (!current.value || loading.value || error.value || transfers.busy.value || edit.value) return
  transfers.dismiss()
  edit.value = { action, path: current.value.path, session: remote?.id, items, index }
}

async function changed(name: string) {
  const original = edit.value
  edit.value = undefined
  if (!original || original.path !== current.value?.path) return
  const before = current.value
  await refresh()
  await nextTick()
  if (current.value !== before && current.value?.path === original.path) {
    list.value?.reveal(name, original.index)
  }
}

watchEffect(() => {
  if (!current.value) return
  const pane = { path: current.value.path, blocked: loading.value || !!error.value, refresh }
  if (remote) transfers.remote.value = { ...pane, id: remote.id }
  else transfers.local.value = pane
})
onBeforeUnmount(() => {
  if (remote) transfers.remote.value = undefined
  else transfers.local.value = undefined
})

const controls = computed(() => [
  { icon: ArrowLeft, text: t('后退'), command: 'back' as const, run: back, disabled: !canBack.value },
  { icon: ArrowRight, text: t('前进'), command: 'forward' as const, run: forward, disabled: !canForward.value },
  { icon: ArrowUp, text: t('上一级'), command: 'up' as const, run: up, disabled: !current.value?.parent },
  ...(!remote
    ? [
        {
          icon: HardDrive,
          text: t('此电脑'),
          run: () => navigate('此电脑'),
          disabled: current.value?.path === '此电脑',
        },
      ]
    : []),
  ...(projectRoot ? [] : [{ icon: House, text: t('主目录'), run: () => navigate('') }]),
  { icon: RefreshCw, text: t('刷新'), command: 'refresh' as const, run: refresh, disabled: loading.value },
])

function navigateByKey(event: KeyboardEvent) {
  const command = matchShortcut(event, 'back', 'forward', 'up', 'refresh', 'address')
  if (!command) return
  event.preventDefault()
  if (event.repeat || offline.value) return
  if (command === 'address') return void focusAddress()
  const control = controls.value.find((item) => 'command' in item && item.command === command)
  if (control && !control.disabled) void control.run()
}

const canOpenProject = computed(
  () =>
    remote &&
    !projectRoot &&
    !!current.value &&
    !loading.value &&
    !error.value &&
    !edit.value &&
    address.value === current.value.path,
)

function openProject(entry?: Entry) {
  if (!current.value || !canOpenProject.value) return
  if (!entry) return emit('project', current.value)
  void inspect(childPath(current.value.path, entry, true), (dir) => emit('project', dir))
}

function editText(path: string, name: string) {
  if (remote?.id && !loading.value && !error.value && !edit.value && !transfers.busy.value) {
    compactTree.value = false
    emit('editText', { session: remote.id, path, name })
    void nextTick(() => editor.value?.focus())
  }
}

function browse(path: string) {
  files?.select()
  compactTree.value = false
  void navigate(path)
}

function open(entry: Entry) {
  if (remote && current.value && entry.kind === 'file') {
    return editText(current.value.path, entry.name)
  }
  if (current.value) browse(childPath(current.value.path, entry, !!remote))
}
function reset() {
  editingPath.value = false
  address.value = current.value?.path ?? projectRoot ?? ''
  if (current.value) error.value = ''
}
function submit() {
  if (!address.value) return reset()
  browse(address.value)
}
async function focusAddress() {
  editingPath.value = true
  await nextTick()
  input.value?.focus()
  input.value?.select()
}

watch(selectedFile, (file, previous) => {
  if (
    !file &&
    previous &&
    !files?.tabs.value.length &&
    active &&
    !offline.value &&
    previous.path === current.value?.path
  ) {
    void nextTick(() => list.value?.reveal(previous.name, -1))
  }
})
watch(
  () => remote?.id,
  (id) => {
    if (external.value?.session !== id) external.value = undefined
    if (!files) return
    if (!id) {
      suspend()
      compactTree.value = false
      editingPath.value = false
      edit.value = undefined
    } else void refresh()
  },
)
watch(current, (dir, previous) => {
  if (!dir) return
  if (previous && dir.path !== previous.path) {
    files?.select()
    compactTree.value = false
  }
  editingPath.value = false
  address.value = dir.path
  emit('navigate', dir.path)
})
onMounted(() => {
  if (!current.value) void navigate(initialPath)
})
</script>

<template>
  <section
    class="directory"
    :aria-label="t('{0}目录', label)"
    :aria-busy="loading"
    @keydown.capture="editor?.shortcut($event)"
    @keydown="navigateByKey"
  >
    <div class="toolbar">
      <AppTooltip
        :text="remote ? remote.host.name + '\n' + formatTarget(remote.host) : t('本地')"
        :disabled="!remote"
      >
        <h2>
          <component :is="remote ? Server : Monitor" />
          <span class="truncate">{{ remote?.host.name ?? t('本地') }}</span>
        </h2>
      </AppTooltip>
      <ProjectGit
        v-if="files && projectRoot"
        :active="active"
        :root="projectRoot"
        :files="files"
        :session="remote?.id ?? ''"
        @edit="editText"
      />
      <ProjectSearch
        v-if="files && projectRoot"
        :active="active"
        :root="projectRoot"
        :files="files"
        :session="remote?.id ?? ''"
        @reveal="revealMatch"
        @edit="(id, text) => editor?.replace(id, text)"
      />
      <slot v-if="offline" name="offline" />
      <template v-else>
        <AppTooltip v-if="projectRoot" :text="treeLabel">
          <button class="icon-btn" :aria-label="treeLabel" :aria-pressed="showTree" @click="toggleTree">
            <ListTree />
          </button>
        </AppTooltip>
        <AppTooltip v-if="remote && projectRoot === undefined" :text="t('以工作区打开当前目录')">
          <button
            class="icon-btn"
            :aria-label="t('以工作区打开当前目录')"
            :disabled="!canOpenProject"
            @click="openProject()"
          >
            <FolderCode />
          </button>
        </AppTooltip>
        <AppTooltip
          v-for="control in controls"
          :key="control.text"
          :text="'command' in control && control.command ? shortcutHint(control.command, control.text) : control.text"
        >
          <button
            class="icon-btn"
            :aria-label="label + control.text"
            :disabled="control.disabled"
            @click="control.run()"
          >
            <component :is="control.icon" :class="{ spinning: loading && control.icon === RefreshCw }" />
          </button>
        </AppTooltip>
      </template>
    </div>
    <ProjectPath
      v-if="projectRoot && !editingPath && !offline"
      class="path"
      :root="projectRoot"
      :path="current?.path ?? initialPath"
      @navigate="browse"
      @edit="focusAddress"
    />
    <form v-else-if="!offline" class="form path" @submit.prevent="submit">
      <FolderOpen />
      <input
        ref="input"
        v-model="displayedAddress"
        :aria-label="t('{0}路径', label)"
        autocomplete="off"
        spellcheck="false"
        :placeholder="loading ? t('正在读取…') : t('输入目录路径')"
        @focus="input?.select()"
        @blur="projectRoot && address === current?.path && (editingPath = false)"
        @keydown.esc.prevent="reset"
      />
      <AppTooltip v-if="address && address !== current?.path" :text="t('前往目录')">
        <button class="icon-btn" type="submit" :aria-label="t('前往{0}目录', label)"><ArrowRight /></button>
      </AppTooltip>
    </form>
    <div v-if="error && !offline" class="failure" role="alert">
      <p class="warning">{{ error }}</p>
      <button class="link" @click="retry">{{ t('重试') }}</button>
      <AppTooltip v-if="current" :text="t('收起提示')">
        <button class="icon-btn" :aria-label="t('收起提示')" @click="reset"><X /></button>
      </AppTooltip>
    </div>
    <div v-if="current" class="directory-body">
      <ProjectTree
        v-if="projectRoot && remote?.id"
        :selected-file="selectedFile?.fullPath"
        v-show="showTree"
        :root="projectRoot"
        :current="current"
        :session="remote.id"
        :visible="showTree"
        :style="{ width: compact ? '100%' : treeWidth + 'px' }"
        @navigate="browse"
        :blocked="loading || transfers.busy.value || !!files?.saving.value"
        @edit="editText"
        @open-with="openWith"
      />
      <ResizeHandle
        v-if="showTree && !compact"
        :aria-label="t('调整项目文件树宽度')"
        :size="treeWidth"
        :min="184"
        :max="maxTreeWidth"
        @preview="preview = $event"
        @change="treeSize = $event"
      />
      <div class="directory-main" v-show="!compact || !showTree">
        <ProjectEditor
          v-if="files && projectRoot && files.tabs.value.length"
          ref="editor"
          :root="projectRoot"
          :session="remote?.id ?? ''"
          :files="files"
          :active="active && (!compact || !showTree)"
          :blocked="loading || transfers.busy.value || files.saving.value"
          @open-with="openWith"
        />
        <DirectoryList
          v-show="!selectedFile && !offline"
          ref="list"
          :directory="current"
          :label="label"
          :loading="loading"
          :remote="!!remote"
          :blocked="!!error || !!edit || !!files?.saving.value"
          @open-with="openWith(current?.path, $event)"
          :project-root="projectRoot"
          :can-open-project="!!canOpenProject"
          @project="openProject"
          @open="open"
          @edit="beginEdit"
        />
      </div>
    </div>
    <p v-else-if="loading" class="loading" role="status">{{ t('正在读取…') }}</p>
    <OpenWithDialog :target="external" @close="external = undefined" />
    <FileChangeDialog :edit="edit" @close="edit = undefined" @changed="changed" @refresh="refresh" />
  </section>
</template>

<style scoped>
.directory {
  container-type: size;
  min-width: 0;
  min-height: 0;
  display: flex;
  flex-direction: column;
  padding-top: 14px;
  position: relative;
}
.directory-main {
  min-width: 0;
  flex-direction: column;
}
.directory-main,
.directory-body {
  display: flex;
  flex: 1;
  min-height: 0;
}
.toolbar button[aria-pressed='true'] {
  color: var(--accent);
  background: var(--accent-soft);
}
.toolbar,
.toolbar h2,
.failure {
  display: flex;
  align-items: center;
  min-width: 0;
}
.toolbar,
.path,
.failure {
  flex: none;
  margin-inline: 14px;
}
.toolbar h2 {
  margin-right: auto;
  padding-right: 8px;
  font-weight: 600;
  gap: 8px;
}
h2 svg {
  color: var(--accent);
}
.path {
  position: relative;
  margin-block: 10px;
}
.path input {
  background: var(--quick);
  border-color: var(--search-border);
  font-size: 13px;
  padding-inline: 36px;
  text-overflow: ellipsis;
}
.path input:focus {
  text-overflow: clip;
  border-color: var(--accent);
}
.path > svg {
  pointer-events: none;
  position: absolute;
  top: 10px;
  left: 12px;
  color: var(--muted);
}
.path:focus-within > svg,
.path button {
  color: var(--accent);
}
.path button {
  position: absolute;
  top: 4px;
  right: 4px;
}
.failure {
  gap: 6px;
  margin-bottom: 8px;
  font-size: 13px;
}
.failure p {
  margin-right: auto;
}
.failure button {
  flex: none;
}
.loading {
  position: absolute;
  bottom: 0;
  right: 14px;
  padding: 8px;
  color: var(--muted);
  font-size: 12px;
  background: var(--canvas);
}
@container (width < 284px) {
  .toolbar {
    margin-inline: 10px;
  }
  .toolbar h2 {
    gap: 4px;
    padding-right: 2px;
  }
}
@container (width < 488px) and (height < 600px) {
  .directory {
    padding-top: 5px;
  }
}
@container (height < 300px) {
  .path {
    margin-block: 4px;
  }
  .failure {
    margin-bottom: 2px;
  }
}
@media (prefers-reduced-motion: no-preference) {
  .spinning {
    animation: spin 900ms linear infinite;
  }
  @keyframes spin {
    to {
      rotate: 1turn;
    }
  }
}
</style>
