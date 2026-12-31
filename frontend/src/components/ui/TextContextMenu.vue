<script setup lang="ts">
import { t } from '../../i18n.ts'
import { computed, nextTick, onBeforeUnmount, onMounted, shallowRef, useTemplateRef, type Component } from 'vue'
import { Clipboard, System } from '@wailsio/runtime'
import { ClipboardPaste, Copy, Scissors, TextSelect, Trash2 } from 'lucide-vue-next'
import {
  computeMenuPosition,
  findEditableField,
  sanitizePasteText,
  supportsSelectionRange,
  type EditableField,
} from '../../textEdit'

type MenuState = {
  target: EditableField
  x: number
  y: number
  left: number
  top: number
  selStart: number | null
  selEnd: number | null
  selectedText: string
  hasValue: boolean
  readonly: boolean
  password: boolean
}

type MenuAction = {
  id: string
  label: string
  icon: Component
  shortcut?: string
  disabled?: boolean
  separatorBefore?: boolean
  run: () => void | Promise<void>
}

const menu = shallowRef<MenuState | null>(null)
const menuEl = useTemplateRef('menuEl')
const highlighted = shallowRef(-1)

function close() {
  menu.value = null
  highlighted.value = -1
}

function readSelection(target: EditableField): { start: number | null; end: number | null; text: string } {
  if (supportsSelectionRange(target.tagName, target.type)) {
    const start = target.selectionStart
    const end = target.selectionEnd
    if (start !== null && end !== null && end > start) {
      return { start, end, text: target.value.slice(start, end) }
    }
    return { start, end, text: '' }
  }
  const text = window.getSelection()?.toString() ?? ''
  return { start: null, end: null, text }
}

async function readClipboardText(): Promise<string> {
  if (System.IsDesktop()) {
    try {
      return await Clipboard.Text()
    } catch {
      return ''
    }
  }
  try {
    return (await navigator.clipboard?.readText()) ?? ''
  } catch {
    return ''
  }
}

async function writeClipboardText(text: string) {
  if (!text) return
  if (System.IsDesktop()) {
    try {
      await Clipboard.SetText(text)
      return
    } catch {
      // Fall through to browser clipboard API if unavailable.
    }
  }
  try {
    await navigator.clipboard?.writeText(text)
  } catch {
    // Ignore clipboard write errors.
  }
}

function replaceText(state: MenuState, rawText: string) {
  const { target } = state
  if (!target.isConnected || target.disabled || target.readOnly) return
  target.focus({ preventScroll: true })
  const isTextarea = target.tagName === 'TEXTAREA'
  const canRange = supportsSelectionRange(target.tagName, target.type)
  if (canRange && state.selStart !== null && state.selEnd !== null) {
    target.setSelectionRange(state.selStart, state.selEnd)
  }
  const selectedLen = canRange && state.selStart !== null && state.selEnd !== null ? state.selEnd - state.selStart : 0
  const text = sanitizePasteText(rawText, isTextarea, target.maxLength, target.value.length, selectedLen)

  if (target.type === 'number') {
    const prev = target.value
    if (text === '') {
      if (document.execCommand('delete') && target.value !== prev) return
      if (!state.selectedText || state.selectedText === prev) {
        target.value = ''
        target.dispatchEvent(new Event('input', { bubbles: true }))
      }
      return
    }
    const trimmed = text.trim()
    if (trimmed && /^-?(?:\d+(?:\.\d*)?|\.\d+)$/.test(trimmed)) {
      if (!document.execCommand('insertText', false, trimmed)) {
        target.value = trimmed
        target.dispatchEvent(new Event('input', { bubbles: true }))
      }
    }
    return
  }

  const prev = target.value
  const executed = text
    ? document.execCommand('insertText', false, text)
    : document.execCommand('delete')
  if (executed && (target.value !== prev || (text === '' && selectedLen === 0))) return

  if (canRange && state.selStart !== null && state.selEnd !== null) {
    target.setRangeText(text, state.selStart, state.selEnd, 'end')
    target.dispatchEvent(new Event('input', { bubbles: true }))
  }
}

const items = computed<MenuAction[]>(() => {
  const state = menu.value
  if (!state) return []
  const hasSelection = state.selectedText.length > 0
  return [
    {
      id: 'cut',
      label: t('剪切'),
      icon: Scissors,
      shortcut: 'Ctrl+X',
      disabled: state.readonly || state.password || !hasSelection,
      run: async () => {
        await writeClipboardText(state.selectedText)
        replaceText(state, '')
      },
    },
    {
      id: 'copy',
      label: t('复制'),
      icon: Copy,
      shortcut: 'Ctrl+C',
      disabled: state.password || !hasSelection,
      run: () => writeClipboardText(state.selectedText),
    },
    {
      id: 'paste',
      label: t('粘贴'),
      icon: ClipboardPaste,
      shortcut: 'Ctrl+V',
      disabled: state.readonly,
      run: async () => {
        const text = await readClipboardText()
        if (text) replaceText(state, text)
      },
    },
    {
      id: 'delete',
      label: t('删除'),
      icon: Trash2,
      disabled: state.readonly || !hasSelection,
      run: () => replaceText(state, ''),
    },
    {
      id: 'selectAll',
      label: t('全选'),
      icon: TextSelect,
      shortcut: 'Ctrl+A',
      disabled: !state.hasValue,
      separatorBefore: true,
      run: () => {
        if (!state.target.isConnected) return
        state.target.focus({ preventScroll: true })
        state.target.select()
      },
    },
  ]
})

function invoke(item: MenuAction) {
  if (item.disabled) return
  close()
  void item.run()
}

function moveHighlight(delta: number) {
  const list = items.value
  if (!list.length) return
  const enabled = list.map((item, idx) => (item.disabled ? -1 : idx)).filter((idx) => idx >= 0)
  if (!enabled.length) return
  const pos = enabled.indexOf(highlighted.value)
  if (pos < 0) highlighted.value = delta > 0 ? enabled[0]! : enabled[enabled.length - 1]!
  else highlighted.value = enabled[(pos + delta + enabled.length) % enabled.length]!
}

async function onContextMenu(event: MouseEvent) {
  const target = findEditableField(event.target)
  if (!target) {
    close()
    return
  }
  event.preventDefault()
  if (document.activeElement !== target) target.focus({ preventScroll: true })
  const sel = readSelection(target)
  menu.value = {
    target,
    x: event.clientX,
    y: event.clientY,
    left: event.clientX,
    top: event.clientY,
    selStart: sel.start,
    selEnd: sel.end,
    selectedText: sel.text,
    hasValue: target.value.length > 0,
    readonly: target.readOnly,
    password: target.tagName === 'INPUT' && (target as HTMLInputElement).type === 'password',
  }
  highlighted.value = -1
  await nextTick()
  const el = menuEl.value
  if (!el || !menu.value) return
  const pos = computeMenuPosition(
    menu.value.x,
    menu.value.y,
    el.offsetWidth,
    el.offsetHeight,
    window.innerWidth,
    window.innerHeight,
  )
  menu.value = { ...menu.value, ...pos }
}

function onPointerDown(event: PointerEvent) {
  if (!menu.value) return
  const target = event.target as Element | null
  if (target?.closest('.text-context-menu')) return
  close()
}

function onKeyDown(event: KeyboardEvent) {
  if (!menu.value) return
  if (event.key === 'Escape') {
    event.preventDefault()
    event.stopImmediatePropagation()
    close()
  } else if (event.key === 'ArrowDown') {
    event.preventDefault()
    event.stopImmediatePropagation()
    moveHighlight(1)
  } else if (event.key === 'ArrowUp') {
    event.preventDefault()
    event.stopImmediatePropagation()
    moveHighlight(-1)
  } else if (event.key === 'Enter' && highlighted.value >= 0) {
    const item = items.value[highlighted.value]
    if (item && !item.disabled) {
      event.preventDefault()
      event.stopImmediatePropagation()
      invoke(item)
    }
  }
}

onMounted(() => {
  document.addEventListener('contextmenu', onContextMenu)
  window.addEventListener('pointerdown', onPointerDown, true)
  window.addEventListener('keydown', onKeyDown, true)
  window.addEventListener('blur', close)
  window.addEventListener('resize', close)
  window.addEventListener('scroll', close, true)
})
onBeforeUnmount(() => {
  document.removeEventListener('contextmenu', onContextMenu)
  window.removeEventListener('pointerdown', onPointerDown, true)
  window.removeEventListener('keydown', onKeyDown, true)
  window.removeEventListener('blur', close)
  window.removeEventListener('resize', close)
  window.removeEventListener('scroll', close, true)
})
</script>

<template>
  <Teleport to="body">
    <div
      v-if="menu"
      ref="menuEl"
      class="text-context-menu popup popup-surface"
      role="menu"
      :aria-label="t('文本编辑')"
      data-state="open"
      :style="{ left: menu.left + 'px', top: menu.top + 'px' }"
      @contextmenu.prevent.stop
    >
      <template v-for="(item, index) in items" :key="item.id">
        <div v-if="item.separatorBefore" class="separator" role="separator" />
        <button
          type="button"
          class="menu-item"
          role="menuitem"
          :disabled="item.disabled"
          :data-disabled="item.disabled ? '' : undefined"
          :data-highlighted="highlighted === index ? '' : undefined"
          @pointermove="highlighted = item.disabled ? -1 : index"
          @pointerleave="highlighted = -1"
          @mousedown.prevent
          @click="invoke(item)"
        >
          <component :is="item.icon" :size="15" aria-hidden="true" />
          <span class="item-label">{{ item.label }}</span>
          <span v-if="item.shortcut" class="shortcut" aria-hidden="true">{{ item.shortcut }}</span>
        </button>
      </template>
    </div>
  </Teleport>
</template>

<style scoped>
.text-context-menu {
  position: fixed;
  z-index: 250;
  pointer-events: auto;
  min-width: 164px;
  padding: 5px;
  display: flex;
  flex-direction: column;
  outline: none;
  --popup-scale: 0.96;
  transform-origin: top left;
}
.separator {
  height: 0;
  margin: 4px 10px;
  border-top: 1px solid var(--group-divider);
}
.menu-item {
  width: 100%;
  text-align: left;
  color: var(--ink);
}
.menu-item:not([data-disabled]) :deep(svg) {
  color: var(--label);
}
.item-label {
  flex: 1;
  min-width: 0;
}
.shortcut {
  margin-inline-start: auto;
  padding-inline-start: 16px;
  font-size: 12px;
  color: var(--muted);
}
.menu-item[data-disabled] {
  color: var(--muted);
  opacity: 0.55;
  cursor: default;
}
</style>
