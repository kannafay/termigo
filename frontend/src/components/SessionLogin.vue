<script setup lang="ts">
import { t } from '../i18n.ts'
import { computed, nextTick, shallowRef, useId, useTemplateRef, watch } from 'vue'
import { Fingerprint, FolderOpen, Network } from 'lucide-vue-next'
import { formatTarget } from '../composables/useHosts'
import type { Host, Login, OpenResult } from '../desktop'
import AppDialog from './ui/AppDialog.vue'
import PasswordInput from './ui/PasswordInput.vue'
import VaultDialog from './VaultDialog.vue'

const props = withDefaults(defineProps<{ open?: boolean; host: Host; prompt?: OpenResult }>(), { open: true })
const emit = defineEmits<{ submit: [reply: Login]; close: [] }>()
const password = useTemplateRef('password')
const missing = shallowRef(false)
const errorId = useId()
const visible = computed(() => props.open && !!props.prompt)
// Preserve the previous prompt while the dialog fades out so copy does not vanish mid-exit.
const current = computed<OpenResult | undefined>((prev) => props.prompt ?? prev)
const firstJump = computed(() => current.value?.jumps?.[0] ?? current.value?.jump)
const activeJump = computed(() => current.value?.jumps?.[current.value?.jumpIndex ?? 0] ?? current.value?.jump)
const hopCount = computed(() => current.value?.jumps?.length ?? (current.value?.jump ? 1 : 0))
const hopNumber = computed(() => (current.value?.jumpIndex ?? 0) + 1)
const proxy = computed(() => (firstJump.value ?? props.host).proxy)
const jumpLogin = computed(() => current.value?.step === 'jump')
const fileLogin = computed(() => current.value?.step === 'sftp')
const trustJump = computed(() => current.value?.step === 'trustJump')
const passwordStep = computed(() => current.value?.step === 'proxy' || jumpLogin.value || fileLogin.value)
const trustStep = computed(() => !passwordStep.value && current.value?.step !== 'unlock' && !!current.value?.fingerprint)
const secretLabel = computed(() => {
  if (fileLogin.value) return props.host.auth === 'key' ? t('私钥口令') : t('SSH 密码')
  if (jumpLogin.value) return activeJump.value?.auth === 'key' ? t('私钥口令') : t('跳板机密码')
  return t('代理密码')
})
const dialogTitle = computed(() => {
  if (fileLogin.value) return t('SFTP 认证')
  if (jumpLogin.value)
    return hopCount.value > 1 ? t('跳板机认证 ({0}/{1})', hopNumber.value, hopCount.value) : t('跳板机认证')
  return t('代理认证')
})
const trustTitle = computed(() => {
  if (!trustJump.value) return t('确认主机指纹')
  return hopCount.value > 1 ? t('确认跳板机指纹 ({0}/{1})', hopNumber.value, hopCount.value) : t('确认跳板机指纹')
})
const endpoint = computed(() => {
  if (current.value?.step === 'proxy' && proxy.value) {
    return (
      proxy.value.type.toUpperCase() +
      ' · ' +
      formatTarget({ address: proxy.value.address ?? '', port: proxy.value.port ?? 0, user: proxy.value.user })
    )
  }
  return formatTarget((trustJump.value || jumpLogin.value) && activeJump.value ? activeJump.value : props.host)
})

watch(
  [() => props.open, () => props.prompt],
  async ([isOpen, nextPrompt]) => {
    if (!isOpen || !nextPrompt) return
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
  const fp = current.value?.fingerprint
  if (!fp) return
  if (!trustJump.value) return emit('submit', { confirmed: fp })
  const hopId = activeJump.value?.id
  if (hopId) return emit('submit', { jumpConfirms: { [hopId]: fp } })
  emit('submit', { jumpConfirmed: fp })
}
</script>

<template>
  <VaultDialog :open="visible && current?.step === 'unlock'" @unlocked="emit('submit', {})" @close="emit('close')" />
  <AppDialog
    :open="visible && passwordStep"
    :width="440"
    :icon="fileLogin ? FolderOpen : Network"
    :title="dialogTitle"
    :description="endpoint"
    @close="emit('close')"
  >
    <form novalidate class="form" autocomplete="off" @submit.prevent="submitPassword">
      <label>
        {{ secretLabel }}
        <PasswordInput
          ref="password"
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
    :open="visible && trustStep"
    :width="460"
    :icon="Fingerprint"
    :title="trustTitle"
    :description="t('首次连接 {0}，请先核对指纹。', endpoint)"
    @close="emit('close')"
  >
    <code class="fingerprint">{{ current?.fingerprint }}</code>
    <div class="actions">
      <button class="button" data-autofocus @click="emit('close')">{{ t('取消') }}</button>
      <button class="button primary" @click="confirm">{{ t('信任并连接') }}</button>
    </div>
  </AppDialog>
</template>

<style scoped>
.fingerprint {
  display: block;
  padding: 10px 12px;
  border-radius: var(--control-radius);
  border: 1px solid var(--separator);
  background: var(--segment-track);
  font: 12.5px/1.6 var(--mono);
  color: var(--ink);
  overflow-wrap: anywhere;
  user-select: text;
}
</style>
