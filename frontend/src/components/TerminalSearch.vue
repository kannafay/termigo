<script setup lang="ts">
import { t } from '../i18n.ts'
import { matchShortcut } from '../shortcuts'
import { computed, nextTick, onBeforeUnmount, onMounted, shallowRef, useTemplateRef, watch } from 'vue'
import { CaseSensitive, ChevronDown, ChevronUp, Search, X } from 'lucide-vue-next'
import { SearchAddon } from '@xterm/addon-search'
import type { Terminal } from '@xterm/xterm'
import { activeTheme } from '../appearance'
import { searchColors } from '../terminal/palette'
import AppTooltip from './ui/AppTooltip.vue'

const { terminal } = defineProps<{ terminal: Terminal }>()
const emit = defineEmits<{ close: [] }>()
const input = useTemplateRef('input')
const box = useTemplateRef('box')
const bottom = shallowRef(false)
const selected = terminal.getSelection()
const query = shallowRef(selected.length <= 256 && !/[\r\n]/.test(selected) ? selected : '')
const matchCase = shallowRef(false)
const limit = 1000
const addon = new SearchAddon({ highlightLimit: limit })
const results = shallowRef({ resultIndex: -1, resultCount: 0 })
const count = computed(() => {
  if (!query.value) return ''
  const { resultIndex, resultCount } = results.value
  if (!resultCount) return t('无结果')
  const total = resultCount >= limit ? `${limit}+` : resultCount
  return resultIndex < 0 ? total : `${resultIndex + 1} / ${total}`
})

function find(previous = false) {
  const options = { caseSensitive: matchCase.value, decorations: searchColors[activeTheme.value] }
  if (previous) addon.findPrevious(query.value, options)
  else addon.findNext(query.value, options)
}
function refresh() {
  addon.clearDecorations()
  find()
}
function focus() {
  input.value?.focus()
  input.value?.select()
}
// Only move the overlay if it covers the selected cells. Resizing the terminal
// to make room for search would cause a ConPTY repaint on every open and close.
function revealMatch() {
  const overlay = box.value?.getBoundingClientRect()
  if (!overlay) return
  const screen = terminal.element?.querySelector('.xterm-screen')?.getBoundingClientRect()
  const range = terminal.getSelectionPosition()
  if (!screen || !range) return
  const row = range.start.y - terminal.buffer.active.viewportY
  const rightCol = range.start.y === range.end.y ? range.end.x : terminal.cols
  const right = screen.left + (screen.width * rightCol) / terminal.cols
  const top = screen.top + (screen.height * row) / terminal.rows
  if (right > overlay.left && top < overlay.bottom && top + screen.height / terminal.rows > overlay.top)
    bottom.value = row < terminal.rows / 2
}
function navigate(event: KeyboardEvent) {
  if (event.isComposing) return
  if (event.key === 'Escape') emit('close')
  else if (matchShortcut(event, 'findOutput')) focus()
  else if (event.key === 'Enter' && event.target === input.value) find(event.shiftKey)
  else return
  event.preventDefault()
  event.stopPropagation()
}
defineExpose({ focus })
onMounted(() => {
  terminal.loadAddon(addon)
  addon.onDidChangeResults((event) => {
    results.value = event
    if (event.resultCount) void nextTick(revealMatch)
  })
  if (query.value) refresh()
  focus()
})
watch([query, matchCase], refresh)
watch(activeTheme, (theme) => {
  if (!query.value) return
  // Rebuild the decorations starting at the current match, without advancing.
  addon.clearDecorations()
  addon.findPrevious(query.value, {
    incremental: true,
    caseSensitive: matchCase.value,
    decorations: searchColors[theme],
  })
})
onBeforeUnmount(() => {
  addon.dispose()
  if (query.value) terminal.clearSelection()
})
</script>

<template>
  <div
    ref="box"
    class="terminal-search popup popup-surface"
    :class="{ bottom }"
    data-state="open"
    role="search"
    :aria-label="t('搜索终端')"
    @keydown="navigate"
  >
    <div class="field input-group">
      <label>
        <Search :size="15" />
        <input
          ref="input"
          v-model="query"
          :placeholder="t('搜索终端')"
          :aria-label="t('搜索终端')"
          autocomplete="off"
          spellcheck="false"
        />
      </label>
      <AppTooltip :text="t('区分大小写')">
        <button
          class="icon-btn"
          :aria-label="t('区分大小写')"
          :aria-pressed="matchCase"
          @mousedown.prevent
          @click="matchCase = !matchCase"
        >
          <CaseSensitive :size="18" />
        </button>
      </AppTooltip>
    </div>
    <span class="count" role="status">{{ count }}</span>
    <AppTooltip :text="t('上一处 (Shift+Enter)')">
      <button
        class="icon-btn"
        :aria-label="t('上一处')"
        :disabled="!query || !results.resultCount"
        @mousedown.prevent
        @click="find(true)"
      >
        <ChevronUp />
      </button>
    </AppTooltip>
    <AppTooltip :text="t('下一处 (Enter)')">
      <button
        class="icon-btn"
        :aria-label="t('下一处')"
        :disabled="!query || !results.resultCount"
        @mousedown.prevent
        @click="find()"
      >
        <ChevronDown />
      </button>
    </AppTooltip>
    <AppTooltip :text="t('关闭搜索 (Esc)')">
      <button class="icon-btn" :aria-label="t('关闭搜索')" @click="emit('close')"><X /></button>
    </AppTooltip>
  </div>
</template>

<style scoped>
.terminal-search {
  position: absolute;
  top: 10px;
  right: var(--scrollbar-space);
  width: min(368px, 100% - 2 * var(--scrollbar-space));
  display: flex;
  align-items: center;
  padding: 6px;
  gap: 2px;
  --popup-scale: 0.98;
  transform-origin: top right;
}
.terminal-search.bottom {
  top: auto;
  bottom: 0;
  transform-origin: bottom right;
}
.field {
  flex: 1;
  min-width: 0;
  display: flex;
  align-items: center;
  height: var(--control-height);
  padding: 0 3px 0 10px;
  gap: 6px;
  background: var(--field-surface);
  border: 1px solid var(--input-border);
  border-radius: var(--control-radius);
  color: var(--muted);
}
.field:focus-within {
  border-color: var(--accent);
  box-shadow: var(--focus-ring);
}
input {
  color: var(--ink);
  font-size: 13px;
}
button[aria-pressed='true'] {
  background: var(--accent-soft);
  color: var(--accent);
}
.count {
  min-width: 52px;
  padding: 0 4px;
  text-align: center;
  font-size: 12px;
  font-variant-numeric: tabular-nums;
  color: var(--label);
}
@container (width < 320px) {
  .terminal-search {
    flex-wrap: wrap;
    justify-content: end;
    gap: 2px 0;
    --icon-button-size: 24px;
  }
  .field {
    flex-basis: 100%;
  }
  .count {
    min-width: 0;
    font-size: 11px;
    padding: 0;
    margin-right: auto;
  }
}
@container (width < 185px) {
  .terminal-search {
    right: 6px;
    width: calc(100% - 12px);
    padding: 4px;
  }
  .field {
    height: 30px;
    padding-left: 6px;
  }
  .field label > svg {
    display: none;
  }
}
</style>
