<script setup lang="ts">
import { onBeforeUnmount, onMounted, shallowRef } from 'vue'
import { LoaderCircle, RefreshCw, ServerOff } from 'lucide-vue-next'
import { formatTarget } from '../composables/useHosts'
import { message, Sessions, type Host, type Login, type OpenResult } from '../desktop'
import DirectoryPane from './DirectoryPane.vue'
import RemoteTextEditor from './RemoteTextEditor.vue'
import type { TextTarget } from '../composables/useRemoteText'
import SessionLogin from './SessionLogin.vue'
import ScrollArea from './ui/ScrollArea.vue'

const { host, active } = defineProps<{ host: Host; active: boolean }>()
defineEmits<{ change: [] }>()
const id = shallowRef('')
const editor = shallowRef<TextTarget>()
const failure = shallowRef('')
const prompt = shallowRef<OpenResult>()
let lastPath = ''
let login: Login = {}
let disposed = false
let opening: ReturnType<typeof Sessions.OpenSFTP> | undefined

function cancel() {
  login = {}
  prompt.value = undefined
  failure.value = '已取消连接'
}

async function connect(reply: Login = {}) {
  if (opening || id.value || disposed) return
  login = { ...login, jump: prompt.value?.jump, ...reply }
  prompt.value = undefined
  failure.value = ''
  try {
    opening = Sessions.OpenSFTP(host, login)
    const result = await opening
    opening = undefined
    if (disposed) {
      if (result.id) void Sessions.Close(result.id)
      return
    }
    if (result.step) {
      prompt.value = result
      return
    }
    login = {}
    if (!result.id) {
      failure.value = result.offline || '无法连接 SFTP'
      return
    }
    id.value = result.id
    try {
      await Sessions.WaitSFTP(result.id)
      failure.value = 'SFTP 连接已断开'
    } finally {
      if (!disposed) void Sessions.Close(result.id)
      id.value = ''
    }
  } catch (e) {
    login = {}
    if (!disposed) failure.value = message(e)
  } finally {
    opening = undefined
  }
}

onMounted(() => void connect())
onBeforeUnmount(() => {
  disposed = true
  login = {}
  if (id.value) void Sessions.Close(id.value)
  else void opening?.cancel()
})
</script>

<template>
  <DirectoryPane
    v-if="id"
    :remote="{ id, host }"
    :initial-path="lastPath"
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
        <button class="button" @click="$emit('change')">更换主机</button>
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
