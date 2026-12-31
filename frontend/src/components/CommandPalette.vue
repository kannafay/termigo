<script setup lang="ts">
import { computed, nextTick, shallowRef, useTemplateRef, watch, type Component } from 'vue'
import { Clipboard } from '@wailsio/runtime'
import {
  DialogContent,
  DialogOverlay,
  DialogPortal,
  DialogRoot,
  DialogTitle,
  type PointerDownOutsideEvent,
} from 'reka-ui'
import {
  Code2,
  Command,
  FileCode2,
  FolderOpen,
  Gauge,
  House,
  Import,
  KeyRound,
  LayoutGrid,
  Network,
  PanelLeft,
  Plus,
  Radio,
  Search,
  Server,
  Settings2,
  SquareTerminal,
} from 'lucide-vue-next'
import { t } from '../i18n.ts'
import { shortcutLabel } from '../shortcuts'
import type { Host } from '../desktop'
import type { Tab } from '../composables/useTabs'
import { formatTarget } from '../composables/useHosts'
import {
  filterPaletteItems,
  parsePaletteQuery,
  type PaletteCategory,
  type PaletteItem,
} from '../composables/commandPalette'
import { commandPreview, validSnippet, type Snippet } from '../terminal/snippets'
import { sessionPresets, type SessionPreset } from '../workspace/presets'
import { hostIconColorStyle } from '../hosts/appearance'
import { probeHostsLatency } from '../hosts/latency'
import { hostIconComponent } from './hostAppearance'
import { shellIcon } from './shellIcon'
import { useDialogLayer } from './ui/dialogLayer'
import ScrollArea from './ui/ScrollArea.vue'
import { toast } from '../toast'

const props = defineProps<{
  open: boolean
  tabs: Tab[]
  activeTab: number
  hosts: Host[]
  activeTerminalConnected: boolean
  activeTerminalCanForward?: boolean
}>()

const emit = defineEmits<{
  close: []
  selectTab: [key: number]
  connectHost: [host: Host, newSession: boolean]
  openSftp: [host: Host]
  openLocal: []
  newHost: []
  toggleSidebar: []
  openHome: []
  openSettings: [page?: string]
  openPresets: []
  openImportSsh: []
  restorePreset: [preset: SessionPreset]
  terminalSearch: []
  terminalSnippets: []
  terminalBroadcast: []
  terminalToggleSftp: []
  terminalForwards: []
  runSnippet: [text: string, execute: boolean]
}>()

const query = shallowRef('')
const activeIndex = shallowRef(0)
const snippets = shallowRef<Snippet[]>([])
const inputEl = useTemplateRef<HTMLInputElement>('inputEl')
const listEl = useTemplateRef<HTMLElement>('listEl')
const { depth } = useDialogLayer(() => props.open)

function loadSnippets(): Snippet[] {
  try {
    const raw = localStorage.getItem('terminalSnippets')
    if (!raw) return []
    const parsed = JSON.parse(raw)
    if (!Array.isArray(parsed)) return []
    return parsed.filter(validSnippet)
  } catch {
    return []
  }
}

watch(
  () => props.open,
  (open) => {
    if (!open) return
    query.value = ''
    activeIndex.value = 0
    snippets.value = loadSnippets()
    void nextTick(() => {
      inputEl.value?.focus({ preventScroll: true })
    })
  },
)

const prefixFilters = computed(() => [
  { prefix: '', label: t('全部') },
  { prefix: '# ', label: t('页签') },
  { prefix: '@ ', label: t('主机') },
  { prefix: '> ', label: t('操作') },
  { prefix: '! ', label: t('片段') },
  { prefix: '$ ', label: t('预设') },
])

const parsedQuery = computed(() => parsePaletteQuery(query.value))

function applyPrefix(prefix: string) {
  const { term } = parsePaletteQuery(query.value)
  query.value = prefix ? `${prefix}${term}` : term
  activeIndex.value = 0
  void nextTick(() => inputEl.value?.focus({ preventScroll: true }))
}

const iconMap: Record<string, Component> = {
  terminal: SquareTerminal,
  sftp: FolderOpen,
  editor: FileCode2,
  host: Server,
  plus: Plus,
  home: House,
  sidebar: PanelLeft,
  settings: Settings2,
  keys: KeyRound,
  presets: LayoutGrid,
  import: Import,
  search: Search,
  snippet: Code2,
  broadcast: Radio,
  forwards: Network,
  gauge: Gauge,
  command: Command,
}

function itemIcon(item: PaletteItem): Component {
  if (item.hostIcon) return hostIconComponent(item.hostIcon)
  if (item.shell) return shellIcon(item.shell, item.title)
  return iconMap[item.iconName ?? 'command'] ?? Command
}

function itemIconStyle(item: PaletteItem) {
  return item.hostColor || item.hostIcon ? hostIconColorStyle(item.hostColor, item.hostIcon) : undefined
}

const allItems = computed<PaletteItem[]>(() => {
  const items: PaletteItem[] = []

  for (const tab of props.tabs) {
    const isActive = tab.key === props.activeTab
    const subtitle =
      tab.kind === 'editor'
        ? tab.file.path
        : tab.host
          ? formatTarget(tab.host)
          : tab.kind === 'sftp'
            ? 'SFTP'
            : t('本地终端')
    items.push({
      id: `tab:${tab.key}`,
      category: 'tab',
      title: tab.title,
      subtitle,
      keywords: `${tab.kind} ${tab.host?.group ?? ''} ${tab.host?.address ?? ''}`,
      badge: isActive ? t('当前') : tab.kind === 'sftp' ? 'SFTP' : tab.kind === 'editor' ? t('编辑') : undefined,
      active: isActive,
      iconName: tab.kind === 'sftp' ? 'sftp' : tab.kind === 'editor' ? 'editor' : 'terminal',
      hostIcon: tab.host?.icon,
      hostColor: tab.host?.color,
      shell: !tab.host && tab.kind === 'terminal' ? tab.shell : undefined,
      run: () => emit('selectTab', tab.key),
    })
  }

  for (const host of props.hosts) {
    items.push({
      id: `host:${host.id}`,
      category: 'host',
      title: host.name,
      subtitle: formatTarget(host),
      keywords: `${host.group} ${host.address} ${host.user}`,
      badge: host.group || undefined,
      secondaryHint: 'SFTP',
      iconName: 'host',
      hostIcon: host.icon,
      hostColor: host.color,
      run: (secondary) => {
        if (secondary) emit('openSftp', host)
        else emit('connectHost', host, false)
      },
    })
  }

  if (props.activeTerminalConnected) {
    items.push(
      {
        id: 'act:terminal-search',
        category: 'action',
        title: t('搜索终端'),
        shortcut: shortcutLabel('findOutput'),
        iconName: 'search',
        run: () => emit('terminalSearch'),
      },
      {
        id: 'act:terminal-snippets',
        category: 'action',
        title: t('命令片段'),
        shortcut: shortcutLabel('snippets'),
        iconName: 'snippet',
        run: () => emit('terminalSnippets'),
      },
      {
        id: 'act:terminal-broadcast',
        category: 'action',
        title: t('广播输入'),
        shortcut: shortcutLabel('broadcast'),
        iconName: 'broadcast',
        run: () => emit('terminalBroadcast'),
      },
      {
        id: 'act:terminal-sftp',
        category: 'action',
        title: t('切换内嵌 SFTP 文件栏'),
        iconName: 'sftp',
        run: () => emit('terminalToggleSftp'),
      },
    )
    if (props.activeTerminalCanForward) {
      items.push({
        id: 'act:terminal-forwards',
        category: 'action',
        title: t('端口转发'),
        iconName: 'forwards',
        run: () => emit('terminalForwards'),
      })
    }
  }

  items.push(
    {
      id: 'act:local',
      category: 'action',
      title: t('打开本地终端'),
      shortcut: shortcutLabel('local'),
      iconName: 'terminal',
      run: () => emit('openLocal'),
    },
    {
      id: 'act:new-host',
      category: 'action',
      title: t('新建主机'),
      shortcut: shortcutLabel('newHost'),
      iconName: 'plus',
      run: () => emit('newHost'),
    },
    {
      id: 'act:home',
      category: 'action',
      title: t('工作台'),
      shortcut: shortcutLabel('quick'),
      iconName: 'home',
      run: () => emit('openHome'),
    },
    {
      id: 'act:sidebar',
      category: 'action',
      title: t('切换主机栏'),
      shortcut: shortcutLabel('sidebar'),
      iconName: 'sidebar',
      run: () => emit('toggleSidebar'),
    },
    {
      id: 'act:presets',
      category: 'action',
      title: t('会话预设'),
      iconName: 'presets',
      run: () => emit('openPresets'),
    },
    ...(props.hosts.length
      ? [
          {
            id: 'act:probe-all',
            category: 'action' as const,
            title: t('全部测速'),
            keywords: 'ping latency speed test',
            iconName: 'gauge',
            run: () => void probeHostsLatency(props.hosts),
          },
        ]
      : []),
    {
      id: 'act:ssh-keys',
      category: 'action',
      title: t('SSH 密钥'),
      keywords: 'ssh key vault public key ed25519 rsa',
      iconName: 'keys',
      run: () => emit('openSettings', 'keys'),
    },
    {
      id: 'act:settings',
      category: 'action',
      title: t('打开设置'),
      shortcut: shortcutLabel('settings'),
      iconName: 'settings',
      run: () => emit('openSettings'),
    },
    {
      id: 'act:import-ssh',
      category: 'action',
      title: t('从 ~/.ssh/config 导入'),
      iconName: 'import',
      run: () => emit('openImportSsh'),
    },
  )

  snippets.value.forEach((snippet, index) => {
    const preview = commandPreview(snippet.command)
    items.push({
      id: `snippet:${index}:${snippet.name}`,
      category: 'snippet',
      title: snippet.name,
      subtitle: preview.extraLines > 0 ? `${preview.firstLine} (+${preview.extraLines})` : preview.firstLine,
      keywords: `${snippet.group ?? ''} ${snippet.command}`,
      badge: snippet.group || undefined,
      secondaryHint: props.activeTerminalConnected ? t('运行') : undefined,
      iconName: 'snippet',
      run: (secondary) => {
        if (props.activeTerminalConnected) {
          emit('runSnippet', snippet.command, !!secondary || !!snippet.autoRun)
        } else {
          void Clipboard.SetText(snippet.command).then(() => toast.success(t('已复制命令片段')))
        }
      },
    })
  })

  for (const preset of sessionPresets.value) {
    items.push({
      id: `preset:${preset.id}`,
      category: 'preset',
      title: preset.name,
      subtitle: t('{0} 个标签页', preset.tabs.length),
      iconName: 'presets',
      run: () => emit('restorePreset', preset),
    })
  }

  return items
})

const filtered = computed(() => filterPaletteItems(allItems.value, query.value, 60))

const categoryTitles = computed<Record<PaletteCategory, string>>(() => ({
  tab: t('已打开页签'),
  host: t('主机'),
  action: t('快捷操作'),
  snippet: t('命令片段'),
  preset: t('会话预设'),
}))

const rows = computed(() => {
  const out: ({ kind: 'header'; key: string; label: string } | { kind: 'item'; item: PaletteItem; index: number })[] = []
  let lastCategory: PaletteCategory | null = null
  filtered.value.forEach((item, index) => {
    if (item.category !== lastCategory) {
      lastCategory = item.category
      out.push({ kind: 'header', key: `hdr:${item.category}:${index}`, label: categoryTitles.value[item.category] })
    }
    out.push({ kind: 'item', item, index })
  })
  return out
})

watch(filtered, (list) => {
  if (activeIndex.value >= list.length) activeIndex.value = Math.max(0, list.length - 1)
})

function scrollActiveIntoView() {
  void nextTick(() => {
    const el = listEl.value?.querySelector<HTMLElement>(`[data-palette-index="${activeIndex.value}"]`)
    el?.scrollIntoView({ block: 'nearest' })
  })
}

function executeItem(item: PaletteItem | undefined, secondary = false) {
  if (!item) return
  emit('close')
  item.run(secondary)
}

function onKeydown(event: KeyboardEvent) {
  if (event.isComposing) return
  const count = filtered.value.length
  if (event.key === 'ArrowDown') {
    event.preventDefault()
    if (count) {
      activeIndex.value = (activeIndex.value + 1) % count
      scrollActiveIntoView()
    }
  } else if (event.key === 'ArrowUp') {
    event.preventDefault()
    if (count) {
      activeIndex.value = (activeIndex.value - 1 + count) % count
      scrollActiveIntoView()
    }
  } else if (event.key === 'Home' && count) {
    event.preventDefault()
    activeIndex.value = 0
    scrollActiveIntoView()
  } else if (event.key === 'End' && count) {
    event.preventDefault()
    activeIndex.value = count - 1
    scrollActiveIntoView()
  } else if (event.key === 'Enter' && count) {
    event.preventDefault()
    executeItem(filtered.value[activeIndex.value], event.ctrlKey || event.metaKey)
  }
}

function preserveOnWindowChrome(event: PointerDownOutsideEvent) {
  const target = event.detail.originalEvent.target
  if (target instanceof Element && target.closest('.window-buttons, .veil-caption, .app-toaster')) {
    event.preventDefault()
  }
}

function isFilterActive(prefix: string): boolean {
  const current = parsedQuery.value.category
  if (!prefix) return current === null
  return parsePaletteQuery(prefix).category === current
}
</script>

<template>
  <DialogRoot :open="open" @update:open="(value) => !value && emit('close')">
    <DialogPortal>
      <DialogOverlay class="palette-veil dialog-veil" :style="{ '--dialog-depth': depth }" />
      <DialogContent
        class="palette-dialog dialog-panel popup-surface"
        :style="{ '--dialog-depth': depth }"
        :aria-describedby="undefined"
        @pointer-down-outside="preserveOnWindowChrome"
        @open-auto-focus.prevent="inputEl?.focus({ preventScroll: true })"
      >
        <DialogTitle class="sr-only">{{ t('命令面板') }}</DialogTitle>
        <div class="palette-search">
          <Search :size="16" class="search-icon" aria-hidden="true" />
          <input
            ref="inputEl"
            v-model="query"
            type="text"
            class="palette-input"
            :placeholder="t('搜索主机、页签、操作或片段…')"
            autocomplete="off"
            spellcheck="false"
            @keydown="onKeydown"
          />
          <kbd class="kbd-chip">Esc</kbd>
        </div>
        <div class="palette-filters" role="tablist" :aria-label="t('筛选范围')">
          <button
            v-for="chip in prefixFilters"
            :key="chip.prefix"
            type="button"
            class="filter-chip"
            :class="{ active: isFilterActive(chip.prefix) }"
            @mousedown.prevent
            @click="applyPrefix(chip.prefix)"
          >
            {{ chip.label }}
          </button>
        </div>
        <ScrollArea class="palette-scroll" padding="6px" fade>
          <div ref="listEl" class="palette-list" role="listbox" :aria-label="t('命令面板')">
            <p v-if="!filtered.length" class="palette-empty">{{ t('无匹配项') }}</p>
            <template v-for="row in rows" :key="row.kind === 'header' ? row.key : row.item.id">
              <div v-if="row.kind === 'header'" class="palette-group">{{ row.label }}</div>
              <button
                v-else
                type="button"
                role="option"
                class="palette-item"
                :class="{ selected: row.index === activeIndex }"
                :aria-selected="row.index === activeIndex"
                :data-palette-index="row.index"
                @mouseenter="activeIndex = row.index"
                @click="executeItem(row.item, $event.ctrlKey || $event.metaKey)"
              >
                <component
                  :is="itemIcon(row.item)"
                  :size="15"
                  class="item-icon"
                  :style="itemIconStyle(row.item)"
                  aria-hidden="true"
                />
                <span class="item-main">
                  <span class="item-title truncate">{{ row.item.title }}</span>
                  <span v-if="row.item.subtitle" class="item-sub truncate">{{ row.item.subtitle }}</span>
                </span>
                <span v-if="row.item.badge" class="item-badge" :class="{ current: row.item.active }">
                  {{ row.item.badge }}
                </span>
                <kbd v-if="row.item.shortcut" class="kbd-chip">{{ row.item.shortcut }}</kbd>
                <span v-else-if="row.item.secondaryHint" class="item-hint">Ctrl+Enter {{ row.item.secondaryHint }}</span>
              </button>
            </template>
          </div>
        </ScrollArea>
      </DialogContent>
    </DialogPortal>
  </DialogRoot>
</template>

<style scoped>
.palette-veil {
  position: fixed;
  inset: 0;
  background: var(--overlay);
  z-index: calc(20 + var(--dialog-depth, 0) * 10);
}
.palette-dialog {
  position: fixed;
  top: min(14vh, 112px);
  left: 0;
  right: 0;
  margin-inline: auto;
  z-index: calc(21 + var(--dialog-depth, 0) * 10);
  width: min(600px, 92vw);
  max-height: min(68vh, 520px);
  display: flex;
  flex-direction: column;
  overflow: clip;
  outline: none;
  border-radius: 12px;
  background: var(--panel);
  box-shadow: var(--dialog-shadow);
}
.palette-search {
  flex: none;
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 12px 14px;
  border-bottom: 1px solid var(--group-divider);
}
.search-icon {
  flex: none;
  color: var(--muted);
}
.palette-input {
  flex: 1;
  min-width: 0;
  border: 0;
  background: transparent;
  color: var(--ink);
  font-size: 14px;
  outline: none;
}
.palette-input::placeholder {
  color: var(--placeholder);
}
.palette-filters {
  flex: none;
  display: flex;
  align-items: center;
  gap: 4px;
  padding: 6px 12px;
  border-bottom: 1px solid var(--group-divider);
}
.filter-chip {
  height: 24px;
  padding: 0 9px;
  border-radius: 6px;
  font-size: 12px;
  color: var(--muted);
}
.filter-chip:hover {
  background: var(--hover);
  color: var(--ink);
}
.filter-chip.active {
  background: var(--accent-soft);
  color: var(--accent);
}
.palette-scroll {
  flex: 1;
  min-height: 0;
}
.palette-list {
  display: flex;
  flex-direction: column;
  gap: 1px;
}
.palette-group {
  padding: 8px 10px 4px;
  font-size: 11px;
  font-weight: 500;
  color: var(--muted);
}
.palette-group:first-child {
  padding-top: 4px;
}
.palette-item {
  display: flex;
  align-items: center;
  gap: 10px;
  width: 100%;
  min-height: 36px;
  padding: 6px 10px;
  border-radius: var(--control-radius-sm);
  text-align: left;
  color: var(--ink);
}
.palette-item.selected {
  background: var(--hover);
}
.item-icon {
  flex: none;
  color: var(--muted);
}
.item-main {
  flex: 1;
  min-width: 0;
  display: flex;
  align-items: baseline;
  gap: 8px;
}
.item-title {
  font-size: 13px;
  color: var(--ink);
}
.item-sub {
  font: 11.5px/1.3 var(--mono);
  color: var(--muted);
  min-width: 0;
}
.item-badge {
  flex: none;
  padding: 1px 6px;
  border-radius: 5px;
  font-size: 11px;
  color: var(--muted);
  background: var(--group-surface);
}
.item-badge.current {
  background: var(--accent-soft);
  color: var(--accent);
}
.item-hint {
  flex: none;
  font-size: 11px;
  color: var(--placeholder);
  white-space: nowrap;
}
.kbd-chip {
  flex: none;
  padding: 2px 6px;
  border-radius: 5px;
  border: 1px solid var(--group-divider);
  background: var(--group-surface);
  color: var(--muted);
  font: 11px/1.2 var(--mono);
}
.palette-empty {
  padding: 28px 12px;
  text-align: center;
  font-size: 13px;
  color: var(--muted);
}
.sr-only {
  position: absolute;
  width: 1px;
  height: 1px;
  overflow: hidden;
  clip: rect(0, 0, 0, 0);
  white-space: nowrap;
}
</style>
