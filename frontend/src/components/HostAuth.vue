<script setup lang="ts">
import { t } from '../i18n.ts'
import { computed, shallowRef, useTemplateRef, watch } from 'vue'
import { LockKeyhole } from 'lucide-vue-next'
import type { CredentialEdit, Host } from '../desktop'
import HostKey from './HostKey.vue'
import AppSwitch from './ui/AppSwitch.vue'
import AppTooltip from './ui/AppTooltip.vue'
import SegmentedControl from './ui/SegmentedControl.vue'

const props = defineProps<{ initial: Host }>()
const auth = shallowRef(props.initial.auth || 'auto')
const agentForward = shallowRef(!!props.initial.agentForward)
const editing = shallowRef<'replace' | 'remove'>()
const saved = computed(() => props.initial.hasSecret && auth.value === props.initial.auth && !editing.value)
const password = useTemplateRef('password')
const key = useTemplateRef('key')
const missing = shallowRef(false)
const filled = shallowRef(false)
const storing = computed(() =>
  auth.value === 'key'
    ? key.value?.importing
    : auth.value === 'password' && (filled.value || editing.value === 'replace'),
)
const modes = [
  { get label() { return t('自动') }, value: 'auto' },
  { get label() { return t('密码') }, value: 'password' },
  { get label() { return t('私钥') }, value: 'key' },
]

watch(auth, () => {
  editing.value = undefined
  filled.value = false
  missing.value = false
})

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
    agentForward: agentForward.value,
    edit,
  }
  if (saved.value || auth.value === 'auto') return result
  if (auth.value === 'key') {
    const identity = key.value?.prepare()
    if (!identity) return null
    result.identityFile = identity.path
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
        <div class="options">
          <LockKeyhole :size="15" aria-hidden="true" />
          <span>{{ auth === 'password' ? t('已保存密码') : t('已导入私钥') }}</span>
          <button type="button" class="option" @click="editing = 'replace'">{{ t('更换') }}</button>
          <button type="button" class="option danger" @click="remove">{{ t('移除') }}</button>
        </div>
        <code v-if="initial.keyFingerprint">{{ initial.keyFingerprint }}</code>
      </div>
      <template v-else-if="auth === 'password'">
        <label>
          {{ t('SSH 密码') }}
          <input
            ref="password"
            type="password"
            autocomplete="new-password"
            :aria-invalid="missing"
            :placeholder="editing === 'replace' ? t('输入新密码') : t('留空则在连接时输入')"
            @input="onPasswordInput"
          />
          <span v-if="missing" class="warning" role="alert">{{ t('请输入新密码') }}</span>
        </label>
        <p v-if="!initial.hasSecret" class="options">
          <LockKeyhole :size="14" aria-hidden="true" />{{ t('填写后随主机加密保存') }}
        </p>
      </template>
      <HostKey v-else-if="auth === 'key'" ref="key" :initial-path="initial.identityFile" />
      <p v-else class="options">{{ t('连接时由 SSH 客户端自动选择认证方式。') }}</p>
      <div class="options" v-if="initial.hasSecret && !saved">
        <span>{{ storing ? t('保存后替换原凭据') : t('保存后移除原凭据') }}</span>
        <button class="option" type="button" @click="undo">{{ t('撤销') }}</button>
      </div>
      <p v-else-if="auth === 'key' && !saved" class="options">
        <LockKeyhole v-if="storing" :size="14" aria-hidden="true" />
        {{ storing ? t('私钥随主机加密保存') : t('只保存本机文件路径') }}
      </p>
    </div>
    <div class="agent-row">
      <span class="agent-label">{{ t('SSH Agent 转发') }}</span>
      <AppTooltip :text="t('允许远端会话通过本机 OpenSSH Agent 认证，仅对可信主机开启')" side="left">
        <AppSwitch v-model="agentForward" :aria-label="t('SSH Agent 转发')" />
      </AppTooltip>
    </div>
  </div>
</template>

<style scoped>
.auth-stack {
  display: grid;
  gap: 14px;
}
.section-card {
  padding: 16px;
  border-radius: 10px;
  border: 1px solid var(--separator);
  background: var(--surface-card);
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
  border-radius: 8px;
  border: 1px solid var(--separator);
  background: var(--segment-track);
}
.stored .options {
  color: var(--label);
}
.stored svg {
  color: var(--accent);
}
code {
  display: block;
  margin-top: var(--label-gap);
  font: 12px/1.5 var(--mono);
  user-select: text;
  overflow-wrap: anywhere;
  color: var(--muted);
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
  padding: 10px 14px;
  border-radius: 10px;
  border: 1px solid var(--separator);
  background: var(--surface-card);
}
.agent-label {
  font-size: 13.5px;
  color: var(--ink);
}
</style>
