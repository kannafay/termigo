<script setup lang="ts">
import { matchShortcut, shortcutHint } from '../shortcuts'
import { computed, nextTick, shallowRef, useTemplateRef, watch } from 'vue'
import { Clipboard } from '@wailsio/runtime'
import { Check, Copy, FilePenLine, RefreshCw } from 'lucide-vue-next'
import { Sessions } from '../desktop'
import { useRemoteText, type TextTarget } from '../composables/useRemoteText'
import CodeEditor from './ui/CodeEditor.vue'
import AppDialog from './ui/AppDialog.vue'
import ConfirmDialog from './ui/ConfirmDialog.vue'
import AppTooltip from './ui/AppTooltip.vue'

const props = defineProps<{ target?: TextTarget; session: string }>()
const emit = defineEmits<{ close: []; saved: [file: TextTarget] }>()
const input = useTemplateRef('input')
const confirm = shallowRef<'close' | 'reload'>()
const copied = shallowRef(false)
const path = computed(() =>
  props.target ? props.target.path.replace(/\/$/, '') + '/' + props.target.name : '',
)
const { source, draft, error, reportError, loading, saving, dirty, connected, canSave, reload, save } =
  useRemoteText(
    Sessions,
    () => props.target,
    () => props.session,
    (file) => emit('saved', file),
  )
const notice = computed(() => (!connected.value ? 'SFTP 连接已断开' : error.value || source.value?.readOnly))
function request(action: 'close' | 'reload') {
  if (saving.value || confirm.value) return
  if (dirty.value) confirm.value = action
  else if (action === 'close') emit('close')
  else void reload()
}
function discard() {
  const action = confirm.value
  confirm.value = undefined
  if (action === 'reload') void reload()
  else emit('close')
}
function saveByKey(event: KeyboardEvent) {
  if (!matchShortcut(event, 'save')) return
  event.preventDefault()
  event.stopPropagation()
  if (!event.repeat) void save()
}
async function copy() {
  try {
    await Clipboard.SetText(draft.value)
    copied.value = true
  } catch (e) {
    reportError(e)
  }
}

watch(draft, () => {
  copied.value = false
})
watch(loading, async (pending) => {
  if (pending || !source.value || error.value) return
  await nextTick()
  input.value?.focus()
})
</script>

<template>
  <AppDialog
    :open="!!target"
    wide
    title="编辑远程文件"
    :icon="FilePenLine"
    :busy="saving"
    @close="request('close')"
  >
    <div class="text-editor" @keydown.capture="saveByKey">
      <div class="tools">
        <AppTooltip :text="path"
          ><bdi class="truncate">{{ path }}</bdi></AppTooltip
        >
        <AppTooltip v-if="source" :text="copied ? '已复制' : '复制全文'" side="top">
          <button class="icon-btn" aria-label="复制全文" @click="copy">
            <component :is="copied ? Check : Copy" :size="15" />
          </button>
        </AppTooltip>
        <AppTooltip text="重新加载" side="top">
          <button
            class="icon-btn"
            aria-label="重新加载"
            :disabled="loading || saving || !connected"
            @click="request('reload')"
          >
            <RefreshCw :size="15" />
          </button>
        </AppTooltip>
      </div>
      <CodeEditor
        v-if="source && target"
        ref="input"
        v-model="draft"
        class="edit-area"
        :name="target.name"
        :read-only="!!source.readOnly || loading || saving"
      />
      <p v-else-if="loading" role="status">正在读取…</p>
      <p v-if="notice" class="warning" role="alert">{{ notice }}</p>
      <div class="actions">
        <span v-if="source" class="details">
          UTF-8{{ source.bom ? ' BOM' : '' }} · {{ source.ending }}
          <span v-if="dirty" class="dirty">未保存</span>
        </span>
        <button class="button" :disabled="saving" @click="request('close')">关闭</button>
        <AppTooltip v-if="source && !source.readOnly" :text="shortcutHint('save', '保存')" side="top">
          <button class="button primary" :disabled="!canSave" @click="save">
            {{ saving ? '保存中…' : '保存' }}
          </button>
        </AppTooltip>
      </div>
    </div>
    <ConfirmDialog
      :open="!!confirm"
      title="放弃未保存的修改？"
      :description="
        confirm === 'reload' ? '将用远程版本替换当前草稿。' : '关闭后将丢失对「' + target?.name + '」的修改。'
      "
      :confirm-label="confirm === 'reload' ? '放弃并重新加载' : '放弃修改'"
      @close="confirm = undefined"
      @confirm="discard"
    />
  </AppDialog>
</template>
<style scoped>
.text-editor {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 12px;
}
.tools,
.details {
  display: flex;
  align-items: center;
  gap: 6px;
  color: var(--muted);
  font-size: 13px;
}
.tools bdi {
  margin-right: auto;
  font-family: var(--mono);
  user-select: text;
  color: var(--label);
}
.text-editor:has(.edit-area) {
  height: clamp(284px, calc(88vh - 116px), 784px);
  grid-template-rows: auto minmax(120px, 1fr) auto;
}
.actions {
  margin-top: 0;
}
.details {
  font-size: 12px;
  margin-right: auto;
}
.dirty {
  color: var(--accent);
  margin-inline-start: 4px;
}
</style>
