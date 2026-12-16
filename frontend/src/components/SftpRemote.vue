<script setup lang="ts">
import { t } from '../i18n.ts'
import { inject, onBeforeUnmount, onMounted, shallowRef, watch } from 'vue'
import { LoaderCircle, RefreshCw, ServerOff } from 'lucide-vue-next'
import { formatTarget } from '../composables/useHosts'
import { Sessions, type Directory, type Host } from '../desktop'
import { createProject, createSftpConnection, type Project } from '../composables/sftpConnection'
import DirectoryPane from './DirectoryPane.vue'
import RemoteTextEditor from './RemoteTextEditor.vue'
import { useProjectFiles } from '../composables/useProjectFiles'
import { watchEdits, type EditStatus } from '../composables/useExitProtection'
import { transferKey } from '../composables/useTransfers'
import type { TextTarget } from '../composables/useRemoteText'
import SessionLogin from './SessionLogin.vue'
import ScrollArea from './ui/ScrollArea.vue'

const { host, active, project, projectWidth } = defineProps<{
  host: Host
  active: boolean
  project?: Project
  projectWidth: number
}>()
const emit = defineEmits<{ change: []; edits: [status: EditStatus]; project: [project: Project] }>()
const connection = project?.connection ?? createSftpConnection(Sessions, host)
const { id, prompt, failure, cancel, connect } = connection
const editor = shallowRef<TextTarget>()
let lastPath = project?.root ?? ''
const { remote } = inject(transferKey)!
const files = useProjectFiles(Sessions, () => id.value, refreshFile)
function refreshFile(file: TextTarget) {
  const pane = remote.value
  if (pane?.id === file.session && pane.path === file.path && !pane.blocked) void pane.refresh()
}
watchEdits(files, (edits) => emit('edits', edits))
watch(id, (session) => {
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
onBeforeUnmount(connection.detach)
</script>

<template>
  <DirectoryPane
    v-if="id || files.tabs.value.length"
    :files="project?.root ? files : undefined"
    :active="active"
    :key="project?.root"
    :remote="{ id, host }"
    :initial-path="lastPath"
    :project="project"
    :project-width="projectWidth"
    @project="openProject"
    @navigate="lastPath = $event"
    @edit-text="editFile"
  >
    <template #offline>
      <div class="offline" role="status">
        <span class="truncate">{{ failure || (prompt ? t('等待验证') : t('正在连接…')) }}</span>
        <button v-if="failure" class="link" @click="connect()">{{ t('重新连接') }}</button>
      </div>
    </template>
  </DirectoryPane>
  <ScrollArea v-else padding="12px">
    <div class="connection" role="status">
      <ServerOff v-if="failure" :size="26" />
      <LoaderCircle v-else :size="26" class="spinner" />
      <strong>{{ formatTarget(host) }}</strong>
      <p>{{ failure || (prompt ? t('等待验证') : t('正在连接…')) }}</p>
      <div v-if="failure" class="choices">
        <button v-if="!project" class="button" @click="$emit('change')">{{ t('更换主机') }}</button>
        <button class="button primary" @click="connect()"><RefreshCw :size="14" />{{ t('重新连接') }}</button>
      </div>
    </div>
  </ScrollArea>
  <SessionLogin v-if="active && prompt" :host="host" :prompt="prompt" @submit="connect" @close="cancel" />
  <RemoteTextEditor
    v-if="!project?.root"
    :target="editor"
    @edits="emit('edits', $event)"
    @saved="refreshFile"
    :session="id"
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
.spinner {
  color: var(--accent);
}
.choices {
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  margin-top: 8px;
  gap: 8px;
}
@media (prefers-reduced-motion: no-preference) {
  .spinner {
    animation: spin 900ms linear infinite;
  }
  @keyframes spin {
    to {
      rotate: 1turn;
    }
  }
}
</style>
