<script setup lang="ts">
import { t } from '../i18n.ts'
import { computed, onMounted, shallowRef, useTemplateRef, watch } from 'vue'
import { Clipboard, Dialogs } from '@wailsio/runtime'
import { ClipboardPaste, FileUp, FolderOpen, KeyRound } from 'lucide-vue-next'
import { Hosts, message, type SSHKey } from '../desktop'
import AppSelect from './ui/AppSelect.vue'
import AppTooltip from './ui/AppTooltip.vue'
import PasswordInput from './ui/PasswordInput.vue'
import SegmentedControl from './ui/SegmentedControl.vue'
import ScrollArea from './ui/ScrollArea.vue'

const maxKeyBytes = 128 * 1024
export type KeySource = 'vault' | 'import' | 'paste' | 'path'
const props = defineProps<{ initialPath?: string; initialKeyId?: string }>()
const source = defineModel<KeySource>('source', { default: 'import' })
const sources = [
  { value: 'vault', get label() { return t('密钥库') }, icon: KeyRound },
  { value: 'import', get label() { return t('导入文件') }, icon: FileUp },
  { value: 'paste', get label() { return t('粘贴私钥') }, icon: ClipboardPaste },
  { value: 'path', get label() { return t('引用路径') }, icon: FolderOpen },
]
const importing = computed(() => source.value === 'import' || source.value === 'paste')
const path = shallowRef(props.initialPath ?? '')
const keyId = shallowRef(props.initialKeyId ?? '')
const managedKeys = shallowRef<SSHKey[]>([])
const loadingKeys = shallowRef(false)
const content = useTemplateRef('content')
const passphrase = useTemplateRef('passphrase')
const error = shallowRef('')

const keyOptions = computed(() =>
  managedKeys.value.map((k) => ({
    value: k.id,
    label: k.name,
    detail: `${k.algorithm} · ${k.fingerprint}`,
  })),
)

async function loadManagedKeys() {
  loadingKeys.value = true
  try {
    const list = (await Hosts.ListSSHKeys()) ?? []
    managedKeys.value = list
    if (!keyId.value && list.length === 1 && source.value === 'vault') {
      keyId.value = list[0]!.id
    }
  } catch {
    // Keep empty list on failure; user can still pick another mode.
  } finally {
    loadingKeys.value = false
  }
}

onMounted(() => void loadManagedKeys())

watch(source, (next) => {
  error.value = ''
  if (next === 'vault' && !managedKeys.value.length && !loadingKeys.value) {
    void loadManagedKeys()
  }
})

async function browse() {
  try {
    const file = await Dialogs.OpenFile({
      Title: t('选择 SSH 私钥'),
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
    error.value = t('无法读取剪贴板，请按 Ctrl+V 粘贴')
  }
}

function prepare() {
  if (source.value === 'vault') {
    if (!keyId.value) {
      error.value = t('请选择密钥库中的 SSH 密钥')
      return null
    }
    return {
      path: '',
      content: '',
      importing: false,
      passphrase: '',
      keyId: keyId.value,
    }
  }
  const pasted = source.value === 'paste'
  const raw = pasted ? (content.value?.value ?? '') : ''
  if (raw.length > maxKeyBytes || new TextEncoder().encode(raw).length > maxKeyBytes) {
    error.value = t('私钥不能超过 128 KB')
    return null
  }
  if (pasted ? !raw.trim() : !path.value.trim()) {
    error.value = pasted ? t('请粘贴完整的 SSH 私钥') : t('请选择私钥文件')
    return null
  }
  return {
    path: pasted ? '' : path.value.trim(),
    content: raw,
    importing: importing.value,
    passphrase: passphrase.value?.value ?? '',
    keyId: '',
  }
}
defineExpose({ prepare, importing, source })
</script>

<template>
  <div class="key-stack">
    <div class="field">
      <span>{{ t('私钥来源') }}</span>
      <SegmentedControl v-model="source" :label="t('私钥来源')" :items="sources" />
    </div>
    <div v-if="source === 'vault'" class="vault-picker">
      <AppSelect
        v-if="keyOptions.length"
        v-model="keyId"
        :label="t('选择 SSH 密钥')"
        :placeholder="t('请选择 SSH 密钥')"
        :items="keyOptions"
        hide-label
        compact
        @update:model-value="error = ''"
      />
      <p v-else class="vault-empty">
        {{ loadingKeys ? t('正在读取…') : t('密钥库为空，请先在「设置 → SSH 密钥」中生成或导入') }}
      </p>
    </div>
    <div v-else-if="source === 'paste'" class="editor">
      <ScrollArea class="content" padding="0 40px 0 12px">
        <textarea
          ref="content"
          class="pem-textarea"
          :aria-label="t('私钥内容')"
          rows="3"
          :aria-invalid="!!error"
          :placeholder="t('粘贴完整私钥，包含首尾标记')"
          spellcheck="false"
          autocomplete="off"
          autocapitalize="off"
          @input="error = ''"
        />
      </ScrollArea>
      <AppTooltip :text="t('从剪贴板粘贴')">
        <button type="button" class="icon-btn paste-btn" :aria-label="t('从剪贴板粘贴')" @click="paste">
          <ClipboardPaste />
        </button>
      </AppTooltip>
    </div>
    <div v-else class="editor">
      <input
        v-model="path"
        :aria-label="t('私钥文件')"
        :aria-invalid="!!error"
        :placeholder="t('选择私钥文件或输入完整路径')"
        spellcheck="false"
        @input="error = ''"
      />
      <AppTooltip :text="t('选择私钥文件')">
        <button type="button" class="icon-btn" :aria-label="t('选择私钥文件')" @click="browse">
          <FolderOpen />
        </button>
      </AppTooltip>
    </div>
    <label v-if="importing">
      {{ t('私钥口令') }}
      <PasswordInput
        ref="passphrase"
        :key="source"
        autocomplete="new-password"
        :placeholder="t('可留空')"
      />
    </label>
    <span v-if="error" role="alert" class="warning">{{ error }}</span>
  </div>
</template>

<style scoped>
.key-stack {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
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
.vault-picker {
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.vault-empty {
  padding: 10px 12px;
  border-radius: var(--control-radius);
  background: var(--group-surface);
  color: var(--muted);
  font-size: 12.5px;
}
.content {
  height: 92px;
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
.paste-btn {
  right: 6px;
  top: 6px;
}
.content textarea.pem-textarea {
  width: 100%;
  min-height: 100%;
  border: 0;
  border-radius: 0;
  background: transparent;
  box-shadow: none;
  field-sizing: content;
  resize: none;
  overflow: hidden;
  outline: none;
  padding: 8px 0;
  user-select: text;
  font: 14px/20px var(--font);
  color: var(--ink);
  overflow-wrap: anywhere;
}
.content textarea.pem-textarea:focus {
  border: 0;
  box-shadow: none;
}
.content textarea.pem-textarea:not(:placeholder-shown) {
  font-family: 'Segoe UI', system-ui, sans-serif;
  -webkit-text-security: disc;
}
</style>
