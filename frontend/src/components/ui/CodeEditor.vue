<script setup lang="ts">
import { t } from '../../i18n.ts'
import { computed, onBeforeUnmount, onMounted, shallowRef, useTemplateRef, watch } from 'vue'
import type { DebugMarks } from '../../editor/debugMonaco'
import type { EditorLanguage } from '../../editor/lsp'
import type { createEditor, EditorCursor } from '../../editor/monaco'

const props = withDefaults(
  defineProps<{
    name: string
    readOnly: boolean
    documentId?: number | null
    location?: { line: number; column: number; value: string }
    language?: EditorLanguage
    marks?: DebugMarks
    openIds?: readonly number[]
    active?: boolean
    flush?: boolean
    wordWrap?: boolean
    minimap?: boolean
    languageOverride?: string
  }>(),
  { documentId: 0, active: true, flush: false, wordWrap: false, minimap: false },
)
const emit = defineEmits<{
  revealed: [found: boolean]
  breakpoints: [lines: number[]]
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

function reveal() {
  if (!props.active || !props.location || !editor || props.documentId === null) return
  emit('revealed', editor.reveal(props.location))
}

function replace(id: number, value: string) {
  editor?.replace(id, value)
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
      (lines) => emit('breakpoints', lines),
      {
        onCursor: (cursor) => emit('cursor', cursor),
        onLanguage: (langId) => emit('detectedLanguage', langId),
      },
    )
    select()
    editor.language(props.language)
    editor.debug.update(props.marks)
    editor.setReadOnly(props.readOnly)
    editor.setWordWrap(props.wordWrap)
    editor.setMinimap(props.minimap)
    state.value = 'ready'
    reveal()
  } catch (e) {
    console.error(t('无法加载代码编辑器'), e)
    state.value = 'error'
  }
}

watch([() => props.documentId, text], select)
watch([() => props.documentId, () => props.marks], () => editor?.debug.update(props.marks), { flush: 'post' })
watch([() => props.documentId, () => props.language], () => editor?.language(props.language), {
  flush: 'post',
})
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
watch(
  () => props.openIds,
  (ids) => {
    if (ids) editor?.keep(ids)
  },
  { flush: 'post' },
)
watch([() => props.location, () => props.active, () => props.documentId], reveal, { flush: 'post' })
onMounted(open)
onBeforeUnmount(() => editor?.dispose())
defineExpose({
  ready,
  focus,
  replace,
  toggleBreakpoint: () => editor?.debug.toggle(),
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
.surface :deep(.monaco-editor .glyph-margin) {
  cursor: pointer;
}
.surface :deep(.point-bound::before),
.surface :deep(.point-rejected::before) {
  content: '';
  position: absolute;
  inset: 0;
  margin: auto;
  width: 11px;
  height: 11px;
  border: 2px solid var(--error);
  border-radius: 50%;
}
.surface :deep(.point-bound::before) {
  background: var(--error);
}
.surface :deep(.debug-line) {
  background: color-mix(in srgb, var(--debug-paused) 14%, transparent);
}
.surface :deep(.debug-arrow::before) {
  content: '';
  position: absolute;
  inset: 0;
  margin: auto;
  width: 12px;
  height: 12px;
  background: var(--debug-paused);
  clip-path: polygon(0 33%, 42% 33%, 42% 0, 100% 50%, 42% 100%, 42% 67%, 0 67%);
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
