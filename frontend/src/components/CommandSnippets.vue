<script setup lang="ts">
import { t } from '../i18n.ts'
import { nextTick, shallowRef, useId, useTemplateRef, watch } from 'vue'
import { Pencil, Plus, SquareTerminal, Trash2 } from 'lucide-vue-next'
import { useLocalList } from '../composables/useLocalList'
import { validCommand, validSnippet, type Snippet } from '../terminal/snippets'
import AppDialog from './ui/AppDialog.vue'
import AppTooltip from './ui/AppTooltip.vue'
import ConfirmDialog from './ui/ConfirmDialog.vue'

const props = defineProps<{ open: boolean }>()
const emit = defineEmits<{ close: []; insert: [text: string] }>()
const { entries, error, load, save } = useLocalList('terminalSnippets', '命令片段', validSnippet)
const editing = shallowRef<Snippet | null>()
const removing = shallowRef<Snippet>()
const confirming = shallowRef(false)
const name = shallowRef('')
const command = shallowRef('')
const nameField = useTemplateRef('nameField')
const commandField = useTemplateRef('commandField')
const add = useTemplateRef('add')
const issue = shallowRef('')
const issueId = useId()
const invalid = shallowRef<'name' | 'command'>()

function edit(item: Snippet | null) {
  editing.value = item
  name.value = item?.name ?? ''
  command.value = item?.command ?? ''
  error.value = issue.value = ''
  void nextTick(() => nameField.value?.focus())
}
function read() {
  editing.value = undefined
  removing.value = undefined
  if (load() && !entries.value.length) edit(null)
}
watch(
  () => props.open,
  (open) => {
    if (open) read()
    else confirming.value = false
  },
)

function reject(field: 'name' | 'command', text: string) {
  invalid.value = field
  issue.value = text
  const target = field === 'name' ? nameField : commandField
  target.value?.focus()
}
function checkPaste(event: ClipboardEvent) {
  const text = event.clipboardData?.getData('text/plain')
  if (text && !validCommand(text)) {
    event.preventDefault()
    reject('command', t('请粘贴单行命令'))
  }
}
function back() {
  if (!entries.value.length) return emit('close')
  editing.value = undefined
  error.value = ''
  void nextTick(() => add.value?.focus())
}
function submit() {
  const item = { name: name.value.trim(), command: command.value }
  if (!item.name) return reject('name', t('请输入片段名称'))
  if (entries.value.some((entry) => entry !== editing.value && entry.name === item.name))
    return reject('name', t('片段名称已存在'))
  if (!validCommand(item.command)) return reject('command', t('请输入单行命令'))
  const next = editing.value
    ? entries.value.map((entry) => (entry === editing.value ? item : entry))
    : [item, ...entries.value]
  if (save(next)) back()
}
function confirm(item: Snippet) {
  removing.value = item
  confirming.value = true
}
function remove() {
  const item = removing.value
  confirming.value = false
  if (save(entries.value.filter((entry) => entry !== item))) {
    if (!entries.value.length) edit(null)
    else void nextTick(() => add.value?.focus())
  }
}
</script>

<template>
  <AppDialog
    :open="open"
    :title="editing === undefined ? t('命令片段') : editing ? t('编辑命令片段') : t('新建命令片段')"
    :icon="SquareTerminal"
    :error="error"
    @close="emit('close')"
  >
    <form
      v-if="editing !== undefined"
      class="form"
      autocomplete="off"
      @submit.prevent="submit"
      @input="issue = ''"
    >
      <label>
        {{ t('名称') }}
        <input
          ref="nameField"
          v-model="name"
          data-autofocus
          :placeholder="t('片段名称')"
          :aria-invalid="!!issue && invalid === 'name'"
          :aria-describedby="issue && invalid === 'name' ? issueId : undefined"
        />
      </label>
      <label>
        {{ t('命令') }}
        <input
          ref="commandField"
          v-model="command"
          class="command"
          spellcheck="false"
          :placeholder="t('输入单行命令')"
          :aria-invalid="!!issue && invalid === 'command'"
          :aria-describedby="issue && invalid === 'command' ? issueId : undefined"
          @paste="checkPaste"
        />
      </label>
      <p v-if="issue" :id="issueId" class="warning" role="alert">{{ issue }}</p>
      <small v-else>{{ t('片段以明文保存在本地，请勿填写密码或密钥。') }}</small>
      <div class="actions">
        <button type="button" class="button" @click="back">{{ t('取消') }}</button>
        <button class="button primary" type="submit">{{ t('保存') }}</button>
      </div>
    </form>
    <template v-else-if="entries.length">
      <div v-for="item in entries" :key="item.name" class="snippet">
        <AppTooltip :text="item.command" side="right">
          <button class="insert" :aria-label="t('插入 {0}', item.name)" @click="emit('insert', item.command)">
            <span class="truncate">{{ item.name }}</span>
            <code class="truncate">{{ item.command }}</code>
          </button>
        </AppTooltip>
        <AppTooltip :text="t('编辑')">
          <button class="icon-btn" :aria-label="t('编辑 {0}', item.name)" @click="edit(item)"><Pencil /></button>
        </AppTooltip>
        <AppTooltip :text="t('删除')">
          <button class="icon-btn remove" :aria-label="t('删除 {0}', item.name)" @click="confirm(item)">
            <Trash2 />
          </button>
        </AppTooltip>
      </div>
      <div class="actions">
        <button ref="add" data-autofocus class="button primary" @click="edit(null)"><Plus />{{ t('新建片段') }}</button>
      </div>
    </template>
    <button v-else class="button" @click="read">{{ t('重试') }}</button>
  </AppDialog>
  <ConfirmDialog
    :open="confirming"
    :icon="Trash2"
    :title="t('删除命令片段')"
    :description="t('删除「{0}」？', removing?.name)"
    :confirm-label="t('删除')"
    @close="confirming = false"
    @confirm="remove"
  />
</template>

<style scoped>
.snippet {
  display: flex;
  align-items: center;
  gap: 4px;
  border-radius: var(--control-radius);
  padding-right: 6px;
}
.snippet:hover {
  background: var(--hover);
}
.insert {
  flex: 1;
  min-width: 0;
  display: grid;
  gap: 2px;
  padding: 8px 10px;
  border-radius: inherit;
  text-align: left;
}
.form .command,
code {
  font-family: var(--mono);
}
code,
small {
  color: var(--muted);
  font-size: 12px;
}
.remove:hover {
  color: var(--error);
  background: var(--danger-soft);
}
</style>
