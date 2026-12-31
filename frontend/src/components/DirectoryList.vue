<script setup lang="ts">
import { language, t } from '../i18n.ts'
import { matchShortcut, shortcutLabel } from '../shortcuts'
import { computed, inject, shallowRef, useTemplateRef, watch } from 'vue'
import { useVirtualizer } from '@tanstack/vue-virtual'
import {
  AppWindow,
  ChevronDown,
  ChevronUp,
  Download,
  ExternalLink,
  Eye,
  FileArchive,
  FilePenLine,
  FilePlus2,
  FileUp,
  FolderOpen,
  FolderOutput,
  FolderPlus,
  FolderUp,
  GitCompareArrows,
  LockKeyhole,
  Pencil,
  RefreshCw,
  SquareTerminal,
  Trash2,
  Upload,
  X,
} from 'lucide-vue-next'
import type { Directory, Entry } from '../desktop'
import { canEdit, type FileAction } from '../composables/fileActions'
import { isBinaryPreviewFile, isPreviewableFile } from '../composables/filePreview'
import { fileOpenMode, type FileOpenMode } from '../editor/preferences'
import { childPath, sortedEntries, type Column } from '../composables/useDirectory'
import { scrollFadeSize } from '../composables/scrollFade'
import { transferable, useFileSelection } from '../composables/useFileSelection'
import { useFileDrop } from '../composables/useFileDrop'
import { transferKey } from '../composables/useTransfers'
import { projectEntryIcon } from './projectFileIcon'
import AppTooltip from './ui/AppTooltip.vue'
import ActionMenu, { type Action } from './ui/ActionMenu.vue'
import ScrollArea from './ui/ScrollArea.vue'

const props = defineProps<{
  directory: Directory
  label: string
  loading: boolean
  remote: boolean
  embedded?: boolean
  blocked: boolean
  terminalAction?: 'sync' | 'open'
}>()
const emit = defineEmits<{
  open: [entry: Entry]
  openIn: [entry: Entry, mode: FileOpenMode]
  preview: [entry: Entry]
  openWith: [entry: Entry]
  openFolder: [entry?: Entry]
  terminal: [path: string]
  edit: [action: FileAction, items: Entry[], index: number]
  compress: [names: string[]]
  extract: [entry: Entry]
  compare: [entry: Entry]
  upload: [mode: 'files' | 'folders', folder?: string]
  download: [names: string[]]
  refresh: []
}>()
const columns = computed(() => ({
  name: t('名称'),
  size: t('大小'),
  ...(props.remote ? { permissions: t('权限') } : {}),
  modified: t('修改时间'),
}))
const column = shallowRef<Column>('name')
const reverse = shallowRef(false)
const entries = computed(() => sortedEntries(props.directory.entries ?? [], column.value, reverse.value))
const { cursor, selection, selectedEntry, names, clear, choose, all, canSend } = useFileSelection(entries)
const { local, ready, remoteReady, run, busy, cancel, current, stopping, status, dismiss } = inject(transferKey)!
const { id, external, dragging, over, start, dragOver, leave, drop } = useFileDrop(props.remote)
const verb = computed(() => (props.remote ? t('下载') : t('上传')))
const canDownload = computed(
  () => props.remote && canSend.value && (ready.value || (!local.value && remoteReady.value)),
)
const notice = computed(() =>
  status.value && (!local.value || status.value.upload === !props.remote) ? status.value : undefined,
)
const summary = computed(() => {
  if (props.loading) return t('正在读取…')
  return selection.value.size ? t('已选 {0} 项', selection.value.size) : t('{0} 项', entries.value.length)
})
const area = useTemplateRef('area')
const list = useTemplateRef('list')
const contextOpen = shallowRef(false)
const optionsOpen = shallowRef(false)
const selected = computed(() => entries.value.filter((entry) => selection.value.has(entry.name)))
const folder = computed(() => {
  const item = selected.value.length === 1 ? selected.value[0] : undefined
  return item?.kind === 'directory' ? item : undefined
})
const singleFile = computed(() => {
  const item = selected.value.length === 1 ? selected.value[0] : undefined
  return item?.kind === 'file' ? item : undefined
})
const isArchive = computed(() => {
  const name = singleFile.value?.name.toLowerCase() ?? ''
  return /\.(tar\.gz|tgz|tar\.bz2|tbz2|tar\.xz|txz|tar|zip)$/.test(name)
})
const terminalTargetPath = computed(() => {
  if (!props.terminalAction) return ''
  if (selected.value.length === 1) {
    const item = selected.value[0]!
    if (item.kind === 'directory' || item.kind === 'drive') {
      return childPath(props.directory.path, item, props.remote)
    }
  }
  return props.directory.path !== '此电脑' ? props.directory.path : ''
})
const locked = computed(
  () => props.loading || props.blocked || busy.value || props.directory.path === '此电脑',
)

function edit(action: FileAction) {
  if (locked.value || !canEdit(action, selected.value)) return
  const items = action === 'file' || action === 'directory' ? [] : selected.value
  const index = items.length ? entries.value.indexOf(items[0]!) : 0
  emit('edit', action, items, index)
}

function uploadMenuItems(folder = ''): Action[] {
  return [
    {
      label: t('上传文件'),
      icon: FileUp,
      disabled: !remoteReady.value,
      run: () => emit('upload', 'files', folder || undefined),
    },
    {
      label: t('上传文件夹'),
      icon: FolderUp,
      disabled: !remoteReady.value,
      run: () => emit('upload', 'folders', folder || undefined),
    },
  ]
}

function finalizeMenu(items: Action[]): Action[] {
  if (!items.length) return items
  const [first, ...rest] = items
  return first?.separatorBefore ? [{ ...first, separatorBefore: false }, ...rest] : items
}

const actions = computed<Action[]>(() => {
  const action = (kind: FileAction) => ({
    disabled: locked.value || !canEdit(kind, selected.value),
    run: () => edit(kind),
  })
  const terminalMenuItem: Action | undefined = props.terminalAction
    ? {
        label: props.terminalAction === 'sync' ? t('终端切换到此目录') : t('在此处打开终端'),
        icon: SquareTerminal,
        disabled: props.loading || props.blocked || !terminalTargetPath.value,
        run: () => terminalTargetPath.value && emit('terminal', terminalTargetPath.value),
      }
    : undefined

  // Empty-space / directory-level menu: only actions that apply to the current directory.
  if (!selected.value.length) {
    const refreshItem: Action = {
      label: t('刷新'),
      icon: RefreshCw,
      shortcut: shortcutLabel('refresh'),
      separatorBefore: true,
      disabled: props.loading,
      run: () => emit('refresh'),
    }
    if (!props.remote && props.directory.path === '此电脑') {
      return finalizeMenu([refreshItem])
    }
    const items: Action[] = []
    if (props.remote) {
      items.push(...uploadMenuItems())
    }
    items.push(
      { label: t('新建文件'), icon: FilePlus2, separatorBefore: items.length > 0, ...action('file') },
      { label: t('新建文件夹'), icon: FolderPlus, shortcut: shortcutLabel('newFolder'), ...action('directory') },
      refreshItem,
    )
    if (!props.remote) {
      items.push({
        label: t('打开文件夹'),
        icon: FolderOpen,
        disabled: props.loading || props.blocked,
        run: () => emit('openFolder'),
      })
    }
    if (terminalMenuItem) items.push(terminalMenuItem)
    return finalizeMenu(items)
  }

  // Single drive under "This PC".
  const single = selected.value.length === 1 ? selected.value[0] : undefined
  if (single?.kind === 'drive') {
    const items: Action[] = [
      { label: t('打开'), icon: FolderOpen, run: () => emit('open', single) },
      {
        label: t('打开文件夹'),
        icon: ExternalLink,
        disabled: props.loading || props.blocked,
        run: () => emit('openFolder', single),
      },
    ]
    if (terminalMenuItem) items.push(terminalMenuItem)
    return finalizeMenu(items)
  }

  // Single file menu.
  if (singleFile.value) {
    const file = singleFile.value
    const previewable = isPreviewableFile(file.name)
    const binaryPreview = isBinaryPreviewFile(file.name)
    const items: Action[] = [
      ...(previewable
        ? [
            {
              label: t('快速预览'),
              icon: Eye,
              shortcut: binaryPreview ? 'Enter' : undefined,
              disabled: locked.value,
              run: () => !locked.value && emit('preview', file),
            },
          ]
        : []),
      ...(!binaryPreview
        ? [
            {
              label: t('在新标签页编辑'),
              icon: FilePenLine,
              shortcut: fileOpenMode.value === 'tab' ? 'Enter' : undefined,
              disabled: locked.value,
              run: () => !locked.value && emit('openIn', file, 'tab'),
            },
            {
              label: t('在新窗口编辑'),
              icon: AppWindow,
              shortcut: fileOpenMode.value === 'window' ? 'Enter' : undefined,
              disabled: locked.value,
              run: () => !locked.value && emit('openIn', file, 'window'),
            },
          ]
        : []),
      {
        label: t('打开方式'),
        icon: ExternalLink,
        disabled: locked.value,
        run: () => emit('openWith', file),
      },
    ]
    const transferGroup: Action[] = []
    if (props.remote) {
      transferGroup.push({
        label: t('下载'),
        icon: Download,
        disabled: !canDownload.value,
        run: () => emit('download', names.value),
      })
    } else if (ready.value) {
      transferGroup.push({
        label: t('上传'),
        icon: Upload,
        disabled: !canSend.value,
        run: () => run(true, names.value),
      })
    }
    if (ready.value) {
      transferGroup.push({
        label: t('与对端同名文件对比'),
        icon: GitCompareArrows,
        disabled: locked.value,
        run: () => emit('compare', file),
      })
    }
    if (!props.remote) {
      transferGroup.push({
        label: t('打开所在文件夹'),
        icon: FolderOpen,
        disabled: props.loading || props.blocked,
        run: () => emit('openFolder', file),
      })
    }
    if (transferGroup.length) {
      transferGroup[0] = { ...transferGroup[0]!, separatorBefore: true }
      items.push(...transferGroup)
    }
    if (props.remote) {
      items.push({
        label: t('打包压缩'),
        icon: FileArchive,
        separatorBefore: true,
        disabled: locked.value,
        run: () => emit('compress', [file.name]),
      })
      if (isArchive.value) {
        items.push({
          label: t('解压到当前目录'),
          icon: FolderOutput,
          disabled: locked.value,
          run: () => emit('extract', file),
        })
      }
    }
    items.push(
      { label: t('重命名'), icon: Pencil, shortcut: shortcutLabel('rename'), separatorBefore: true, ...action('rename') },
      ...(props.remote
        ? [{ label: t('文件权限'), icon: LockKeyhole, shortcut: shortcutLabel('permissions'), ...action('permissions') }]
        : []),
      { label: t('删除'), icon: Trash2, shortcut: shortcutLabel('deleteFiles'), danger: true, ...action('delete') },
    )
    return finalizeMenu(items)
  }

  // Single folder menu.
  if (folder.value) {
    const dir = folder.value
    const items: Action[] = [
      { label: t('打开'), icon: FolderOpen, run: () => emit('open', dir) },
    ]
    if (terminalMenuItem) items.push(terminalMenuItem)
    if (!props.remote) {
      items.push({
        label: t('打开文件夹'),
        icon: ExternalLink,
        disabled: props.loading || props.blocked,
        run: () => emit('openFolder', dir),
      })
    } else {
      items.push({
        label: t('打开方式'),
        icon: ExternalLink,
        disabled: locked.value,
        run: () => emit('openWith', dir),
      })
    }
    const transferGroup: Action[] = []
    if (props.remote) {
      transferGroup.push(
        {
          label: t('上传到此目录'),
          icon: Upload,
          disabled: !remoteReady.value,
          children: uploadMenuItems(dir.name),
        },
        {
          label: t('下载'),
          icon: Download,
          disabled: !canDownload.value,
          run: () => emit('download', names.value),
        },
      )
    } else if (ready.value) {
      transferGroup.push({
        label: t('上传'),
        icon: Upload,
        disabled: !canSend.value,
        run: () => run(true, names.value),
      })
    }
    if (transferGroup.length) {
      transferGroup[0] = { ...transferGroup[0]!, separatorBefore: true }
      items.push(...transferGroup)
    }
    if (props.remote) {
      items.push({
        label: t('打包压缩'),
        icon: FileArchive,
        separatorBefore: true,
        disabled: locked.value,
        run: () => emit('compress', [dir.name]),
      })
    }
    items.push(
      { label: t('重命名'), icon: Pencil, shortcut: shortcutLabel('rename'), separatorBefore: true, ...action('rename') },
      ...(props.remote
        ? [{ label: t('文件权限'), icon: LockKeyhole, shortcut: shortcutLabel('permissions'), ...action('permissions') }]
        : []),
      { label: t('删除'), icon: Trash2, shortcut: shortcutLabel('deleteFiles'), danger: true, ...action('delete') },
    )
    return finalizeMenu(items)
  }

  // Multi-selection or non-regular entry (symlink/device) menu.
  const items: Action[] = []
  if (props.remote && canSend.value) {
    items.push({
      label: t('下载'),
      icon: Download,
      disabled: !canDownload.value,
      run: () => emit('download', names.value),
    })
  } else if (!props.remote && ready.value && canSend.value) {
    items.push({
      label: t('上传'),
      icon: Upload,
      run: () => run(true, names.value),
    })
  }
  if (!props.remote && single) {
    items.push({
      label: t('打开所在文件夹'),
      icon: FolderOpen,
      disabled: props.loading || props.blocked,
      run: () => emit('openFolder', single),
    })
  }
  if (props.remote && selected.value.every(transferable)) {
    items.push({
      label: t('打包压缩'),
      icon: FileArchive,
      separatorBefore: items.length > 0,
      disabled: locked.value,
      run: () => emit('compress', selected.value.map((item) => item.name)),
    })
  }
  if (canEdit('rename', selected.value)) {
    items.push({
      label: t('重命名'),
      icon: Pencil,
      shortcut: shortcutLabel('rename'),
      separatorBefore: items.length > 0,
      ...action('rename'),
    })
  }
  if (canEdit('delete', selected.value)) {
    items.push({
      label: t('删除'),
      icon: Trash2,
      shortcut: shortcutLabel('deleteFiles'),
      danger: true,
      separatorBefore: items.length > 0 && !canEdit('rename', selected.value),
      ...action('delete'),
    })
  }
  return finalizeMenu(items)
})

function context(event: MouseEvent) {
  const option = (event.target as Element).closest('[role="option"]')
  if (!option) {
    if (event.button === 2) clear()
    return
  }
  const index = Number(option.getAttribute('aria-posinset')) - 1
  const item = entries.value[index]
  if (item && !selection.value.has(item.name)) choose(index)
}

function shortcut(event: KeyboardEvent) {
  if (!event.ctrlKey && !event.altKey && !event.metaKey && !event.isComposing) {
    const start = cursor.value < 0 ? firstVisible() : cursor.value
    const target: Record<string, number> = {
      Home: 0,
      End: entries.value.length - 1,
      PageUp: start - page.value,
      PageDown: start + page.value,
      ArrowUp: cursor.value < 0 ? start : start - 1,
      ArrowDown: cursor.value < 0 ? start : start + 1,
    }
    const index = target[event.key]
    if (typeof index === 'number') {
      event.preventDefault()
      select(index, event.shiftKey)
      return
    }
  }
  const command = matchShortcut(event, 'newFolder', 'rename', 'deleteFiles', 'selectFiles', 'permissions')
  if (!command) return
  event.preventDefault()
  if (event.repeat) return
  if (command === 'selectFiles') all()
  else if (command === 'permissions') {
    if (props.remote) edit('permissions')
  } else if (command === 'newFolder') edit('directory')
  else edit(command === 'rename' ? 'rename' : 'delete')
}

function reveal(name: string, index: number) {
  const position = name ? entries.value.findIndex((item) => item.name === name) : index
  if (position >= 0 && entries.value.length) select(position)
  else clear()
  focus()
}
function focus() {
  list.value?.focus({ preventScroll: true })
}
defineExpose({ reveal, focus })
function observeVerticalRect(
  instance: { scrollElement: Element | null },
  cb: (rect: { width: number; height: number }) => void,
) {
  const element = instance.scrollElement
  if (!element) return
  let lastHeight = -1
  const notify = () => {
    const height = Math.round(element.clientHeight)
    if (height <= 0 || height === lastHeight) return
    lastHeight = height
    cb({ width: Math.round(element.clientWidth), height })
  }
  notify()
  if (typeof ResizeObserver === 'undefined') return
  const observer = new ResizeObserver(notify)
  observer.observe(element)
  return () => observer.disconnect()
}

const rowHeight = 36
const listPadding = 8
const rows = useVirtualizer(
  computed(() => ({
    count: entries.value.length,
    getScrollElement: () => area.value?.viewport ?? null,
    estimateSize: () => rowHeight,
    paddingStart: listPadding,
    paddingEnd: listPadding,
    scrollPaddingStart: scrollFadeSize,
    scrollPaddingEnd: scrollFadeSize,
    overscan: 5,
    observeElementRect: observeVerticalRect,
  })),
)
const page = computed(() => Math.max(1, Math.floor((rows.value.scrollRect?.height ?? 0) / rowHeight)))
const visible = computed(() =>
  rows.value.getVirtualItems().map(({ index, start }) => ({
    index,
    start,
    entry: entries.value[index]!,
  })),
)
const active = computed(() => {
  const index = cursor.value
  if (visible.value.some((row) => row.index === index)) return id + '-' + index
})
const dateFormat = computed(() => new Intl.DateTimeFormat(language.value, {
  year: 'numeric',
  month: '2-digit',
  day: '2-digit',
  hour: '2-digit',
  minute: '2-digit',
  hour12: false,
}))
function modified(entry: Entry) {
  return entry.modified ? dateFormat.value.format(entry.modified * 1000) : ''
}
function size(entry: Entry) {
  if (entry.kind !== 'file') return ''
  const units = ['B', 'KB', 'MB', 'GB', 'TB', 'PB']
  const power = Math.min(units.length - 1, Math.floor(Math.log2(Math.max(1, entry.size)) / 10))
  return Number((entry.size / 1024 ** power).toFixed(1)) + ' ' + units[power]
}
function entryTooltip(entry: Entry) {
  const meta = [size(entry), props.remote ? entry.permissions : '', modified(entry)]
    .filter(Boolean)
    .join(' · ')
  return meta ? `${entry.name}\n${meta}` : entry.name
}
function icon(entry: Entry) {
  return projectEntryIcon(entry)
}
function sort(key: Column) {
  reverse.value = column.value === key ? !reverse.value : key !== 'name'
  column.value = key
}
function open(entry?: Entry) {
  if (entry?.kind === 'file' && !locked.value) return emit('open', entry)
  if (entry && ['directory', 'drive', 'link'].includes(entry.kind)) emit('open', entry)
}

function select(index: number, extend = false) {
  if (!entries.value.length) return
  choose(Math.max(0, Math.min(entries.value.length - 1, index)), extend)
  rows.value.scrollToIndex(cursor.value)
}

function drag(event: DragEvent, index: number) {
  if (!selection.value.has(entries.value[index]!.name)) choose(index)
  start(event, canSend.value ? names.value : [])
}

function firstVisible() {
  return Math.ceil(Math.max(0, (area.value?.viewport?.scrollTop ?? 0) - listPadding) / rowHeight)
}

function focusList(event: FocusEvent) {
  if (cursor.value < 0 && (event.target as HTMLElement).matches(':focus-visible')) {
    select(firstVisible())
  }
}
watch([() => props.directory.path, column, reverse], () => {
  clear()
  dragging.value = undefined
  rows.value.scrollToOffset(0)
})
</script>

<template>
  <div
    :id="id"
    class="directory-list"
    :class="{ receiving: over === '', remote }"
    :data-file-drop-target="external ? '' : undefined"
    @dragover="dragOver"
    @dragleave="leave"
    @drop="drop"
    @dragend="dragging = undefined"
  >
    <div class="columns line">
      <button
        v-for="(text, key) in columns"
        :key="key"
        :class="key"
        :aria-label="text + (column === key ? (reverse ? t('，降序') : t('，升序')) : '')"
        @click="sort(key)"
      >
        {{ text }}
        <component v-if="key === column" :is="reverse ? ChevronDown : ChevronUp" :size="13" />
      </button>
    </div>
    <ScrollArea ref="area" fade padding="0 var(--dir-inset, 12px)">
      <ActionMenu v-model:open="contextOpen" context :label="t('{0}文件操作', label)" :items="actions">
        <div
          ref="list"
          class="rows"
          role="listbox"
          tabindex="0"
          aria-multiselectable="true"
          :aria-label="t('{0}文件列表', label)"
          :aria-activedescendant="active"
          :style="{ height: entries.length ? rows.getTotalSize() + 'px' : '100%' }"
          @focus="focusList"
          @contextmenu.capture="context"
          @keydown="shortcut"
          @keydown.esc.prevent="clear"
          @keydown.enter.exact.prevent="!$event.repeat && !$event.isComposing && open(selectedEntry)"
          @click.self="clear"
        >
          <div v-if="!entries.length" class="empty" role="status">
            <FolderOpen :size="26" />
            {{ t('此目录为空') }}
          </div>
          <AppTooltip
            v-for="{ entry, index, start: top } in visible"
            :key="entry.name"
            :text="entryTooltip(entry)"
            side="top"
            :disabled="contextOpen || optionsOpen || !!dragging"
          >
            <div
              :id="id + '-' + index"
              role="option"
              class="line file-row"
              :class="[entry.kind, { cursor: cursor === index, receiving: over === entry.name }]"
              :style="{ top: top + 'px', height: rowHeight + 'px' }"
              :aria-selected="selection.has(entry.name)"
              :aria-posinset="index + 1"
              :aria-setsize="entries.length"
              :draggable="ready && transferable(entry)"
              :data-folder="entry.kind === 'directory' ? entry.name : undefined"
              :data-file-drop-target="external && entry.kind === 'directory' ? '' : undefined"
              @dragstart="drag($event, index)"
              @click="choose(index, $event.shiftKey, $event.ctrlKey)"
              @dblclick="open(entry)"
            >
              <span class="name">
                <component :is="icon(entry)" />
                <bdi class="truncate">{{ entry.name }}</bdi>
              </span>
              <span class="size">{{ size(entry) }}</span>
              <span v-if="remote" class="permissions">{{ entry.permissions ?? '—' }}</span>
              <span class="modified">{{ modified(entry) }}</span>
            </div>
          </AppTooltip>
        </div>
      </ActionMenu>
    </ScrollArea>
    <footer>
      <AppTooltip :text="notice?.text ?? ''" :disabled="!notice" side="top" when-truncated>
        <span role="status" class="truncate" :class="{ failed: notice?.error }">{{
          notice?.text ?? summary
        }}</span>
      </AppTooltip>
      <AppTooltip v-if="current && (!local || current.request.upload === !remote)" :text="t('取消当前传输')">
        <button class="icon-btn" :aria-label="t('取消')" :disabled="stopping" @click="cancel(current)">
          <X />
        </button>
      </AppTooltip>
      <button v-if="notice?.error" class="icon-btn" :aria-label="t('收起传输提示')" @click="dismiss"><X /></button>
      <ActionMenu
        v-if="remote && embedded"
        :label="t('上传')"
        align="end"
        :items="() => uploadMenuItems()"
      >
        <template #trigger>
          <button type="button" class="transfer" :disabled="!remoteReady">
            <Upload :size="14" />{{ t('上传') }}
          </button>
        </template>
      </ActionMenu>
      <button
        v-if="remote || !embedded"
        type="button"
        class="transfer"
        :disabled="remote ? !canDownload : !ready || !canSend"
        @click="remote ? emit('download', names) : run(true, names)"
      >
        <component :is="remote ? Download : Upload" :size="14" />{{ verb }}
      </button>
      <ActionMenu
        v-if="directory.path !== '此电脑'"
        v-model:open="optionsOpen"
        :label="t('{0}文件操作', label)"
        :items="actions"
      />
    </footer>
  </div>
</template>

<style scoped>
.directory-list {
  --permissions-width: 52px;
  container-type: inline-size;
  min-height: 0;
  display: grid;
  grid-template-rows: 32px minmax(0, 1fr) 40px;
  flex: 1;
  font-size: 12px;
  color: var(--muted);
  font-variant-numeric: tabular-nums;
}
.directory-list:lang(en) {
  --permissions-width: 88px;
}
.line {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 76px 112px;
  gap: 12px;
  padding-inline: var(--dir-row-pad, 8px);
  align-items: center;
  white-space: nowrap;
}
.columns {
  margin-inline: var(--dir-inset, 12px);
  border-bottom: 1px solid var(--search-border);
}
.columns button,
.name {
  display: flex;
  align-items: center;
  gap: 4px;
  min-width: 0;
}
.columns button {
  height: 26px;
  border-radius: 4px;
}
.columns button:hover {
  color: var(--ink);
}
.size,
.permissions {
  text-align: right;
  justify-content: end;
}
.modified {
  justify-content: end;
  text-align: right;
}
.rows {
  position: relative;
  min-height: 100%;
  outline: none;
  align-self: start;
}
.rows:focus-visible .file-row.cursor {
  outline: 1px solid var(--accent);
  outline-offset: -1px;
}
.file-row {
  position: absolute;
  inset-inline: 0;
  border-radius: 6px;
}
.file-row:hover {
  background: var(--hover);
}
.file-row[aria-selected='true'] {
  background: var(--accent-soft);
}
.receiving {
  border-radius: var(--control-radius);
  background: var(--drop-bg);
  box-shadow: inset 0 0 0 1px var(--drop-border);
}
.file-row.receiving {
  border-radius: 6px;
}
.file-row.file,
.file-row:is(.directory, .drive, .link) {
  cursor: pointer;
}
.file-row .name {
  color: var(--ink);
  font-size: 13px;
  gap: 8px;
}
.file-row svg:not(.vscode-file-icon) {
  color: var(--muted);
}
.file-row:is(.drive, .link) svg:not(.vscode-file-icon) {
  color: var(--accent);
}
.empty {
  height: 100%;
  display: grid;
  place-content: center;
  justify-items: center;
  gap: 8px;
  padding: 12px;
}
footer {
  display: flex;
  align-items: center;
  gap: 4px;
  padding: 0 var(--dir-inset, 12px) 0 calc(var(--dir-inset, 12px) + var(--dir-row-pad, 8px));
  border-top: 1px solid var(--search-border);
}
footer span {
  margin-right: auto;
}
.failed {
  color: var(--error);
}
.transfer {
  flex: none;
  height: 28px;
  padding-inline: 9px;
  display: inline-flex;
  align-items: center;
  gap: 6px;
  color: var(--accent);
  font-size: 13px;
  border-radius: 6px;
}
.transfer:enabled:hover,
.transfer[data-state='open'] {
  background: var(--accent-soft);
}
.transfer:disabled {
  color: var(--muted);
}
@container (max-width: 399px) {
  .line {
    grid-template-columns: minmax(0, 1fr) 76px;
  }
  .line > .modified {
    display: none;
  }
}
@container (width >= 456px) {
  .remote .line {
    grid-template-columns: minmax(0, 1fr) 76px var(--permissions-width) 112px;
  }
}
@container (308px <= width < 456px) {
  .remote .line {
    grid-template-columns: minmax(0, 1fr) 76px var(--permissions-width);
  }
  .remote .modified {
    display: none;
  }
}
@container (width < 308px) {
  .remote .permissions {
    display: none;
  }
}
@container (height < 300px) {
  .directory-list {
    grid-template-rows: 26px minmax(0, 1fr) 30px;
  }
}
@container (width < 280px) {
  .line {
    grid-template-columns: minmax(0, 1fr) 58px;
    gap: 6px;
  }
  .transfer {
    padding-inline: 6px;
    gap: 4px;
  }
}
@media (prefers-reduced-motion: no-preference) {
  .file-row {
    transition: background-color 120ms var(--ease);
  }
}
</style>
