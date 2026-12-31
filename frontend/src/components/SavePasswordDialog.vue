<script setup lang="ts">
import { t } from '../i18n.ts'
import { computed, shallowRef, watch } from 'vue'
import { LockKeyhole } from 'lucide-vue-next'
import { Hosts, type Host } from '../desktop'
import { encryptCredentials, loadCredentialEncryption } from '../credentials'
import { useErrorMessage } from '../errors'
import { formatTarget } from '../composables/useHosts'
import AppCheckbox from './ui/AppCheckbox.vue'
import AppDialog from './ui/AppDialog.vue'
import VaultDialog from './VaultDialog.vue'

const props = defineProps<{
  open: boolean
  host: Host
  secret: string
}>()
const emit = defineEmits<{
  saved: [hosts: Host[]]
  dismiss: []
  never: []
}>()

const saving = shallowRef(false)
const remember = shallowRef(false)
const vault = shallowRef<{ create: boolean }>()
const error = useErrorMessage()
const target = computed(() => formatTarget(props.host))

watch(
  () => props.open,
  (open) => {
    if (open) {
      remember.value = false
      void loadCredentialEncryption()
    } else {
      vault.value = undefined
      error.value = ''
    }
  },
)

function decline() {
  if (saving.value) return
  if (remember.value) emit('never')
  else emit('dismiss')
}

async function persist() {
  if (saving.value || !props.open || !props.secret || !props.host.id) return
  const hostId = props.host.id
  const secret = props.secret
  saving.value = true
  error.value = ''
  try {
    const encrypted = await loadCredentialEncryption()
    if (!props.open || props.host.id !== hostId) return
    if (encrypted) {
      const state = await Hosts.VaultState()
      if (!props.open || props.host.id !== hostId) return
      if (state !== 'open') {
        vault.value = { create: state === 'new' }
        return
      }
    }
    const list = (await Hosts.List()) ?? []
    if (!props.open || props.host.id !== hostId) return
    const fresh = list.find((item) => item.id === hostId)
    if (!fresh) {
      error.value = '主机已不存在，请刷新列表'
      return
    }
    if (fresh.hasSecret) {
      emit('saved', list)
      return
    }
    if (fresh.auth === 'key') {
      error.value = '主机认证方式已更改为私钥认证，未保存密码'
      return
    }
    const updated =
      (await Hosts.SaveCredential(
        { ...fresh, auth: 'password', identityFile: '' },
        { action: 'store', secret },
      )) ?? []
    if (!props.open || props.host.id !== hostId) return
    emit('saved', updated)
  } catch (e) {
    if (props.open && props.host.id === hostId) error.value = e
  } finally {
    saving.value = false
  }
}

function onVaultUnlocked() {
  vault.value = undefined
  void persist()
}
</script>

<template>
  <AppDialog
    :open="open && !vault"
    :width="440"
    :icon="LockKeyhole"
    :title="t('保存密码')"
    :busy="saving"
    :error="error"
    @close="emit('dismiss')"
  >
    <p class="prompt-copy">
      {{
        encryptCredentials
          ? t('已成功登录 {0}，是否将本次输入的密码加密保存到本地，以便下次自动登录？', target)
          : t('已成功登录 {0}，是否保存本次输入的密码，以便下次自动登录？', target)
      }}
    </p>
    <template #actions>
      <span class="remember">
        <AppCheckbox v-model="remember" :disabled="saving">{{ t('记住选择') }}</AppCheckbox>
      </span>
      <button type="button" class="button" :disabled="saving" @click="decline">{{ t('不保存') }}</button>
      <button type="button" class="button primary" data-autofocus :disabled="saving" @click="persist">
        {{ saving ? t('保存中…') : t('保存') }}
      </button>
    </template>
  </AppDialog>
  <VaultDialog :open="open && !!vault" :create="vault?.create" @unlocked="onVaultUnlocked" @close="vault = undefined" />
</template>

<style scoped>
.prompt-copy {
  margin: 0;
  color: var(--label);
  font-size: 13.5px;
  line-height: 1.55;
  overflow-wrap: anywhere;
}
.remember {
  margin-right: auto;
  display: inline-flex;
  align-items: center;
}
.remember :deep(.checkbox) {
  justify-content: flex-start;
  padding-inline: 0 4px;
}
</style>
