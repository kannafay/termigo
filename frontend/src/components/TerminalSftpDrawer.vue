<script setup lang="ts">
import { t } from '../i18n.ts'
import { computed, provide, shallowRef, watch } from 'vue'
import {
  CornerDownRight,
  ExternalLink,
  FolderOpen,
  Link2,
  PanelBottom,
  PanelRight,
  X,
} from 'lucide-vue-next'
import type { EditStatus } from '../composables/useExitProtection'
import type { Project, SftpConnection } from '../composables/sftpConnection'
import { transferKey, useTransfers } from '../composables/useTransfers'
import { Sessions, type Host } from '../desktop'
import AppTooltip from './ui/AppTooltip.vue'
import SftpRemote from './SftpRemote.vue'
import TransferQueue from './TransferQueue.vue'

const props = defineProps<{
  host: Host
  active: boolean
  dock: 'right' | 'bottom'
  followCwd: boolean
  cwd: string
}>()
const emit = defineEmits<{
  toggleDock: []
  toggleFollow: []
  popout: [path: string]
  openProject: [project: Project]
  openEditor: [file: { path: string; name: string }, connection: SftpConnection]
  syncToTerminal: [path: string]
  edits: [status: EditStatus]
  transfers: [count: number]
  close: []
}>()

const transfers = useTransfers(Sessions, () => props.active)
provide(transferKey, transfers)
watch(transfers.pending, (count) => emit('transfers', count), { flush: 'sync' })

const currentRemotePath = shallowRef(props.cwd || '')
const initialPath = props.cwd || undefined
const syncPath = shallowRef<{ path: string; seq: number }>()
let syncSeq = 0
let lastSyncedCwd = props.cwd || ''

watch(
  [() => props.cwd, () => props.followCwd, () => props.active],
  ([cwd, follow, active]) => {
    if (!follow || !active || !cwd || cwd === lastSyncedCwd) return
    lastSyncedCwd = cwd
    syncPath.value = { path: cwd, seq: ++syncSeq }
  },
  { immediate: true },
)

function onNavigate(path: string) {
  currentRemotePath.value = path
  if (path === props.cwd) lastSyncedCwd = path
}

const dockTitle = computed(() => (props.dock === 'right' ? t('切换到底部布局') : t('切换到右侧布局')))
const followTitle = computed(() =>
  props.followCwd ? t('跟随终端目录（已开启）') : t('跟随终端目录（已关闭）'),
)
</script>

<template>
  <aside class="sftp-drawer" :data-dock="dock" :aria-label="t('远程文件')">
    <div class="drawer-head">
      <div class="drawer-title">
        <FolderOpen :size="14" class="drawer-icon" aria-hidden="true" />
        <span>{{ t('远程文件') }}</span>
      </div>
      <div class="drawer-actions">
        <AppTooltip :text="followTitle" side="bottom">
          <button
            type="button"
            class="drawer-btn"
            :class="{ active: followCwd }"
            :aria-pressed="followCwd"
            :aria-label="t('目录跟随')"
            @click="emit('toggleFollow')"
          >
            <Link2 :size="13" aria-hidden="true" />
          </button>
        </AppTooltip>
        <AppTooltip :text="t('终端切换到当前目录')" side="bottom">
          <button
            type="button"
            class="drawer-btn"
            :disabled="!currentRemotePath"
            :aria-label="t('终端切换到当前目录')"
            @click="currentRemotePath && emit('syncToTerminal', currentRemotePath)"
          >
            <CornerDownRight :size="13" aria-hidden="true" />
          </button>
        </AppTooltip>
        <AppTooltip :text="dockTitle" side="bottom">
          <button type="button" class="drawer-btn" :aria-label="dockTitle" @click="emit('toggleDock')">
            <PanelBottom v-if="dock === 'right'" :size="13" aria-hidden="true" />
            <PanelRight v-else :size="13" aria-hidden="true" />
          </button>
        </AppTooltip>
        <AppTooltip :text="t('在独立 SFTP 页签中打开')" side="bottom">
          <button
            type="button"
            class="drawer-btn"
            :aria-label="t('在独立 SFTP 页签中打开')"
            @click="emit('popout', currentRemotePath || cwd)"
          >
            <ExternalLink :size="13" aria-hidden="true" />
          </button>
        </AppTooltip>
        <AppTooltip :text="t('收起文件栏')" side="bottom">
          <button type="button" class="drawer-btn" :aria-label="t('收起文件栏')" @click="emit('close')">
            <X :size="13" aria-hidden="true" />
          </button>
        </AppTooltip>
      </div>
    </div>
    <div class="drawer-body">
      <SftpRemote
        :host="host"
        :active="active"
        :initial-path="initialPath"
        :sync-path="syncPath"
        :project-width="0"
        embedded
        @edits="emit('edits', $event)"
        @project="emit('openProject', $event)"
        @open-editor="(file, conn) => emit('openEditor', file, conn)"
        @open-terminal="(_, path) => emit('syncToTerminal', path)"
        @navigate="onNavigate"
      />
    </div>
    <TransferQueue />
  </aside>
</template>

<style scoped>
.sftp-drawer {
  display: flex;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
  background: var(--canvas);
  overflow: hidden;
  container-type: size;
}
.drawer-head {
  flex: none;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  height: 32px;
  padding: 0 6px 0 12px;
  border-bottom: 1px solid var(--group-divider);
  background: color-mix(in srgb, var(--panel) 55%, var(--canvas));
}
.drawer-title {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  color: var(--ink);
  font-size: 12px;
  font-weight: 550;
}
.drawer-icon {
  flex: none;
  color: var(--muted);
}
.drawer-actions {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  flex: none;
}
.drawer-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 24px;
  height: 24px;
  border-radius: 6px;
  color: var(--muted);
}
.drawer-btn:enabled:hover {
  background: var(--hover);
  color: var(--ink);
}
.drawer-btn.active {
  background: var(--accent-soft);
  color: var(--accent);
}
.drawer-btn.active:enabled:hover {
  background: color-mix(in srgb, var(--accent) 18%, transparent);
}
.drawer-body {
  position: relative;
  flex: 1;
  min-height: 0;
  display: grid;
  grid-template: minmax(0, 1fr) / minmax(0, 1fr);
  overflow: hidden;
}
.drawer-body :deep(section.directory) {
  padding-top: 6px;
}
</style>
