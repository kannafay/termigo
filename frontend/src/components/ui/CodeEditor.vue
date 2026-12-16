<script setup lang="ts">
import { onBeforeUnmount, onMounted, shallowRef, useTemplateRef, watch } from 'vue'
import type { createEditor } from '../../editor/monaco'

const props = defineProps<{ name: string; readOnly: boolean }>()
const text = defineModel<string>({ required: true })
const host = useTemplateRef('host')
const scroll = useTemplateRef('scroll')
const state = shallowRef<'loading' | 'ready' | 'error'>('loading')
let editor: ReturnType<typeof createEditor> | undefined

async function open() {
  state.value = 'loading'
  try {
    const { createEditor } = await import('../../editor/monaco')
    if (!host.value || !scroll.value) return
    editor = createEditor(host.value, scroll.value, props.name, text.value, props.readOnly, (value) => {
      text.value = value
    })
    state.value = 'ready'
    editor.focus()
  } catch (e) {
    console.error('无法加载代码编辑器', e)
    state.value = 'error'
  }
}

watch(text, (value) => editor?.setText(value))
watch(
  () => props.readOnly,
  (value) => editor?.setReadOnly(value),
)
onMounted(open)
onBeforeUnmount(() => editor?.dispose())
defineExpose({ focus: () => editor?.focus() })
</script>

<template>
  <div class="code-editor">
    <div ref="host" class="surface"></div>
    <div ref="scroll" class="bars" aria-hidden="true"></div>
    <span v-if="state === 'loading'" role="status">正在加载编辑器…</span>
    <div v-else-if="state === 'error'" role="alert">
      无法加载编辑器
      <button class="link" @click="open">重试</button>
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
.code-editor:focus-within {
  border-color: var(--accent);
  box-shadow: var(--focus-ring);
}
.surface {
  position: absolute;
  inset: 0 var(--scrollbar-space) var(--scrollbar-space) 8px;
  user-select: text;
}
.surface :deep(.monaco-editor .find-widget) {
  border-radius: 0 0 var(--control-radius) var(--control-radius);
  box-shadow: var(--menu-shadow);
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
