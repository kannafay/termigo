<script setup lang="ts">
import { language, t } from '../i18n.ts'
import { matchShortcut, shortcutLabel } from '../shortcuts'
import { computed, inject, shallowRef, useTemplateRef, watch } from 'vue'
import { useVirtualizer } from '@tanstack/vue-virtual'
import {
  ChevronDown,
  ChevronUp,
  Download,
  ExternalLink,
  File,
  FileArchive,
  FilePenLine,
  FilePlus2,
  Folder,
  FolderCode,
  FolderOpen,
  FolderOutput,
  FolderPlus,
  GitCompareArrows,
  HardDrive,
  Link2,
  LockKeyhole,
  Pencil,
  SquareTerminal,
  Trash2,
  Upload,
  X,
} from 'lucide-vue-next'
import type { Directory, Entry } from '../desktop'
import { canEdit, type FileAction } from '../composables/fileActions'
import { childPath, sortedEntries, type Column } from '../composables/useDirectory'
import { transferable, useFileSelection } from '../composables/useFileSelection'
import { useFileDrop } from '../composables/useFileDrop'
import { transferKey } from '../composables/useTransfers'
import AppTooltip from './ui/AppTooltip.vue'
import ActionMenu from './ui/ActionMenu.vue'
import ScrollArea from './ui/ScrollArea.vue'

const props = defineProps<{
  directory: Directory
  label: string
  loading: boolean
  remote: boolean
  blocked: boolean
  projectRoot?: string
  canOpenProject: boolean
  terminalAction?: 'sync' | 'open'
}>()
const emit = defineEmits<{
  open: [entry: Entry]
  openWith: [entry: Entry]
  project: [entry?: Entry]
  terminal: [path: string]
  edit: [action: FileAction, items: Entry[], index: number]
  compress: [names: string[]]
  extract: [entry: Entry]
  compare: [entry: Entry]
}>()
const choosing = computed(() => props.projectRoot === '')
const columns = computed(() => ({
  name: t('名称'),
  ...(!choosing.value ? { size: t('大小') } : {}),
  ...(props.remote && !choosing.value ? { permissions: t('权限') } : {}),
  modified: t('修改时间'),
}))
const column = shallowRef<Column>('name')
const reverse = shallowRef(false)
const entries = computed(() => {
  const items = props.directory.entries ?? []
  const shown = choosing.value
    ? items.filter((item) => item.kind === 'directory' || item.kind === 'link')
    : items
  return sortedEntries(shown, column.value, reverse.value)
})
const { cursor, selection, selectedEntry, names, clear, choose, all, canSend } = useFileSelection(entries)
const { ready, run, busy, cancel, current, stopping, status, dismiss } = inject(transferKey)!
const { id, external, dragging, over, start, dragOver, leave, drop } = useFileDrop(props.remote)
const verb = computed(() => (props.remote ? t('下载') : t('上传')))
const notice = computed(() => (status.value?.upload === !props.remote ? status.value : undefined))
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
  if (choosing.value || !props.terminalAction) return ''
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
  if (choosing.value || locked.value || !canEdit(action, selected.value)) return
  const items = action === 'file' || action === 'directory' ? [] : selected.value
  const index = items.length ? entries.value.indexOf(items[0]!) : 0
  emit('edit', action, items, index)
}

const actions = computed(() => {
  const action = (kind: FileAction) => ({
    disabled: locked.value || !canEdit(kind, selected.value),
    run: () => edit(kind),
  })
  const projectAction = {
    label: t('以工作区打开'),
    icon: FolderCode,
    disabled: !props.canOpenProject || !folder.value,
    run: () => folder.value && emit('project', folder.value),
  }
  const terminalMenuItem = props.terminalAction
    ? {
        label: props.terminalAction === 'sync' ? t('终端切换到此目录') : t('在此处打开终端'),
        icon: SquareTerminal,
        disabled: props.loading || props.blocked || !terminalTargetPath.value,
        run: () => terminalTargetPath.value && emit('terminal', terminalTargetPath.value),
      }
    : undefined
  if (choosing.value) return [projectAction]
  return [
    ...(props.remote && !props.projectRoot && folder.value ? [projectAction] : []),
    ...(terminalMenuItem && !singleFile.value ? [terminalMenuItem] : []),
    ...(!folder.value
      ? [
          {
            label: t('编辑文件'),
            icon: FilePenLine,
            shortcut: 'Enter',
            disabled: locked.value || selected.value.length !== 1 || selected.value[0]?.kind !== 'file',
            run: () => open(selected.value[0]),
          },
        ]
      : []),
    {
      label: t('打开方式'),
      icon: ExternalLink,
      disabled: locked.value || selected.value.length !== 1 || !transferable(selected.value[0]!),
      run: () => selected.value[0] && emit('openWith', selected.value[0]),
    },
    ...(terminalMenuItem && singleFile.value ? [terminalMenuItem] : []),
    ...(!props.projectRoot && singleFile.value && ready.value
      ? [
          {
            label: t('与对端同名文件对比'),
            icon: GitCompareArrows,
            disabled: locked.value,
            run: () => singleFile.value && emit('compare', singleFile.value),
          },
        ]
      : []),
    ...(props.remote
      ? [
          {
            label: t('打包压缩…'),
            icon: FileArchive,
            separatorBefore: true,
            disabled: locked.value || !selected.value.length || selected.value.some((item) => !transferable(item)),
            run: () => emit('compress', selected.value.map((item) => item.name)),
          },
          ...(isArchive.value
            ? [
                {
                  label: t('解压到当前目录'),
                  icon: FolderOutput,
                  disabled: locked.value,
                  run: () => singleFile.value && emit('extract', singleFile.value),
                },
              ]
            : []),
        ]
      : []),
    { label: t('新建文件'), separatorBefore: true, icon: FilePlus2, ...action('file') },
    { label: t('新建文件夹'), icon: FolderPlus, shortcut: shortcutLabel('newFolder'), ...action('directory') },
    { label: t('重命名'), icon: Pencil, shortcut: shortcutLabel('rename'), separatorBefore: true, ...action('rename') },
    ...(props.remote
      ? [{ label: t('文件权限'), icon: LockKeyhole, shortcut: shortcutLabel('permissions'), ...action('permissions') }]
      : []),
    { label: t('删除'), icon: Trash2, shortcut: shortcutLabel('deleteFiles'), danger: true, ...action('delete') },
  ]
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
  if (event.repeat || choosing.value) return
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
const rowHeight = 36
const listPadding = 8
const rows = useVirtualizer(
  computed(() => ({
    count: entries.value.length,
    getScrollElement: () => area.value?.viewport ?? null,
    estimateSize: () => rowHeight,
    paddingStart: listPadding,
    paddingEnd: listPadding,
    overscan: 5,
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
function icon(entry: Entry) {
  switch (entry.kind) {
    case 'directory':
      return Folder
    case 'drive':
      return HardDrive
    case 'link':
      return Link2
    default:
      return File
  }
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
  choose(Math.max(0, Math.min(entries.value.length - 1, index)), extend && !choosing.value)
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
    :class="{ receiving: over === '', remote, choosing }"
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
    <ScrollArea ref="area" padding="0 12px">
      <ActionMenu v-model:open="contextOpen" context :label="t('{0}文件操作', label)" :items="actions">
        <div
          ref="list"
          class="rows"
          role="listbox"
          tabindex="0"
          :aria-multiselectable="!choosing"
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
            {{ choosing ? t('没有子目录') : t('此目录为空') }}
          </div>
          <div
            v-for="{ entry, index, start: top } in visible"
            :key="entry.name"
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
            @click="choose(index, !choosing && $event.shiftKey, !choosing && $event.ctrlKey)"
            @dblclick="open(entry)"
          >
            <span class="name">
              <component :is="icon(entry)" />
              <bdi class="truncate">{{ entry.name }}</bdi>
            </span>
            <span v-if="!choosing" class="size">{{ size(entry) }}</span>
            <span v-if="remote && !choosing" class="permissions">{{ entry.permissions ?? '—' }}</span>
            <span class="modified">{{ modified(entry) }}</span>
          </div>
        </div>
      </ActionMenu>
    </ScrollArea>
    <footer>
      <AppTooltip :text="notice?.text ?? ''" :disabled="!notice" side="top">
        <span role="status" class="truncate" :class="{ failed: notice?.error }">{{
          notice?.text ?? summary
        }}</span>
      </AppTooltip>
      <AppTooltip v-if="current && current.request.upload === !remote" :text="t('取消当前传输')">
        <button class="icon-btn" :aria-label="t('取消')" :disabled="stopping" @click="cancel(current)">
          <X />
        </button>
      </AppTooltip>
      <button v-if="notice?.error" class="icon-btn" :aria-label="t('收起传输提示')" @click="dismiss"><X /></button>
      <button
        v-if="choosing"
        class="button primary choose"
        :disabled="!canOpenProject || (selection.size > 0 && !folder)"
        @click="emit('project', folder)"
      >
        <FolderCode :size="15" />{{ folder ? t('打开所选目录') : t('打开当前目录') }}
      </button>
      <button
        v-else-if="!projectRoot"
        class="transfer"
        :disabled="!ready || !canSend"
        @click="run(!remote, names)"
      >
        <component :is="remote ? Download : Upload" :size="14" />{{ verb }}
      </button>
      <ActionMenu
        v-if="!choosing && directory.path !== '此电脑'"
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
  padding-inline: 8px;
  align-items: center;
  white-space: nowrap;
}
.columns {
  margin-inline: 12px;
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
  outline: 1px solid var(--accent);
  outline-offset: -1px;
  background: var(--accent-soft);
  border-radius: var(--control-radius);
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
.file-row svg {
  color: var(--muted);
}
.file-row:is(.directory, .drive, .link) svg {
  color: var(--accent);
}
.file-row.directory svg {
  fill: var(--accent-soft);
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
  padding: 0 12px 0 20px;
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
.transfer:enabled:hover {
  background: var(--accent-soft);
}
.button.choose {
  height: 28px;
  font-size: 13px;
  border-radius: 6px;
  padding-inline: 10px;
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
@container (max-width: 280px) {
  .line {
    grid-template-columns: minmax(0, 1fr) 58px;
    gap: 6px;
    padding-inline: 4px;
  }
}
.remote.choosing .line {
  grid-template-columns: minmax(0, 1fr) 112px;
}
@container (width < 400px) {
  .remote.choosing .line {
    grid-template-columns: minmax(0, 1fr);
  }
}
@media (prefers-reduced-motion: no-preference) {
  .file-row {
    transition: background-color 120ms var(--ease);
  }
}
</style>
