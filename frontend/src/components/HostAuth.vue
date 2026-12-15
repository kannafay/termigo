<script setup lang="ts">
import { shallowRef, useTemplateRef } from 'vue'
import { Dialogs } from '@wailsio/runtime'
import { FolderOpen } from 'lucide-vue-next'
import { message } from '../desktop'
import AppTooltip from './ui/AppTooltip.vue'
import SegmentedControl from './ui/SegmentedControl.vue'

const auth = defineModel<string>('auth', { required: true })
const identityFile = defineModel<string>('identityFile', { required: true })
const path = useTemplateRef('path')
const error = shallowRef('')
const modes = [
  { label: '自动', value: 'auto' },
  { label: '密码', value: 'password' },
  { label: '私钥', value: 'key' },
]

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

function validate() {
  if (auth.value !== 'key' || identityFile.value.trim()) return true
  error.value = '请选择私钥文件'
  path.value?.focus()
  return false
}
defineExpose({ validate })
</script>

<template>
  <div class="auth">
    <span>认证方式</span>
    <SegmentedControl v-model="auth" label="认证方式" :items="modes" @update:model-value="error = ''" />
    <template v-if="auth === 'key'">
      <div class="file">
        <input
          ref="path"
          v-model="identityFile"
          placeholder="选择私钥文件或输入完整路径"
          aria-label="私钥文件"
          :aria-invalid="!!error"
          spellcheck="false"
          @input="error = ''"
        />
        <AppTooltip text="选择私钥文件">
          <button type="button" class="icon-btn" aria-label="选择私钥文件" @click="browse">
            <FolderOpen />
          </button>
        </AppTooltip>
      </div>
      <span v-if="error" role="alert" class="warning">{{ error }}</span>
    </template>
  </div>
</template>

<style scoped>
.auth {
  display: grid;
  gap: 6px;
  min-width: 0;
  color: var(--label);
}
.file {
  position: relative;
  margin-top: 4px;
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
