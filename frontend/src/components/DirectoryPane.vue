<script setup lang="ts">
import { computed, inject, nextTick, onMounted, shallowRef, useTemplateRef, watch } from 'vue'
import { Dialogs } from '@wailsio/runtime'
import { ArrowLeftRight, FolderOpen, Search, SquareTerminal } from 'lucide-vue-next'
import { t } from '../i18n.ts'
import { message, Opener, Sessions, type Entry, type Host, type RemoteSearchHit } from '../desktop'
import { toast } from '../toast'
import { childPath, useDirectory } from '../composables/useDirectory'
import { useDirectoryActions } from '../composables/useDirectoryActions'
import { isBinaryPreviewFile } from '../composables/filePreview'
import type { TextTarget } from '../composables/useRemoteText'
import type { FileOpenMode } from '../editor/preferences'
import { droppedSource, transferKey } from '../composables/useTransfers'
import AppTooltip from './ui/AppTooltip.vue'
import DirectoryList from './DirectoryList.vue'
import DirectoryNavigation from './DirectoryNavigation.vue'
import FileChangeDialog from './FileChangeDialog.vue'
import FileDiffDialog, { type CompareRequest } from './FileDiffDialog.vue'
import FilePreviewDialog from './FilePreviewDialog.vue'
import FolderSyncDialog from './FolderSyncDialog.vue'
import OpenWithDialog from './OpenWithDialog.vue'
import RemoteArchiveDialog from './RemoteArchiveDialog.vue'
import RemoteFileSearch from './RemoteFileSearch.vue'

const {
  remote,
  wslDistro,
  initialPath = '',
  syncPath,
  embedded = false,
  terminalAction,
} = defineProps<{
  remote?: { host: Host; id: string }
  wslDistro?: string
  initialPath?: string
  syncPath?: { path: string; seq: number }
  active?: boolean
  embedded?: boolean
  terminalAction?: 'sync' | 'open'
}>()
const emit = defineEmits<{
  navigate: [path: string]
  editText: [target: TextTarget, mode?: FileOpenMode]
  openTerminal: [path: string]
}>()
const effectiveTerminalAction = computed(() => terminalAction ?? (remote ? 'open' : undefined))
const label = computed(() => (remote ? t('远程') : t('本地')))
const navigation = useTemplateRef('navigation')
const address = shallowRef(initialPath)
const directory = useDirectory((path) =>
  remote ? Sessions.RemoteDirectory(remote.id, path) : Sessions.LocalDirectory(path),
)
const { current, loading, error, navigate, refresh } = directory

const transfers = inject(transferKey)!
const list = useTemplateRef('list')
const pane = useTemplateRef('pane')

function focus() {
  if (list.value) return list.value.focus()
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
  () => false,
  (name, index) => list.value?.reveal(name, index),
)

const archiveTarget = shallowRef<{ session: string; dir: string; names: string[] }>()
const remoteSearchOpen = shallowRef(false)
const syncOpen = shallowRef(false)
const compareRequest = shallowRef<CompareRequest>()
const previewEntry = shallowRef<Entry>()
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

function editText(path: string, name: string, mode?: FileOpenMode) {
  if (!loading.value && !error.value && !edit.value && !transfers.busy.value) {
    if (remote && !remote.id) return
    emit('editText', { session: remote?.id ?? '', path, name }, mode)
  }
}

function browse(path: string) {
  void navigate(path)
}

function open(entry: Entry) {
  if (current.value && entry.kind === 'file') {
    if (isBinaryPreviewFile(entry.name)) {
      previewEntry.value = entry
      return
    }
    return editText(current.value.path, entry.name)
  }
  if (current.value) browse(childPath(current.value.path, entry, !!remote))
}

function openPreview(entry: Entry) {
  if (!current.value || entry.kind !== 'file' || loading.value || error.value || edit.value) return
  if (remote && !remote.id) return
  previewEntry.value = entry
}

function editFromPreview(entry: Entry) {
  previewEntry.value = undefined
  if (current.value) editText(current.value.path, entry.name)
}

function openIn(entry: Entry, mode: FileOpenMode) {
  if (current.value && entry.kind === 'file') {
    editText(current.value.path, entry.name, mode)
  }
}

async function openLocalFolder(entry?: Entry) {
  if (remote || !current.value) return
  try {
    if (entry?.kind === 'drive') {
      await Opener.OpenFolder(childPath(current.value.path, entry, false), '')
      return
    }
    if (current.value.path === '此电脑') return
    await Opener.OpenFolder(current.value.path, entry?.name ?? '')
  } catch (e) {
    toast.error(message(e))
  }
}

let pickingTransfer = false
async function pickAndUpload(mode: 'files' | 'folders', folder = '') {
  if (!remote || !transfers.remoteReady.value || !transfers.remote.value || pickingTransfer) return
  const origin = { sessionId: transfers.remote.value.id, basePath: transfers.remote.value.path }
  pickingTransfer = true
  try {
    const initialDir =
      transfers.local.value && transfers.local.value.path !== '此电脑'
        ? transfers.local.value.path
        : ''
    const picked = await Dialogs.OpenFile({
      Title: mode === 'folders' ? t('选择要上传的文件夹') : t('选择要上传的文件'),
      CanChooseFiles: mode === 'files',
      CanChooseDirectories: mode === 'folders',
      AllowsMultipleSelection: true,
      ShowHiddenFiles: true,
      Directory: initialDir || undefined,
    })
    const paths = Array.isArray(picked) ? picked.filter(Boolean) : picked ? [picked] : []
    if (!paths.length) return
    const valid = paths.filter((p) => {
      const src = droppedSource(p)
      return !!(src.local && src.name)
    })
    if (!valid.length) {
      toast.warning(t('无法直接上传整个磁盘根目录'))
      return
    }
    void transfers.uploadPaths(valid, folder, origin)
  } catch (e) {
    toast.error(message(e))
  } finally {
    pickingTransfer = false
  }
}

async function pickAndDownload(names: string[]) {
  if (!remote || !names.length || !transfers.remoteReady.value || !transfers.remote.value || pickingTransfer) return
  if (transfers.ready.value) {
    void transfers.run(false, names)
    return
  }
  const origin = { sessionId: transfers.remote.value.id, basePath: transfers.remote.value.path }
  pickingTransfer = true
  try {
    const folder = await Dialogs.OpenFile({
      Title: t('选择下载目录'),
      CanChooseDirectories: true,
      CanChooseFiles: false,
      CanCreateDirectories: true,
      AllowsMultipleSelection: false,
    })
    if (!folder) return
    void transfers.downloadTo(folder, names, origin)
  } catch (e) {
    toast.error(message(e))
  } finally {
    pickingTransfer = false
  }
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

watch(current, (dir) => {
  if (!dir) return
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
</script>

<template>
  <section
    ref="pane"
    tabindex="-1"
    class="directory"
    :class="{ embedded }"
    :aria-label="t('{0}目录', label)"
    :aria-busy="loading"
    @keydown="navigation?.navigateByKey($event)"
  >
    <DirectoryNavigation
      ref="navigation"
      v-model:address="address"
      :directory="directory"
      :label="label"
      :host="remote?.host"
      :wsl-distro="wslDistro"
      :embedded="embedded"
      @browse="browse"
      @retry="focus(); directory.retry()"
    >
      <AppTooltip v-if="!remote && current && current.path !== '此电脑'" :text="t('打开文件夹')">
        <button
          class="icon-btn"
          :aria-label="t('打开文件夹')"
          :disabled="loading"
          @click="openLocalFolder()"
        >
          <FolderOpen />
        </button>
      </AppTooltip>
      <AppTooltip v-if="remote && !embedded" :text="t('目录对比与同步')">
        <button
          class="icon-btn"
          :aria-label="t('目录对比与同步')"
          :disabled="!current || loading || !transfers.ready.value"
          @click="syncOpen = true"
        >
          <ArrowLeftRight />
        </button>
      </AppTooltip>
      <AppTooltip v-if="remote" :text="t('搜索远程文件')">
        <button
          class="icon-btn"
          :aria-label="t('搜索远程文件')"
          :disabled="!current || loading || !remote.id"
          @click="remoteSearchOpen = true"
        >
          <Search />
        </button>
      </AppTooltip>
      <AppTooltip v-if="remote && !embedded" :text="t('在当前目录打开终端')">
        <button
          class="icon-btn"
          :aria-label="t('在当前目录打开终端')"
          :disabled="!current || loading"
          @click="current && emit('openTerminal', current.path)"
        >
          <SquareTerminal />
        </button>
      </AppTooltip>
    </DirectoryNavigation>
    <div v-if="current" class="directory-body">
      <div class="directory-main">
        <DirectoryList
          ref="list"
          :directory="current"
          :label="label"
          :loading="loading"
          :remote="!!remote"
          :embedded="embedded"
          :blocked="!!error || !!edit || extracting"
          :terminal-action="effectiveTerminalAction"
          @open-with="openWith(current?.path, $event)"
          @open-folder="openLocalFolder"
          @terminal="emit('openTerminal', $event)"
          @open="open"
          @open-in="openIn"
          @preview="openPreview"
          @edit="beginEdit"
          @compress="openCompress"
          @extract="runExtract"
          @compare="openCompare"
          @upload="pickAndUpload"
          @download="pickAndDownload"
          @refresh="refresh()"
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
    <FolderSyncDialog
      v-if="remote && !embedded"
      :open="syncOpen"
      :session-id="remote.id"
      :local-dir="transfers.local.value?.path ?? ''"
      :remote-dir="current?.path ?? ''"
      @close="syncOpen = false"
    />
    <FilePreviewDialog
      :open="!!previewEntry"
      :remote="remote"
      :dir="current?.path ?? ''"
      :entry="previewEntry"
      :entries="current?.entries ?? []"
      @close="previewEntry = undefined"
      @edit-text="editFromPreview"
    />
  </section>
</template>

<style scoped>
.directory {
  --dir-inset: 14px;
  --dir-row-pad: 8px;
  container-type: size;
  min-width: 0;
  min-height: 0;
  display: flex;
  flex-direction: column;
  padding-top: 14px;
  position: relative;
}
.directory.embedded {
  --dir-inset: 10px;
}
@container (width < 280px) {
  .directory > :deep(*) {
    --dir-inset: 8px;
    --dir-row-pad: 6px;
  }
}
@container (width < 214px) {
  .directory > :deep(*) {
    --dir-inset: 6px;
    --dir-row-pad: 4px;
  }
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
