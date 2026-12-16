<script setup lang="ts">
import { t } from '../i18n.ts'
import { computed, shallowRef, useId, useTemplateRef } from 'vue'
import { Fingerprint, FolderOpen, Network } from 'lucide-vue-next'
import { formatTarget } from '../composables/useHosts'
import type { Host, Login, OpenResult } from '../desktop'
import AppDialog from './ui/AppDialog.vue'
import VaultDialog from './VaultDialog.vue'

const { host, prompt } = defineProps<{ host: Host; prompt: OpenResult }>()
const emit = defineEmits<{ submit: [reply: Login]; close: [] }>()
const password = useTemplateRef('password')
const missing = shallowRef(false)
const errorId = useId()
const proxy = computed(() => (prompt.jump ?? host).proxy)
const jumpLogin = computed(() => prompt.step === 'jump')
const fileLogin = computed(() => prompt.step === 'sftp')
const trustJump = computed(() => prompt.step === 'trustJump')
const secretLabel = computed(() => {
  if (fileLogin.value) return host.auth === 'key' ? t('私钥口令') : t('SSH 密码')
  if (jumpLogin.value) return prompt.jump?.auth === 'key' ? t('私钥口令') : t('跳板机密码')
  return t('代理密码')
})
const endpoint = computed(() => {
  if (prompt.step === 'proxy' && proxy.value)
    return proxy.value.type.toUpperCase() + ' · ' + formatTarget(proxy.value)
  return formatTarget((trustJump.value || jumpLogin.value) && prompt.jump ? prompt.jump : host)
})
function submitPassword() {
  if (!password.value?.value) {
    missing.value = true
    password.value?.focus()
    return
  }
  missing.value = false
  const field = fileLogin.value ? 'secret' : jumpLogin.value ? 'jumpSecret' : 'proxyPassword'
  emit('submit', { [field]: password.value.value })
}
function confirm() {
  emit('submit', trustJump.value ? { jumpConfirmed: prompt.fingerprint } : { confirmed: prompt.fingerprint })
}
</script>

<template>
  <VaultDialog v-if="prompt.step === 'unlock'" @unlocked="emit('submit', {})" @close="emit('close')" />
  <AppDialog
    v-else-if="prompt.step === 'proxy' || jumpLogin || fileLogin"
    open
    :icon="fileLogin ? FolderOpen : Network"
    :title="fileLogin ? t('SFTP 认证') : jumpLogin ? t('跳板机认证') : t('代理认证')"
    :description="endpoint"
    @close="emit('close')"
  >
    <form novalidate class="form" autocomplete="off" @submit.prevent="submitPassword">
      <label>
        {{ secretLabel }}
        <input
          ref="password"
          type="password"
          :placeholder="t('仅用于本次连接')"
          data-autofocus
          autocomplete="new-password"
          :aria-invalid="missing"
          :aria-describedby="missing ? errorId : undefined"
          @input="missing = false"
          required
        />
      </label>
      <p v-if="missing" :id="errorId" role="alert" class="warning">{{ t('请输入{0}', secretLabel) }}</p>
      <div class="actions">
        <button type="button" class="button" @click="emit('close')">{{ t('取消') }}</button>
        <button class="button primary" type="submit">{{ t('连接') }}</button>
      </div>
    </form>
  </AppDialog>
  <AppDialog
    v-else-if="prompt.fingerprint"
    open
    :icon="Fingerprint"
    :title="trustJump ? t('确认跳板机指纹') : t('确认主机指纹')"
    :description="t('首次连接 {0}，请先核对指纹。', endpoint)"
    @close="emit('close')"
  >
    <code class="fingerprint">{{ prompt.fingerprint }}</code>
    <div class="actions">
      <button class="button" data-autofocus @click="emit('close')">{{ t('取消') }}</button>
      <button class="button primary" @click="confirm">{{ t('信任并连接') }}</button>
    </div>
  </AppDialog>
</template>
<style scoped>
.fingerprint {
  display: block;
  font: 13px/1.5 var(--mono);
  color: var(--ink);
  overflow-wrap: anywhere;
  user-select: text;
}
</style>
