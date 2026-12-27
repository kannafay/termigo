<script setup lang="ts">
import { t } from '../i18n.ts'
import { computed, onBeforeUnmount, onMounted, shallowRef, useTemplateRef, watch } from 'vue'
import { Events, System, Window } from '@wailsio/runtime'
import { Copy, FileWarning, LoaderCircle, Minus, PanelTop, Square, X } from 'lucide-vue-next'
import { activeTheme, themeColor } from '../appearance'
import { EditorWindows, message, type EditorWindowInit, type Host } from '../desktop'
import type { EditStatus } from '../composables/useExitProtection'
import { formatTarget } from '../composables/useHosts'
import { toast } from '../toast'
import { projectFileIcon } from './projectFileIcon'
import RemoteFileWorkspace from './RemoteFileWorkspace.vue'
import AppTooltip from './ui/AppTooltip.vue'
import ConfirmDialog from './ui/ConfirmDialog.vue'
import AppToaster from './ui/AppToaster.vue'
import TextContextMenu from './ui/TextContextMenu.vue'
import { useCoveredByDialog } from './ui/dialogLayer'

const props = defineProps<{ windowId: string }>()

const init = shallowRef<EditorWindowInit>()
const loadError = shallowRef('')
const edits = shallowRef<EditStatus>({ dirty: 0, saving: false })
const closeConfirmOpen = shallowRef(false)
const docking = shallowRef(false)
const maximised = shallowRef(false)
const windowHover = shallowRef(false)
const workspace = useTemplateRef('workspace')
const dialogOpen = useCoveredByDialog()

const maximiseLabel = computed(() => (maximised.value ? t('还原') : t('最大化')))
const fileIcon = computed(() => (init.value ? projectFileIcon(init.value.name) : undefined))
const hostLabel = computed(() => {
  const host = init.value?.host
  if (!host) return t('本地')
  const target = formatTarget(host, false)
  return host.name && host.name !== target ? `${host.name} · ${target}` : target
})
const isDirty = computed(() => edits.value.dirty > 0)

function onEdits(next: EditStatus) {
  edits.value = next
  if (System.IsDesktop()) {
    void EditorWindows.SetStatus(props.windowId, next.dirty > 0, next.saving).catch(() => {})
  }
}

function onReleaseLease() {
  if (System.IsDesktop()) {
    void EditorWindows.ReleaseSession(props.windowId).catch(() => {})
  }
}

function onOpenSftp(host: Host, path: string) {
  if (System.IsDesktop()) {
    void EditorWindows.OpenSftpInMain(host, path).catch((e) => toast.error(message(e)))
  }
}

async function dockToMain() {
  if (docking.value || edits.value.saving || !init.value) return
  docking.value = true
  try {
    const payload = workspace.value?.getTransferPayload() ?? { sessionId: '' }
    await EditorWindows.DockToMain(props.windowId, payload.sessionId, payload.draft ?? null)
  } catch (e) {
    toast.error(message(e))
    docking.value = false
  }
}

function confirmDiscardClose() {
  if (edits.value.saving) return
  closeConfirmOpen.value = false
  if (System.IsDesktop()) {
    void EditorWindows.ForceClose(props.windowId).catch(() => void Window.Close())
  }
}

function onTitleDoubleClick(event: MouseEvent) {
  if (!System.IsDesktop() || event.defaultPrevented || !(event.target instanceof Element)) return
  if (getComputedStyle(event.target).getPropertyValue('--wails-draggable').trim() === 'drag') {
    void Window.ToggleMaximise()
  }
}

function clearWindowHover() {
  windowHover.value = false
}

watch(
  activeTheme,
  () => {
    if (!System.IsDesktop()) return
    const rgb = parseInt(themeColor(getComputedStyle(document.documentElement), 'canvas').slice(1), 16)
    void Window.SetBackgroundColour(rgb >> 16, (rgb >> 8) & 255, rgb & 255, 255).catch(() => {})
  },
  { immediate: true },
)

const stopMaximise = Events.On(Events.Types.Common.WindowMaximise, () => (maximised.value = true))
const stopRestore = Events.On(Events.Types.Common.WindowRestore, () => (maximised.value = false))
const stopCloseRequested = Events.On('editor:close-requested', ({ data }) => {
  if (data && data !== props.windowId) return
  closeConfirmOpen.value = true
})

onMounted(async () => {
  window.addEventListener('blur', clearWindowHover)
  if (System.IsDesktop()) maximised.value = await Window.IsMaximised()
  try {
    init.value = await EditorWindows.Init(props.windowId)
  } catch (e) {
    loadError.value = message(e)
  }
})

onBeforeUnmount(() => {
  stopMaximise()
  stopRestore()
  stopCloseRequested()
  window.removeEventListener('blur', clearWindowHover)
})
</script>

<template>
  <div class="editor-window">
    <header
      class="editor-titlebar"
      :class="{ 'dialog-open': dialogOpen }"
      @dblclick.left="onTitleDoubleClick"
    >
      <div class="title-caption">
        <component :is="fileIcon" v-if="fileIcon" :size="15" class="title-icon" aria-hidden="true" />
        <bdi class="title-name truncate">{{ init?.name || 'Termigo' }}</bdi>
        <span v-if="isDirty" class="title-dirty">{{ t('未保存') }}</span>
        <span v-if="init" class="title-host truncate">{{ hostLabel }}</span>
      </div>
      <div class="title-drag" />
      <div class="title-actions">
        <AppTooltip v-if="init" :text="t('移回主窗口标签页')" side="bottom">
          <button
            type="button"
            class="icon-btn dock-btn"
            :disabled="docking || edits.saving"
            :aria-label="t('移回主窗口标签页')"
            @click="dockToMain"
          >
            <PanelTop :size="14" aria-hidden="true" />
          </button>
        </AppTooltip>
      </div>
      <div
        class="window-buttons"
        :class="{ 'hover-enabled': windowHover }"
        @pointermove="windowHover = true"
        @pointercancel="clearWindowHover"
        @mousedown.left.prevent
        @click.capture="clearWindowHover"
      >
        <button type="button" :aria-label="t('最小化')" @click="Window.Minimise()">
          <Minus :size="16" />
        </button>
        <button type="button" :aria-label="maximiseLabel" @click="Window.ToggleMaximise()">
          <Copy v-if="maximised" class="restore" :size="14" />
          <Square v-else :size="13" />
        </button>
        <button type="button" :aria-label="t('关闭')" @click="Window.Close()">
          <X :size="17" />
        </button>
      </div>
    </header>

    <main class="editor-body">
      <RemoteFileWorkspace
        v-if="init"
        ref="workspace"
        :host="init.host ?? null"
        :file="{ path: init.path, name: init.name }"
        :leased-session-id="init.sessionId || undefined"
        :initial-draft="init.draft ?? undefined"
        :active="true"
        standalone
        @edits="onEdits"
        @release-lease="onReleaseLease"
        @open-sftp="onOpenSftp"
      />
      <div v-else-if="loadError" class="window-state" role="alert">
        <FileWarning :size="26" class="state-warn" aria-hidden="true" />
        <p>{{ loadError }}</p>
        <button type="button" class="button" @click="Window.Close()">{{ t('关闭') }}</button>
      </div>
      <div v-else class="window-state" role="status">
        <LoaderCircle :size="22" class="loading-spin" aria-hidden="true" />
        <p>{{ t('正在读取…') }}</p>
      </div>
    </main>
  </div>

  <ConfirmDialog
    :open="closeConfirmOpen"
    :title="edits.saving ? t('保存中…') : t('放弃未保存的修改？')"
    :description="
      edits.saving
        ? t('请等待当前操作完成。')
        : t('关闭后将丢失对「{0}」的修改。', init?.name ?? '')
    "
    :confirm-disabled="edits.saving"
    :confirm-label="t('放弃修改并关闭')"
    @close="closeConfirmOpen = false"
    @confirm="confirmDiscardClose"
  />
  <TextContextMenu />
  <AppToaster />
</template>

<style scoped>
.editor-window {
  display: flex;
  flex-direction: column;
  width: 100vw;
  height: 100vh;
  background: var(--canvas);
  overflow: hidden;
}
.editor-titlebar {
  position: relative;
  flex: none;
  display: flex;
  align-items: center;
  height: 38px;
  background: var(--bar);
  border-bottom: 1px solid var(--group-divider);
  --wails-draggable: drag;
}
.editor-titlebar.dialog-open {
  pointer-events: none;
}
.editor-titlebar.dialog-open > .window-buttons {
  position: relative;
  z-index: 200;
  pointer-events: auto;
  app-region: no-drag;
  --wails-draggable: no-drag;
  color: var(--ink);
}
.editor-titlebar:not(.dialog-open) :is(.title-caption, .title-drag) {
  app-region: drag;
}
.title-caption {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  max-width: 68%;
  height: 100%;
  padding-inline: 14px 8px;
}
.title-icon {
  flex: none;
  color: var(--accent);
}
.title-name {
  color: var(--ink);
  font-size: 13px;
  font-weight: 560;
  line-height: 1.2;
}
.title-dirty {
  flex: none;
  padding: 2px 6px;
  border-radius: 5px;
  font-size: 11px;
  font-weight: 500;
  color: var(--accent);
  background: var(--accent-soft);
}
.title-host {
  color: var(--muted);
  font: 11.5px/1.2 var(--mono);
  min-width: 0;
}
.title-drag {
  flex: 1;
  align-self: stretch;
  min-width: 24px;
}
.title-actions {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding-inline-end: 6px;
  app-region: no-drag;
  --wails-draggable: no-drag;
}
.dock-btn {
  width: 28px;
  height: 28px;
  border-radius: 6px;
  color: var(--muted);
}
.dock-btn:enabled:hover {
  background: var(--hover);
  color: var(--ink);
}
.window-buttons {
  display: flex;
  align-items: center;
  height: 100%;
  color: var(--window-control);
  app-region: no-drag;
  --wails-draggable: no-drag;
}
.window-buttons button {
  display: grid;
  place-items: center;
  width: 44px;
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
.editor-body {
  position: relative;
  flex: 1;
  min-height: 0;
}
.window-state {
  position: absolute;
  inset: 0;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 10px;
  color: var(--muted);
  font-size: 13px;
}
.state-warn {
  color: var(--broadcast);
}
</style>
