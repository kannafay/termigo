<script setup lang="ts">
import { t } from '../i18n.ts'
import { computed, onBeforeUnmount, onMounted, provide, shallowRef, useTemplateRef, watch } from 'vue'
import { Files, Upload } from 'lucide-vue-next'
import type { SftpConnection } from '../composables/sftpConnection'
import type { FileOpenMode } from '../editor/preferences'
import { transferKey, useTransfers } from '../composables/useTransfers'
import { Sessions, type Host, type TabTransfer } from '../desktop'
import DirectoryPane from './DirectoryPane.vue'
import SftpPicker from './SftpPicker.vue'
import SftpRemote from './SftpRemote.vue'
import TransferQueue from './TransferQueue.vue'
import AppDialog from './ui/AppDialog.vue'
import { useCoveredByDialog } from './ui/dialogLayer'
import ResizeHandle from './ui/ResizeHandle.vue'

const props = defineProps<{
  host: Host | null
  hosts: Host[]
  active: boolean
  initialPath?: string
  initialLocalPath?: string
  leasedSessionId?: string
  syncPath?: { path: string; seq: number }
}>()
const emit = defineEmits<{
  choose: [host: Host | null]
  transfers: [count: number]
  openEditor: [host: Host | null, file: { path: string; name: string }, connection?: SftpConnection, mode?: FileOpenMode]
  openTerminal: [host: Host | null, path: string]
  navigate: [path: string]
}>()
const transfers = useTransfers(Sessions, () => props.active)
provide(transferKey, transfers)
watch(transfers.pending, (count) => emit('transfers', count), { flush: 'sync' })
const { prompt, answer } = transfers
const promptView = computed<typeof prompt.value>((prev) => prompt.value ?? prev)
const surface = useTemplateRef('surface')
const local = useTemplateRef('local')
const remote = useTemplateRef('remote')
const picker = useTemplateRef('picker')
const covered = useCoveredByDialog()
const localFocused = shallowRef(false)
let lastLocalPath = props.initialLocalPath ?? ''

function focus() {
  if (!props.active || covered.value) return
  const target = localFocused.value && local.value ? local.value : remote.value ?? picker.value
  target?.focus()
}
function getTransferPayload(): TabTransfer {
  const remotePayload = remote.value?.getTransferPayload()
  return {
    kind: 'sftp',
    host: props.host ?? undefined,
    localPath: lastLocalPath,
    remotePath: remotePayload?.path || props.initialPath || '',
    sessionId: props.host ? (remotePayload?.sessionId || '') : '',
  }
}
defineExpose({ focus, getTransferPayload })
watch(
  () => props.active,
  (active) => {
    if (active) {
      measure()
      focus()
    }
  },
  { flush: 'post' },
)

const width = shallowRef(0)
const height = shallowRef(0)
const stacked = computed(() => width.value < 488)
const available = computed(() => (stacked.value ? height.value : width.value) - 1)
const min = computed(() => Math.min(stacked.value ? 212 : 240, Math.max(0, available.value / 2)))
const max = computed(() => available.value - min.value)
const preview = shallowRef<number>()
const ratio = shallowRef(0.5)
const split = computed(() =>
  Math.min(max.value, Math.max(min.value, preview.value ?? available.value * ratio.value)),
)

function change(size?: number) {
  preview.value = undefined
  ratio.value = size === undefined ? 0.5 : size / available.value
}
function measure() {
  if (!props.active || !surface.value) return
  const w = surface.value.clientWidth
  const h = surface.value.clientHeight
  if (!w || !h) return
  width.value = w
  height.value = h
}
const observer = new ResizeObserver(measure)
onMounted(() => {
  measure()
  observer.observe(surface.value!)
  // Menus return focus to their launch button. Leave a newly focused input alone.
  const current = document.activeElement
  if (current === document.body || current instanceof HTMLButtonElement || current?.closest('[inert]')) focus()
})
onBeforeUnmount(() => observer.disconnect())
</script>

<template>
  <div class="workspace-files" :inert="!active">
    <div
      ref="surface"
      class="file-browser"
      :class="{ stacked }"
      :style="{ '--split': split + 'px' }"
      :inert="!active"
    >
      <DirectoryPane
        ref="local"
        :initial-path="initialLocalPath"
        terminal-action="open"
        @focusin="localFocused = true"
        @navigate="lastLocalPath = $event"
        @open-terminal="emit('openTerminal', null, $event)"
        @edit-text="(target, mode) => emit('openEditor', null, { path: target.path, name: target.name }, undefined, mode)"
      />
      <ResizeHandle
        v-if="available > 0"
        :aria-label="t('调整文件面板大小')"
        :split="stacked ? 'y' : 'x'"
        :style="
          stacked
            ? { top: 'calc(var(--split) - 3px)', width: '100%', height: '8px', '--split-line': '3px' }
            : {
                left: 'calc(var(--split) - var(--scrollbar-edge))',
                height: '100%',
                width: '8px',
                '--split-line': 'var(--scrollbar-edge)',
              }
        "
        :min="min"
        :max="max"
        :size="split"
        @preview="preview = $event"
        @change="change"
      />
      <SftpRemote
        v-if="host"
        ref="remote"
        @activate="localFocused = false"
        :active="active"
        :host="host"
        :initial-path="initialPath"
        :leased-session-id="leasedSessionId"
        :sync-path="syncPath"
        @open-editor="(file, conn, mode) => host && emit('openEditor', host, file, conn, mode)"
        @open-terminal="(h, p) => emit('openTerminal', h, p)"
        @navigate="emit('navigate', $event)"
        @change="$emit('choose', null)"
      />
      <SftpPicker v-else ref="picker" :hosts="hosts" @focusin="localFocused = false" @choose="$emit('choose', $event)" />
    </div>
    <TransferQueue />
  </div>
  <AppDialog
    :open="active && !!prompt"
    :width="460"
    :title="promptView?.title ?? ''"
    :description="promptView?.description"
    :icon="promptView?.external ? Upload : Files"
    @close="answer('cancel')"
  >
    <div class="actions">
      <template v-if="promptView?.external">
        <button class="button" data-autofocus @click="answer('cancel')">{{ t('取消') }}</button>
        <button class="button primary" @click="answer('upload')">{{ t('上传') }}</button>
      </template>
      <template v-else>
        <button class="button" data-autofocus @click="answer('skip')">{{ t('跳过') }}</button>
        <button v-if="promptView?.canReplace" class="button delete" @click="answer('replace')">{{ t('替换') }}</button>
        <button class="button primary" @click="answer('keep')">{{ t('保留两者') }}</button>
      </template>
    </div>
  </AppDialog>
</template>

<style scoped>
.workspace-files {
  position: absolute;
  inset: 0;
  display: flex;
  flex-direction: column;
  container-type: size;
}
.workspace-files[inert] {
  visibility: hidden;
  content-visibility: hidden;
}
.file-browser {
  position: relative;
  flex: 1;
  min-height: 0;
  container-type: size;
  display: grid;
  grid-template: minmax(0, 1fr) / var(--split) minmax(0, 1fr);
  gap: 1px;
}
.file-browser.stacked {
  grid-template: var(--split) minmax(0, 1fr) / minmax(0, 1fr);
  /* Two 176px panes fit their controls and a full row. Keep one queue record accessible. */
  min-height: min(calc(2 * 176px + 1px), 100% - 84px);
}
</style>
