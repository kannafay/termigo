<script setup lang="ts">
import { splitRemotePath } from '../filePaths.ts'
import { t } from '../i18n.ts'
import { matchShortcut } from '../shortcuts'
import { computed, nextTick, shallowRef, useId, useTemplateRef, watch } from 'vue'
import { useVirtualizer } from '@tanstack/vue-virtual'
import {
  ChevronRight,
  ChevronsDownUp,
  CircleAlert,
  ExternalLink,
  Folder,
  FolderOpen,
  Link2,
  LoaderCircle,
  LocateFixed,
} from 'lucide-vue-next'
import { projectFileIcon } from './projectFileIcon'
import { Sessions, type Directory } from '../desktop'
import { childPath, sortedEntries } from '../composables/useDirectory'
import { useProjectTree, type TreeRow } from '../composables/useProjectTree'
import ActionMenu from './ui/ActionMenu.vue'
import AppTooltip from './ui/AppTooltip.vue'
import ScrollArea from './ui/ScrollArea.vue'

const { root, session, current, visible, selectedFile, blocked } = defineProps<{
  root: string
  session: string
  current: Directory
  visible: boolean
  blocked: boolean
  selectedFile?: string
}>()
const emit = defineEmits<{
  navigate: [path: string]
  edit: [parent: string, name: string]
  openWith: [parent: string, row: TreeRow]
}>()
const { rows, expanded, loading, failures, empty, update, expand, collapse, reveal, load } = useProjectTree(
  root,
  (path) => Sessions.RemoteDirectory(session, path),
  (dir) =>
    sortedEntries(dir.entries ?? [], 'name', false).map((entry) => ({
      name: entry.name,
      kind: entry.kind,
      path: childPath(dir.path, entry, true),
    })),
)
const area = useTemplateRef('area')
const tree = useTemplateRef('tree')
const uid = useId()
const cursor = shallowRef(root)
const index = computed(() =>
  Math.max(
    0,
    rows.value.findIndex((row) => row.path === cursor.value),
  ),
)
const height = 30
const virtual = useVirtualizer(
  computed(() => ({
    count: rows.value.length,
    getScrollElement: () => area.value?.viewport ?? null,
    estimateSize: () => height,
    getItemKey: (i: number) => rows.value[i]!.path,
    overscan: 6,
  })),
)
const items = computed(() =>
  virtual.value.getVirtualItems().map(({ index, start }) => ({
    row: rows.value[index]!,
    index,
    start,
  })),
)
const activeId = computed(() =>
  items.value.some((item) => item.index === index.value) ? uid + '-' + index.value : undefined,
)

function focus(i: number) {
  const row = rows.value[i]
  if (!row) return
  cursor.value = row.path
  virtual.value.scrollToIndex(i, { align: 'auto' })
}

async function locate() {
  const path = current.path
  await reveal(path)
  await nextTick()
  if (path === current.path && visible && tree.value) focus(rows.value.findIndex((row) => row.path === path))
}

watch(
  () => current,
  (dir, previous) => {
    update(dir)
    if (dir.path !== previous?.path && visible) void locate()
  },
  { immediate: true },
)
watch(
  () => visible,
  (show) => {
    if (show) void locate()
  },
)

function toggle(row: TreeRow) {
  cursor.value = row.path
  if (expanded.has(row.path) && !failures.has(row.path)) collapse(row.path)
  else void expand(row.path)
}

function collapseAll() {
  collapse()
  void expand(root)
  focus(0)
  tree.value?.focus({ preventScroll: true })
}

function activate(row: TreeRow) {
  cursor.value = row.path
  if (row.kind === 'file') emit('edit', row.parent, row.name)
  else if (row.kind === 'link') emit('navigate', row.path)
  else if (row.kind === 'directory') {
    if (row.path === current.path && !selectedFile) toggle(row)
    else emit('navigate', row.path)
  }
}

function onKey(event: KeyboardEvent) {
  const i = index.value
  const row = rows.value[i]
  if (!row || event.isComposing) return
  const folder = row.kind === 'directory'
  if (matchShortcut(event, 'refresh')) {
    const path = folder ? row.path : row.parent
    if (path === current.path) return
    event.stopPropagation()
    event.preventDefault()
    if (!event.repeat) void load(path)
    return
  }
  if (event.altKey || event.ctrlKey || event.metaKey) return
  switch (event.key) {
    case 'ArrowUp':
      focus(i - 1)
      break
    case 'ArrowDown':
      focus(i + 1)
      break
    case 'Home':
      focus(0)
      break
    case 'End':
      focus(rows.value.length - 1)
      break
    case 'ArrowRight':
      if (folder && (!expanded.has(row.path) || failures.has(row.path))) void expand(row.path)
      else if (rows.value[i + 1]?.parent === row.path) focus(i + 1)
      break
    case 'ArrowLeft':
      if (expanded.has(row.path)) collapse(row.path)
      else if (row.parent) focus(rows.value.findIndex((item) => item.path === row.parent))
      break
    case ' ':
      if (folder && !event.repeat) toggle(row)
      break
    case 'Enter':
      if (!event.repeat) activate(row)
      break
    default:
      return
  }
  event.preventDefault()
}

const menu = shallowRef(false)
const target = shallowRef<TreeRow>()
function context(event: MouseEvent) {
  const node = (event.target as Element).closest<HTMLElement>('[role="treeitem"]')
  const row = rows.value[node ? Number(node.dataset.index) : index.value]
  if (row) cursor.value = row.path
  target.value = row
}

const actions = computed(() => {
  const row = target.value
  if (!row) return []
  const parent = row.parent || splitRemotePath(row.path).path
  return [
    {
      label: t('打开'),
      icon: FolderOpen,
      shortcut: 'Enter',
      disabled: blocked || !['file', 'directory', 'link'].includes(row.kind),
      run: () => activate(row),
    },
    {
      label: t('打开方式'),
      icon: ExternalLink,
      disabled: blocked || !['file', 'directory'].includes(row.kind) || row.path === '/',
      run: () => emit('openWith', parent, row),
    },
  ]
})

function icon(row: TreeRow) {
  if (row.kind === 'directory') return expanded.has(row.path) ? FolderOpen : Folder
  if (row.kind === 'link') return Link2
  return projectFileIcon(row.name)
}
</script>

<template>
  <aside class="project-tree">
    <header>
      <span>{{ t('项目文件') }}</span>
      <AppTooltip :text="t('定位当前目录')">
        <button class="icon-btn" :aria-label="t('定位当前目录')" @click="locate"><LocateFixed :size="15" /></button>
      </AppTooltip>
      <AppTooltip :text="t('折叠所有文件夹')">
        <button class="icon-btn" :aria-label="t('折叠所有文件夹')" @click="collapseAll">
          <ChevronsDownUp :size="16" />
        </button>
      </AppTooltip>
    </header>
    <ScrollArea ref="area" fade padding="4px 12px">
      <ActionMenu v-model:open="menu" context :label="t('文件操作')" :items="actions">
        <div
          ref="tree"
          class="tree"
          role="tree"
          tabindex="0"
          :aria-label="t('项目文件树')"
          :aria-activedescendant="activeId"
          :style="{ height: virtual.getTotalSize() + 'px' }"
          @keydown="onKey"
          @contextmenu.capture="context"
        >
          <AppTooltip
            v-for="{ row, index: i, start } in items"
            :key="row.path"
            :text="failures.get(row.path) ? t('{0}\n点击箭头重试', failures.get(row.path)) : row.path"
            side="right"
            :disabled="menu"
          >
            <div
              :id="uid + '-' + i"
              role="treeitem"
              :data-index="i"
              :aria-label="row.name"
              :aria-description="failures.get(row.path) ?? (empty(row.path) ? t('空文件夹') : undefined)"
              :aria-level="row.depth + 1"
              :aria-posinset="row.position"
              :aria-setsize="row.count"
              :aria-expanded="row.kind === 'directory' ? expanded.has(row.path) : undefined"
              :aria-current="row.path === (selectedFile ?? current.path) ? 'location' : undefined"
              :aria-busy="loading.has(row.path) || undefined"
              :class="['node', { cursor: index === i, folder: row.kind === 'directory' }]"
              :style="{ top: start + 'px', height: height + 'px', '--depth': row.depth }"
              @click="activate(row)"
            >
              <span
                v-if="row.kind === 'directory'"
                class="disclosure"
                aria-hidden="true"
                @click.stop="toggle(row)"
              >
                <LoaderCircle v-if="loading.has(row.path)" :size="13" class="spinner" />
                <CircleAlert v-else-if="failures.has(row.path)" :size="14" class="failed" />
                <ChevronRight v-else :size="14" class="arrow" />
              </span>
              <component :is="icon(row)" class="node-icon" :size="15" />
              <bdi class="truncate">{{ row.name }}</bdi>
              <span v-if="empty(row.path) && !loading.has(row.path) && !failures.has(row.path)" class="empty"
                >{{ t('空') }}</span
              >
            </div>
          </AppTooltip>
        </div>
      </ActionMenu>
    </ScrollArea>
  </aside>
</template>

<style scoped>
.project-tree {
  display: grid;
  grid-template: 32px minmax(0, 1fr) / minmax(0, 1fr);
  min-height: 0;
  min-width: 0;
  border-right: 1px solid var(--search-border);
}
header {
  display: flex;
  align-items: center;
  padding-left: 8px;
  margin-inline: 12px;
  color: var(--muted);
  font-size: 12px;
  border-bottom: 1px solid var(--search-border);
}
header span {
  margin-right: auto;
}
.tree {
  position: relative;
  min-width: 0;
  outline: none;
}
.node {
  display: flex;
  align-items: center;
  position: absolute;
  inset-inline: 0;
  padding-inline: min(calc(3px + var(--depth) * 14px), 43%) 6px;
  color: var(--label);
  font-size: 13px;
  border-radius: 6px;
  cursor: pointer;
}
.node:hover {
  background: var(--hover);
  color: var(--ink);
}
.node[aria-current] {
  background: var(--accent-soft);
  color: var(--ink);
}
.tree:focus-visible .cursor {
  outline: 1px solid var(--accent);
  outline-offset: -1px;
}
.node-icon {
  color: var(--muted);
  margin-right: 7px;
  flex: none;
}
.folder .node-icon {
  color: var(--accent);
  fill: var(--accent-soft);
}
.node:not(.folder) .node-icon {
  margin-left: 21px;
}
.disclosure {
  display: grid;
  place-items: center;
  height: 100%;
  flex: 0 0 21px;
  color: var(--muted);
}
.disclosure:hover {
  color: var(--ink);
}
.empty {
  margin-left: auto;
  padding-left: 6px;
  color: var(--muted);
  font-size: 12px;
}
.failed {
  color: var(--error);
}
.node[aria-expanded='true'] .arrow {
  rotate: 90deg;
}
@media (prefers-reduced-motion: no-preference) {
  .arrow {
    transition: rotate 140ms var(--ease);
  }
  .node {
    transition:
      color 120ms var(--ease),
      background-color 120ms var(--ease);
  }
  .spinner {
    animation: spin 900ms linear infinite;
  }
  @keyframes spin {
    to {
      rotate: 1turn;
    }
  }
}
</style>
