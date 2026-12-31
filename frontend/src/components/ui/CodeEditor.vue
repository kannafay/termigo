<script setup lang="ts">
import { language, t } from '../../i18n.ts'
import { computed, onBeforeUnmount, onMounted, shallowRef, useTemplateRef, watch } from 'vue'
import { sidebarFolding } from '../../composables/sidebarMotion'
import type { createEditor, EditorCursor, EditorFindActions, EditorFindState } from '../../editor/monaco'
import EditorSearch from './EditorSearch.vue'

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
const findState = shallowRef<EditorFindState>({
  open: false,
  replaceOpen: false,
  query: '',
  replace: '',
  matchCase: false,
  wholeWord: false,
  regex: false,
  preserveCase: false,
  inSelection: false,
  matchIndex: 0,
  matchCount: 0,
})
const findActions = shallowRef<EditorFindActions>()
const findFocusRequest = shallowRef<{ target: 'find' | 'replace'; seq: number } | null>(null)
let findFocusSeq = 0
let editor: ReturnType<typeof createEditor> | undefined
let resizeObserver: ResizeObserver | undefined
let layoutFrame = 0
let needsLayout = true
let lastWidth = 0
let lastHeight = 0

function cancelLayoutFrame() {
  if (layoutFrame) {
    cancelAnimationFrame(layoutFrame)
    layoutFrame = 0
  }
}

function applyLayout() {
  const el = host.value
  if (!editor || !el || !props.active || sidebarFolding.value) {
    needsLayout = true
    return
  }
  const width = el.clientWidth
  const height = el.clientHeight
  if (!width || !height) {
    needsLayout = true
    return
  }
  needsLayout = false
  if (width === lastWidth && height === lastHeight) return
  lastWidth = width
  lastHeight = height
  editor.layout({ width, height })
}

function scheduleLayout() {
  if (!props.active || sidebarFolding.value) {
    needsLayout = true
    return
  }
  if (layoutFrame) return
  layoutFrame = requestAnimationFrame(() => {
    layoutFrame = 0
    applyLayout()
  })
}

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
    if (language.value === 'zh-CN') await import('monaco-editor/nls/lang/zh-cn')
    const { createEditor } = await import('../../editor/monaco')
    if (!host.value || !scroll.value) return
    editor = createEditor(
      host.value,
      scroll.value,
      (value) => {
        text.value = value
      },
      {
        flush: props.flush,
        onCursor: (cursor) => emit('cursor', cursor),
        onLanguage: (langId) => emit('detectedLanguage', langId),
        onFindState: (next) => {
          findState.value = next
        },
        onFindFocus: (target) => {
          findFocusRequest.value = { target, seq: ++findFocusSeq }
        },
      },
    )
    findActions.value = editor.find
    select()
    editor.setReadOnly(props.readOnly)
    editor.setWordWrap(props.wordWrap)
    editor.setMinimap(props.minimap)
    resizeObserver?.disconnect()
    resizeObserver = new ResizeObserver(scheduleLayout)
    resizeObserver.observe(host.value)
    applyLayout()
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
watch(
  [() => props.active, sidebarFolding],
  ([active, folding]) => {
    if (folding) {
      cancelLayoutFrame()
      return
    }
    if (active && needsLayout) {
      cancelLayoutFrame()
      applyLayout()
    }
  },
  { flush: 'post' },
)
onMounted(open)
onBeforeUnmount(() => {
  cancelLayoutFrame()
  resizeObserver?.disconnect()
  editor?.dispose()
})
defineExpose({
  ready,
  focus,
  syncText: (value: string) => editor?.select(props.documentId, props.name, value, true),
  setLanguage: (langId: string) => editor?.setLanguage(langId),
  openFind: () => editor?.openFind(),
  openReplace: () => editor?.openReplace(),
})
</script>

<template>
  <div class="code-editor" :class="{ flush }">
    <div ref="host" class="surface"></div>
    <div ref="scroll" class="bars" aria-hidden="true"></div>
    <EditorSearch
      v-if="findActions && findState.open"
      :state="findState"
      :actions="findActions"
      :read-only="readOnly"
      :focus-request="findFocusRequest"
    />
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
.code-editor:not(.flush):has(
  :deep(.suggest-widget.visible, .parameter-hints-widget.visible, .colorpicker-widget, .context-view, .monaco-hover, .monaco-menu-container)
) {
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
.surface :deep(.monaco-editor .suggest-details-container .suggest-details),
.surface :deep(.monaco-editor .parameter-hints-widget),
.surface :deep(.monaco-editor .colorpicker-widget),
.surface :deep(.context-view .monaco-hover) {
  border-radius: 10px;
  border: 1px solid var(--border) !important;
  background: var(--panel);
  box-shadow: var(--menu-shadow);
  font-family: var(--font);
}
.surface :deep(.monaco-editor .suggest-widget .monaco-list .monaco-list-row) {
  padding-inline: 8px !important;
  background: transparent !important;
  outline: none !important;
}
.surface :deep(.monaco-editor .suggest-widget .monaco-list .monaco-list-row::before) {
  content: '';
  position: absolute;
  inset: 1px 4px;
  border-radius: 6px;
  pointer-events: none;
  z-index: 0;
  transition: background-color 120ms var(--ease);
}
.surface :deep(.monaco-editor .suggest-widget .monaco-list .monaco-list-row:hover::before) {
  background: var(--menu-hover);
}
.surface :deep(.monaco-editor .suggest-widget .monaco-list .monaco-list-row.focused::before) {
  background: var(--accent-soft);
}
.surface :deep(.monaco-editor .suggest-widget .monaco-list .monaco-list-row > *) {
  position: relative;
  z-index: 1;
}
.surface :deep(.monaco-editor .suggest-widget .monaco-list .monaco-list-row .suggest-icon) {
  margin-right: 6px;
}
.surface :deep(.monaco-editor .suggest-widget .monaco-list .monaco-list-row > .contents > .main > .right > .details-label) {
  color: var(--muted) !important;
  font-family: var(--mono);
  font-size: 11px;
  opacity: 0.78;
}
.surface :deep(.monaco-editor .suggest-details-container) {
  margin-inline-start: 6px;
}
/* SuggestDetailsWidget sizes itself to type.clientHeight + docs.clientHeight without
   adding borderHeight; draw the 1px border via box-shadow so border-box does not
   shrink the inner viewport by 2px and trigger a phantom vertical scrollbar. */
.surface :deep(.monaco-editor .suggest-details-container .suggest-details) {
  border: 0 !important;
  box-shadow:
    0 0 0 1px var(--border),
    var(--menu-shadow);
  overflow: hidden;
}
.surface :deep(.monaco-editor .suggest-details-container .suggest-details:focus) {
  outline: none;
}
.surface :deep(.monaco-editor .suggest-details > .monaco-scrollable-element > .body) {
  padding: 0 !important;
  margin: 0 !important;
}
.surface :deep(.monaco-editor .suggest-details > .monaco-scrollable-element > .body > .header) {
  position: relative;
  padding: 0 !important;
  margin: 0 !important;
  border: 0 !important;
}
.surface :deep(.monaco-editor .suggest-details > .monaco-scrollable-element > .body > .header > .type) {
  box-sizing: border-box;
  width: 100%;
  padding: 8px 34px 8px 12px !important;
  margin: 0 !important;
  border-bottom: 0;
  font-family: var(--font) !important;
  font-size: 12px !important;
  font-weight: 500 !important;
  line-height: 18px !important;
  color: var(--label) !important;
  opacity: 1 !important;
}
.surface :deep(.monaco-editor .suggest-details.detail-and-doc > .monaco-scrollable-element > .body > .header > .type) {
  border-bottom: 1px solid var(--group-divider);
}
.surface :deep(.monaco-editor .suggest-details > .monaco-scrollable-element > .body > .header > .codicon-close) {
  top: 6px !important;
  right: 7px !important;
  width: 22px !important;
  height: 22px !important;
  display: grid !important;
  place-items: center;
  border-radius: 5px;
  color: var(--muted) !important;
  opacity: 1 !important;
  transition:
    background-color 130ms var(--ease),
    color 130ms var(--ease);
}
.surface :deep(.monaco-editor .suggest-details > .monaco-scrollable-element > .body > .header > .codicon-close::before) {
  content: '' !important;
  display: block;
  width: 14px;
  height: 14px;
  background: currentColor;
  mask: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 24 24' fill='none' stroke='black' stroke-width='2' stroke-linecap='round' stroke-linejoin='round'%3E%3Cpath d='M18 6 6 18'/%3E%3Cpath d='m6 6 12 12'/%3E%3C/svg%3E")
    center / contain no-repeat;
}
.surface :deep(.monaco-editor .suggest-details > .monaco-scrollable-element > .body > .header > .codicon-close:hover) {
  background: var(--hover);
  color: var(--ink) !important;
}
.surface :deep(.monaco-editor .suggest-details > .monaco-scrollable-element > .body > .docs) {
  box-sizing: border-box;
  margin: 0 !important;
  padding: 10px 12px !important;
  font-family: var(--font) !important;
  font-size: 12.5px !important;
  line-height: 19px !important;
  color: var(--label);
}
.surface :deep(.monaco-editor .suggest-details.no-type > .monaco-scrollable-element > .body > .docs) {
  margin-right: 0 !important;
  padding: 10px 34px 10px 12px !important;
}
.surface :deep(.monaco-editor .suggest-details > .monaco-scrollable-element > .body > .docs:empty) {
  display: none !important;
  padding: 0 !important;
  min-height: 0 !important;
}
.surface :deep(.monaco-editor .suggest-details > .monaco-scrollable-element > .body > .docs.markdown-docs) {
  padding: 10px !important;
  min-height: 0 !important;
}
.surface :deep(.monaco-editor .suggest-details.no-type > .monaco-scrollable-element > .body > .docs.markdown-docs) {
  padding: 10px 34px 10px 10px !important;
}
.surface :deep(.monaco-editor .suggest-details > .monaco-scrollable-element > .body > .docs.markdown-docs > div),
.surface :deep(.monaco-editor .suggest-details > .monaco-scrollable-element > .body > .docs.markdown-docs > span:not(:empty)) {
  padding: 0 !important;
  margin: 0 !important;
}
.surface :deep(.monaco-editor .suggest-details > .monaco-scrollable-element > .body > .docs.markdown-docs .code) {
  margin: 0 !important;
  padding: 0 !important;
}
.surface :deep(.monaco-editor .suggest-details > .monaco-scrollable-element > .body > .docs.markdown-docs p) {
  margin: 0 0 6px !important;
}
.surface :deep(.monaco-editor .suggest-details > .monaco-scrollable-element > .body > .docs.markdown-docs p:last-child) {
  margin-bottom: 0 !important;
}
.surface :deep(.monaco-editor .suggest-details > .monaco-scrollable-element > .body > .docs.markdown-docs .monaco-tokenized-source) {
  display: block;
  box-sizing: border-box;
  white-space: pre-wrap;
  overflow-wrap: break-word;
  font-family: var(--mono) !important;
  font-size: 12px !important;
  line-height: 19px !important;
  padding: 9px 11px;
  border-radius: 7px;
  background: var(--group-surface);
}
.surface :deep(.monaco-editor .suggest-details code) {
  font-family: var(--mono) !important;
  font-size: 11.5px;
  padding: 1px 5px;
  border-radius: 4px;
  background: var(--group-surface);
  color: var(--ink);
}
/* Match Termigo's hover-only thin pill scrollbar (os-theme-termigo) across Monaco popups. */
.surface :deep(:is(.suggest-widget, .suggest-details, .monaco-hover, .parameter-hints-widget) .monaco-scrollable-element > .shadow) {
  display: none !important;
}
.surface :deep(:is(.suggest-widget, .suggest-details, .monaco-hover, .parameter-hints-widget) .monaco-scrollable-element > .scrollbar) {
  background: transparent !important;
  opacity: 0 !important;
  pointer-events: none;
  transition: opacity 150ms var(--ease) !important;
}
.surface :deep(:is(.suggest-widget, .suggest-details, .monaco-hover, .parameter-hints-widget):hover .monaco-scrollable-element > .scrollbar.visible),
.surface :deep(:is(.suggest-widget, .suggest-details, .monaco-hover, .parameter-hints-widget) .monaco-scrollable-element > .scrollbar:has(> .slider.active)) {
  opacity: 1 !important;
  pointer-events: auto;
}
.surface :deep(:is(.suggest-widget, .suggest-details, .monaco-hover, .parameter-hints-widget) .monaco-scrollable-element > .scrollbar.invisible) {
  opacity: 0 !important;
  pointer-events: none !important;
}
.surface :deep(:is(.suggest-widget, .suggest-details, .monaco-hover, .parameter-hints-widget) .monaco-scrollable-element > .scrollbar.vertical) {
  width: 10px !important;
  right: 0 !important;
}
.surface :deep(:is(.suggest-widget, .suggest-details, .monaco-hover, .parameter-hints-widget) .monaco-scrollable-element > .scrollbar.vertical > .slider) {
  width: 5px !important;
  left: auto !important;
  right: 3px !important;
  border-radius: 999px !important;
  background: color-mix(in srgb, var(--muted) 30%, transparent) !important;
  transition:
    background-color 120ms var(--ease),
    width 120ms var(--ease);
}
.surface :deep(:is(.suggest-widget, .suggest-details, .monaco-hover, .parameter-hints-widget) .monaco-scrollable-element > .scrollbar.vertical > .slider:hover) {
  width: 6px !important;
  background: color-mix(in srgb, var(--muted) 80%, transparent) !important;
}
.surface :deep(:is(.suggest-widget, .suggest-details, .monaco-hover, .parameter-hints-widget) .monaco-scrollable-element > .scrollbar.vertical > .slider.active) {
  width: 6px !important;
  background: var(--accent) !important;
}
.surface :deep(:is(.suggest-widget, .suggest-details, .monaco-hover, .parameter-hints-widget) .monaco-scrollable-element > .scrollbar.horizontal) {
  height: 10px !important;
  bottom: 0 !important;
}
.surface :deep(:is(.suggest-widget, .suggest-details, .monaco-hover, .parameter-hints-widget) .monaco-scrollable-element > .scrollbar.horizontal > .slider) {
  height: 5px !important;
  top: auto !important;
  bottom: 3px !important;
  border-radius: 999px !important;
  background: color-mix(in srgb, var(--muted) 30%, transparent) !important;
  transition:
    background-color 120ms var(--ease),
    height 120ms var(--ease);
}
.surface :deep(:is(.suggest-widget, .suggest-details, .monaco-hover, .parameter-hints-widget) .monaco-scrollable-element > .scrollbar.horizontal > .slider:hover) {
  height: 6px !important;
  background: color-mix(in srgb, var(--muted) 80%, transparent) !important;
}
.surface :deep(:is(.suggest-widget, .suggest-details, .monaco-hover, .parameter-hints-widget) .monaco-scrollable-element > .scrollbar.horizontal > .slider.active) {
  height: 6px !important;
  background: var(--accent) !important;
}
.surface :deep(.context-view:has(.workbench-hover-container)) {
  width: max-content !important;
}
.surface :deep(.monaco-hover.workbench-hover) {
  border-radius: var(--control-radius) !important;
  border: 1px solid var(--border) !important;
  background: var(--panel) !important;
  color: var(--ink) !important;
  box-shadow: var(--menu-shadow) !important;
  font-family: var(--font) !important;
  font-size: 12px !important;
}
.surface :deep(.monaco-hover.workbench-hover .hover-contents) {
  padding: 6px 10px !important;
}
.surface :deep(.monaco-hover.workbench-hover .hover-pointer) {
  display: none !important;
}
.surface :deep(.monaco-hover.workbench-hover.with-pointer) {
  white-space: nowrap;
}
.surface :deep(.monaco-editor .monaco-hover .hover-row:not(:first-child):not(:empty)) {
  border-top: 1px solid var(--group-divider) !important;
}
.surface :deep(.monaco-editor .monaco-hover .hover-contents:not(.html-hover-contents)) {
  padding: 8px 10px;
  font-family: var(--font);
  font-size: 12.5px;
  line-height: 1.55;
  color: var(--label);
}
.surface :deep(.monaco-editor .monaco-hover .monaco-tokenized-source) {
  display: block;
  padding: 7px 9px;
  border-radius: 7px;
  background: var(--group-surface);
  font-family: var(--mono);
  font-size: 12px;
  line-height: 1.5;
}
.surface :deep(.monaco-editor .monaco-hover code) {
  font-family: var(--mono);
  font-size: 11.5px;
  padding: 1px 5px;
  border-radius: 4px;
  background: var(--group-surface);
  color: var(--ink);
}
.surface :deep(.monaco-editor .monaco-hover .hover-row.status-bar) {
  background: var(--group-surface);
  color: var(--muted);
}
/* Adapt Monaco's right-click context menu to match ActionMenu. */
.surface :deep(.context-view .monaco-menu-container) {
  border-radius: 10px !important;
  border: 1px solid var(--border) !important;
  background: var(--panel) !important;
  box-shadow: var(--menu-shadow) !important;
  padding: 5px !important;
  font-family: var(--font) !important;
}
.surface :deep(.context-view .monaco-menu .monaco-action-bar.vertical .action-item) {
  padding: 0 !important;
}
.surface :deep(.context-view .monaco-menu .monaco-action-bar.vertical .action-menu-item) {
  height: 30px !important;
  padding: 0 10px !important;
  border-radius: 7px !important;
  color: var(--ink) !important;
  font-family: var(--font) !important;
  font-size: 13px !important;
  transition: background-color 120ms var(--ease);
}
.surface :deep(.context-view .monaco-menu .monaco-action-bar.vertical .action-menu-item:hover:not(.disabled)),
.surface :deep(.context-view .monaco-menu .monaco-action-bar.vertical .action-item.focused > .action-menu-item:not(.disabled)) {
  background: var(--menu-hover) !important;
  outline: none !important;
}
.surface :deep(.context-view .monaco-menu .monaco-action-bar.vertical .action-menu-item.disabled) {
  color: var(--muted) !important;
  opacity: 0.6;
}
.surface :deep(.context-view .monaco-menu .monaco-action-bar.vertical .keybinding) {
  color: var(--muted) !important;
  font-family: var(--font) !important;
  font-size: 12px !important;
  padding-left: 16px !important;
}
.surface :deep(.context-view .monaco-menu .monaco-action-bar.vertical .action-label.separator) {
  margin: 4px 8px !important;
  border-bottom-color: var(--separator) !important;
}
/* Adapt Monaco's Quick Input (F1 / Ctrl+G) and Rename (F2) popups to Termigo surfaces. */
.surface :deep(.monaco-editor .quick-input-widget) {
  border-radius: 12px !important;
  border: 1px solid var(--border) !important;
  background: var(--panel) !important;
  box-shadow: var(--dialog-shadow) !important;
  padding: 8px !important;
  font-family: var(--font) !important;
}
.surface :deep(.monaco-editor .quick-input-widget .quick-input-header) {
  padding: 0 0 6px !important;
}
.surface :deep(.monaco-editor .quick-input-widget .monaco-inputbox) {
  border-radius: var(--control-radius) !important;
  border: 1px solid var(--input-border) !important;
  background: var(--field-surface) !important;
  padding: 3px 8px !important;
}
.surface :deep(.monaco-editor .quick-input-widget .monaco-inputbox.synthetic-focus) {
  outline: none !important;
  border-color: var(--accent) !important;
  box-shadow: var(--focus-ring) !important;
}
.surface :deep(.monaco-editor .quick-input-widget .monaco-list-row) {
  border-radius: 7px !important;
  padding-inline: 8px !important;
}
.surface :deep(.monaco-editor .quick-input-widget .monaco-list-row.focused) {
  background: var(--accent-soft) !important;
  color: var(--ink) !important;
}
.surface :deep(.monaco-editor .rename-box) {
  border-radius: 10px !important;
  border: 1px solid var(--border) !important;
  background: var(--panel) !important;
  box-shadow: var(--menu-shadow) !important;
  padding: 6px !important;
  font-family: var(--font) !important;
}
.surface :deep(.monaco-editor .rename-box .rename-input) {
  border-radius: 7px !important;
  border: 1px solid var(--accent) !important;
  background: var(--field-surface) !important;
  color: var(--ink) !important;
  box-shadow: var(--focus-ring) !important;
  padding: 4px 8px !important;
  font-family: var(--mono) !important;
  font-size: 13px !important;
}
.surface :deep(.monaco-editor .parameter-hints-widget .signature),
.surface :deep(.monaco-editor .parameter-hints-widget .docs) {
  padding: 8px 10px !important;
  font-family: var(--font) !important;
  font-size: 12.5px !important;
}
.surface :deep(.monaco-editor .parameter-hints-widget .signature) {
  font-family: var(--mono) !important;
  font-size: 12px !important;
}
.surface :deep(.monaco-editor .parameter-hints-widget .docs:not(:empty)) {
  border-top: 1px solid var(--group-divider) !important;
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
