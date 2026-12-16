<script setup lang="ts">
import { onBeforeUnmount, onMounted, shallowRef } from 'vue'
import { LoaderCircle, RefreshCw, ServerOff } from 'lucide-vue-next'
import { formatTarget } from '../composables/useHosts'
import { Sessions, type Directory, type Host } from '../desktop'
import { createProject, createSftpConnection, type Project } from '../composables/sftpConnection'
import DirectoryPane from './DirectoryPane.vue'
import RemoteTextEditor from './RemoteTextEditor.vue'
import type { TextTarget } from '../composables/useRemoteText'
import SessionLogin from './SessionLogin.vue'
import ScrollArea from './ui/ScrollArea.vue'

const { host, active, project, projectWidth } = defineProps<{
  host: Host
  active: boolean
  project?: Project
  projectWidth: number
}>()
const emit = defineEmits<{ change: []; project: [project: Project] }>()
const connection = project?.connection ?? createSftpConnection(Sessions, host)
const { id, prompt, failure, cancel, connect } = connection
const editor = shallowRef<TextTarget>()
let lastPath = project?.root ?? ''

function openProject(directory: Directory) {
  if (project) lastPath = directory.path
  emit('project', createProject(connection, directory))
}

onMounted(connection.attach)
onBeforeUnmount(connection.detach)
</script>

<template>
  <DirectoryPane
    v-if="id"
    :key="project?.root"
    :remote="{ id, host }"
    :initial-path="lastPath"
    :project="project"
    :project-width="projectWidth"
    @project="openProject"
    @navigate="lastPath = $event"
    @edit-text="editor = $event"
  />
  <ScrollArea v-else padding="12px">
    <div class="connection" role="status">
      <ServerOff v-if="failure" :size="26" />
      <LoaderCircle v-else :size="26" class="spinner" />
      <strong>{{ formatTarget(host) }}</strong>
      <p>{{ failure || (prompt ? '等待验证' : '正在连接…') }}</p>
      <div v-if="failure" class="choices">
        <button v-if="!project" class="button" @click="$emit('change')">更换主机</button>
        <button class="button primary" @click="connect()"><RefreshCw :size="14" />重新连接</button>
      </div>
    </div>
  </ScrollArea>
  <SessionLogin v-if="active && prompt" :host="host" :prompt="prompt" @submit="connect" @close="cancel" />
  <RemoteTextEditor :target="editor" :session="id" @close="editor = undefined" />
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
