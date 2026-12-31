<script setup lang="ts">
import { t } from '../i18n.ts'
import { onBeforeUnmount, onMounted, useId, useTemplateRef, watch, watchEffect } from 'vue'
import { LoaderCircle, RefreshCw, ServerOff } from 'lucide-vue-next'
import { formatTarget } from '../composables/useHosts'
import { Sessions, type Host } from '../desktop'
import { createSftpConnection, type SftpConnection } from '../composables/sftpConnection'
import { useWindowSession } from '../composables/windowSession'
import DirectoryPane from './DirectoryPane.vue'
import { useHostStatus } from '../composables/useHostStatus'
import type { TextTarget } from '../composables/useRemoteText'
import type { FileOpenMode } from '../editor/preferences'
import SessionLogin from './SessionLogin.vue'
import ScrollArea from './ui/ScrollArea.vue'
import { useCoveredByDialog } from './ui/dialogLayer'

const { host, active, initialPath, syncPath, embedded = false, leasedSessionId } = defineProps<{
  host: Host
  active: boolean
  initialPath?: string
  syncPath?: { path: string; seq: number }
  embedded?: boolean
  leasedSessionId?: string
}>()
const emit = defineEmits<{
  activate: []
  change: []
  openEditor: [file: { path: string; name: string }, connection: SftpConnection, mode?: FileOpenMode]
  openTerminal: [host: Host, path: string]
  navigate: [path: string]
}>()
const windowSession = useWindowSession()
const connection = createSftpConnection(Sessions, host, {
  initialSessionId: leasedSessionId,
  registerSession: windowSession?.register,
  releaseSession: windowSession?.release,
})
const { id, prompt, failure, cancel, connect } = connection
watch(
  () => host,
  (next) => connection.updateHost(next),
)
const hostStatus = useHostStatus()
const statusKey = `sftp:${useId()}`
watchEffect(() => {
  if (!host.id) {
    hostStatus?.clear(statusKey)
    return
  }
  if (id.value) hostStatus?.report(statusKey, host.id, 'connected')
  else if (!failure.value) hostStatus?.report(statusKey, host.id, 'connecting')
  else hostStatus?.clear(statusKey)
})
const pane = useTemplateRef('pane')
const status = useTemplateRef('status')
const covered = useCoveredByDialog()

function focus() {
  if (!active || covered.value) return
  if (pane.value) pane.value.focus()
  else status.value?.focus({ preventScroll: true })
}
function getTransferPayload() {
  return { sessionId: id.value, path: lastPath }
}
defineExpose({ focus, getTransferPayload })

// Connecting replaces the status panel. Never displace another active control.
watch(
  [id, pane],
  () => {
    if (document.activeElement === document.body) focus()
  },
  { flush: 'post' },
)

let lastPath = initialPath ?? ''

function editFile(target: TextTarget, mode?: FileOpenMode) {
  emit('openEditor', { path: target.path, name: target.name }, connection, mode)
}

onMounted(connection.attach)
onBeforeUnmount(() => {
  hostStatus?.clear(statusKey)
  connection.detach()
})
</script>

<template>
  <DirectoryPane
    v-if="id"
    ref="pane"
    @focusin="emit('activate')"
    :active="active"
    :remote="{ id, host }"
    :initial-path="lastPath"
    :sync-path="syncPath"
    :embedded="embedded"
    :terminal-action="embedded ? 'sync' : 'open'"
    @open-terminal="emit('openTerminal', host, $event)"
    @navigate="(lastPath = $event), emit('navigate', $event)"
    @edit-text="editFile"
  />
  <ScrollArea v-else padding="12px">
    <div ref="status" class="connection" role="status" tabindex="-1" @focusin="emit('activate')">
      <ServerOff v-if="failure" :size="26" />
      <LoaderCircle v-else :size="26" class="loading-spin" />
      <strong>{{ formatTarget(host) }}</strong>
      <p>{{ failure || (prompt ? t('等待验证') : t('正在连接…')) }}</p>
      <div v-if="failure" class="choices">
        <button v-if="!embedded" class="button" @click="$emit('change')">{{ t('更换主机') }}</button>
        <button class="button primary" @click="connect()"><RefreshCw :size="14" />{{ t('重新连接') }}</button>
      </div>
    </div>
  </ScrollArea>
  <SessionLogin :open="active && !!prompt" :host="host" :prompt="prompt" @submit="connect" @close="cancel" />
</template>

<style scoped>
.connection {
  display: grid;
  justify-items: center;
  align-content: center;
  gap: 8px;
  text-align: center;
  font-size: 13px;
  color: var(--muted);
  overflow-wrap: anywhere;
}
.connection strong {
  color: var(--ink);
  font-size: 14px;
}
.connection p {
  user-select: text;
}
.loading-spin {
  color: var(--accent);
}
.choices {
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  margin-top: 8px;
  gap: 8px;
}
</style>
