<script setup lang="ts">
import { t } from '../i18n.ts'
import { matchShortcut, shortcutHint } from '../shortcuts'
import { computed, useTemplateRef, watch } from 'vue'
import { FilePenLine } from 'lucide-vue-next'
import { remotePath } from '../filePaths.ts'
import { useEditorActions, useEditorFocus } from '../composables/useEditorActions'
import { useRemoteText, type TextAPI, type TextTarget } from '../composables/useRemoteText'
import { watchEdits, type EditStatus } from '../composables/useExitProtection'
import EditorTools from './EditorTools.vue'
import CodeEditor from './ui/CodeEditor.vue'
import AppDialog from './ui/AppDialog.vue'
import ConfirmDialog from './ui/ConfirmDialog.vue'
import AppTooltip from './ui/AppTooltip.vue'

const props = defineProps<{ target?: TextTarget; session: string; failure: string; documents: TextAPI }>()
const emit = defineEmits<{ close: []; reconnect: []; saved: [file: TextTarget]; edits: [status: EditStatus] }>()
const panel = useTemplateRef('panel')
const input = useTemplateRef('input')
const focus = useEditorFocus(panel, input)
const file = useRemoteText(
  props.documents,
  () => props.target,
  () => props.session,
  (target) => emit('saved', target),
  true,
)
const { source, draft, loading, saving, dirty, connected, canSave, save, format } = file
const { confirm, request, discard } = useEditorActions(() => emit('close'))
const path = computed(() => props.target ? remotePath(props.target.path, props.target.name) : '')
const notice = computed(() => connected.value ? file.notice.value : props.failure || t('正在连接…'))

function saveByKey(event: KeyboardEvent) {
  if (!matchShortcut(event, 'save')) return
  event.preventDefault()
  event.stopPropagation()
  if (!event.repeat) void save()
}

watchEdits(file, (edits) => emit('edits', edits))
watch(
  () => props.target,
  () => {
    confirm.value = undefined
  },
)
</script>

<template>
  <AppDialog
    :open="!!target"
    wide
    :title="t('编辑远程文件')"
    :icon="FilePenLine"
    :busy="saving"
    @close="request(file)"
  >
    <div ref="panel" class="text-editor" data-autofocus tabindex="-1" @focus.self="focus" @keydown.capture="saveByKey">
      <div class="tools">
        <AppTooltip :text="path"
          ><bdi class="truncate">{{ path }}</bdi></AppTooltip
        >
        <EditorTools :file="file" @reload="focus(); request(file, 'reload')" />
      </div>
      <CodeEditor
        v-if="source && target"
        ref="input"
        v-model="draft"
        class="edit-area"
        :name="target.name"
        :read-only="!!source.readOnly || loading || saving"
      />
      <p v-else-if="loading" role="status">{{ t('正在读取…') }}</p>
      <p v-if="notice" class="warning" role="alert">{{ notice }}</p>
      <div class="actions">
        <span v-if="source" class="details">
          {{ format }}
          <span v-if="dirty" class="dirty">{{ t('未保存') }}</span>
        </span>
        <button class="button" :disabled="saving" @click="request(file)">{{ t('关闭') }}</button>
        <button v-if="!connected" class="button primary" :disabled="!failure || saving" @click="focus(); emit('reconnect')">
          {{ t('重新连接') }}
        </button>
        <AppTooltip v-else-if="source && !source.readOnly" :text="shortcutHint('save', t('保存'))" side="top">
          <button class="button primary" :disabled="!canSave" @click="save">
            {{ saving ? t('保存中…') : t('保存') }}
          </button>
        </AppTooltip>
      </div>
    </div>
    <ConfirmDialog
      :open="!!confirm"
      :title="t('放弃未保存的修改？')"
      :description="
        confirm?.action === 'reload' ? t('将用远程版本替换当前草稿。') : t('关闭后将丢失对「{0}」的修改。', target?.name)
      "
      :confirm-label="confirm?.action === 'reload' ? t('放弃并重新加载') : t('放弃修改')"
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
