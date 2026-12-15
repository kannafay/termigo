<script setup lang="ts">
import { computed, useTemplateRef } from 'vue'
import { Fingerprint, Network } from 'lucide-vue-next'
import { formatTarget } from '../composables/useHosts'
import type { Host, Login, OpenResult } from '../desktop'
import AppDialog from './ui/AppDialog.vue'
import VaultDialog from './VaultDialog.vue'

const { host, prompt } = defineProps<{ host: Host; prompt: OpenResult }>()
const emit = defineEmits<{ submit: [reply: Login]; close: [] }>()
const password = useTemplateRef('password')
const proxy = computed(() => (prompt.jump ?? host).proxy)
const jumpLogin = computed(() => prompt.step === 'jump')
const trustJump = computed(() => prompt.step === 'trustJump')
const endpoint = computed(() => {
  if (prompt.step === 'proxy' && proxy.value)
    return proxy.value.type.toUpperCase() + ' · ' + formatTarget(proxy.value)
  return formatTarget((trustJump.value || jumpLogin.value) && prompt.jump ? prompt.jump : host)
})
function submitPassword() {
  if (!password.value?.value) return
  emit(
    'submit',
    jumpLogin.value ? { jumpSecret: password.value.value } : { proxyPassword: password.value.value },
  )
}
function confirm() {
  emit('submit', trustJump.value ? { jumpConfirmed: prompt.fingerprint } : { confirmed: prompt.fingerprint })
}
</script>

<template>
  <VaultDialog v-if="prompt.step === 'unlock'" @unlocked="emit('submit', {})" @close="emit('close')" />
  <AppDialog
    v-else-if="prompt.step === 'proxy' || jumpLogin"
    open
    :icon="Network"
    :title="jumpLogin ? '跳板机认证' : '代理认证'"
    :description="endpoint"
    @close="emit('close')"
  >
    <form class="form" autocomplete="off" @submit.prevent="submitPassword">
      <label>
        {{ jumpLogin ? (prompt.jump?.auth === 'key' ? '私钥口令' : '跳板机密码') : '代理密码' }}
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
    :title="trustJump ? '确认跳板机指纹' : '确认主机指纹'"
    :description="'首次连接 ' + endpoint + '，请先核对指纹。'"
    @close="emit('close')"
  >
    <code class="fingerprint">{{ prompt.fingerprint }}</code>
    <div class="actions">
      <button class="button" data-autofocus @click="emit('close')">取消</button>
      <button class="button primary" @click="confirm">信任并连接</button>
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
