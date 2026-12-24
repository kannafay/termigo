<script setup lang="ts">
import { t } from '../i18n.ts'
import { matchShortcut, shortcutHint } from '../shortcuts'
import { computed, nextTick, useTemplateRef, watch } from 'vue'
import { CodeXml, LoaderCircle, Save } from 'lucide-vue-next'
import { Sessions } from '../desktop'
import { useEditorActions, useEditorFocus } from '../composables/useEditorActions'
import { useProjectDebug } from '../composables/useProjectDebug'
import { useProjectLanguage } from '../composables/useProjectLanguage'
import type { ProjectFiles } from '../composables/useProjectFiles'
import EditorTools from './EditorTools.vue'
import ProjectDebug from './ProjectDebug.vue'
import ProjectDebugActions from './ProjectDebugActions.vue'
import ProjectFileTabs from './ProjectFileTabs.vue'
import CodeEditor from './ui/CodeEditor.vue'
import AppTooltip from './ui/AppTooltip.vue'
import AppDialog from './ui/AppDialog.vue'
import { useCoveredByDialog } from './ui/dialogLayer'

const emit = defineEmits<{ openWith: [path: string, item: { name: string; kind: 'file' }] }>()
const { files, active, session, root, blocked } = defineProps<{
  files: ProjectFiles
  active: boolean
  blocked: boolean
  session: string
  root: string
}>()
const debug = useProjectDebug(root, () => session, files, Sessions)
const tools = useTemplateRef('tools')
const offline = computed(() => !session)
const {
  name: server,
  language,
  enabled,
  busy,
  label,
  warning,
  toggle,
} = useProjectLanguage(root, () => session, files, Sessions)
const { tabs, selected: file, select, close } = files
const covered = useCoveredByDialog()
const page = useTemplateRef('page')
const input = useTemplateRef('input')
const focusEditor = useEditorFocus(page, input)
const hasDocument = computed(() => tabs.value.some((tab) => !!tab.source.value))
const ids = computed(() => tabs.value.map((tab) => tab.id))
const { confirm, request, discard } = useEditorActions(close)
const confirmView = computed<typeof confirm.value>((prev) => confirm.value ?? prev)
const pending = computed(() => confirm.value?.file)
const pendingView = computed(() => confirmView.value?.file)
const ready = computed(() => (file.value?.source.value ? file.value : undefined))
const notice = computed(() => file.value?.notice.value)

function focus() {
  if (active && !covered.value && file.value) focusEditor()
}
async function saveAndClose() {
  const target = pending.value
  if (!target?.canSave.value) return
  await target.save()
  if (pending.value !== target) return
  confirm.value = undefined
  if (target.dirty.value) select(target)
  else close(target)
}
watch(file, (_, previous) => {
  // Preserve keyboard editing when switching or closing the current document.
  if (page.value?.contains(document.activeElement) || (previous && !tabs.value.includes(previous))) {
    void nextTick(focus)
  }
})
watch(
  () => active,
  (show) => {
    if (show) void nextTick(focus)
  },
)

function shortcut(event: KeyboardEvent) {
  if (!active || covered.value || event.isComposing) return
  tools.value?.shortcut(event)
  const command = matchShortcut(event, 'save', 'saveAll', 'closeFile', 'previousFile', 'nextFile')
  const target = file.value
  if (command === 'saveAll') {
    if (!event.repeat) void files.saveAll()
  } else if (command === 'save' && target) {
    if (!event.repeat) void target.save()
  } else if (command === 'closeFile' && target) {
    if (!event.repeat) request(target)
  } else if (command === 'nextFile' || command === 'previousFile') {
    files.cycle(command === 'nextFile' ? 1 : -1)
    if (!target) void nextTick(focus)
  } else return
  event.preventDefault()
  event.stopPropagation()
}
function revealed(found: boolean) {
  if (!ready.value) return
  ready.value.location.value = undefined
  if (!found) ready.value.reportError('匹配内容已变化，请重新搜索')
}
function replace(id: number, text: string) {
  input.value?.replace(id, text)
}
defineExpose({ shortcut, focus, replace })
</script>

<template>
  <div class="project-editor" :class="{ editing: file }">
    <ProjectFileTabs
      :files="files"
      :blocked="blocked || offline"
      :offline="offline"
      @open-with="emit('openWith', $event.path, { name: $event.name, kind: 'file' })"
      @close="request"
      @focus="focus"
    >
      <ProjectDebugActions
        ref="tools"
        :debug="debug"
        :files="files"
        @focus="nextTick(focus)"
        @breakpoint="input?.toggleBreakpoint()"
      />
    </ProjectFileTabs>
    <div v-show="file" ref="page" class="page" tabindex="-1" @keydown.stop>
      <CodeEditor
        v-if="hasDocument"
        v-show="ready"
        ref="input"
        :document-id="ready?.id ?? null"
        :language="language"
        :marks="debug.marker.value"
        @breakpoints="debug.setLines"
        :location="ready?.location.value"
        @revealed="revealed"
        :open-ids="ids"
        :active="active && !covered"
        :name="ready?.name ?? ''"
        :model-value="ready?.draft.value ?? ''"
        :read-only="
          !ready ||
          !!ready.source.value?.readOnly ||
          ready.loading.value ||
          (ready.saving.value && !files.progress.value)
        "
        @update:model-value="ready && (ready.draft.value = $event)"
      />
      <p v-if="file && !ready" class="empty" role="status">
        {{ file.loading.value ? t('正在读取…') : offline ? t('等待重新连接') : notice }}
      </p>
      <p v-if="ready && notice" class="warning" role="alert">{{ notice }}</p>
      <p v-else-if="ready && warning" class="warning truncate" role="status">{{ warning }}</p>
      <ProjectDebug v-if="debug.phase.value !== 'idle'" :debug="debug" />
      <footer v-if="file">
        <AppTooltip :text="file.fullPath" side="top"
          ><bdi class="truncate">{{ file.fullPath }}</bdi></AppTooltip
        >
        <span v-if="ready" class="format">{{ ready.format.value }}</span>
        <AppTooltip
          v-if="ready && server"
          :text="label + ' · ' + server + (enabled ? '\n' + shortcutHint('definition') : '')"
          side="top"
        >
          <button
            class="icon-btn language"
            :aria-label="label"
            :aria-pressed="enabled"
            :disabled="offline"
            @click="toggle"
          >
            <component :is="busy ? LoaderCircle : CodeXml" :class="{ 'loading-spin-slow': busy }" :size="16" />
          </button>
        </AppTooltip>
        <EditorTools :file="file" @reload="focus(); request(file, 'reload')" />
        <AppTooltip v-if="ready && !ready.source.value?.readOnly" :text="shortcutHint('save', t('保存'))" side="top">
          <button
            class="icon-btn save"
            :aria-label="t('保存')"
            :disabled="!ready.canSave.value"
            @click="ready.save()"
          >
            <Save :size="15" />
          </button>
        </AppTooltip>
      </footer>
    </div>
    <AppDialog
      :open="!!confirm"
      :width="440"
      :title="confirmView?.action === 'reload' ? t('重新加载文件？') : t('保存修改？')"
      :description="
        confirmView?.action === 'reload'
          ? t('远程版本将替换「{0}」的草稿。', pendingView?.name)
          : t('「{0}」有未保存的修改。', pendingView?.fullPath)
      "
      :busy="pendingView?.saving.value"
      @close="confirm = undefined"
    >
      <div class="actions">
        <button class="button" data-autofocus :disabled="pendingView?.saving.value" @click="confirm = undefined">
          {{ t('取消') }}
        </button>
        <button class="button delete" :disabled="pendingView?.saving.value" @click="discard">
          {{ confirmView?.action === 'reload' ? t('放弃并重新加载') : t('放弃修改') }}
        </button>
        <button
          v-if="confirmView?.action === 'close' && pendingView?.connected.value && !pendingView.source.value?.readOnly"
          class="button primary"
          :disabled="!pendingView.canSave.value"
          @click="saveAndClose"
        >
          {{ pendingView.saving.value ? t('保存中…') : t('保存并关闭') }}
        </button>
      </div>
    </AppDialog>
  </div>
</template>

<style scoped>
.project-editor,
.page {
  display: flex;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
}
.project-editor.editing,
.page,
.empty,
.code-editor {
  flex: 1;
}
.page {
  padding: 10px 14px 0;
  container-type: inline-size;
}
.empty {
  min-height: 0;
  display: grid;
  place-items: center;
  color: var(--muted);
  font-size: 13px;
  overflow-wrap: anywhere;
}
.warning {
  margin-top: 6px;
}
footer {
  display: flex;
  align-items: center;
  height: 40px;
  gap: 4px;
  flex: none;
  color: var(--muted);
  font-size: 12px;
}
footer bdi {
  margin-right: auto;
  user-select: text;
}
.format {
  white-space: nowrap;
  margin-inline: 6px;
}
.language[aria-pressed='true'],
.save:enabled {
  color: var(--accent);
}
@container (width<410px) {
  .format {
    display: none;
  }
}
.actions {
  flex-wrap: wrap;
}
</style>
