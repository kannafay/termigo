<script setup lang="ts">
import { computed, shallowRef, useTemplateRef, watch } from 'vue'
import { Dialogs } from '@wailsio/runtime'
import { FolderOpen, LockKeyhole, Square, SquareCheck } from 'lucide-vue-next'
import { message, type CredentialEdit, type Host } from '../desktop'
import AppTooltip from './ui/AppTooltip.vue'
import SegmentedControl from './ui/SegmentedControl.vue'

const props = defineProps<{ initial: Host }>()
const auth = defineModel<string>('auth', { required: true })
const identityFile = defineModel<string>('identityFile', { required: true })
const path = useTemplateRef('path')
const secret = useTemplateRef('secret')
const store = shallowRef(false)
const editing = shallowRef(false)
const saved = computed(() => props.initial.hasSecret && auth.value === props.initial.auth && !editing.value)
const error = shallowRef('')
const modes = [
  { label: '自动', value: 'auto' },
  { label: '密码', value: 'password' },
  { label: '私钥', value: 'key' },
]

watch([auth, () => props.initial], () => {
  error.value = ''
  editing.value = false
  store.value = false
})

function toggleStore() {
  store.value = !store.value
  error.value = ''
}

function changeCredential(replace: boolean) {
  if (!replace && auth.value === 'key') {
    auth.value = 'auto'
    return
  }
  editing.value = true
  store.value = replace
}

function undo() {
  auth.value = props.initial.auth || 'auto'
  identityFile.value = props.initial.identityFile ?? ''
  editing.value = store.value = false
  error.value = ''
}

async function browse() {
  try {
    const file = await Dialogs.OpenFile({
      Title: '选择 SSH 私钥',
      CanChooseFiles: true,
      ShowHiddenFiles: true,
    })
    if (file) {
      identityFile.value = file
      error.value = ''
    }
  } catch (e) {
    error.value = message(e)
  }
}

function prepare(): CredentialEdit | null {
  if (!saved.value && auth.value === 'key' && !identityFile.value.trim()) {
    error.value = '请选择私钥文件'
    path.value?.focus()
    return null
  }
  if (store.value && auth.value === 'password' && !secret.value?.value) {
    error.value = '请输入要保存的 SSH 密码'
    secret.value?.focus()
    return null
  }
  if (store.value) return { action: 'store', secret: secret.value?.value ?? '' }
  return { action: props.initial.hasSecret && !saved.value ? 'forget' : '', secret: '' }
}
defineExpose({ prepare })
</script>

<template>
  <div class="field">
    <div class="options">
      <span>认证方式</span>
      <button
        v-if="auth !== 'auto' && !saved"
        type="button"
        class="option"
        :aria-pressed="store"
        @click="toggleStore"
      >
        <component :is="store ? SquareCheck : Square" :size="15" aria-hidden="true" />
        {{ auth === 'password' ? '加密保存密码' : '加密导入私钥' }}
      </button>
    </div>
    <SegmentedControl v-model="auth" label="认证方式" :items="modes" />
    <div v-if="saved" class="options">
      <LockKeyhole :size="14" aria-hidden="true" />
      <span>{{ auth === 'password' ? '已保存密码' : '已导入私钥' }}</span>
      <button type="button" class="option" @click="changeCredential(true)">更换</button>
      <button type="button" class="option danger" @click="changeCredential(false)">移除</button>
    </div>
    <code v-if="saved && initial.keyFingerprint">{{ initial.keyFingerprint }}</code>
    <template v-if="auth === 'key' && !saved">
      <div class="file">
        <input
          ref="path"
          v-model="identityFile"
          placeholder="选择私钥文件或输入完整路径"
          aria-label="私钥文件"
          :aria-invalid="!!error && !identityFile.trim()"
          spellcheck="false"
          @input="error = ''"
        />
        <AppTooltip text="选择私钥文件">
          <button type="button" class="icon-btn" aria-label="选择私钥文件" @click="browse">
            <FolderOpen />
          </button>
        </AppTooltip>
      </div>
    </template>
    <input
      v-if="store"
      :key="auth"
      ref="secret"
      type="password"
      autocomplete="new-password"
      :aria-label="auth === 'password' ? 'SSH 密码' : '私钥口令'"
      :aria-invalid="!!error && auth === 'password'"
      :placeholder="auth === 'password' ? '输入 SSH 密码' : '私钥口令（未加密可留空）'"
      @input="error = ''"
    />
    <div class="options" v-if="initial.hasSecret && !saved">
      <span>{{ store ? '保存后替换原凭据' : '保存后移除原凭据' }}</span>
      <button class="option" type="button" @click="undo">撤销</button>
    </div>
    <span v-if="error" role="alert" class="warning">{{ error }}</span>
  </div>
</template>

<style scoped>
.options,
.option {
  display: flex;
  align-items: center;
  gap: 6px;
}
.options {
  min-height: 20px;
}
.options:not(:first-child),
code {
  font-size: 13px;
  color: var(--muted);
}
code {
  font-family: var(--mono);
  user-select: text;
  overflow-wrap: anywhere;
}
.option {
  padding-inline: 4px;
  border-radius: 4px;
  color: var(--accent);
  font-size: 13px;
}
.option:first-of-type {
  margin-left: auto;
}
.option[aria-pressed='false'] {
  color: var(--muted);
}
.option.danger {
  color: var(--error);
}
.option:hover {
  background: var(--hover);
}
.file {
  position: relative;
}
.file,
.field > input {
  margin-top: var(--label-gap);
}
.file input {
  padding-right: 38px;
}
.file button {
  position: absolute;
  right: 4px;
  top: 4px;
}
</style>
