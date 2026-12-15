<script setup lang="ts">
import { useTemplateRef } from 'vue'
import { Fingerprint, Network } from 'lucide-vue-next'
import { formatTarget } from '../composables/useHosts'
import type { Host, Login, OpenResult } from '../desktop'
import AppDialog from './ui/AppDialog.vue'
import VaultDialog from './VaultDialog.vue'

const { host, prompt } = defineProps<{ host: Host; prompt: OpenResult }>()
const emit = defineEmits<{ submit: [reply: Login]; close: [] }>()
const password = useTemplateRef('password')
function submitProxy() {
  if (password.value?.value) emit('submit', { proxyPassword: password.value.value })
}
</script>

<template>
  <VaultDialog v-if="prompt.locked" @unlocked="emit('submit', {})" @close="emit('close')" />
  <AppDialog
    v-else-if="prompt.proxyLogin && host.proxy"
    open
    :icon="Network"
    title="代理认证"
    :description="host.proxy.type.toUpperCase() + ' · ' + formatTarget(host.proxy)"
    @close="emit('close')"
  >
    <form class="form" autocomplete="off" @submit.prevent="submitProxy">
      <label
        >代理密码
        <input
          ref="password"
          type="password"
          placeholder="仅用于本次连接"
          data-autofocus
          autocomplete="new-password"
          required
        />
      </label>
      <div class="actions">
        <button type="button" class="button" @click="emit('close')">取消</button>
        <button class="button primary" type="submit">连接</button>
      </div>
    </form>
  </AppDialog>
  <AppDialog
    v-else-if="prompt.fingerprint"
    open
    :icon="Fingerprint"
    title="确认主机指纹"
    :description="'首次连接 ' + formatTarget(host) + '，请先核对指纹。'"
    @close="emit('close')"
  >
    <code class="fingerprint">{{ prompt.fingerprint }}</code>
    <div class="actions">
      <button class="button" data-autofocus @click="emit('close')">取消</button>
      <button class="button primary" @click="emit('submit', { confirmed: prompt.fingerprint })">
        信任并连接
      </button>
    </div>
  </AppDialog>
</template>
<style scoped>
.form,
.fingerprint {
  margin-top: 12px;
}
.fingerprint {
  display: block;
  font: 13px/1.5 var(--mono);
  color: var(--ink);
  overflow-wrap: anywhere;
  user-select: text;
}
</style>
