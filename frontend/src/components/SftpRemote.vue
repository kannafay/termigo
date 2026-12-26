<script setup lang="ts">
import { t } from '../i18n.ts'
import { inject, onBeforeUnmount, onMounted, shallowRef, useId, useTemplateRef, watch, watchEffect } from 'vue'
import { LoaderCircle, RefreshCw, ServerOff } from 'lucide-vue-next'
import { formatTarget } from '../composables/useHosts'
import { Hosts, Sessions, type Directory, type Host } from '../desktop'
import { createProject, createSftpConnection, type Project } from '../composables/sftpConnection'
import DirectoryPane from './DirectoryPane.vue'
import RemoteTextEditor from './RemoteTextEditor.vue'
import { useProjectFiles } from '../composables/useProjectFiles'
import { useHostStatus } from '../composables/useHostStatus'
import { watchEdits, type EditStatus } from '../composables/useExitProtection'
import { transferKey } from '../composables/useTransfers'
import type { TextTarget } from '../composables/useRemoteText'
import SessionLogin from './SessionLogin.vue'
import ScrollArea from './ui/ScrollArea.vue'
import { useCoveredByDialog } from './ui/dialogLayer'

const { host, active, project, projectWidth, initialPath, syncPath, embedded = false } = defineProps<{
  host: Host
  active: boolean
  project?: Project
  projectWidth: number
  initialPath?: string
  syncPath?: { path: string; seq: number }
  embedded?: boolean
}>()
const emit = defineEmits<{
  activate: []
  change: []
  edits: [status: EditStatus]
  project: [project: Project]
  openTerminal: [host: Host, path: string]
  navigate: [path: string]
}>()
const connection = project?.connection ?? createSftpConnection(Sessions, host)
const { id, prompt, failure, cancel, connect } = connection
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
const editor = shallowRef<TextTarget>()
const pane = useTemplateRef('pane')
const status = useTemplateRef('status')
const covered = useCoveredByDialog()

function focus() {
  if (!active || covered.value) return
  if (pane.value) pane.value.focus()
  else status.value?.focus({ preventScroll: true })
}
defineExpose({ focus })

// Connecting replaces the status panel. Never displace another active control.
watch(
  [id, pane],
  () => {
    if (document.activeElement === document.body) focus()
  },
  { flush: 'post' },
)

let lastPath = project?.root ?? initialPath ?? ''
const { remote } = inject(transferKey)!
const documents = {
  ReadRemoteText: Sessions.ReadRemoteText,
  SaveRemoteText: Sessions.SaveRemoteText,
  recovery: { host, vault: Hosts, storage: localStorage },
}
const files = useProjectFiles(documents, () => id.value, refreshFile)
function refreshFile(file: TextTarget) {
  const pane = remote.value
  if (pane?.id === file.session && pane.path === file.path && !pane.blocked) void pane.refresh()
}
watchEdits(files, (edits) => emit('edits', edits))
watch(id, (session) => {
  if (session && editor.value) editor.value = { ...editor.value, session }
  if (!session && !files.selected.value) files.select(files.tabs.value[0])
})

function editFile(target: TextTarget) {
  if (project?.root) files.open(target)
  else editor.value = target
}

function openProject(directory: Directory) {
  if (project) lastPath = directory.path
  emit('project', createProject(connection, directory))
}

onMounted(connection.attach)
onBeforeUnmount(() => {
  hostStatus?.clear(statusKey)
  connection.detach()
})
</script>

<template>
  <DirectoryPane
    v-if="id || files.tabs.value.length"
    ref="pane"
    @focusin="emit('activate')"
    :files="project?.root ? files : undefined"
    :active="active"
    :key="project?.root"
    :remote="{ id, host }"
    :initial-path="lastPath"
    :sync-path="syncPath"
    :project="project"
    :project-width="projectWidth"
    @project="openProject"
    @open-terminal="emit('openTerminal', host, $event)"
    @navigate="(lastPath = $event), emit('navigate', $event)"
    @edit-text="editFile"
  >
    <template #offline>
      <div class="offline" role="status">
        <span class="truncate">{{ failure || (prompt ? t('等待验证') : t('正在连接…')) }}</span>
        <button v-if="failure" class="link" @click="focus(); connect()">{{ t('重新连接') }}</button>
      </div>
    </template>
  </DirectoryPane>
  <ScrollArea v-else padding="12px">
    <div ref="status" class="connection" role="status" tabindex="-1" @focusin="emit('activate')">
      <ServerOff v-if="failure" :size="26" />
      <LoaderCircle v-else :size="26" class="loading-spin" />
      <strong>{{ formatTarget(host) }}</strong>
      <p>{{ failure || (prompt ? t('等待验证') : t('正在连接…')) }}</p>
      <div v-if="failure" class="choices">
        <button v-if="!project && !embedded" class="button" @click="$emit('change')">{{ t('更换主机') }}</button>
        <button class="button primary" @click="connect()"><RefreshCw :size="14" />{{ t('重新连接') }}</button>
      </div>
    </div>
  </ScrollArea>
  <SessionLogin :open="active && !!prompt" :host="host" :prompt="prompt" @submit="connect" @close="cancel" />
  <RemoteTextEditor
    v-if="!project?.root"
    :target="editor"
    :documents="documents"
    @edits="emit('edits', $event)"
    @saved="refreshFile"
    :session="id"
    :failure="failure"
    @reconnect="connect()"
    @close="editor = undefined"
  />
</template>

<style scoped>
.offline {
  display: flex;
  align-items: center;
  gap: 10px;
  font-size: 13px;
  min-width: 0;
  color: var(--muted);
}
.offline button {
  flex: none;
}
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
