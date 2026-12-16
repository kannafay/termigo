<script setup lang="ts">
import { computed, shallowRef, useTemplateRef, watch } from 'vue'
import { Clipboard, Dialogs } from '@wailsio/runtime'
import { ClipboardPaste, FolderOpen } from 'lucide-vue-next'
import { message } from '../desktop'
import AppTooltip from './ui/AppTooltip.vue'
import SegmentedControl from './ui/SegmentedControl.vue'
import ScrollArea from './ui/ScrollArea.vue'

const maxKeyBytes = 128 * 1024
const props = defineProps<{ initialPath?: string }>()
const sources = [
  { value: 'import', label: '导入文件' },
  { value: 'paste', label: '粘贴私钥' },
  { value: 'path', label: '引用路径' },
]
const source = shallowRef(props.initialPath ? 'path' : 'import')
const importing = computed(() => source.value !== 'path')
const path = shallowRef(props.initialPath ?? '')
const content = useTemplateRef('content')
const passphrase = useTemplateRef('passphrase')
const error = shallowRef('')

watch(source, () => {
  error.value = ''
})

async function browse() {
  try {
    const file = await Dialogs.OpenFile({
      Title: '选择 SSH 私钥',
      CanChooseFiles: true,
      ShowHiddenFiles: true,
    })
    if (file) {
      path.value = file
      error.value = ''
    }
  } catch (e) {
    error.value = message(e)
  }
}
async function paste() {
  const field = content.value
  if (!field) return
  try {
    const key = await Clipboard.Text()
    if (!key || field !== content.value) return
    field.value = key
    field.focus()
    field.dispatchEvent(new Event('input', { bubbles: true }))
  } catch {
    error.value = '无法读取剪贴板，请按 Ctrl+V 粘贴'
  }
}

function prepare() {
  const pasted = source.value === 'paste'
  const raw = pasted ? (content.value?.value ?? '') : ''
  if (raw.length > maxKeyBytes || new TextEncoder().encode(raw).length > maxKeyBytes) {
    error.value = '私钥不能超过 128 KB'
    return null
  }
  if (pasted ? !raw.trim() : !path.value.trim()) {
    error.value = pasted ? '请粘贴完整的 SSH 私钥' : '请选择私钥文件'
    return null
  }
  return {
    path: pasted ? '' : path.value.trim(),
    content: raw,
    importing: importing.value,
    passphrase: passphrase.value?.value ?? '',
  }
}
defineExpose({ prepare, importing })
</script>

<template>
  <div class="field">
    <div class="key-options">
      <div class="field">
        <span>私钥来源</span>
        <SegmentedControl v-model="source" label="私钥来源" :items="sources" />
      </div>
      <label>
        私钥口令
        <input
          ref="passphrase"
          :key="source"
          type="password"
          autocomplete="new-password"
          :disabled="!importing"
          :placeholder="importing ? '可留空' : '连接时输入'"
        />
      </label>
    </div>
    <div v-if="source === 'paste'" class="editor">
      <ScrollArea class="content" padding="0 38px 0 12px">
        <textarea
          ref="content"
          aria-label="私钥内容"
          rows="2"
          :aria-invalid="!!error"
          placeholder="粘贴完整私钥，包含首尾标记"
          spellcheck="false"
          autocomplete="off"
          autocapitalize="off"
          @input="error = ''"
        />
      </ScrollArea>
      <AppTooltip text="从剪贴板粘贴">
        <button type="button" class="icon-btn" aria-label="从剪贴板粘贴" @click="paste">
          <ClipboardPaste />
        </button>
      </AppTooltip>
    </div>
    <div v-else class="editor">
      <input
        v-model="path"
        aria-label="私钥文件"
        :aria-invalid="!!error"
        placeholder="选择私钥文件或输入完整路径"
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
  </div>
</template>

<style scoped>
.key-options {
  display: grid;
  grid-template-columns: minmax(0, 1.7fr) minmax(0, 1fr);
  gap: 12px;
}
.editor {
  position: relative;
}
.editor input {
  padding-right: 38px;
}
.editor button {
  position: absolute;
  right: 4px;
  top: 4px;
}
.content {
  height: 54px;
  border: 1px solid var(--input-border);
  background: var(--field-surface);
  border-radius: var(--control-radius);
}
.content:focus-within {
  border-color: var(--accent);
  box-shadow: var(--focus-ring);
}
.content:has([aria-invalid='true']) {
  border-color: var(--error);
}
.content:has([aria-invalid='true']):focus-within {
  box-shadow: 0 0 0 1px var(--error);
}
.content + :deep(button) {
  right: var(--scrollbar-space);
}
textarea {
  width: 100%;
  field-sizing: content;
  resize: none;
  overflow: hidden;
  outline: none;
  padding-block: 6px;
  user-select: text;
  font: 14px/20px var(--font);
  color: var(--ink);
  overflow-wrap: anywhere;
}
textarea:not(:placeholder-shown) {
  -webkit-text-security: disc;
}
</style>
