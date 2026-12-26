<script setup lang="ts">
import { t } from '../i18n.ts'
import { ariaShortcuts, shortcutHint, shortcutLabel } from '../shortcuts'
import { computed, nextTick, reactive, shallowRef, useTemplateRef, watch } from 'vue'
import {
  ChevronDown,
  ChevronsDownUp,
  ChevronsUpDown,
  Download,
  Folder,
  FolderPlus,
  Pencil,
  Plus,
  Search,
  Server,
  Settings2,
  Star,
  Trash2,
  X,
} from 'lucide-vue-next'
import { emptyHost, formatTarget } from '../composables/useHosts'
import { useHostDrag } from '../composables/useHostDrag'
import { hostBadgeStyle } from '../hosts/appearance'
import { parseCollapsedGroups } from '../hosts/order'
import type { HostSessionItem } from '../hosts/sessions'
import type { HostStatusSummary } from '../hosts/status'
import { hostIconComponent } from './hostAppearance'
import type { Host, HostOrder } from '../desktop'
import ActionMenu, { type Action } from './ui/ActionMenu.vue'
import AppTabs from './ui/AppTabs.vue'
import AppTooltip from './ui/AppTooltip.vue'
import HostRow from './HostRow.vue'

const props = defineProps<{
  hosts: Host[] | undefined
  groups: string[]
  selected?: string
  statuses?: Record<string, HostStatusSummary>
  sessions?: Record<string, HostSessionItem[]>
  mode: string
  updateAvailable: boolean
  busy?: boolean
  error: string
}>()
const emit = defineEmits<{
  create: [host: Host]
  createGroup: []
  renameGroup: [name: string]
  deleteGroup: [name: string]
  reorderGroups: [groups: string[]]
  reorderHosts: [order: HostOrder[]]
  edit: [host: Host]
  move: [host: Host]
  remove: [host: Host]
  favorite: [host: Host]
  connect: [host: Host]
  newSession: [host: Host]
  selectTab: [key: number]
  closeTab: [key: number]
  files: [host: Host]
  project: [host: Host]
  importSsh: []
  settings: []
  reload: []
}>()
const views = [
  { value: 'hosts', get label() { return t('主机库') }, icon: Server },
  {
    value: 'favorites',
    get label() { return t('我的收藏') },
    icon: Star,
    activeIconColor: 'var(--favorite-outline)',
    activeIconFill: 'var(--favorite)',
  },
] as const
const view = shallowRef<'hosts' | 'favorites'>('hosts')
const favorites = computed(() => view.value === 'favorites')
const input = useTemplateRef('input')
const tabs = useTemplateRef('tabs')
const groupSections = useTemplateRef('groupSections')
const collapsedStorageKey = 'hostCollapsedGroups'
function readCollapsedGroups(): string[] {
  try {
    return parseCollapsedGroups(localStorage.getItem(collapsedStorageKey))
  } catch {
    return []
  }
}

const query = shallowRef('')
const needle = computed(() => query.value.trim().toLowerCase())
const hiddenGroups = reactive(new Set<string>(readCollapsedGroups()))
const hiddenMatches = reactive(new Set<string>())
const collapsed = computed(() => (needle.value ? hiddenMatches : hiddenGroups))
watch(needle, () => hiddenMatches.clear())

function persistCollapsed() {
  try {
    if (hiddenGroups.size) localStorage.setItem(collapsedStorageKey, JSON.stringify([...hiddenGroups]))
    else localStorage.removeItem(collapsedStorageKey)
  } catch {
    // Ignore storage write errors so expanding/collapsing groups stays responsive.
  }
}

watch([() => props.hosts, () => props.groups], ([hosts, groups]) => {
  if (!hosts || !hiddenGroups.size) return
  const valid = new Set(groups)
  let changed = false
  for (const name of [...hiddenGroups]) {
    if (!name || !valid.has(name)) {
      hiddenGroups.delete(name)
      changed = true
    }
  }
  if (changed) persistCollapsed()
})

const drag = useHostDrag({
  enabled: () => !needle.value && !props.busy && !props.error && !!props.hosts,
  view: () => view.value,
  hosts: () => props.hosts ?? [],
  groups: () => props.groups,
  isGroupFolded: (group) => collapsed.value.has(group),
  expandGroup: (group) => {
    if (collapsed.value.delete(group) && !needle.value) persistCollapsed()
  },
  onReorderGroups: (names) => emit('reorderGroups', names),
  onReorderHosts: (order) => emit('reorderHosts', order),
})
watch([view, needle], () => drag.cancel())

const sections = computed(() => {
  if (!props.hosts) return { hosts: [], favorites: [] }
  const buckets = new Map<string, Host[]>()
  const starred: Host[] = []
  const matches = (text: string) => text.toLowerCase().includes(needle.value)
  for (const name of props.groups) buckets.set(name, [])
  for (const host of props.hosts) {
    if (needle.value && ![host.name, host.address, host.user, host.group || t('未分组')].some(matches)) continue
    if (host.favorite) starred.push(host)
    if (!buckets.has(host.group)) buckets.set(host.group, [])
    buckets.get(host.group)!.push(host)
  }
  const hosts = [...buckets]
    .filter(([name, items]) => items.length || (name && matches(name)))
    .map(([name, items]) => ({ name, items, folded: name ? collapsed.value.has(name) : false }))
  return { hosts, favorites: starred.length ? [{ name: '', items: starred, folded: false }] : [] }
})

const emptyState = computed(() => {
  if (needle.value) {
    const noMatch = {
      tone: 'search' as const,
      icon: Search,
      message: t('没有匹配的主机'),
      hint: t('试试搜索主机名、地址或分组'),
      action: t('清除搜索'),
      run: clearSearch,
    }
    return { hosts: noMatch, favorites: noMatch }
  }
  return {
    hosts: {
      tone: 'hosts' as const,
      icon: Server,
      message: t('暂无保存的主机'),
      hint: t('保存常用地址、凭据与跳板配置'),
      action: t('新建主机'),
      run: () => create(),
    },
    favorites: {
      tone: 'favorites' as const,
      icon: Star,
      message: t('还没有收藏主机'),
      hint: t('收藏常用主机后，会集中显示在这里'),
      action: t('显示全部'),
      run: showAll,
    },
  }
})

function create(group = '') {
  emit('create', { ...emptyHost(), group, favorite: favorites.value })
}
function toggleGroup(group: string) {
  if (!collapsed.value.delete(group)) collapsed.value.add(group)
  if (!needle.value) persistCollapsed()
}
function expandAllGroups() {
  if (!collapsed.value.size) return
  collapsed.value.clear()
  if (!needle.value) persistCollapsed()
}
function collapseAllGroups() {
  const names = sections.value.hosts.map((section) => section.name).filter(Boolean)
  if (!names.length) return
  let changed = false
  for (const name of names) {
    if (!collapsed.value.has(name)) {
      collapsed.value.add(name)
      changed = true
    }
  }
  if (changed && !needle.value) persistCollapsed()
}
function libraryActions(tab: 'hosts' | 'favorites'): Action[] {
  if (tab === 'favorites') {
    return [
      { label: t('新建主机'), icon: Plus, shortcut: shortcutLabel('newHost'), run: () => create() },
      { label: t('显示全部'), icon: Server, separatorBefore: true, run: showAll },
    ]
  }
  const items: Action[] = [
    { label: t('新建主机'), icon: Plus, shortcut: shortcutLabel('newHost'), run: () => create() },
    { label: t('新建分组'), icon: FolderPlus, disabled: !props.hosts, run: () => emit('createGroup') },
    { label: t('从 ~/.ssh/config 导入'), icon: Download, separatorBefore: true, run: () => emit('importSsh') },
  ]
  const namedSections = sections.value.hosts.filter((section) => section.name !== '')
  if (namedSections.length) {
    const anyFolded = namedSections.some((section) => section.folded)
    const anyExpanded = namedSections.some((section) => !section.folded)
    items.push(
      {
        label: t('展开全部分组'),
        icon: ChevronsUpDown,
        disabled: !anyFolded,
        separatorBefore: true,
        run: expandAllGroups,
      },
      {
        label: t('折叠全部分组'),
        icon: ChevronsDownUp,
        disabled: !anyExpanded,
        run: collapseAllGroups,
      },
    )
  }
  return items
}
function onLibraryContextMenu(event: MouseEvent) {
  if (!drag.dragging.value) return
  event.preventDefault()
  event.stopImmediatePropagation()
}
function groupActions(name: string): Action[] {
  return [
    { label: t('新建主机'), icon: Plus, run: () => create(name) },
    { label: t('重命名分组'), icon: Pencil, separatorBefore: true, run: () => emit('renameGroup', name) },
    { label: t('删除分组'), icon: Trash2, danger: true, separatorBefore: true, run: () => emit('deleteGroup', name) },
  ]
}
function clearSearch() {
  query.value = ''
  void nextTick(() => input.value?.focus())
}
function showAll() {
  view.value = 'hosts'
  void nextTick(() => tabs.value?.focus())
}
function reveal(group: string, favorite = false) {
  query.value = ''
  if (!favorite) view.value = 'hosts'
  if (group && hiddenGroups.delete(group)) persistCollapsed()
  void nextTick(() => {
    const target = groupSections.value?.find((el) => el.dataset.groupSection === group)
    target?.scrollIntoView({ block: 'nearest' })
  })
}
function revealHost(hostId: string, group: string) {
  if (!hostId || needle.value) return
  if (group && hiddenGroups.delete(group)) persistCollapsed()
  void nextTick(() => {
    const scope = groupSections.value?.find((el) => el.dataset.groupSection === group)
    const row = scope?.querySelector<HTMLElement>(`[data-host-id="${CSS.escape(hostId)}"]`)
    row?.scrollIntoView({ block: 'nearest' })
  })
}
function resetCollapsed() {
  hiddenGroups.clear()
  hiddenMatches.clear()
}
defineExpose({ focus: () => input.value?.focus({ preventScroll: true }), reveal, revealHost, resetCollapsed })
</script>

<template>
  <aside>
    <div class="search input-group">
      <label @pointerdown.left.self.prevent="input?.focus()">
        <Search />
        <input
          ref="input"
          v-model="query"
          :placeholder="t('搜索主机')"
          :aria-label="t('搜索主机')"
          spellcheck="false"
          @keydown.esc="clearSearch"
        />
        <kbd v-if="!query && shortcutLabel('findHost')">{{ shortcutLabel('findHost', ' ') }}</kbd>
      </label>
      <button v-if="query" class="icon-btn" :aria-label="t('清除搜索')" @click="clearSearch">
        <X :size="14" />
      </button>
    </div>
    <AppTabs ref="tabs" v-model="view" :label="t('主机视图')" :items="views">
      <template #actions>
        <div class="group-action" :inert="favorites" :aria-hidden="favorites">
          <AppTooltip :text="t('新建分组')" side="right" :side-offset="48" :disabled="favorites">
            <button class="icon-btn" :disabled="!hosts" :aria-label="t('新建分组')" @click="emit('createGroup')">
              <FolderPlus :size="17" />
            </button>
          </AppTooltip>
        </div>
        <AppTooltip :text="shortcutHint('newHost')" side="right">
          <button class="icon-btn" :aria-label="t('新建主机')" @click="create()">
            <Plus :size="18" />
          </button>
        </AppTooltip>
      </template>
      <template #default="{ value }">
        <ActionMenu context :label="t('主机库操作')" :items="() => libraryActions(value)">
          <div
            class="library"
            :class="{ dragging: drag.dragging.value }"
            :aria-busy="!hosts && !error"
            @click.capture="drag.afterDrag"
            @contextmenu.capture="onLibraryContextMenu"
          >
          <div v-if="error" class="warning px-2" role="alert">
            {{ error }}
            <button class="link" @click="emit('reload')">{{ t('重新加载') }}</button>
          </div>
          <Transition v-else name="empty">
            <div v-if="hosts && !sections[value].length" class="empty">
              <div class="empty-badge" :data-tone="emptyState[value].tone" aria-hidden="true">
                <component :is="emptyState[value].icon" :size="20" class="empty-icon" />
              </div>
              <p class="empty-title" role="status">{{ emptyState[value].message }}</p>
              <p class="empty-hint">{{ emptyState[value].hint }}</p>
              <div class="empty-actions">
                <button class="link" @click="emptyState[value].run">{{ emptyState[value].action }}</button>
                <button v-if="value === 'hosts' && !needle" class="link secondary-link" @click="emit('importSsh')">
                  {{ t('从 ~/.ssh/config 导入') }}
                </button>
              </div>
            </div>
          </Transition>
          <section
            v-for="{ name, items, folded } in sections[value]"
            :key="name"
            ref="groupSections"
            :data-group-section="value === 'hosts' ? name : undefined"
            :class="{
              'drag-source': value === 'hosts' && drag.draggedGroup.value === name && name !== '',
              'ungrouped-section': value === 'hosts' && !name && sections[value].length > 1,
            }"
          >
            <ActionMenu
              v-if="value === 'hosts' && name"
              v-slot="{ open }"
              context
              :label="t('{0} 分组操作', name)"
              :items="() => groupActions(name)"
            >
              <div
                class="group-header"
                :class="{ 'drop-into': drag.dropIntoGroup.value === name, 'menu-open': open }"
                :data-group="name"
                @pointerdown="drag.startGroupDrag($event, name, items.length)"
              >
                <button class="group-title" :aria-expanded="!folded" @click="toggleGroup(name)">
                  <ChevronDown :size="14" :class="{ '-rotate-90': folded }" />
                  <Folder />
                  <span class="truncate">{{ name }}</span>
                  <span class="count">{{ items.length }}</span>
                </button>
                <div class="group-end">
                  <AppTooltip
                    :text="t('在此分组新建主机')"
                    side="right"
                    :disabled="drag.dragging.value || open"
                  >
                    <button
                      class="icon-btn"
                      :aria-label="t('在{0}中新建主机', name)"
                      @click="create(name)"
                    >
                      <Plus />
                    </button>
                  </AppTooltip>
                  <ActionMenu
                    align="start"
                    :label="t('{0} 更多操作', name)"
                    :items="() => groupActions(name)"
                  />
                </div>
              </div>
            </ActionMenu>
            <div class="group-body" :inert="folded">
              <div class="rows" :class="{ grouped: value === 'hosts' && !!name }">
                <button
                  v-if="!items.length"
                  class="link text-action add-to-group"
                  :aria-label="t('在{0}中新建主机', name)"
                  @click="create(name)"
                >
                  <Plus :size="14" /> {{ t('添加主机') }}
                </button>
                <div
                  v-for="host in items"
                  :key="host.id"
                  class="host-item"
                  :class="{ 'drag-source': drag.draggedHostId.value === host.id }"
                  :data-host-id="host.id"
                  @pointerdown="drag.startHostDrag($event, host)"
                >
                  <HostRow
                    :host="host"
                    :selected="selected === host.id"
                    :status="statuses?.[host.id]"
                    :sessions="sessions?.[host.id]"
                    :in-favorites="value === 'favorites'"
                    :dragging="drag.dragging.value"
                    @connect="emit('connect', host)"
                    @new-session="emit('newSession', host)"
                    @select-tab="emit('selectTab', $event)"
                    @close-tab="emit('closeTab', $event)"
                    @files="emit('files', host)"
                    @project="emit('project', host)"
                    @edit="emit('edit', host)"
                    @move="emit('move', host)"
                    @favorite="emit('favorite', host)"
                    @remove="emit('remove', host)"
                  />
                </div>
              </div>
            </div>
          </section>
          <div
            v-if="drag.dropLine.value && value === view"
            class="drop-indicator"
            aria-hidden="true"
            :style="{
              top: drag.dropLine.value.top + 'px',
              left: drag.dropLine.value.left + 'px',
              width: drag.dropLine.value.width + 'px',
            }"
          />
          </div>
        </ActionMenu>
      </template>
    </AppTabs>
    <Teleport to="body">
      <div
        v-if="drag.ghost.value"
        class="drag-ghost popup-surface"
        aria-hidden="true"
        :style="{
          left: drag.ghost.value.x + 'px',
          top: drag.ghost.value.y + 'px',
          width: drag.ghost.value.width + 'px',
        }"
      >
        <template v-if="drag.ghost.value.kind === 'group'">
          <div class="ghost-group">
            <Folder :size="16" />
            <span class="truncate">{{ drag.ghost.value.group }}</span>
            <span class="count">{{ drag.ghost.value.count }}</span>
          </div>
        </template>
        <template v-else>
          <div class="ghost-host">
            <span class="ghost-server" :style="hostBadgeStyle(drag.ghost.value.host.color, drag.ghost.value.host.icon)">
              <component :is="hostIconComponent(drag.ghost.value.host.icon)" :size="16" />
            </span>
            <span class="ghost-name">
              <Star v-if="drag.ghost.value.host.favorite" :size="12" class="ghost-gold" fill="currentColor" />
              <span class="truncate">{{ drag.ghost.value.host.name }}</span>
            </span>
            <small class="truncate">{{ formatTarget(drag.ghost.value.host, false) }}</small>
          </div>
        </template>
      </div>
    </Teleport>
    <button class="settings" :aria-keyshortcuts="ariaShortcuts('settings')" @click="emit('settings')">
      <Settings2 />
      {{ t('设置') }}
      <span v-if="updateAvailable" class="update">{{ t('有新版本') }}</span>
      <span v-else>{{ mode }}</span>
    </button>
  </aside>
</template>

<style scoped>
aside {
  display: flex;
  flex-direction: column;
  flex: none;
  width: var(--rail);
  margin-inline-start: calc(-1 * var(--rail) * var(--rail-fold));
  background: var(--sidebar);
  padding: 12px;
  min-height: 0;
}
aside[inert] {
  --rail-fold: 1;
  opacity: 0;
}
.search,
.group-header,
.group-title,
.settings {
  display: flex;
  align-items: center;
}
.search,
.settings {
  flex: none;
  height: var(--control-height);
  gap: 8px;
  border-radius: var(--control-radius);
}
.search {
  background: var(--search);
  border: 1px solid var(--search-border);
  padding: 0 10px;
  color: var(--muted);
  margin-bottom: 10px;
}
.search:focus-within {
  border-color: var(--accent);
  box-shadow: var(--focus-ring);
}
.search input {
  color: var(--ink);
}
.search kbd {
  max-width: 50%;
  overflow: hidden;
  text-overflow: ellipsis;
  border: none;
  background: none;
  padding: 0;
}
.search button {
  margin-right: -6px;
}
.group-action {
  display: flex;
}
.group-action[inert] {
  opacity: 0;
  visibility: hidden;
}
.library {
  position: relative;
  min-height: 100%;
  display: flex;
  flex-direction: column;
  padding-block: 8px;
}
.library.dragging,
.library.dragging * {
  cursor: grabbing !important;
}
.drag-source {
  opacity: 0.35;
}
.group-header.drop-into {
  border-radius: var(--control-radius);
  background: var(--accent-soft);
  box-shadow: inset 0 0 0 1px var(--accent);
}
.drop-indicator {
  position: absolute;
  height: 2px;
  border-radius: 999px;
  background: var(--accent);
  pointer-events: none;
  z-index: 4;
}
.drop-indicator::before {
  content: '';
  position: absolute;
  left: -3px;
  top: -2.5px;
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--accent);
}
.empty {
  flex: 1;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  padding: 24px 12px 48px;
  text-align: center;
}
.empty-badge {
  display: grid;
  place-items: center;
  width: 44px;
  height: 44px;
  border-radius: 13px;
  border: 1px solid var(--separator);
  background: var(--hover);
  color: var(--muted);
}
.empty-badge[data-tone='hosts'] {
  border-color: color-mix(in srgb, var(--accent) 20%, transparent);
  background: var(--accent-soft);
  color: var(--accent);
}
.empty-badge[data-tone='favorites'] {
  border-color: color-mix(in srgb, var(--favorite) 26%, transparent);
  background: color-mix(in srgb, var(--favorite) 14%, transparent);
  color: var(--favorite);
}
.empty-icon {
  stroke-width: 1.7;
}
.empty-title {
  margin: 14px 0 4px;
  font-size: 13.5px;
  font-weight: 560;
  line-height: 1.4;
  color: var(--ink);
}
.empty-hint {
  margin: 0;
  max-width: 204px;
  font-size: 12px;
  line-height: 1.55;
  color: var(--muted);
  text-wrap: balance;
}
.empty-actions {
  display: flex;
  flex-direction: column;
  align-items: center;
  margin-top: 8px;
}
.empty-leave-active {
  display: none;
}
.link {
  height: var(--control-height);
  padding: 0 10px;
  border-radius: var(--control-radius);
  font-size: 13px;
}
.link:hover {
  color: var(--accent-hover);
  background-color: var(--accent-soft);
}
.empty .link {
  /* Keep the 36px hit target while insetting the hover fill. */
  margin-top: 4px;
  border: 4px solid transparent;
  padding-inline: 6px;
  border-radius: 10px;
  background-clip: padding-box;
  outline-offset: -4px;
}
.empty .secondary-link {
  margin-top: 0;
  color: var(--muted);
}
.empty .secondary-link:hover {
  color: var(--accent-hover);
}
.group-header {
  --group-hover-bg: color-mix(in srgb, var(--ink) 5%, var(--sidebar));
  position: relative;
  border-radius: var(--control-radius);
  overflow: clip;
}
.group-header:hover,
.group-header.menu-open,
.group-header:has(.group-end :is(:focus-visible, [aria-expanded='true'])) {
  background: var(--group-hover-bg);
}
.group-header:hover .group-title,
.group-header.menu-open .group-title,
.group-header:has(.group-end :is(:focus-visible, [aria-expanded='true'])) .group-title {
  color: var(--ink);
}
.group-end {
  position: absolute;
  inset: 0 0 0 auto;
  display: flex;
  align-items: center;
  gap: 2px;
  padding: 0 4px 0 24px;
  border-radius: 0 var(--control-radius) var(--control-radius) 0;
  background: linear-gradient(to right, transparent, var(--group-hover-bg) 20px);
  opacity: 0;
  pointer-events: none;
}
.library:not(.dragging) .group-header:not(.drop-into):hover .group-end,
.library:not(.dragging) .group-header:not(.drop-into).menu-open .group-end,
.library:not(.dragging) .group-header:not(.drop-into):has(.group-end :is(:focus-visible, [aria-expanded='true'])) .group-end {
  opacity: 1;
  pointer-events: auto;
}
@media (hover: none) {
  .group-end {
    opacity: 1;
    pointer-events: auto;
  }
}
.group-title {
  flex: 1;
  min-width: 0;
  height: var(--control-height);
  gap: 7px;
  padding: 0 12px 0 8px;
  border-radius: var(--control-radius);
  color: var(--label);
  font-size: 13px;
  font-weight: 550;
}
.group-title svg,
.count {
  color: var(--muted);
}
.count {
  margin-left: auto;
  font-size: 12px;
  font-variant-numeric: tabular-nums;
}
.group-body {
  display: grid;
  grid-template-rows: 1fr;
}
.group-body[inert] {
  grid-template-rows: 0fr;
  opacity: 0;
}
.ungrouped-section {
  margin-top: 6px;
}
.rows {
  min-width: 0;
  min-height: 0;
  overflow: clip;
}
.rows.grouped {
  padding-inline-start: 12px;
}
.add-to-group {
  margin-left: 8px;
}
.settings {
  padding-inline: 11px;
  color: var(--action-ink);
}
.settings:hover {
  background: var(--hover);
}
.settings .update {
  color: var(--accent);
}
.settings span {
  margin-left: auto;
  font-size: 12px;
  color: var(--muted);
}
.drag-ghost {
  position: fixed;
  z-index: 40;
  pointer-events: none;
  border-radius: var(--control-radius);
  opacity: 0.94;
  transform: scale(1.015);
  transform-origin: center;
}
.ghost-group {
  display: flex;
  align-items: center;
  gap: 7px;
  height: var(--control-height);
  padding: 0 10px;
  color: var(--ink);
  font-size: 13px;
  font-weight: 550;
}
.ghost-group svg {
  color: var(--muted);
}
.ghost-host {
  --line: 16px;
  display: grid;
  grid-template-columns: calc(2 * var(--line)) minmax(0, 1fr);
  column-gap: 8px;
  line-height: var(--line);
  padding: 10px 10px 10px 8px;
}
.ghost-server {
  grid-row: span 2;
  display: grid;
  place-items: center;
  background: var(--accent-soft);
  color: var(--accent);
  border-radius: var(--control-radius);
}
.ghost-name {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 13px;
  font-weight: 520;
  color: var(--ink);
}
.ghost-host small {
  color: var(--muted);
  font-size: 12px;
}
.ghost-gold {
  color: var(--favorite);
}
@media (prefers-reduced-motion: no-preference) {
  .group-action {
    transition: opacity 140ms var(--ease);
  }
  .group-action[inert] {
    transition-property: opacity, visibility;
  }
  .group-action .icon-btn:active > svg {
    scale: none;
  }
  .empty-enter-active {
    transition: opacity 150ms var(--ease);
  }
  .empty-enter-from {
    opacity: 0;
  }
  aside {
    transition:
      var(--rail-motion),
      opacity 200ms var(--ease);
  }
  .group-header {
    transition: background-color 130ms var(--ease);
  }
  .group-end {
    transition: opacity 130ms var(--ease);
  }
  .group-body {
    transition:
      grid-template-rows 200ms var(--ease),
      opacity 160ms var(--ease);
  }
  .group-title svg {
    transition: rotate 180ms var(--ease);
  }
}
</style>
