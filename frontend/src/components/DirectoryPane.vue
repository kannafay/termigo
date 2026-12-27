<script setup lang="ts">
import { computed, inject, nextTick, onMounted, shallowRef, useTemplateRef, watch } from 'vue'
import { FolderCode, ListTree, Search, SquareTerminal } from 'lucide-vue-next'
import { t } from '../i18n.ts'
import { Sessions, type Directory, type Entry, type Host, type RemoteSearchHit } from '../desktop'
import type { Project } from '../composables/sftpConnection'
import { childPath, useDirectory } from '../composables/useDirectory'
import { useDirectoryActions } from '../composables/useDirectoryActions'
import type { TextTarget } from '../composables/useRemoteText'
import { transferKey } from '../composables/useTransfers'
import AppTooltip from './ui/AppTooltip.vue'
import DirectoryList from './DirectoryList.vue'
import DirectoryNavigation from './DirectoryNavigation.vue'
import type { ProjectFiles } from '../composables/useProjectFiles'
import ProjectEditor from './ProjectEditor.vue'
import ProjectGit from './ProjectGit.vue'
import ProjectSearch from './ProjectSearch.vue'
import ProjectTerminal from './ProjectTerminal.vue'
import ProjectTree from './ProjectTree.vue'
import ResizeHandle from './ui/ResizeHandle.vue'
import FileChangeDialog from './FileChangeDialog.vue'
import FileDiffDialog, { type CompareRequest } from './FileDiffDialog.vue'
import OpenWithDialog from './OpenWithDialog.vue'
import RemoteArchiveDialog from './RemoteArchiveDialog.vue'
import RemoteFileSearch from './RemoteFileSearch.vue'

const {
  remote,
  wslDistro,
  initialPath = '',
  syncPath,
  project,
  projectWidth = 0,
  files,
  active = false,
  embedded = false,
  terminalAction,
} = defineProps<{
  remote?: { host: Host; id: string }
  wslDistro?: string
  initialPath?: string
  syncPath?: { path: string; seq: number }
  project?: Project
  projectWidth?: number
  files?: ProjectFiles
  active?: boolean
  embedded?: boolean
  terminalAction?: 'sync' | 'open'
}>()
const emit = defineEmits<{
  navigate: [path: string]
  editText: [target: TextTarget]
  project: [directory: Directory]
  openTerminal: [path: string]
}>()
const projectRoot = project?.root
const effectiveTerminalAction = computed(() =>
  projectRoot !== undefined ? undefined : (terminalAction ?? (remote ? 'open' : undefined)),
)
const editor = useTemplateRef('editor')
const offline = computed(() => !!files && !remote?.id)
const selectedFile = computed(() => files?.selected.value)
const label = computed(() => (projectRoot ? t('项目') : remote ? t('远程') : t('本地')))
const navigation = useTemplateRef('navigation')
const address = shallowRef(initialPath)
const directory = useDirectory(
  (path) => (remote ? Sessions.RemoteDirectory(remote.id, path) : Sessions.LocalDirectory(path)),
  projectRoot,
  project?.takeInitial?.(),
)
const { current, loading, error, inspect, navigate, refresh, suspend } = directory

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

const terminalMounted = shallowRef(false)
const showTerminal = shallowRef(false)
const terminalHeight = shallowRef(220)
const terminalPreview = shallowRef<number>()
const terminalPanel = useTemplateRef('terminalPanel')
const mainArea = useTemplateRef('mainArea')
const maxTerminalHeight = computed(() => {
  const available = mainArea.value?.clientHeight ?? 600
  return Math.max(140, Math.floor(available * 0.65))
})
const resolvedTerminalHeight = computed(() =>
  Math.min(maxTerminalHeight.value, Math.max(120, terminalPreview.value ?? terminalHeight.value)),
)
const terminalLabel = computed(() => (showTerminal.value ? t('隐藏集成终端') : t('集成终端')))

function toggleTerminal() {
  if (!projectRoot || !remote?.id) return
  if (!terminalMounted.value) {
    terminalMounted.value = true
    showTerminal.value = true
  } else {
    showTerminal.value = !showTerminal.value
  }
  if (showTerminal.value) {
    void nextTick(() => terminalPanel.value?.focus())
  }
}

function closeTerminal() {
  showTerminal.value = false
  terminalMounted.value = false
}

function toggleTree() {
  if (compact.value) compactTree.value = !compactTree.value
  else wideTree.value = !wideTree.value
}

const transfers = inject(transferKey)!
const list = useTemplateRef('list')
const pane = useTemplateRef('pane')

function focus() {
  if (!compact.value || !showTree.value) {
    if (selectedFile.value && editor.value) return editor.value.focus()
    if (!offline.value && list.value) return list.value.focus()
  }
  pane.value?.focus({ preventScroll: true })
}
defineExpose({ focus })
watch(
  list,
  (target) => {
    if (target && document.activeElement === pane.value) focus()
  },
  { flush: 'post' },
)

const { edit, external, beginEdit, openWith, changed } = useDirectoryActions(
  directory,
  transfers,
  () => remote?.id,
  () => !!files?.saving.value,
  (name, index) => list.value?.reveal(name, index),
)

const archiveTarget = shallowRef<{ session: string; dir: string; names: string[] }>()
const remoteSearchOpen = shallowRef(false)
const compareRequest = shallowRef<CompareRequest>()
const extracting = shallowRef(false)

function openCompress(names: string[]) {
  if (!remote?.id || !current.value || !names.length) return
  archiveTarget.value = { session: remote.id, dir: current.value.path, names }
}

async function onCompressed(archive: string) {
  archiveTarget.value = undefined
  await refresh()
  await nextTick()
  list.value?.reveal(archive, 0)
}

async function runExtract(entry: Entry) {
  if (!remote?.id || !current.value || extracting.value) return
  extracting.value = true
  try {
    await Sessions.ExtractRemote(remote.id, current.value.path, entry.name)
    await refresh()
  } catch (e) {
    error.value = e
  } finally {
    extracting.value = false
  }
}

async function onSearchSelect(hit: RemoteSearchHit) {
  remoteSearchOpen.value = false
  if (hit.kind === 'directory') {
    browse(hit.dir === '/' ? '/' + hit.name : hit.dir + '/' + hit.name)
    return
  }
  await navigate(hit.dir)
  await nextTick()
  list.value?.reveal(hit.name, 0)
}

function openCompare(entry: Entry) {
  const localPane = transfers.local.value
  const remotePane = transfers.remote.value
  if (!localPane || !remotePane || !current.value) return
  compareRequest.value = {
    session: remotePane.id,
    localDir: localPane.path,
    localName: entry.name,
    remoteDir: remotePane.path,
    remoteName: entry.name,
  }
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

function focusEditor() {
  compactTree.value = false
  void nextTick(() => editor.value?.focus())
}

function editText(path: string, name: string) {
  if (!loading.value && !error.value && !edit.value && !transfers.busy.value) {
    if (remote && !remote.id) return
    emit('editText', { session: remote?.id ?? '', path, name })
    focusEditor()
  }
}

function browse(path: string) {
  files?.select()
  compactTree.value = false
  void navigate(path)
}

function open(entry: Entry) {
  if (current.value && entry.kind === 'file') {
    return editText(current.value.path, entry.name)
  }
  if (current.value) browse(childPath(current.value.path, entry, !!remote))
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
    if (!files) return
    if (!id) {
      suspend()
      compactTree.value = false
    } else void refresh()
  },
)
let suppressEditorClearCount = 0
function syncDirectoryNavigate(path: string) {
  if (!path || path === current.value?.path) return
  suppressEditorClearCount++
  void navigate(path).finally(() => {
    suppressEditorClearCount = Math.max(0, suppressEditorClearCount - 1)
  })
}

let lastHandledSyncSeq = 0
function applyPendingSync() {
  if (!syncPath?.path || syncPath.seq === lastHandledSyncSeq) return
  if (remote && !remote.id) return
  lastHandledSyncSeq = syncPath.seq
  if (syncPath.path !== current.value?.path) {
    void navigate(syncPath.path)
  }
}

watch([() => syncPath?.seq, () => remote?.id], applyPendingSync)

watch(current, (dir, previous) => {
  if (!dir) return
  if (previous && dir.path !== previous.path && suppressEditorClearCount === 0) {
    files?.select()
    compactTree.value = false
  }
  address.value = dir.path
  emit('navigate', dir.path)
})
onMounted(() => {
  if (syncPath?.path && (!remote || remote.id)) {
    lastHandledSyncSeq = syncPath.seq
    if (!current.value || current.value.path !== syncPath.path) {
      void navigate(syncPath.path)
    }
  } else if (!current.value) {
    void navigate(initialPath)
  }
})

function onKeydownCapture(event: KeyboardEvent) {
  if (event.target instanceof Element && event.target.closest('.project-terminal')) return
  editor.value?.shortcut(event)
}
</script>

<template>
  <section
    ref="pane"
    tabindex="-1"
    class="directory"
    :aria-label="t('{0}目录', label)"
    :aria-busy="loading"
    @keydown.capture="onKeydownCapture"
    @keydown="navigation?.navigateByKey($event)"
  >
    <DirectoryNavigation
      ref="navigation"
      v-model:address="address"
      :directory="directory"
      :label="label"
      :host="remote?.host"
      :wsl-distro="wslDistro"
      :project-root="projectRoot"
      :offline="offline"
      :embedded="embedded"
      @browse="browse"
      @retry="focus(); directory.retry()"
    >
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
        @reveal="focusEditor"
        @edit="(id, text) => editor?.replace(id, text)"
      />
      <slot v-if="offline" name="offline" />
      <template v-else>
        <AppTooltip v-if="projectRoot" :text="treeLabel">
          <button class="icon-btn tree-toggle" :aria-label="treeLabel" :aria-pressed="showTree" @click="toggleTree">
            <ListTree />
          </button>
        </AppTooltip>
        <AppTooltip v-if="projectRoot && remote?.id" :text="terminalLabel">
          <button
            class="icon-btn tree-toggle"
            :aria-label="terminalLabel"
            :aria-pressed="showTerminal"
            @click="toggleTerminal"
          >
            <SquareTerminal />
          </button>
        </AppTooltip>
        <AppTooltip v-if="remote && projectRoot === undefined" :text="t('搜索远程文件')">
          <button
            class="icon-btn"
            :aria-label="t('搜索远程文件')"
            :disabled="!current || loading || !remote.id"
            @click="remoteSearchOpen = true"
          >
            <Search />
          </button>
        </AppTooltip>
        <AppTooltip
          v-if="remote && projectRoot === undefined && !embedded"
          :text="t('在当前目录打开终端')"
        >
          <button
            class="icon-btn"
            :aria-label="t('在当前目录打开终端')"
            :disabled="!current || loading"
            @click="current && emit('openTerminal', current.path)"
          >
            <SquareTerminal />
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
      </template>
    </DirectoryNavigation>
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
      <div ref="mainArea" class="directory-main" v-show="!compact || !showTree">
        <div class="main-content">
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
            :blocked="!!error || !!edit || !!files?.saving.value || extracting"
            @open-with="openWith(current?.path, $event)"
            :project-root="projectRoot"
            :can-open-project="!!canOpenProject"
            :terminal-action="effectiveTerminalAction"
            @project="openProject"
            @terminal="emit('openTerminal', $event)"
            @open="open"
            @edit="beginEdit"
            @compress="openCompress"
            @extract="runExtract"
            @compare="openCompare"
          />
        </div>
        <ResizeHandle
          v-if="projectRoot && terminalMounted && showTerminal"
          class="terminal-resize"
          split="y"
          :reverse="true"
          :aria-label="t('调整集成终端高度')"
          :size="resolvedTerminalHeight"
          :min="120"
          :max="maxTerminalHeight"
          @preview="terminalPreview = $event"
          @change="(size) => { terminalPreview = undefined; terminalHeight = size ?? 220 }"
        />
        <ProjectTerminal
          v-if="projectRoot && remote && terminalMounted"
          v-show="showTerminal"
          ref="terminalPanel"
          class="terminal-drawer"
          :style="{ height: resolvedTerminalHeight + 'px' }"
          :session="remote.id"
          :host="remote.host"
          :root="projectRoot"
          :current-dir="current.path"
          :active="active"
          :visible="showTerminal"
          @hide="showTerminal = false"
          @close="closeTerminal"
          @cwd="syncDirectoryNavigate"
        />
      </div>
    </div>
    <p v-else-if="loading" class="loading" role="status">{{ t('正在读取…') }}</p>
    <OpenWithDialog :target="external" @close="external = undefined" />
    <FileChangeDialog :edit="edit" @close="edit = undefined" @changed="changed" @refresh="refresh" />
    <RemoteArchiveDialog :target="archiveTarget" @close="archiveTarget = undefined" @done="onCompressed" />
    <RemoteFileSearch
      v-if="remote"
      :open="remoteSearchOpen"
      :session="remote.id"
      :dir="current?.path ?? ''"
      @close="remoteSearchOpen = false"
      @select="onSearchSelect"
    />
    <FileDiffDialog :request="compareRequest" @close="compareRequest = undefined" />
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
.main-content {
  flex: 1;
  min-width: 0;
  min-height: 0;
  display: flex;
  flex-direction: column;
}
.terminal-resize {
  position: relative;
  flex: 0 0 7px;
  width: 100%;
}
.terminal-drawer {
  flex: none;
}
.directory-main,
.directory-body {
  display: flex;
  flex: 1;
  min-height: 0;
}
.tree-toggle[aria-pressed='true'] {
  color: var(--accent);
  background: var(--accent-soft);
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
@container (width < 488px) and (height < 600px) {
  .directory {
    padding-top: 5px;
  }
}
</style>
