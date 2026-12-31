<script setup lang="ts">
import { t } from '../i18n.ts'
import { computed, onBeforeUnmount, shallowRef, useTemplateRef, watch } from 'vue'
import { Check, Copy, Eye, EyeOff, KeyRound, LockKeyhole, Pencil, ShieldCheck, Sparkles, Trash2 } from 'lucide-vue-next'
import { Clipboard } from '@wailsio/runtime'
import { Hosts, message, type CredentialEdit, type Host } from '../desktop'
import { encryptCredentials, isVaultLockedError } from '../credentials'
import { toast } from '../toast'
import HostKey, { type KeySource } from './HostKey.vue'
import VaultDialog from './VaultDialog.vue'
import AppSwitch from './ui/AppSwitch.vue'
import AppTooltip from './ui/AppTooltip.vue'
import PasswordInput from './ui/PasswordInput.vue'
import SegmentedControl from './ui/SegmentedControl.vue'

const props = withDefaults(defineProps<{ initial: Host; open?: boolean }>(), { open: true })
const auth = shallowRef(props.initial.auth || 'auto')
const keySource = shallowRef<KeySource>(
  props.initial.keyId ? 'vault' : props.initial.identityFile ? 'path' : 'import',
)
const agentForward = shallowRef(!!props.initial.agentForward)
const editing = shallowRef<'replace' | 'remove'>()
const saved = computed(() => props.initial.hasSecret && auth.value === props.initial.auth && !editing.value)
const password = useTemplateRef('password')
const key = useTemplateRef('key')
const missing = shallowRef(false)
const filled = shallowRef(false)
const revealed = shallowRef(false)
const revealedPassword = shallowRef('')
const revealing = shallowRef(false)
const revealError = shallowRef('')
const copied = shallowRef(false)
const vaultOpen = shallowRef(false)
const pendingRevealAction = shallowRef<'reveal' | 'copy'>()
let copyTimer: ReturnType<typeof setTimeout> | undefined
let unmounted = false
const storing = computed(() =>
  auth.value === 'key'
    ? keySource.value === 'import' || keySource.value === 'paste'
    : auth.value === 'password' && (filled.value || editing.value === 'replace'),
)
const modes = [
  { get label() { return t('自动') }, value: 'auto', icon: Sparkles },
  { get label() { return t('密码') }, value: 'password', icon: LockKeyhole },
  { get label() { return t('私钥') }, value: 'key', icon: KeyRound },
]

function clearRevealed() {
  revealed.value = false
  revealedPassword.value = ''
  revealError.value = ''
  copied.value = false
  vaultOpen.value = false
  pendingRevealAction.value = undefined
  if (copyTimer !== undefined) {
    clearTimeout(copyTimer)
    copyTimer = undefined
  }
}

onBeforeUnmount(() => {
  unmounted = true
  clearRevealed()
})

watch(auth, () => {
  editing.value = undefined
  filled.value = false
  missing.value = false
  clearRevealed()
})

watch(editing, () => {
  clearRevealed()
})

watch(
  () => props.open,
  (open) => {
    if (!open) clearRevealed()
  },
)

watch(
  () => props.initial,
  () => {
    clearRevealed()
  },
)

async function fetchSavedPassword(action: 'reveal' | 'copy'): Promise<string | null> {
  if (!props.initial.id) return null
  revealing.value = true
  revealError.value = ''
  const hostId = props.initial.id
  try {
    const secret = await Hosts.RevealPassword(hostId)
    if (unmounted || !props.open || props.initial.id !== hostId || !saved.value) return null
    return secret
  } catch (e) {
    if (unmounted || !props.open || props.initial.id !== hostId) return null
    if (isVaultLockedError(e)) {
      pendingRevealAction.value = action
      vaultOpen.value = true
      return null
    }
    revealError.value = message(e)
    return null
  } finally {
    revealing.value = false
  }
}

async function toggleReveal() {
  if (revealing.value) return
  if (revealed.value) {
    revealed.value = false
    revealedPassword.value = ''
    revealError.value = ''
    return
  }
  const secret = await fetchSavedPassword('reveal')
  if (secret === null) return
  revealedPassword.value = secret
  revealed.value = true
}

async function copyPassword() {
  if (revealing.value) return
  const secret = revealed.value ? revealedPassword.value : await fetchSavedPassword('copy')
  if (secret === null) return
  if (copyTimer !== undefined) {
    clearTimeout(copyTimer)
    copyTimer = undefined
  }
  try {
    await Clipboard.SetText(secret)
    if (unmounted || !props.open) return
    copied.value = true
    toast.success(t('已复制密码'))
    copyTimer = setTimeout(() => {
      copied.value = false
      copyTimer = undefined
    }, 1800)
  } catch (e) {
    if (!unmounted) toast.error(message(e))
  }
}

function resumeReveal() {
  const action = pendingRevealAction.value
  pendingRevealAction.value = undefined
  vaultOpen.value = false
  if (action === 'reveal') void toggleReveal()
  else if (action === 'copy') void copyPassword()
}

function cancelVault() {
  pendingRevealAction.value = undefined
  vaultOpen.value = false
}

function onPasswordInput() {
  missing.value = false
  filled.value = !!password.value?.value
}

function remove() {
  if (auth.value === 'key') auth.value = 'auto'
  else editing.value = 'remove'
}

function undo() {
  auth.value = props.initial.auth || 'auto'
  editing.value = undefined
  filled.value = false
  missing.value = false
}

function prepare() {
  const edit: CredentialEdit = { action: props.initial.hasSecret && !saved.value ? 'forget' : '', secret: '' }
  const result = {
    auth: auth.value === 'auto' ? '' : auth.value,
    identityFile: '',
    keyId: '',
    agentForward: agentForward.value,
    edit,
  }
  if (saved.value || auth.value === 'auto') return result
  if (auth.value === 'key') {
    const identity = key.value?.prepare()
    if (!identity) return null
    result.identityFile = identity.path
    result.keyId = identity.keyId
    if (identity.importing) {
      edit.action = 'store'
      edit.secret = identity.passphrase
      if (identity.content) edit.privateKey = identity.content
    }
  } else if (password.value?.value) {
    edit.action = 'store'
    edit.secret = password.value.value
  } else if (editing.value === 'replace') {
    missing.value = true
    return null
  }
  return result
}
defineExpose({ prepare })
</script>

<template>
  <div class="auth-stack">
    <div class="section-card form">
      <SegmentedControl v-model="auth" :label="t('认证方式')" :items="modes" />
      <div v-if="saved" class="stored">
        <div class="stored-head">
          <span class="stored-badge" aria-hidden="true">
            <ShieldCheck v-if="encryptCredentials" :size="15" />
            <KeyRound v-else :size="15" />
          </span>
          <span class="stored-title">
            {{ auth === 'password' ? t('已保存密码') : t('已导入私钥') }}
            <span class="stored-mode">{{ encryptCredentials ? t('已加密') : t('明文') }}</span>
          </span>
          <div class="stored-actions">
            <template v-if="auth === 'password'">
              <AppTooltip :text="revealed ? t('隐藏密码') : t('查看密码')">
                <button
                  type="button"
                  class="stored-icon-btn"
                  :aria-label="revealed ? t('隐藏密码') : t('查看密码')"
                  :aria-pressed="revealed"
                  :disabled="revealing"
                  @click="toggleReveal"
                >
                  <EyeOff v-if="revealed" :size="14" aria-hidden="true" />
                  <Eye v-else :size="14" aria-hidden="true" />
                </button>
              </AppTooltip>
              <AppTooltip :text="copied ? t('已复制') : t('复制密码')">
                <button
                  type="button"
                  class="stored-icon-btn"
                  :class="{ copied }"
                  :aria-label="copied ? t('已复制') : t('复制密码')"
                  :disabled="revealing"
                  @click="copyPassword"
                >
                  <Check v-if="copied" :size="14" aria-hidden="true" />
                  <Copy v-else :size="14" aria-hidden="true" />
                </button>
              </AppTooltip>
            </template>
            <AppTooltip :text="t('更换')">
              <button
                type="button"
                class="stored-icon-btn"
                :aria-label="t('更换')"
                @click="editing = 'replace'"
              >
                <Pencil :size="14" aria-hidden="true" />
              </button>
            </AppTooltip>
            <AppTooltip :text="t('移除')">
              <button
                type="button"
                class="stored-icon-btn danger"
                :aria-label="t('移除')"
                @click="remove"
              >
                <Trash2 :size="14" aria-hidden="true" />
              </button>
            </AppTooltip>
          </div>
        </div>
        <code v-if="auth === 'password' && revealed" class="stored-secret">{{ revealedPassword }}</code>
        <code v-else-if="initial.keyFingerprint" class="stored-fingerprint">{{ initial.keyFingerprint }}</code>
        <p v-if="revealError" class="warning stored-error" role="alert">{{ revealError }}</p>
      </div>
      <template v-else-if="auth === 'password'">
        <label>
          {{ t('SSH 密码') }}
          <PasswordInput
            ref="password"
            autocomplete="new-password"
            :aria-invalid="missing"
            :placeholder="editing === 'replace' ? t('输入新密码') : t('留空则在连接时输入')"
            @input="onPasswordInput"
          />
          <span v-if="missing" class="warning" role="alert">{{ t('请输入新密码') }}</span>
        </label>
        <p v-if="!initial.hasSecret" class="options">
          <LockKeyhole v-if="encryptCredentials" :size="14" aria-hidden="true" />
          <KeyRound v-else :size="14" aria-hidden="true" />
          {{ encryptCredentials ? t('填写后随主机加密保存') : t('填写后明文保存在本地主机配置中') }}
        </p>
      </template>
      <HostKey
        v-else-if="auth === 'key'"
        ref="key"
        v-model:source="keySource"
        :initial-path="initial.identityFile"
        :initial-key-id="initial.keyId"
      />
      <p v-else class="options">{{ t('连接时由 SSH 客户端自动选择认证方式。') }}</p>
      <div class="options" v-if="initial.hasSecret && !saved">
        <span>{{ storing ? t('保存后替换原凭据') : t('保存后移除原凭据') }}</span>
        <button class="option" type="button" @click="undo">{{ t('撤销') }}</button>
      </div>
      <p v-else-if="auth === 'key' && !saved && keySource !== 'vault'" class="options">
        <LockKeyhole v-if="storing && encryptCredentials" :size="14" aria-hidden="true" />
        <KeyRound v-else-if="storing" :size="14" aria-hidden="true" />
        {{
          storing
            ? encryptCredentials
              ? t('私钥随主机加密保存')
              : t('私钥明文保存在本地主机配置中')
            : t('只保存本机文件路径')
        }}
      </p>
    </div>
    <div class="agent-row">
      <span class="agent-label">{{ t('SSH Agent 转发') }}</span>
      <AppSwitch v-model="agentForward" :aria-label="t('SSH Agent 转发')" />
    </div>
  </div>
  <VaultDialog :open="open && vaultOpen" @unlocked="resumeReveal" @close="cancelVault" />
</template>

<style scoped>
.auth-stack {
  display: grid;
  gap: 18px;
}
.section-card {
  padding: 0;
}
.options,
.option {
  display: flex;
  align-items: center;
  gap: 6px;
}
.options {
  font-size: 13px;
  color: var(--muted);
  min-height: 20px;
}
.stored {
  padding: 10px 12px;
  border-radius: 10px;
  background: var(--group-surface);
}
.stored-head {
  display: flex;
  align-items: center;
  gap: 10px;
  min-height: 28px;
}
.stored-badge {
  flex: none;
  display: grid;
  place-items: center;
  width: 28px;
  height: 28px;
  border-radius: 7px;
  background: color-mix(in srgb, var(--status-connected) 14%, transparent);
  color: var(--status-connected);
}
.stored-title {
  flex: 1;
  min-width: 0;
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 13.5px;
  font-weight: 500;
  color: var(--ink);
}
.stored-mode {
  flex: none;
  padding: 1px 6px;
  border-radius: 4px;
  background: var(--hover);
  color: var(--muted);
  font-size: 11px;
  font-weight: 500;
  line-height: 1.4;
}
.stored-actions {
  flex: none;
  display: inline-flex;
  align-items: center;
  gap: 4px;
}
.stored-icon-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 28px;
  height: 28px;
  border-radius: 7px;
  color: var(--muted);
  background: transparent;
}
.stored-icon-btn:enabled:hover {
  background: var(--hover);
  color: var(--ink);
}
.stored-icon-btn[aria-pressed='true'],
.stored-icon-btn.copied {
  color: var(--accent);
}
.stored-icon-btn.danger:enabled:hover {
  background: var(--danger-soft);
  color: var(--error);
}
.stored-secret,
.stored-fingerprint {
  display: block;
  margin-top: 10px;
  padding-top: 8px;
  border-top: 1px solid var(--group-divider);
  font: 12.5px/1.5 var(--mono);
  user-select: text;
  overflow-wrap: anywhere;
  color: var(--ink);
}
.stored-secret {
  white-space: pre-wrap;
  word-break: break-all;
}
.stored-fingerprint {
  font-size: 12px;
  color: var(--muted);
}
.stored-error {
  margin: 8px 0 0;
  font-size: 12.5px;
}
.option {
  padding-inline: 6px;
  min-height: 28px;
  border-radius: 6px;
  color: var(--accent);
}
.option:first-of-type {
  margin-left: auto;
}
.option.danger {
  color: var(--error);
}
.option:hover {
  background: var(--hover);
}
.option.danger:hover {
  background: var(--danger-soft);
}
.agent-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  min-height: 48px;
  padding: 10px 14px;
  border-radius: 10px;
  background: var(--group-surface);
}
.agent-label {
  font-size: 13.5px;
  color: var(--ink);
}
</style>
