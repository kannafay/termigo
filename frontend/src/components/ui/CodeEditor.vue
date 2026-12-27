<script setup lang="ts">
import { t } from '../../i18n.ts'
import { computed, onBeforeUnmount, onMounted, shallowRef, useTemplateRef, watch } from 'vue'
import type { createEditor, EditorCursor } from '../../editor/monaco'

const props = withDefaults(
  defineProps<{
    name: string
    readOnly: boolean
    documentId?: number | null
    active?: boolean
    flush?: boolean
    wordWrap?: boolean
    minimap?: boolean
    languageOverride?: string
  }>(),
  { documentId: 0, active: true, flush: false, wordWrap: false, minimap: false },
)
const emit = defineEmits<{
  cursor: [cursor: EditorCursor]
  detectedLanguage: [langId: string]
}>()
const text = defineModel<string>({ required: true })
const host = useTemplateRef('host')
const scroll = useTemplateRef('scroll')
const state = shallowRef<'loading' | 'ready' | 'error'>('loading')
const ready = computed(() => state.value === 'ready' && props.documentId !== null)
let editor: ReturnType<typeof createEditor> | undefined

function select() {
  editor?.select(props.documentId, props.name, text.value)
  if (props.languageOverride) editor?.setLanguage(props.languageOverride)
}

function focus() {
  // A lazy Monaco import can finish after a file's context menu has opened.
  if (!props.active || props.documentId === null || document.querySelector('[role="menu"][data-state="open"]')) return
  editor?.focus()
}

async function open() {
  state.value = 'loading'
  try {
    const { createEditor } = await import('../../editor/monaco')
    if (!host.value || !scroll.value) return
    editor = createEditor(
      host.value,
      scroll.value,
      (value) => {
        text.value = value
      },
      {
        onCursor: (cursor) => emit('cursor', cursor),
        onLanguage: (langId) => emit('detectedLanguage', langId),
      },
    )
    select()
    editor.setReadOnly(props.readOnly)
    editor.setWordWrap(props.wordWrap)
    editor.setMinimap(props.minimap)
    state.value = 'ready'
  } catch (e) {
    console.error(t('无法加载代码编辑器'), e)
    state.value = 'error'
  }
}

watch([() => props.documentId, text], select)
watch(
  () => props.readOnly,
  (value) => editor?.setReadOnly(value),
)
watch(
  () => props.wordWrap,
  (value) => editor?.setWordWrap(value),
)
watch(
  () => props.minimap,
  (value) => editor?.setMinimap(value),
)
watch(
  () => props.languageOverride,
  (lang) => {
    if (lang) editor?.setLanguage(lang)
  },
)
onMounted(open)
onBeforeUnmount(() => editor?.dispose())
defineExpose({
  ready,
  focus,
  setLanguage: (langId: string) => editor?.setLanguage(langId),
  openFind: () => editor?.openFind(),
  openReplace: () => editor?.openReplace(),
})
</script>

<template>
  <div class="code-editor" :class="{ flush }">
    <div ref="host" class="surface"></div>
    <div ref="scroll" class="bars" aria-hidden="true"></div>
    <span v-if="state === 'loading'" role="status">{{ t('正在加载编辑器…') }}</span>
    <div v-else-if="state === 'error'" role="alert">
      {{ t('无法加载编辑器') }}
      <button class="link" @click="open">{{ t('重试') }}</button>
    </div>
  </div>
</template>

<style scoped>
.code-editor {
  position: relative;
  display: grid;
  place-items: center;
  min-width: 0;
  color: var(--muted);
  background: var(--input);
  border: 1px solid var(--input-border);
  border-radius: var(--control-radius);
  overflow: hidden;
}
.code-editor:not(.flush) {
  z-index: 0;
  isolation: isolate;
}
.code-editor.flush {
  border: 0;
  border-radius: 0;
  overflow: visible;
}
.code-editor:has(:deep(.suggest-widget.visible, .context-view, .monaco-hover, .monaco-menu-container)) {
  overflow: visible;
}
.code-editor:not(.flush):focus-within {
  border-color: var(--accent);
  box-shadow: var(--focus-ring);
}
.surface {
  position: absolute;
  inset: 0 var(--scrollbar-space) var(--scrollbar-space) 8px;
  user-select: text;
}
.code-editor.flush .surface {
  inset: 0 var(--scrollbar-space) var(--scrollbar-space) 0;
}
.surface :deep(.monaco-editor .monaco-hover),
.surface :deep(.monaco-editor .suggest-widget),
.surface :deep(.context-view .monaco-hover) {
  border-radius: var(--control-radius);
  box-shadow: var(--menu-shadow);
}
.surface :deep(.context-view:has(.workbench-hover-container)) {
  width: max-content !important;
}
.surface :deep(.monaco-hover.workbench-hover.with-pointer) {
  white-space: nowrap;
}
.surface :deep(.monaco-editor .find-widget) {
  border-radius: var(--control-radius);
  box-shadow: var(--menu-shadow);
}
.surface :deep(.monaco-editor .find-widget .button:not(.toggle):not(.wide)) {
  box-sizing: content-box;
}
.surface :deep(.monaco-editor .find-widget .matchesCount) {
  margin-inline: 6px;
  font: 12px/1.5 var(--font);
}
.bars {
  position: absolute;
  inset: 0;
  pointer-events: none;
  --scrollbar-inset: 0px;
}
.code-editor:hover .bars :deep(.os-scrollbar-visible) {
  opacity: 1;
  visibility: visible;
}
[role='alert'] {
  position: relative;
  display: flex;
  gap: 8px;
}
</style>
