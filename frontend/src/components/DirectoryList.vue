<script setup lang="ts">
import { computed, shallowRef, useId, useTemplateRef, watch } from 'vue'
import { useVirtualizer } from '@tanstack/vue-virtual'
import { ChevronDown, ChevronUp, File, Folder, FolderOpen, HardDrive, Link2 } from 'lucide-vue-next'
import type { Directory, Entry } from '../desktop'
import { sortedEntries, type Column } from '../composables/useDirectory'
import AppTooltip from './ui/AppTooltip.vue'
import ScrollArea from './ui/ScrollArea.vue'

const { directory, label, loading } = defineProps<{ directory: Directory; label: string; loading: boolean }>()
const emit = defineEmits<{ open: [entry: Entry] }>()
const columns = { name: '名称', size: '大小', modified: '修改时间' }
const column = shallowRef<Column>('name')
const reverse = shallowRef(false)
const entries = computed(() => sortedEntries(directory.entries ?? [], column.value, reverse.value))
const selected = shallowRef(-1)
const id = useId()
const area = useTemplateRef('area')
const rowHeight = 36
const rows = useVirtualizer(
  computed(() => ({
    count: entries.value.length,
    getScrollElement: () => area.value?.viewport ?? null,
    estimateSize: () => rowHeight,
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
  const index = selected.value
  if (visible.value.some((row) => row.index === index)) return id + '-' + index
})
const dateFormat = new Intl.DateTimeFormat('zh-CN', {
  year: 'numeric',
  month: '2-digit',
  day: '2-digit',
  hour: '2-digit',
  minute: '2-digit',
  hour12: false,
})
function modified(entry: Entry) {
  return entry.modified ? dateFormat.format(entry.modified * 1000) : ''
}
function size(entry: Entry) {
  if (entry.kind !== 'file') return ''
  const units = ['B', 'KB', 'MB', 'GB', 'TB', 'PB']
  const power = Math.min(units.length - 1, Math.floor(Math.log2(Math.max(1, entry.size)) / 10))
  return Number((entry.size / 1024 ** power).toFixed(1)) + ' ' + units[power]
}
function tooltip(entry: Entry) {
  return [entry.name, size(entry), modified(entry)].filter(Boolean).join('\n')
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
  if (entry && ['directory', 'drive', 'link'].includes(entry.kind)) emit('open', entry)
}

function select(index: number) {
  if (!entries.value.length) return
  selected.value = Math.max(0, Math.min(entries.value.length - 1, index))
  rows.value.scrollToIndex(selected.value)
}

function focusList(event: FocusEvent) {
  if (selected.value < 0 && (event.target as HTMLElement).matches(':focus-visible')) {
    select(Math.ceil((area.value?.viewport?.scrollTop ?? 0) / rowHeight))
  }
}
watch([() => directory.path, column, reverse], () => {
  selected.value = -1
  rows.value.scrollToOffset(0)
})
watch(entries, (items, previous) => {
  const name = previous[selected.value]?.name
  selected.value = name === undefined ? -1 : items.findIndex((entry) => entry.name === name)
})
</script>

<template>
  <div class="directory-list">
    <div class="columns line">
      <button
        v-for="(text, key) in columns"
        :key="key"
        :class="key"
        :aria-label="text + (column === key ? (reverse ? '，降序' : '，升序') : '')"
        @click="sort(key)"
      >
        {{ text }}
        <component v-if="key === column" :is="reverse ? ChevronDown : ChevronUp" :size="13" />
      </button>
    </div>
    <ScrollArea ref="area" padding="0 12px">
      <div
        class="rows"
        role="listbox"
        tabindex="0"
        :aria-label="label + '文件列表'"
        :aria-activedescendant="active"
        :style="{ height: entries.length ? rows.getTotalSize() + 'px' : '100%' }"
        @focus="focusList"
        @keydown.down.exact.prevent="select(selected + 1)"
        @keydown.up.exact.prevent="select(selected - 1)"
        @keydown.home.prevent="select(0)"
        @keydown.end.prevent="select(entries.length - 1)"
        @keydown.page-down.prevent="select(selected + page)"
        @keydown.page-up.prevent="select(selected - page)"
        @keydown.enter.prevent="!$event.repeat && open(entries[Math.max(0, selected)])"
      >
        <div v-if="!entries.length" class="empty" role="status">
          <FolderOpen :size="26" />
          此目录为空
        </div>
        <AppTooltip v-for="{ entry, index, start } in visible" :key="entry.name" :text="tooltip(entry)">
          <div
            :id="id + '-' + index"
            role="option"
            class="line file-row"
            :class="entry.kind"
            :style="{ top: start + 'px', height: rowHeight + 'px' }"
            :aria-selected="selected === index"
            :aria-posinset="index + 1"
            :aria-setsize="entries.length"
            @click="selected = index"
            @dblclick="open(entry)"
          >
            <span class="name">
              <component :is="icon(entry)" />
              <bdi class="truncate">{{ entry.name }}</bdi>
            </span>
            <span class="size">{{ size(entry) }}</span>
            <span class="modified">{{ modified(entry) }}</span>
          </div>
        </AppTooltip>
      </div>
    </ScrollArea>
    <footer role="status">{{ loading ? '正在读取…' : entries.length + ' 项' }}</footer>
  </div>
</template>

<style scoped>
.directory-list {
  container-type: inline-size;
  min-height: 0;
  display: grid;
  grid-template-rows: 32px minmax(0, 1fr) 32px;
  flex: 1;
  font-size: 12px;
  color: var(--muted);
  font-variant-numeric: tabular-nums;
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
.size {
  text-align: right;
  justify-content: end;
}
.modified {
  justify-content: end;
  text-align: right;
}
.rows {
  position: relative;
  outline: none;
  align-self: start;
}
.rows:focus-visible .file-row[aria-selected='true'],
.rows:focus-visible:not(:has([aria-selected='true'])) .file-row:first-child {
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
  padding: 6px 20px;
  border-top: 1px solid var(--search-border);
}
@container (max-width: 399px) {
  .line {
    grid-template-columns: minmax(0, 1fr) 76px;
  }
  .line > .modified {
    display: none;
  }
}
@container (height < 300px) {
  .directory-list {
    grid-template-rows: 26px minmax(0, 1fr) 24px;
  }
  footer {
    padding-block: 2px;
  }
}
@container (max-width: 280px) {
  .line {
    grid-template-columns: minmax(0, 1fr) 58px;
    gap: 6px;
    padding-inline: 4px;
  }
}
@media (prefers-reduced-motion: no-preference) {
  .file-row {
    transition: background-color 120ms var(--ease);
  }
}
</style>
