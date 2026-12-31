<script setup lang="ts">
import { t } from '../i18n.ts'
import { ariaShortcuts, shortcutHint, shortcutLabel } from '../shortcuts'
import { computed, nextTick, reactive, ref, shallowRef, useTemplateRef, watch } from 'vue'
import {
  Check,
  ChevronDown,
  ChevronsDownUp,
  ChevronsUpDown,
  Command,
  Download,
  Folder,
  FolderInput,
  FolderPlus,
  Gauge,
  ListChecks,
  Minus,
  Pencil,
  Plus,
  Search,
  Server,
  Settings2,
  SquareTerminal,
  Star,
  Trash2,
  X,
} from 'lucide-vue-next'
import { emptyHost, formatTarget } from '../composables/useHosts'
import { endSidebarFold, sidebarFolding } from '../composables/sidebarMotion'
import { useHostDrag, type ExternalHostDrag } from '../composables/useHostDrag'
import { useHostMarquee } from '../composables/useHostMarquee'
import { hostBadgeStyle } from '../hosts/appearance'
import { clearAllHostLatencies, hasAnyHostLatency, probeHostsLatency, probingBatch } from '../hosts/latency'
import { pruneHostSelection, selectHostRange, toggleHostSelection } from '../hosts/multiSelect'
import { parseGroupOrder } from '../hosts/order'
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
  canSplitHost?: boolean
  externalDrag?: ExternalHostDrag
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
  connectMany: [hosts: Host[]]
  newSession: [host: Host]
  splitHost: [host: Host, axis: 'x' | 'y']
  files: [host: Host]
  moveMany: [hosts: Host[]]
  favoriteMany: [hosts: Host[], favorite: boolean]
  removeMany: [hosts: Host[]]
  importSsh: []
  palette: []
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
const asideEl = useTemplateRef('asideEl')
const input = useTemplateRef('input')
const tabs = useTemplateRef('tabs')
const groupSections = useTemplateRef('groupSections')
const expandedStorageKey = 'hostExpandedGroups'
function readExpandedGroups(): string[] {
  try {
    return parseGroupOrder(localStorage.getItem(expandedStorageKey))
  } catch {
    return []
  }
}

const query = shallowRef('')
const needle = computed(() => query.value.trim().toLowerCase())
const selecting = shallowRef(false)
const selectedIds = ref<Set<string>>(new Set())
const selectionAnchor = shallowRef('')
const expandedGroups = reactive(new Set<string>(readExpandedGroups()))
const hiddenMatches = reactive(new Set<string>())
watch(needle, () => hiddenMatches.clear())

function isGroupFolded(group: string) {
  if (!group) return false
  return needle.value ? hiddenMatches.has(group) : !expandedGroups.has(group)
}

function persistExpanded() {
  try {
    if (expandedGroups.size) localStorage.setItem(expandedStorageKey, JSON.stringify([...expandedGroups]))
    else localStorage.removeItem(expandedStorageKey)
  } catch {
    // Ignore storage write errors so expanding/collapsing groups stays responsive.
  }
}

watch([() => props.hosts, () => props.groups], ([hosts, groups]) => {
  if (!hosts || !expandedGroups.size) return
  const valid = new Set(groups)
  let changed = false
  for (const name of [...expandedGroups]) {
    if (!name || !valid.has(name)) {
      expandedGroups.delete(name)
      changed = true
    }
  }
  if (changed) persistExpanded()
})

const drag = useHostDrag({
  enabled: () => !selecting.value && !needle.value && !props.busy && !props.error && !!props.hosts,
  view: () => view.value,
  hosts: () => props.hosts ?? [],
  groups: () => props.groups,
  isGroupFolded,
  expandGroup: (group) => {
    if (!group) return
    if (needle.value) {
      hiddenMatches.delete(group)
    } else if (!expandedGroups.has(group)) {
      expandedGroups.add(group)
      persistExpanded()
    }
  },
  onReorderGroups: (names) => emit('reorderGroups', names),
  onReorderHosts: (order) => emit('reorderHosts', order),
  externalDrag: () => props.externalDrag,
})
const marquee = useHostMarquee({
  enabled: () => !drag.dragging.value && !props.busy && !props.error && (visibleHostIds.value.length > 0 || selecting.value),
  selecting: () => selecting.value,
  selectedIds: () => selectedIds.value,
  onApply: (next, anchorId) => {
    if (!selecting.value && next.size > 0) selecting.value = true
    selectedIds.value = next
    if (anchorId) selectionAnchor.value = anchorId
  },
  onBlankClick: () => {
    clearSelection()
  },
  onFinish: (selectedCount, hadSelection, mode) => {
    if (selectedCount === 0 && (!hadSelection || mode === 'replace')) {
      clearSelection()
    }
  },
  onCancel: (base, wasSelecting) => {
    selectedIds.value = base
    selecting.value = wasSelecting
  },
})

function onLibraryClickCapture(event: MouseEvent) {
  drag.afterDrag(event)
  marquee.afterMarquee(event)
}

watch([view, needle], () => {
  drag.cancel()
  marquee.cancel()
})

watch(
  () => props.hosts,
  (list) => {
    if (!list) return
    const valid = new Set(list.map((h) => h.id))
    selectedIds.value = pruneHostSelection(selectedIds.value, valid)
    if (selectionAnchor.value && !valid.has(selectionAnchor.value)) selectionAnchor.value = ''
    if (!list.length && selecting.value) clearSelection()
  },
)

const visibleHostIds = computed(() => {
  const out: string[] = []
  for (const section of sections.value[view.value]) {
    if (section.folded) continue
    for (const host of section.items) out.push(host.id)
  }
  return out
})

const selectedHosts = computed(() => {
  if (!props.hosts || !selectedIds.value.size) return []
  return props.hosts.filter((h) => selectedIds.value.has(h.id))
})

const allVisibleSelected = computed(
  () => visibleHostIds.value.length > 0 && visibleHostIds.value.every((id) => selectedIds.value.has(id)),
)

const allSelectedFavorited = computed(
  () => selectedHosts.value.length > 0 && selectedHosts.value.every((h) => h.favorite),
)

function clearSelection() {
  selecting.value = false
  selectedIds.value = new Set()
  selectionAnchor.value = ''
}

function enterMultiSelect(initialId?: string) {
  drag.cancel()
  selecting.value = true
  if (initialId) {
    selectedIds.value = new Set([initialId])
    selectionAnchor.value = initialId
  } else {
    selectedIds.value = new Set()
    selectionAnchor.value = ''
  }
}

function onToggleHostSelect(hostId: string, shift: boolean) {
  drag.cancel()
  if (!selecting.value) selecting.value = true
  if (shift && (selectionAnchor.value || props.selected)) {
    const anchor = selectionAnchor.value || props.selected || ''
    selectedIds.value = selectHostRange(visibleHostIds.value, selectedIds.value, anchor, hostId, true)
  } else {
    selectedIds.value = toggleHostSelection(selectedIds.value, hostId)
  }
  selectionAnchor.value = hostId
}

function toggleSelectAllVisible(checked: boolean) {
  if (!checked) {
    const next = new Set(selectedIds.value)
    for (const id of visibleHostIds.value) next.delete(id)
    selectedIds.value = next
    return
  }
  const next = new Set(selectedIds.value)
  for (const id of visibleHostIds.value) next.add(id)
  selectedIds.value = next
}

function groupSelectionState(items: Host[]): 'all' | 'some' | 'none' {
  if (!items.length) return 'none'
  let count = 0
  for (const h of items) {
    if (selectedIds.value.has(h.id)) count++
  }
  if (count === 0) return 'none'
  return count === items.length ? 'all' : 'some'
}

function toggleGroupSelection(groupName: string) {
  const section = sections.value.hosts.find((s) => s.name === groupName)
  if (!section || !section.items.length) return
  if (!selecting.value) selecting.value = true
  const allChecked = section.items.every((h) => selectedIds.value.has(h.id))
  const next = new Set(selectedIds.value)
  for (const h of section.items) {
    if (allChecked) next.delete(h.id)
    else next.add(h.id)
  }
  selectedIds.value = next
}

function multiActions(): Action[] {
  const items = selectedHosts.value
  const count = items.length
  const unstar = allSelectedFavorited.value
  return [
    {
      label: t('连接 ({0})', count),
      icon: SquareTerminal,
      disabled: !count,
      run: () => {
        if (!count) return
        emit('connectMany', items)
        clearSelection()
      },
    },
    {
      label: t('测试延迟 ({0})', count),
      icon: Gauge,
      disabled: !count || probingBatch.value,
      run: () => count && void probeHostsLatency(items),
    },
    {
      label: t('移动到分组'),
      icon: FolderInput,
      separatorBefore: true,
      disabled: !count,
      run: () => count && emit('moveMany', items),
    },
    {
      label: unstar ? t('取消收藏') : t('收藏主机'),
      icon: Star,
      disabled: !count,
      run: () => count && emit('favoriteMany', items, !unstar),
    },
    {
      label: t('删除 ({0})', count),
      icon: Trash2,
      danger: true,
      separatorBefore: true,
      disabled: !count,
      run: () => count && emit('removeMany', items),
    },
    {
      label: t('退出多选'),
      icon: X,
      separatorBefore: true,
      run: clearSelection,
    },
  ]
}

function onAsideKeydown(event: KeyboardEvent) {
  if (!selecting.value || document.activeElement === input.value) return
  if (event.key === 'Escape') {
    event.preventDefault()
    clearSelection()
    return
  }
  if ((event.ctrlKey || event.metaKey) && !event.altKey && !event.shiftKey && event.key.toLowerCase() === 'a') {
    event.preventDefault()
    toggleSelectAllVisible(!allVisibleSelected.value)
  }
}

const sections = computed(() => {
  const sourceHosts = drag.liveHosts.value ?? props.hosts
  const sourceGroups = drag.liveGroups.value ?? props.groups
  if (!sourceHosts) return { hosts: [], favorites: [] }
  const buckets = new Map<string, Host[]>()
  const starred: Host[] = []
  const matches = (text: string) => text.toLowerCase().includes(needle.value)
  for (const name of sourceGroups) buckets.set(name, [])
  for (const host of sourceHosts) {
    if (needle.value && ![host.name, host.address, host.user, host.group || t('未分组')].some(matches)) continue
    if (host.favorite) starred.push(host)
    if (!buckets.has(host.group)) buckets.set(host.group, [])
    buckets.get(host.group)!.push(host)
  }
  const hosts = [...buckets]
    .filter(([name, items]) => items.length || (name && matches(name)))
    .map(([name, items]) => ({ name, items, folded: isGroupFolded(name) }))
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
  if (!group) return
  if (needle.value) {
    if (!hiddenMatches.delete(group)) hiddenMatches.add(group)
    return
  }
  if (!expandedGroups.delete(group)) expandedGroups.add(group)
  persistExpanded()
}
function expandAllGroups() {
  if (needle.value) {
    hiddenMatches.clear()
    return
  }
  const names = sections.value.hosts.map((section) => section.name).filter(Boolean)
  if (!names.length) return
  let changed = false
  for (const name of names) {
    if (!expandedGroups.has(name)) {
      expandedGroups.add(name)
      changed = true
    }
  }
  if (changed) persistExpanded()
}
function collapseAllGroups() {
  if (needle.value) {
    for (const section of sections.value.hosts) {
      if (section.name) hiddenMatches.add(section.name)
    }
    return
  }
  if (!expandedGroups.size) return
  expandedGroups.clear()
  persistExpanded()
}
function libraryActions(tab: 'hosts' | 'favorites'): Action[] {
  if (tab === 'favorites') {
    return [
      { label: t('新建主机'), icon: Plus, shortcut: shortcutLabel('newHost'), run: () => create() },
      ...(sections.value.favorites.length
        ? [
            {
              label: selecting.value ? t('退出多选') : t('多选'),
              icon: ListChecks,
              run: () => (selecting.value ? clearSelection() : enterMultiSelect()),
            },
          ]
        : []),
      ...(hasAnyHostLatency()
        ? [{ label: t('清除测速结果'), icon: X, run: clearAllHostLatencies }]
        : []),
      { label: t('显示全部'), icon: Server, separatorBefore: true, run: showAll },
    ]
  }
  const items: Action[] = [
    { label: t('新建主机'), icon: Plus, shortcut: shortcutLabel('newHost'), run: () => create() },
    { label: t('新建分组'), icon: FolderPlus, disabled: !props.hosts, run: () => emit('createGroup') },
    ...(props.hosts?.length
      ? [
          {
            label: selecting.value ? t('退出多选') : t('多选'),
            icon: ListChecks,
            separatorBefore: true,
            run: () => (selecting.value ? clearSelection() : enterMultiSelect()),
          },
          {
            label: t('全部测速'),
            icon: Gauge,
            disabled: probingBatch.value,
            run: () => props.hosts && void probeHostsLatency(props.hosts),
          },
          ...(hasAnyHostLatency()
            ? [
                {
                  label: t('清除测速结果'),
                  icon: X,
                  run: clearAllHostLatencies,
                },
              ]
            : []),
        ]
      : []),
    { label: t('命令面板'), icon: Command, shortcut: shortcutLabel('palette'), separatorBefore: true, run: () => emit('palette') },
    { label: t('从 ~/.ssh/config 导入'), icon: Download, run: () => emit('importSsh') },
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
  const section = sections.value.hosts.find((s) => s.name === name)
  const hasItems = !!section?.items.length
  const allChecked = hasItems && section!.items.every((h) => selectedIds.value.has(h.id))
  return [
    { label: t('新建主机'), icon: Plus, run: () => create(name) },
    ...(hasItems
      ? [
          {
            label: allChecked ? t('取消选择此分组') : t('选择此分组'),
            icon: ListChecks,
            run: () => toggleGroupSelection(name),
          },
        ]
      : []),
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
  if (group && !expandedGroups.has(group)) {
    expandedGroups.add(group)
    persistExpanded()
  }
  void nextTick(() => {
    const target = groupSections.value?.find((el) => el.dataset.groupSection === group)
    target?.scrollIntoView({ block: 'nearest' })
  })
}
function revealHost(hostId: string, group: string) {
  if (!hostId || needle.value) return
  if (view.value === 'favorites') {
    void nextTick(() => {
      const row = asideEl.value?.querySelector<HTMLElement>(`[data-host-id="${CSS.escape(hostId)}"]`)
      row?.scrollIntoView({ block: 'nearest' })
    })
    return
  }
  if (group && !expandedGroups.has(group)) {
    expandedGroups.add(group)
    persistExpanded()
  }
  void nextTick(() => {
    const scope = groupSections.value?.find((el) => el.dataset.groupSection === group)
    const row = scope?.querySelector<HTMLElement>(`[data-host-id="${CSS.escape(hostId)}"]`)
    row?.scrollIntoView({ block: 'nearest' })
  })
}
function resetCollapsed() {
  expandedGroups.clear()
  hiddenMatches.clear()
}
function onAsideTransitionEnd(event: TransitionEvent) {
  if (event.propertyName !== '--rail-fold') return
  const stillFolding = !!asideEl.value
    ?.getAnimations()
    .some((animation) => animation instanceof CSSTransition && animation.transitionProperty === '--rail-fold')
  if (!stillFolding) endSidebarFold()
}
defineExpose({
  focus: () => input.value?.focus({ preventScroll: true }),
  reveal,
  revealHost,
  resetCollapsed,
  clearSelection,
})
</script>

<template>
  <aside
    ref="asideEl"
    :class="{ folding: sidebarFolding }"
    @keydown="onAsideKeydown"
    @transitionend.self="onAsideTransitionEnd"
    @transitioncancel.self="onAsideTransitionEnd"
  >
    <div class="search input-group">
      <label @pointerdown.left.self.prevent="input?.focus()">
        <Search :size="14" />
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
        <X :size="13" />
      </button>
    </div>
    <AppTabs ref="tabs" v-model="view" :label="t('主机视图')" :items="views" :bar-hidden="selecting">
      <template #actions>
        <div class="group-action" :inert="favorites" :aria-hidden="favorites">
          <AppTooltip :text="t('新建分组')" side="bottom" :disabled="favorites">
            <button class="icon-btn bar-action" :disabled="!hosts" :aria-label="t('新建分组')" @click="emit('createGroup')">
              <FolderPlus :size="15" />
            </button>
          </AppTooltip>
        </div>
        <AppTooltip :text="shortcutHint('newHost')" side="bottom">
          <button class="icon-btn bar-action" :aria-label="t('新建主机')" @click="create()">
            <Plus :size="16" />
          </button>
        </AppTooltip>
      </template>
      <template #bar-overlay>
        <div v-if="selecting" class="select-head">
          <span class="select-status" :class="{ active: selectedHosts.length > 0 }">
            {{ selectedHosts.length ? t('已选 {0} 项', selectedHosts.length) : t('选择主机') }}
          </span>
          <div class="select-head-end">
            <button
              type="button"
              class="select-toggle-all"
              :disabled="!visibleHostIds.length"
              @click="toggleSelectAllVisible(!allVisibleSelected)"
            >
              {{ allVisibleSelected ? t('取消全选') : t('全选') }}
            </button>
            <AppTooltip :text="t('退出多选')" side="bottom">
              <button type="button" class="icon-btn select-exit" :aria-label="t('退出多选')" @click="clearSelection">
                <X :size="15" />
              </button>
            </AppTooltip>
          </div>
        </div>
      </template>
      <template #default="{ value }">
        <ActionMenu context :label="t('主机库操作')" :items="() => libraryActions(value)">
          <div
            class="library"
            :class="{ dragging: drag.dragging.value, marqueeing: marquee.active.value }"
            :aria-busy="!hosts && !error"
            @pointerdown="marquee.start"
            @click.capture="onLibraryClickCapture"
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
                  <Folder :size="15" />
                  <span class="truncate">{{ name }}</span>
                  <span class="count">{{ items.length }}</span>
                </button>
                <div v-if="!selecting" class="group-end">
                  <AppTooltip
                    :text="t('在此分组新建主机')"
                    side="top"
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
                <button
                  v-else-if="items.length"
                  type="button"
                  class="group-select-btn"
                  :aria-label="
                    groupSelectionState(items) === 'all' ? t('取消选择此分组') : t('选择此分组')
                  "
                  :aria-pressed="groupSelectionState(items) === 'all'"
                  @click.stop="toggleGroupSelection(name)"
                >
                  <span class="group-check-ring" :data-state="groupSelectionState(items)" aria-hidden="true">
                    <Check v-if="groupSelectionState(items) === 'all'" :size="10.5" />
                    <Minus v-else-if="groupSelectionState(items) === 'some'" :size="10" />
                  </span>
                </button>
              </div>
            </ActionMenu>
            <div class="group-body" :inert="folded">
              <div class="rows" :class="{ grouped: value === 'hosts' && !!name }">
                <button
                  v-if="!items.length"
                  type="button"
                  class="empty-group-row"
                  :aria-label="t('在{0}中新建主机', name)"
                  @click="create(name)"
                >
                  <Plus :size="13" aria-hidden="true" />
                  <span>{{ t('添加主机') }}</span>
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
                    :has-sessions="!!sessions?.[host.id]?.length"
                    :can-split="canSplitHost"
                    :in-favorites="value === 'favorites'"
                    :dragging="drag.dragging.value || marquee.active.value"
                    :selecting="selecting"
                    :checked="selectedIds.has(host.id)"
                    :multi-actions="multiActions"
                    @connect="emit('connect', host)"
                    @new-session="emit('newSession', host)"
                    @split="emit('splitHost', host, $event)"
                    @files="emit('files', host)"
                    @edit="emit('edit', host)"
                    @move="emit('move', host)"
                    @favorite="emit('favorite', host)"
                    @remove="emit('remove', host)"
                    @enter-select="enterMultiSelect(host.id)"
                    @toggle-select="onToggleHostSelect(host.id, $event)"
                  />
                </div>
              </div>
            </div>
          </section>
          <div
            v-if="marquee.rect.value && value === view"
            class="marquee-box"
            aria-hidden="true"
            :style="{
              left: marquee.rect.value.left + 'px',
              top: marquee.rect.value.top + 'px',
              width: marquee.rect.value.width + 'px',
              height: marquee.rect.value.height + 'px',
            }"
          />
          </div>
        </ActionMenu>
      </template>
    </AppTabs>
    <Teleport to="body">
      <div
        v-if="drag.ghost.value"
        class="drag-ghost"
        aria-hidden="true"
        :style="{
          left: drag.ghost.value.x + 'px',
          top: drag.ghost.value.y + 'px',
          width: drag.ghost.value.width + 'px',
        }"
      >
        <template v-if="drag.ghost.value.kind === 'group'">
          <div class="ghost-group">
            <Folder :size="15" />
            <span class="ghost-name truncate">{{ drag.ghost.value.group }}</span>
            <span class="ghost-count">{{ drag.ghost.value.count }}</span>
          </div>
        </template>
        <template v-else>
          <div class="ghost-host">
            <span class="ghost-badge" :style="hostBadgeStyle(drag.ghost.value.host.color, drag.ghost.value.host.icon)">
              <component :is="hostIconComponent(drag.ghost.value.host.icon)" :size="15" />
            </span>
            <span class="ghost-host-name">
              <Star
                v-if="drag.ghost.value.host.favorite && view !== 'favorites'"
                :size="11.5"
                class="ghost-gold"
                fill="currentColor"
              />
              <span class="truncate">{{ drag.ghost.value.host.name }}</span>
            </span>
            <small class="ghost-endpoint truncate">{{ formatTarget(drag.ghost.value.host, false) }}</small>
          </div>
        </template>
      </div>
    </Teleport>
    <div v-if="selecting" class="select-dock" role="toolbar" :aria-label="t('多选')">
      <AppTooltip :text="selectedHosts.length ? t('连接 ({0})', selectedHosts.length) : t('连接')" side="top">
        <button
          type="button"
          class="dock-primary"
          :disabled="!selectedHosts.length"
          :aria-label="t('连接')"
          @click="selectedHosts.length && (emit('connectMany', selectedHosts), clearSelection())"
        >
          <SquareTerminal :size="14" aria-hidden="true" />
          <span class="dock-primary-label truncate">{{ t('连接') }}</span>
        </button>
      </AppTooltip>
      <div class="dock-icons">
        <AppTooltip :text="t('测试延迟')" side="top">
          <button
            type="button"
            class="icon-btn dock-btn"
            :disabled="!selectedHosts.length || probingBatch"
            :aria-label="t('测试延迟')"
            @click="selectedHosts.length && void probeHostsLatency(selectedHosts)"
          >
            <Gauge :size="15" :class="{ 'loading-spin': probingBatch }" />
          </button>
        </AppTooltip>
        <AppTooltip :text="t('移动到分组')" side="top">
          <button
            type="button"
            class="icon-btn dock-btn"
            :disabled="!selectedHosts.length || busy"
            :aria-label="t('移动到分组')"
            @click="selectedHosts.length && emit('moveMany', selectedHosts)"
          >
            <FolderInput :size="15" />
          </button>
        </AppTooltip>
        <AppTooltip :text="allSelectedFavorited ? t('取消收藏') : t('收藏主机')" side="top">
          <button
            type="button"
            class="icon-btn dock-btn dock-star"
            :class="{ starred: allSelectedFavorited }"
            :aria-pressed="allSelectedFavorited"
            :disabled="!selectedHosts.length || busy"
            :aria-label="allSelectedFavorited ? t('取消收藏') : t('收藏主机')"
            @click="selectedHosts.length && emit('favoriteMany', selectedHosts, !allSelectedFavorited)"
          >
            <Star :size="15" />
          </button>
        </AppTooltip>
        <span class="dock-sep" aria-hidden="true" />
        <AppTooltip :text="t('删除')" side="top">
          <button
            type="button"
            class="icon-btn dock-btn danger"
            :disabled="!selectedHosts.length || busy"
            :aria-label="t('删除')"
            @click="selectedHosts.length && emit('removeMany', selectedHosts)"
          >
            <Trash2 :size="15" />
          </button>
        </AppTooltip>
      </div>
    </div>
    <div v-else class="sidebar-foot">
      <button class="settings" :aria-keyshortcuts="ariaShortcuts('settings')" @click="emit('settings')">
        <Settings2 :size="15" />
        {{ t('设置') }}
        <span v-if="updateAvailable" class="update">{{ t('有新版本') }}</span>
        <span v-else>{{ mode }}</span>
      </button>
    </div>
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
  padding: 8px 12px;
  min-height: 0;
  contain: layout paint;
}
aside.folding {
  will-change: margin-inline-start, opacity;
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
  height: 32px;
  gap: 7px;
  border-radius: 7px;
}
.search {
  background: var(--search);
  border: 1px solid var(--search-border);
  padding: 0 9px;
  color: var(--muted);
  margin-bottom: 6px;
}
.search:focus-within {
  border-color: var(--accent);
  box-shadow: var(--focus-ring);
}
.search input {
  color: var(--ink);
  font-size: 13px;
}
.search kbd {
  flex: none;
  max-width: 50%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  margin-right: -3px;
}
.search button {
  width: 22px;
  height: 22px;
  margin-right: -4px;
}
.bar-action {
  width: 26px;
  height: 26px;
  margin-bottom: 3px;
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
  padding-block: 6px;
}
.library.dragging,
.library.dragging * {
  cursor: grabbing !important;
}
/* Allow FLIP-animated host rows to glide smoothly across group boundaries without getting clipped,
   and snap auto-expanded folders to their true height immediately so drag hit-testing never jitters. */
.library.dragging .group-body:not([inert]) > .rows {
  overflow: visible;
}
.library.dragging .group-body {
  transition: none;
}
.library.marqueeing,
.library.marqueeing * {
  user-select: none;
}
.marquee-box {
  position: absolute;
  z-index: 8;
  pointer-events: none;
  border-radius: 4px;
  border: 1px solid color-mix(in srgb, var(--accent) 68%, transparent);
  background: color-mix(in srgb, var(--accent) 13%, transparent);
}
.host-item.drag-source,
section.drag-source {
  position: relative;
  z-index: 1;
  border-radius: 7px;
  background: var(--drop-bg);
  box-shadow: inset 0 0 0 1px var(--drop-border);
  pointer-events: none;
}
.host-item.drag-source > *,
section.drag-source > .group-header > *,
section.drag-source > .group-body {
  opacity: 0.42;
}
.group-header.drop-into {
  border-radius: var(--control-radius);
  background: var(--drop-bg);
  box-shadow: inset 0 0 0 1px var(--drop-border);
}
.empty {
  flex: 1;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: flex-start;
  padding: clamp(32px, 8vh, 72px) 12px 24px;
  text-align: center;
}
.empty-badge {
  display: grid;
  place-items: center;
  width: 40px;
  height: 40px;
  border-radius: var(--control-radius);
  background: var(--hover);
  color: var(--muted);
}
.empty-badge[data-tone='hosts'] {
  background: var(--accent-soft);
  color: var(--accent);
}
.empty-badge[data-tone='favorites'] {
  background: color-mix(in srgb, var(--favorite) 12%, transparent);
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
.library:not(.dragging, .marqueeing) .group-header:hover,
.group-header.menu-open,
.group-header:has(.group-end :is(:focus-visible, [aria-expanded='true'])) {
  background: var(--group-hover-bg);
}
.library:not(.dragging, .marqueeing) .group-header:hover .group-title,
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
  border-radius: 0 7px 7px 0;
  background: linear-gradient(to right, transparent, var(--group-hover-bg) 20px);
  opacity: 0;
  pointer-events: none;
}
.group-end :deep(.icon-btn) {
  width: 26px;
  height: 26px;
}
.library:not(.dragging, .marqueeing) .group-header:not(.drop-into):hover .group-end,
.library:not(.dragging, .marqueeing) .group-header:not(.drop-into).menu-open .group-end,
.library:not(.dragging, .marqueeing) .group-header:not(.drop-into):has(.group-end :is(:focus-visible, [aria-expanded='true'])) .group-end {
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
  height: 34px;
  gap: 7px;
  padding: 0 10px 0 8px;
  border-radius: 7px;
  color: var(--label);
  font-size: 13px;
  font-weight: 400;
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
  margin-top: 4px;
}
.rows {
  min-width: 0;
  min-height: 0;
  overflow: clip;
}
.rows.grouped {
  padding-inline-start: 10px;
}
.empty-group-row {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 5px;
  width: 100%;
  height: 32px;
  margin: 2px 0 4px;
  padding: 0 10px;
  border-radius: 7px;
  border: 1px dashed color-mix(in srgb, var(--ink) 12%, transparent);
  color: var(--muted);
  font-size: 12px;
  font-weight: 500;
}
.empty-group-row:hover {
  border-color: color-mix(in srgb, var(--accent) 40%, transparent);
  background: var(--accent-soft);
  color: var(--accent);
}
.sidebar-foot {
  flex: none;
  margin-top: 4px;
}
.settings {
  width: 100%;
  padding-inline: 8px;
  font-size: 13px;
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
  font-size: 11.5px;
  color: var(--muted);
}
.select-head {
  position: absolute;
  inset: 0 0 1px;
  z-index: 2;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
  padding: 0 0 3px 6px;
  background: var(--sidebar);
}
.select-status {
  min-width: 0;
  font-size: 12.5px;
  font-weight: 500;
  color: var(--muted);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.select-status.active {
  color: var(--ink);
}
.select-head-end {
  flex: none;
  display: flex;
  align-items: center;
  gap: 2px;
}
.select-toggle-all {
  height: 24px;
  padding: 0 7px;
  border-radius: 6px;
  font-size: 12px;
  color: var(--muted);
  white-space: nowrap;
}
.select-toggle-all:enabled:hover {
  background: var(--hover);
  color: var(--ink);
}
.select-exit {
  width: 26px;
  height: 26px;
}
.group-select-btn {
  flex: none;
  display: grid;
  place-items: center;
  width: 28px;
  height: 28px;
  margin-right: 7px;
  border-radius: 6px;
}
.group-select-btn:hover .group-check-ring[data-state='none'] {
  border-color: color-mix(in srgb, var(--accent) 55%, transparent);
}
.group-check-ring {
  display: grid;
  place-items: center;
  width: 16px;
  height: 16px;
  border-radius: 999px;
  border: 1.5px solid color-mix(in srgb, var(--ink) 20%, transparent);
  color: var(--accent-ink);
}
.group-check-ring svg {
  stroke-width: 3;
}
.group-check-ring[data-state='all'] {
  border-color: var(--accent-fill);
  background: var(--accent-fill);
}
.group-check-ring[data-state='some'] {
  border-color: var(--accent-fill);
  background: var(--accent-soft);
  color: var(--accent);
}
.select-dock {
  container-type: inline-size;
  flex: none;
  display: flex;
  align-items: center;
  gap: 4px;
  height: 32px;
  margin-top: 4px;
  padding: 2px;
  border-radius: var(--control-radius-sm);
  border: 1px solid var(--search-border);
  background: var(--search);
}
.dock-primary {
  flex: 1;
  min-width: 0;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 5px;
  height: 26px;
  padding: 0 9px;
  border-radius: 5px;
  font-size: 12px;
  font-weight: 500;
  background: var(--accent-fill);
  color: var(--accent-ink);
  white-space: nowrap;
}
.dock-primary:enabled:hover {
  background: var(--accent-fill-hover);
}
.dock-primary:disabled {
  background: var(--hover);
  color: var(--muted);
  opacity: 0.65;
}
.dock-icons {
  flex: none;
  display: flex;
  align-items: center;
  gap: 2px;
}
.dock-btn {
  width: 26px;
  height: 26px;
  border-radius: 5px;
  color: var(--label);
}
.dock-btn:enabled:hover {
  background: var(--hover);
  color: var(--ink);
}
.dock-star > svg {
  fill: transparent;
}
.dock-star.starred > svg {
  color: var(--favorite-outline);
  fill: var(--favorite);
}
.dock-btn.danger:enabled:hover {
  background: var(--danger-soft);
  color: var(--error);
}
.dock-sep {
  flex: none;
  width: 1px;
  height: 14px;
  margin-inline: 1px;
  background: var(--separator);
}
@container (max-width: 204px) {
  .dock-primary {
    flex: none;
    width: 26px;
    padding: 0;
  }
  .dock-primary-label {
    display: none;
  }
  .dock-icons {
    margin-left: auto;
  }
}
.drag-ghost {
  position: fixed;
  z-index: 40;
  pointer-events: none;
  border-radius: 8px;
  border: 1px solid var(--border);
  background: var(--panel);
  box-shadow: var(--dialog-shadow);
}
.ghost-group {
  display: flex;
  align-items: center;
  gap: 7px;
  height: 34px;
  padding: 0 10px 0 9px;
  color: var(--ink);
  font-size: 13px;
  font-weight: 400;
}
.ghost-group svg {
  flex: none;
  color: var(--muted);
}
.ghost-name {
  min-width: 0;
}
.ghost-count {
  margin-left: auto;
  flex: none;
  color: var(--muted);
  font-size: 12px;
  font-variant-numeric: tabular-nums;
}
.ghost-host {
  --line: 15px;
  display: grid;
  grid-template-columns: 28px minmax(0, 1fr);
  column-gap: 9px;
  row-gap: 1px;
  padding: 7px 10px 7px 7px;
  line-height: var(--line);
}
.ghost-badge {
  grid-row: span 2;
  align-self: center;
  display: grid;
  place-items: center;
  width: 28px;
  height: 28px;
  border-radius: 7px;
  background: var(--accent-soft);
  color: var(--accent);
}
.ghost-host-name {
  display: flex;
  align-items: center;
  gap: 5px;
  min-width: 0;
  color: var(--ink);
  font-size: 13px;
  font-weight: 400;
}
.ghost-gold {
  flex: none;
  color: var(--favorite);
}
.ghost-endpoint {
  color: var(--muted);
  font: 11.5px/var(--line) var(--mono);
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
  .empty-group-row {
    transition:
      opacity 140ms var(--ease),
      border-color 120ms var(--ease),
      background-color 120ms var(--ease),
      color 120ms var(--ease);
  }
  @starting-style {
    .empty-group-row {
      opacity: 0;
    }
  }
}
</style>
