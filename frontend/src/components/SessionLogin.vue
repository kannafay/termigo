<script setup lang="ts">
import { t } from '../i18n.ts'
import { computed, nextTick, shallowRef, useId, useTemplateRef, watch } from 'vue'
import { Fingerprint, FolderOpen, Network } from 'lucide-vue-next'
import { formatTarget } from '../composables/useHosts'
import type { Host, Login, OpenResult } from '../desktop'
import AppDialog from './ui/AppDialog.vue'
import VaultDialog from './VaultDialog.vue'

const props = defineProps<{ host: Host; prompt: OpenResult }>()
const emit = defineEmits<{ submit: [reply: Login]; close: [] }>()
const password = useTemplateRef('password')
const missing = shallowRef(false)
const errorId = useId()
const firstJump = computed(() => props.prompt.jumps?.[0] ?? props.prompt.jump)
const activeJump = computed(() => props.prompt.jumps?.[props.prompt.jumpIndex ?? 0] ?? props.prompt.jump)
const hopCount = computed(() => props.prompt.jumps?.length ?? (props.prompt.jump ? 1 : 0))
const hopNumber = computed(() => (props.prompt.jumpIndex ?? 0) + 1)
const proxy = computed(() => (firstJump.value ?? props.host).proxy)
const jumpLogin = computed(() => props.prompt.step === 'jump')
const fileLogin = computed(() => props.prompt.step === 'sftp')
const trustJump = computed(() => props.prompt.step === 'trustJump')
const secretLabel = computed(() => {
  if (fileLogin.value) return props.host.auth === 'key' ? t('私钥口令') : t('SSH 密码')
  if (jumpLogin.value) return activeJump.value?.auth === 'key' ? t('私钥口令') : t('跳板机密码')
  return t('代理密码')
})
const dialogTitle = computed(() => {
  if (fileLogin.value) return t('SFTP 认证')
  if (jumpLogin.value)
    return hopCount.value > 1 ? t('跳板机认证（{0}/{1}）', hopNumber.value, hopCount.value) : t('跳板机认证')
  return t('代理认证')
})
const trustTitle = computed(() => {
  if (!trustJump.value) return t('确认主机指纹')
  return hopCount.value > 1 ? t('确认跳板机指纹（{0}/{1}）', hopNumber.value, hopCount.value) : t('确认跳板机指纹')
})
const endpoint = computed(() => {
  if (props.prompt.step === 'proxy' && proxy.value)
    return proxy.value.type.toUpperCase() + ' · ' + formatTarget(proxy.value)
  return formatTarget((trustJump.value || jumpLogin.value) && activeJump.value ? activeJump.value : props.host)
})

watch(
  () => props.prompt,
  async () => {
    missing.value = false
    if (password.value) {
      password.value.value = ''
      await nextTick()
      password.value?.focus()
    }
  },
)

function submitPassword() {
  if (!password.value?.value) {
    missing.value = true
    password.value?.focus()
    return
  }
  missing.value = false
  const secret = password.value.value
  if (fileLogin.value) return emit('submit', { secret })
  if (jumpLogin.value) {
    const hopId = activeJump.value?.id
    if (hopId) return emit('submit', { jumpSecrets: { [hopId]: secret } })
    return emit('submit', { jumpSecret: secret })
  }
  emit('submit', { proxyPassword: secret })
}
function confirm() {
  if (!trustJump.value) return emit('submit', { confirmed: props.prompt.fingerprint })
  const hopId = activeJump.value?.id
  if (hopId) return emit('submit', { jumpConfirms: { [hopId]: props.prompt.fingerprint } })
  emit('submit', { jumpConfirmed: props.prompt.fingerprint })
}
</script>

<template>
  <VaultDialog v-if="prompt.step === 'unlock'" @unlocked="emit('submit', {})" @close="emit('close')" />
  <AppDialog
    v-else-if="prompt.step === 'proxy' || jumpLogin || fileLogin"
    open
    :icon="fileLogin ? FolderOpen : Network"
    :title="dialogTitle"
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
    :title="trustTitle"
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
