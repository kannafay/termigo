<script setup lang="ts">
import { t } from '../i18n.ts'
import { ariaShortcuts, matchShortcut, shortcutHint, shortcutLabel } from '../shortcuts'
import { computed, nextTick, onBeforeUnmount, onMounted, shallowRef, useTemplateRef, watch } from 'vue'
import { Events, System, Window } from '@wailsio/runtime'
import {
  ChevronDown,
  Copy,
  FolderCode,
  FolderOpen,
  House,
  LayoutGrid,
  Minus,
  PanelLeft,
  Plus,
  Radio,
  Square,
  SquareTerminal,
  X,
} from 'lucide-vue-next'
import type { Host } from '../desktop'
import type { Tab } from '../composables/useTabs'
import { defaultLocalShell, localShellName, localShells } from '../terminal/shells'
import { remotePath, windowsPath } from '../filePaths'
import { hostIconColorStyle } from '../hosts/appearance'
import { hostIconComponent } from './hostAppearance'
import { projectFileIcon } from './projectFileIcon'
import { shellIcon } from './shellIcon'
import { useTabActions } from '../composables/useTabActions'
import { toast } from '../toast'
import { useTabDrag } from '../composables/useTabDrag'
import { useTabScroll } from '../composables/useTabScroll'
import { useBroadcastContext } from '../composables/useBroadcast'
import { formatTarget } from '../composables/useHosts'
import ActionMenu from './ui/ActionMenu.vue'
import AppTooltip from './ui/AppTooltip.vue'
import { useCoveredByDialog } from './ui/dialogLayer'
import ConfirmDialog from './ui/ConfirmDialog.vue'

const props = defineProps<{ tabs: Tab[]; active: number; sidebar: boolean; hosts?: Host[] }>()
const emit = defineEmits<{
  select: [key: number]
  close: [keys: number | number[]]
  move: [key: number, index: number]
  duplicate: [key: number]
  rename: [key: number, title: string]
  files: [host: Host]
  project: [host: Host]
  local: [shell?: string]
  presets: []
  toggle: []
}>()
const homeTooltip = computed(() => {
  const key = shortcutLabel('quick')
  return key ? `${t('工作台')} (${key})` : t('工作台')
})
const shellActions = computed(() =>
  localShells.value.map((shell) => ({
    label: shell.name,
    icon: shellIcon(shell.id, shell.name),
    checked: shell.id === defaultLocalShell.value.id,
    run: () => emit('local', shell.id),
  })),
)
const editingKey = shallowRef<number | null>(null)
const editingName = shallowRef('')
let pendingRename: number | null = null
const homeButton = useTemplateRef('homeButton')
const renameInput = useTemplateRef<HTMLInputElement[]>('renameInput')
const { actions, confirming, request, impact, description, closeOne, confirmClose } = useTabActions(
  () => props.tabs,
  closeFromMenu,
  (key) => emit('select', key),
  (key) => emit('duplicate', key),
  (host) => emit('files', host),
  (host) => emit('project', host),
  queueRename,
)
function onConfirmTabClose(dontAsk: boolean) {
  const suppress = dontAsk && request.value.canSuppress && !impact.value.needsConfirmation
  confirmClose(dontAsk)
  if (suppress) {
    toast.info(t('已关闭确认提示，可在「设置 → 通用」中重新开启'))
  }
}
const dialogOpen = useCoveredByDialog()
const broadcast = useBroadcastContext()
const brand = useTemplateRef('brand')
const folding = shallowRef(false)
const list = useTemplateRef('list')
const track = useTemplateRef('track')
const windowHover = shallowRef(false)
const maximised = shallowRef(false)
const maximiseLabel = computed(() => (maximised.value ? t('还原') : t('最大化')))
const { onWheel, updateEdges, stop, edge } = useTabScroll(list, track, () => props.active)
const { dragging, start, update, release, afterDrag } = useTabDrag(
  list,
  track,
  () => props.tabs,
  (key, index) => emit('move', key, index),
)
function moveByKey(event: KeyboardEvent, key: number, index: number) {
  const command = matchShortcut(event, 'tabLeft', 'tabRight')
  if (!command) return
  event.preventDefault()
  const to = index + (command === 'tabLeft' ? -1 : 1)
  if (dragging.value || to < 0 || to >= props.tabs.length) return
  const button = event.currentTarget as HTMLElement
  emit('move', key, to)
  void nextTick(() => {
    button.focus({ preventScroll: true })
    button.scrollIntoView({ block: 'nearest', inline: 'nearest' })
  })
}
const labels = computed(() => {
  const names = new Set<string>()
  const duplicates = new Set<string>()
  const hostById = new Map((props.hosts ?? []).map((item) => [item.id, item]))
  for (const { title } of props.tabs) {
    if (names.has(title)) duplicates.add(title)
    names.add(title)
  }
  return props.tabs.map((tab) => {
    const { key, host, title, kind } = tab
    const liveHost = host ? (host.id && hostById.get(host.id)) || host : null
    const liveTitle =
      liveHost && kind === 'terminal'
        ? liveHost.name
        : liveHost && kind === 'sftp'
          ? `SFTP · ${liveHost.name}`
          : title
    const defaultTitle = !host && kind === 'terminal' ? localShellName(tab.shell) : liveTitle
    const icon =
      kind === 'sftp'
        ? FolderOpen
        : liveHost
          ? liveHost.icon
            ? hostIconComponent(liveHost.icon)
            : SquareTerminal
          : shellIcon(kind === 'terminal' ? tab.shell : undefined, defaultTitle)
    const iconStyle = liveHost ? hostIconColorStyle(liveHost.color, liveHost.icon) : undefined
    const duplicate = duplicates.has(title)
    const broadcasting = broadcast.isTabBroadcasting(key)
    if (tab.kind === 'editor') {
      const fullPath = host
        ? remotePath(tab.file.path, tab.file.name)
        : windowsPath(tab.file.path, tab.file.name)
      const dirty = !!tab.activity.edits?.dirty
      const scope = host ? (liveHost?.name ?? host.name) : t('本地')
      const base = duplicate ? `${tab.file.name} · ${scope}` : tab.file.name
      const label = dirty ? `• ${base}` : base
      const detailTarget = host ? formatTarget(host) : t('本地')
      return {
        key,
        kind,
        host,
        icon: projectFileIcon(tab.file.name),
        iconStyle,
        label,
        defaultTitle: tab.file.name,
        canRename: false,
        duplicate,
        broadcasting,
        detail: `${fullPath} · ${detailTarget}`,
        tooltip: `${fullPath}\n${detailTarget}`,
      }
    }
    if (!host) {
      const canRename = kind === 'terminal'
      const custom = canRename && !!tab.customTitle && title !== defaultTitle
      const detail = duplicate ? `${title} ${key}` : title
      return {
        key,
        kind,
        host,
        icon,
        iconStyle: undefined,
        label: title,
        defaultTitle,
        canRename,
        duplicate,
        broadcasting,
        detail,
        tooltip: custom ? `${detail}\n${defaultTitle}` : detail,
      }
    }
    const target = formatTarget(host)
    if (tab.kind === 'project') {
      const { root } = tab.project
      const label = duplicate ? `${key} · ${title}` : title
      const detail = `${root || title} · ${target}`
      return {
        key,
        kind,
        host,
        icon: FolderCode,
        iconStyle,
        label,
        defaultTitle: title,
        canRename: false,
        duplicate,
        broadcasting,
        detail,
        tooltip: `${root || title}\n${target}`,
      }
    }
    const label = duplicate ? `${key} · ${target}` : liveTitle
    return {
      key,
      kind,
      host,
      icon,
      iconStyle,
      label,
      defaultTitle: liveTitle,
      canRename: false,
      duplicate,
      broadcasting,
      detail: `${liveTitle} · ${target}`,
      tooltip: `${liveTitle}\n${target}`,
    }
  })
})
function startRename(key: number) {
  const tab = props.tabs.find((item) => item.key === key)
  if (!tab || tab.kind !== 'terminal' || tab.host) return
  editingKey.value = key
  editingName.value = tab.title
  void nextTick(() => {
    const input = renameInput.value?.[0]
    input?.focus({ preventScroll: true })
    input?.select()
  })
}
function queueRename(key: number) {
  pendingRename = key
}
function flushPendingRename() {
  if (pendingRename === null) return
  const key = pendingRename
  pendingRename = null
  void nextTick(() => startRename(key))
}
function commitRename() {
  const key = editingKey.value
  if (key === null) return
  const value = editingName.value
  editingKey.value = null
  emit('rename', key, value)
}
function cancelRename() {
  if (editingKey.value === null) return
  editingKey.value = null
}
function onRenameKeydown(event: KeyboardEvent) {
  if (event.isComposing) return
  if (event.key === 'Enter') {
    event.preventDefault()
    commitRename()
  } else if (event.key === 'Escape') {
    event.preventDefault()
    cancelRename()
  }
}
// Wails serves these URLs directly from the Windows icon group.
const iconURL = (size: number) => `/icons/${size}/termigo.png`
function closeTab(key: number) {
  if (editingKey.value === key) editingKey.value = null
  closeOne(key, (key) => emit('close', key))
}
defineExpose({ closeTab })
async function closeFromMenu(keys: number | number[]) {
  emit('close', keys)
  await nextTick()
  if (props.active) emit('select', props.active)
  else homeButton.value?.focus({ preventScroll: true })
}
function retireTab(tab: Element) {
  // The session is gone. Only the header stays until its space has collapsed.
  tab.setAttribute('inert', '')
  tab.removeAttribute('aria-current')
}
function measureSessions() {
  if (!track.value) return
  // Read intrinsic widths before writing any animated widths. Duplicate names can change other tabs too.
  const tabs = Array.from(track.value.querySelectorAll<HTMLElement>('.session:not([inert])'), (tab) => ({
    tab,
    width: tab.querySelector('.tab-body')!.getBoundingClientRect().width,
  }))
  for (const { tab, width } of tabs) {
    tab.style.setProperty('--session-width', `${width}px`)
  }
}
// Check before the first animation frame and after cancellation, including reduced motion.
function syncFold() {
  folding.value = !!brand.value
    ?.getAnimations()
    .some((animation) => animation instanceof CSSTransition && animation.transitionProperty === '--rail-fold')
}
watch(() => props.sidebar, syncFold, { flush: 'post' })

// Native caption clicks stay in Windows. Older WebViews still deliver them to the DOM.
function onTitleDoubleClick(event: MouseEvent) {
  if (!System.IsDesktop() || event.defaultPrevented || !(event.target instanceof Element)) return
  if (getComputedStyle(event.target).getPropertyValue('--wails-draggable').trim() === 'drag') {
    void Window.ToggleMaximise()
  }
}
// The WebView can keep :hover when it is hidden before the pointer leaves.
function clearWindowHover() {
  windowHover.value = false
}
const stopMaximise = Events.On(Events.Types.Common.WindowMaximise, () => (maximised.value = true))
const stopRestore = Events.On(Events.Types.Common.WindowRestore, () => (maximised.value = false))
onMounted(async () => {
  measureSessions()
  window.addEventListener('blur', clearWindowHover)
  if (System.IsDesktop()) maximised.value = await Window.IsMaximised()
})
onBeforeUnmount(() => {
  stopMaximise()
  stopRestore()
  window.removeEventListener('blur', clearWindowHover)
})
watch(
  () => props.tabs,
  (tabs) => {
    if (editingKey.value !== null && !tabs.some((tab) => tab.key === editingKey.value)) {
      editingKey.value = null
    }
  },
)
watch([labels, editingKey], measureSessions, { flush: 'post' })
</script>

<template>
  <header
    class="titlebar"
    :class="{ folding, 'dialog-open': dialogOpen }"
    @dblclick.left="onTitleDoubleClick"
  >
    <div
      ref="brand"
      class="brand"
      :class="{ compact: !sidebar }"
      @transitionend.self="syncFold"
      @transitioncancel.self="syncFold"
    >
      <div class="brand-caption">
        <picture class="logo">
          <source media="(min-resolution: 1.75dppx)" :srcset="iconURL(256)" />
          <source media="(min-resolution: 1.5dppx)" :srcset="iconURL(128)" />
          <source media="(min-resolution: 1.25dppx)" :srcset="iconURL(56)" />
          <img :src="iconURL(84)" width="28" height="28" alt="" draggable="false" />
        </picture>
        <strong :aria-hidden="!sidebar">Termigo</strong>
      </div>
      <AppTooltip :text="shortcutHint('sidebar')">
        <button
          type="button"
          class="icon-btn"
          :aria-label="t('切换主机栏')"
          aria-controls="host-library"
          :aria-expanded="sidebar"
          :aria-disabled="folding"
          @click="!folding && $emit('toggle')"
        >
          <PanelLeft />
        </button>
      </AppTooltip>
      <span v-if="folding" class="toggle-guard" aria-hidden="true" />
    </div>
    <AppTooltip :text="homeTooltip">
      <button
        ref="homeButton"
        type="button"
        class="tab home"
        :aria-label="t('工作台')"
        :aria-current="active === 0 ? 'page' : undefined"
        @click="$emit('select', 0)"
      >
        <span class="tab-surface" aria-hidden="true" />
        <House />
      </button>
    </AppTooltip>
    <nav
      ref="list"
      class="tab-scroll"
      :aria-label="t('标签页')"
      :style="{ scrollPaddingInline: edge + 'px' }"
      @wheel="dragging ? $event.preventDefault() : onWheel($event)"
      @scroll.passive="updateEdges"
      @pointerdown="stop"
      @pointermove="update"
      @pointerup="release"
      @pointercancel="release"
      @lostpointercapture="release"
    >
      <div ref="track" class="tab-track" :class="{ sorting: dragging }">
        <TransitionGroup name="session" @before-leave="retireTab">
          <div
            v-for="(tab, index) in labels"
            :key="tab.key"
            class="tab session"
            :aria-current="active === tab.key ? 'page' : undefined"
            @pointerdown="start($event, tab.key)"
            @click.capture="afterDrag"
            @contextmenu.capture="dragging && $event.preventDefault()"
            @mousedown.middle.prevent
            @auxclick.middle="closeTab(tab.key)"
          >
            <span class="tab-surface" aria-hidden="true" />
            <ActionMenu
              v-slot="{ open }"
              context
              :label="t('{0} 会话操作', tab.detail)"
              :items="() => actions(tab.key, tab.detail, index)"
              @closed="flushPendingRename"
            >
              <div class="tab-clip">
                <div class="tab-body">
                  <div v-if="editingKey === tab.key" class="tab-name editing">
                    <component :is="tab.icon" />
                    <input
                      ref="renameInput"
                      v-model="editingName"
                      type="text"
                      class="tab-rename"
                      maxlength="60"
                      :placeholder="tab.defaultTitle"
                      :aria-label="t('重命名页签')"
                      @keydown.stop="onRenameKeydown"
                      @blur="commitRename"
                      @mousedown.stop
                      @click.stop
                    />
                  </div>
                  <AppTooltip v-else :text="tab.tooltip ?? tab.detail" :disabled="open || dragging">
                    <button
                      class="tab-name"
                      :aria-label="tab.detail"
                      @click="$emit('select', tab.key)"
                      @dblclick.left.stop="tab.canRename && startRename(tab.key)"
                      :aria-keyshortcuts="ariaShortcuts('tabLeft', 'tabRight')"
                      @keydown="moveByKey($event, tab.key, index)"
                    >
                      <component :is="tab.icon" :style="tab.iconStyle" />
                      <span class="truncate">
                        {{ tab.label }}
                        <span v-if="!tab.host && tab.kind === 'terminal'" class="tab-number" :aria-hidden="!tab.duplicate">
                          {{ tab.key }}
                        </span>
                      </span>
                      <Radio
                        v-if="tab.broadcasting"
                        class="tab-broadcast"
                        :size="13"
                        :aria-label="t('广播输入')"
                      />
                    </button>
                  </AppTooltip>
                  <button
                    class="icon-btn"
                    :aria-label="t('关闭 {0}', tab.detail)"
                    @mousedown.left.prevent
                    @click="closeTab(tab.key)"
                  >
                    <X :size="14" />
                  </button>
                </div>
              </div>
            </ActionMenu>
          </div>
        </TransitionGroup>
      </div>
    </nav>
    <div class="new-tab-group">
      <div class="split-new-tab" :class="{ single: localShells.length <= 1 }">
        <AppTooltip :text="shortcutHint('local')">
          <button type="button" class="icon-btn new-tab-btn" :aria-label="t('打开本地终端')" @click="$emit('local')">
            <Plus :size="17" />
          </button>
        </AppTooltip>
        <ActionMenu
          v-if="localShells.length > 1"
          :label="t('选择本地终端')"
          :tooltip="t('选择本地终端')"
          align="start"
          tooltip-side="bottom"
          :items="shellActions"
        >
          <template #trigger>
            <button type="button" class="icon-btn shell-picker" :aria-label="t('选择本地终端')">
              <ChevronDown :size="13" />
            </button>
          </template>
        </ActionMenu>
      </div>
      <AppTooltip :text="t('会话预设')">
        <button type="button" class="icon-btn" :aria-label="t('会话预设')" @click="$emit('presets')">
          <LayoutGrid :size="15" />
        </button>
      </AppTooltip>
    </div>
    <div class="drag-space" />
    <div
      class="window-buttons"
      :class="{ 'hover-enabled': windowHover }"
      @pointermove="windowHover = true"
      @pointercancel="clearWindowHover"
      @mousedown.left.prevent
      @click.capture="clearWindowHover"
    >
      <button :aria-label="t('最小化')" @click="Window.Minimise()"><Minus :size="16" /></button>
      <button :aria-label="maximiseLabel" @click="Window.ToggleMaximise()">
        <Copy v-if="maximised" class="restore" :size="14" />
        <Square v-else :size="13" />
      </button>
      <AppTooltip :text="t('隐藏到系统托盘')" topmost>
        <button :aria-label="t('隐藏到系统托盘')" @click="Window.Close()"><X :size="17" /></button>
      </AppTooltip>
    </div>
  </header>
  <ConfirmDialog
    :open="confirming"
    :title="request.title"
    :description="description"
    :confirm-disabled="impact.blocked"
    :confirm-label="impact.dirty ? t('放弃修改并关闭') : request.confirmLabel || t('关闭会话')"
    :dont-ask-label="request.canSuppress && !impact.needsConfirmation ? t('不再提醒') : undefined"
    @close="confirming = false"
    @confirm="onConfirmTabClose"
  />
</template>

<style scoped>
.titlebar,
.brand,
.brand-caption,
nav,
.tab,
.tab-body,
.window-buttons,
.tab-name,
.logo {
  display: flex;
  align-items: center;
}
.titlebar {
  position: relative;
  --available: calc(100vw - var(--rail));
  --tab-height: 41px;
  --tab-radius: 9px;
  --tab-content-bottom: 2px;
  height: var(--titlebar-height);
  background: var(--bar);
  --wails-draggable: drag;
}
/* Let full-screen dialog veils cover the header while keeping window controls clickable above them. */
.titlebar.dialog-open {
  pointer-events: none;
}
.titlebar.dialog-open > .window-buttons {
  position: relative;
  z-index: 200;
  pointer-events: auto;
  app-region: no-drag;
  --wails-draggable: no-drag;
  color: var(--ink);
}
.titlebar:not(.folding, .dialog-open) :is(.brand-caption, .drag-space) {
  /* Register two solid caption rectangles. Cutting moving buttons out of one large
     drag region makes WebView2 rebuild native windows on every animation frame. */
  app-region: drag;
}
/* Keep one complete session tab accessible even with the widest sidebar. */
.drag-space {
  flex: 1;
  align-self: stretch;
  min-width: clamp(0px, var(--available) - 390px, 35px);
}
.brand {
  width: var(--rail);
  margin-inline-start: calc((56px - var(--rail)) * var(--rail-fold));
  flex: none;
  align-self: stretch;
  padding-inline-end: 14px;
}
/* At 125% the Windows frame covers the first physical row of the title bar.
   Use layout margin instead of transform so background transitions never snap by 1px. */
@media (resolution: 1.25dppx) {
  .brand .icon-btn,
  .new-tab-group {
    margin-top: 0.8px;
  }
}
.brand-caption {
  flex: 1;
  align-self: stretch;
  gap: 9px;
  padding-inline: 19px 10px;
}
/* Catch repeat clicks at the old button position while the tabs slide underneath. */
.toggle-guard {
  position: absolute;
  z-index: 1;
  inset-inline-start: 14px;
  width: var(--icon-button-size);
  height: var(--icon-button-size);
  --wails-draggable: no-drag;
}
.brand.compact .toggle-guard {
  inset-inline-start: calc(var(--rail) - 14px - var(--icon-button-size));
}
.brand.compact {
  --rail-fold: 1;
}
.brand.compact :is(.logo, strong) {
  opacity: 0;
}
.brand strong {
  font-size: 15px;
  font-weight: 560;
  letter-spacing: -0.25px;
  line-height: 1;
  flex: 1;
}
.logo {
  flex: none;
}
.tab.home {
  width: 44px;
  height: var(--tab-height);
  align-self: flex-end;
  justify-content: center;
  padding-bottom: var(--tab-content-bottom);
  z-index: 1;
}
.tab.home[aria-current] {
  z-index: 3;
}
.brand:not(.compact) + .tab.home > .tab-surface::before {
  opacity: 0;
}
nav {
  position: relative;
  z-index: 2;
  height: 100%;
  align-items: end;
  padding-inline: var(--tab-radius);
  margin-inline-start: calc(-1 * var(--tab-radius));
  pointer-events: none;
  --wails-draggable: no-drag;
}
.tab-track {
  --tab-fade: 140ms cubic-bezier(0.3, 0, 0.28, 1);
  display: flex;
  flex: none;
  position: relative;
  isolation: isolate;
  height: var(--tab-height);
  pointer-events: auto;
}
.new-tab-group {
  display: flex;
  align-items: center;
  gap: 6px;
  /* The scroll area already includes the space for the tab's outer corner. */
  margin-inline-start: calc(7px - var(--tab-radius));
}
.split-new-tab {
  display: inline-flex;
  align-items: center;
  height: var(--icon-button-size);
  border-radius: 6px;
}
.split-new-tab:not(.single):is(:hover, :has([data-state='open'])) {
  background: var(--hover);
}
.split-new-tab .icon-btn {
  position: relative;
  height: 100%;
}
.split-new-tab .icon-btn:focus-visible {
  z-index: 1;
}
.split-new-tab:not(.single) .new-tab-btn {
  width: 26px;
  border-radius: 6px 0 0 6px;
}
.split-new-tab .shell-picker {
  width: 18px;
  border-radius: 0 6px 6px 0;
}
.split-new-tab:not(.single) .icon-btn:enabled:hover,
.split-new-tab:not(.single) .icon-btn[data-state='open'] {
  background: var(--control-hover);
}
.shell-picker[data-state='open'] svg {
  transform: rotate(180deg);
}
@media (prefers-reduced-motion: no-preference) {
  .split-new-tab {
    transition: background-color 130ms var(--ease);
  }
  .shell-picker svg {
    transition: transform 140ms var(--ease);
  }
}
.tab,
.tab-surface {
  height: 100%;
  border-radius: var(--tab-radius) var(--tab-radius) 0 0;
}
.tab {
  position: relative;
  flex: none;
  color: var(--muted);
  font-size: 13px;
  line-height: 1.2;
}
.session {
  width: var(--session-width, 0px);
  touch-action: none;
}
.session[data-dragging] {
  z-index: 2;
  background: var(--bar);
  box-shadow: var(--menu-shadow);
}
.session[data-dragging] :is(.tab-name, .tab-clip) {
  cursor: grabbing;
}
/* Clip the label as the tab grows, leaving the lower corners outside the clip. */
.tab-clip {
  width: 100%;
  min-width: 0;
  height: 100%;
  overflow: clip;
}
.tab-body {
  width: max-content;
  min-width: 152px;
  max-width: 206px;
  height: 100%;
  gap: 12px;
  padding: 0 7px var(--tab-content-bottom) 15px;
}
.home::before,
.tab-clip::before {
  content: '';
  position: absolute;
  inset: 0;
  z-index: -2;
  border-radius: var(--tab-radius) var(--tab-radius) 0 0;
  background-color: var(--tab-hover, transparent);
  pointer-events: none;
}
.tab:not([aria-current]):is(:hover, :has(.tab-clip[data-state='open'])) {
  --tab-hover: var(--tab-tint);
  color: var(--strong);
}
.tab[aria-current] {
  color: var(--tab-ink);
}
.tab-surface {
  position: absolute;
  bottom: 0;
  inset-inline: 0;
  z-index: -1;
  opacity: 0;
  pointer-events: none;
  background: var(--canvas);
}
.tab[aria-current] > .tab-surface {
  opacity: 1;
}
.tab-surface::before,
.tab-surface::after {
  content: '';
  position: absolute;
  bottom: 0;
  /* Overlap the tab by 1px so fractional display scales cannot expose a seam. */
  width: min(calc(var(--tab-radius) + 1px), 50%);
  height: var(--tab-radius);
  pointer-events: none;
  background: radial-gradient(
    circle var(--tab-radius) at top var(--corner, right),
    transparent calc(100% - 0.5px),
    var(--canvas) calc(100% + 0.5px)
  );
}
.tab-surface::before {
  --corner: left;
  right: calc(100% - 1px);
}
.tab-surface::after {
  left: calc(100% - 1px);
}
.tab.home[aria-current] > svg,
.tab[aria-current] .tab-name > svg:not(.tab-broadcast) {
  color: var(--accent);
}
.tab-name {
  height: 100%;
  min-width: 0;
  gap: 8px;
  border-radius: 6px;
  flex: 1;
  line-height: 1.2;
}
.tab-name.editing {
  cursor: default;
}
.tab-rename {
  width: 118px;
  min-width: 0;
  flex: 1;
  height: 24px;
  padding: 0 6px;
  border-radius: 5px;
  border: 1px solid var(--accent);
  background: var(--input);
  color: var(--ink);
  font: inherit;
  font-size: 13px;
  line-height: 1.2;
  outline: none;
  box-shadow: 0 0 0 1px var(--accent-soft);
}
.tab-broadcast {
  flex: none;
  color: var(--broadcast);
}
/* Reserve the session number from the start so toggling it never moves the close button. */
.tab-number {
  font-variant-numeric: tabular-nums;
}
.tab-number[aria-hidden='true'] {
  opacity: 0;
}
.tab .icon-btn {
  width: 24px;
  height: 24px;
}
.window-buttons {
  margin-left: clamp(4px, var(--available) - 380px, 14px);
  color: var(--window-control);
  height: 100%;
}
.window-buttons button {
  display: grid;
  place-items: center;
  width: clamp(32px, (var(--available) - 244px) / 3, 46px);
  height: 100%;
}
.restore {
  scale: -1 1;
}
.window-buttons:not(.hover-enabled) button {
  transition: none;
}
.window-buttons.hover-enabled button:hover {
  background: var(--control-hover);
}
.window-buttons.hover-enabled button:last-child:hover {
  background: #c63448;
  color: white;
}
@media (prefers-reduced-motion: no-preference) {
  .brand {
    transition: var(--rail-motion);
  }
  .brand :is(.logo, strong) {
    transition: opacity 160ms var(--ease);
  }
  .tab-surface,
  .tab-number,
  .tab-body {
    transition: opacity var(--tab-fade);
  }
  .tab-number {
    transition-duration: 120ms;
  }
  .home > .tab-surface {
    will-change: opacity;
  }
  .home > .tab-surface::before {
    transition: opacity 160ms var(--ease);
  }
  /* TransitionGroup counts transitionend on this element, including its pseudo-elements.
     Keep color and hover transitions on children so only width can finish a removal. */
  .session {
    --tab-duration: 200ms;
    --tab-motion: var(--tab-duration) cubic-bezier(0.32, 0.04, 0.32, 1);
    transition: width var(--tab-motion);
  }
  .session[inert] {
    --tab-duration: 180ms;
  }
  .sorting .session:not([data-dragging]) {
    transition: translate 135ms var(--focus-ease);
  }
  .session[inert] > .tab-surface {
    transition: opacity var(--tab-motion);
  }
  .session-enter-active .tab-clip,
  .session-leave-active .tab-clip {
    margin-inline-end: 7px;
  }
  .session-enter-active .tab-body {
    transition: opacity var(--tab-duration) cubic-bezier(0.52, 0, 0.38, 1);
  }
  .session-leave-active {
    width: 0;
  }
  .session-leave-active .tab-body {
    opacity: 0;
    transition-duration: var(--tab-duration);
  }
  .home::before,
  .tab-clip::before {
    transition: background-color var(--tab-fade);
  }
  .home,
  .home > svg,
  .tab-name,
  .tab-name > svg {
    transition: color var(--tab-fade);
  }
  @starting-style {
    .session[aria-current] > .tab-surface,
    .tab-body {
      opacity: 0;
    }
  }
}
</style>
