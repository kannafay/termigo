<script setup lang="ts">
import { t } from '../../i18n.ts'
import { computed, nextTick, useTemplateRef, watch } from 'vue'
import {
  ALargeSmall,
  CaseSensitive,
  ChevronDown,
  ChevronRight,
  ChevronUp,
  Regex,
  Replace,
  ReplaceAll,
  Search,
  TextSelect,
  WholeWord,
  X,
} from 'lucide-vue-next'
import type { EditorFindActions, EditorFindState } from '../../editor/monaco'
import AppTooltip from './AppTooltip.vue'

const props = defineProps<{
  state: EditorFindState
  actions: EditorFindActions
  readOnly: boolean
  focusRequest: { target: 'find' | 'replace'; seq: number } | null
}>()

const findInput = useTemplateRef('findInput')
const replaceInput = useTemplateRef('replaceInput')

const regexInvalid = computed(() => {
  if (!props.state.regex || !props.state.query) return false
  try {
    new RegExp(props.state.query)
    return false
  } catch {
    return true
  }
})

const countText = computed(() => {
  if (!props.state.query) return ''
  if (regexInvalid.value) return t('正则无效')
  const { matchIndex, matchCount } = props.state
  if (!matchCount) return t('无结果')
  const total = matchCount >= 19999 ? '19999+' : String(matchCount)
  return matchIndex > 0 ? `${matchIndex} / ${total}` : total
})

const noResults = computed(() => !!props.state.query && (regexInvalid.value || props.state.matchCount === 0))

function focusInput(target: 'find' | 'replace') {
  void nextTick(() => {
    const el = target === 'replace' && !props.readOnly ? replaceInput.value : findInput.value
    el?.focus({ preventScroll: true })
    el?.select()
  })
}

watch(
  () => props.focusRequest,
  (req) => {
    if (req && props.state.open) focusInput(req.target)
  },
  { immediate: true },
)

function onQueryInput(event: Event) {
  props.actions.setQuery((event.target as HTMLInputElement).value)
}

function onReplaceInput(event: Event) {
  props.actions.setReplace((event.target as HTMLInputElement).value)
}

function toggleReplaceRow() {
  if (props.readOnly) return
  const next = !props.state.replaceOpen
  props.actions.setReplaceOpen(next)
  if (next) focusInput('replace')
}

function onKeydown(event: KeyboardEvent) {
  if (event.isComposing) return
  const mod = event.ctrlKey || event.metaKey
  if (event.key === 'Escape') {
    event.preventDefault()
    event.stopPropagation()
    props.actions.close()
    return
  }
  if (mod && !event.altKey && !event.shiftKey) {
    const lower = event.key.toLowerCase()
    if (lower === 'f') {
      event.preventDefault()
      event.stopPropagation()
      focusInput('find')
      return
    }
    if (lower === 'h' && !props.readOnly) {
      event.preventDefault()
      event.stopPropagation()
      props.actions.setReplaceOpen(true)
      focusInput('replace')
      return
    }
  }
  if (event.altKey && !mod) {
    const lower = event.key.toLowerCase()
    if (lower === 'c') {
      event.preventDefault()
      props.actions.toggleMatchCase()
      return
    }
    if (lower === 'w') {
      event.preventDefault()
      props.actions.toggleWholeWord()
      return
    }
    if (lower === 'r') {
      event.preventDefault()
      props.actions.toggleRegex()
      return
    }
    if (lower === 'l') {
      event.preventDefault()
      props.actions.toggleInSelection()
      return
    }
    if (lower === 'p' && !props.readOnly) {
      event.preventDefault()
      props.actions.togglePreserveCase()
      return
    }
  }
  if (event.key === 'F3') {
    event.preventDefault()
    event.stopPropagation()
    if (event.shiftKey) props.actions.prev()
    else props.actions.next()
    return
  }
  if (event.key === 'Enter') {
    if (event.target === findInput.value) {
      event.preventDefault()
      event.stopPropagation()
      if (event.shiftKey) props.actions.prev()
      else props.actions.next()
    } else if (event.target === replaceInput.value && !props.readOnly) {
      event.preventDefault()
      event.stopPropagation()
      if (mod && event.altKey) props.actions.replaceAll()
      else props.actions.replaceOne()
    }
  }
}
</script>

<template>
  <div
    v-if="state.open"
    class="editor-search popup popup-surface"
    data-state="open"
    role="search"
    :aria-label="t('查找')"
    @keydown="onKeydown"
  >
    <div class="search-row">
      <AppTooltip v-if="!readOnly" :text="t('切换替换')" side="bottom">
        <button
          type="button"
          class="icon-btn toggle-replace"
          :class="{ expanded: state.replaceOpen }"
          :aria-label="t('切换替换')"
          :aria-expanded="state.replaceOpen"
          @mousedown.prevent
          @click="toggleReplaceRow"
        >
          <ChevronRight :size="14" />
        </button>
      </AppTooltip>

      <div class="field input-group" :data-invalid="regexInvalid || undefined">
        <label>
          <Search :size="14" />
          <input
            ref="findInput"
            :value="state.query"
            :placeholder="t('查找')"
            :aria-label="t('查找')"
            autocomplete="off"
            spellcheck="false"
            @input="onQueryInput"
          />
        </label>
        <div class="inline-toggles">
          <AppTooltip :text="`${t('区分大小写')} (Alt+C)`" side="bottom">
            <button
              type="button"
              class="icon-btn option-btn"
              :aria-label="t('区分大小写')"
              :aria-pressed="state.matchCase"
              @mousedown.prevent
              @click="actions.toggleMatchCase()"
            >
              <CaseSensitive :size="15" />
            </button>
          </AppTooltip>
          <AppTooltip :text="`${t('全字匹配')} (Alt+W)`" side="bottom">
            <button
              type="button"
              class="icon-btn option-btn"
              :aria-label="t('全字匹配')"
              :aria-pressed="state.wholeWord"
              @mousedown.prevent
              @click="actions.toggleWholeWord()"
            >
              <WholeWord :size="15" />
            </button>
          </AppTooltip>
          <AppTooltip :text="`${t('正则表达式')} (Alt+R)`" side="bottom">
            <button
              type="button"
              class="icon-btn option-btn"
              :aria-label="t('正则表达式')"
              :aria-pressed="state.regex"
              @mousedown.prevent
              @click="actions.toggleRegex()"
            >
              <Regex :size="14" />
            </button>
          </AppTooltip>
        </div>
      </div>

      <span class="count" :class="{ empty: noResults }" role="status">{{ countText }}</span>

      <div class="row-actions">
        <AppTooltip :text="t('上一处 (Shift+Enter)')" side="bottom">
          <button
            type="button"
            class="icon-btn"
            :aria-label="t('上一处')"
            :disabled="!state.query || !state.matchCount"
            @mousedown.prevent
            @click="actions.prev()"
          >
            <ChevronUp :size="15" />
          </button>
        </AppTooltip>
        <AppTooltip :text="t('下一处 (Enter)')" side="bottom">
          <button
            type="button"
            class="icon-btn"
            :aria-label="t('下一处')"
            :disabled="!state.query || !state.matchCount"
            @mousedown.prevent
            @click="actions.next()"
          >
            <ChevronDown :size="15" />
          </button>
        </AppTooltip>
        <AppTooltip :text="`${t('在选定内容中查找')} (Alt+L)`" side="bottom">
          <button
            type="button"
            class="icon-btn"
            :aria-label="t('在选定内容中查找')"
            :aria-pressed="state.inSelection"
            @mousedown.prevent
            @click="actions.toggleInSelection()"
          >
            <TextSelect :size="14" />
          </button>
        </AppTooltip>
        <AppTooltip :text="`${t('关闭')} (Esc)`" side="bottom">
          <button type="button" class="icon-btn" :aria-label="t('关闭')" @click="actions.close()">
            <X :size="15" />
          </button>
        </AppTooltip>
      </div>
    </div>

    <div v-if="state.replaceOpen && !readOnly" class="search-row replace-row">
      <span class="toggle-spacer" aria-hidden="true" />
      <div class="field input-group">
        <label>
          <Replace :size="13.5" />
          <input
            ref="replaceInput"
            :value="state.replace"
            :placeholder="t('替换')"
            :aria-label="t('替换')"
            autocomplete="off"
            spellcheck="false"
            @input="onReplaceInput"
          />
        </label>
        <div class="inline-toggles">
          <AppTooltip :text="`${t('保留大小写')} (Alt+P)`" side="bottom">
            <button
              type="button"
              class="icon-btn option-btn"
              :aria-label="t('保留大小写')"
              :aria-pressed="state.preserveCase"
              @mousedown.prevent
              @click="actions.togglePreserveCase()"
            >
              <ALargeSmall :size="15" />
            </button>
          </AppTooltip>
        </div>
      </div>

      <div class="row-actions replace-actions">
        <AppTooltip :text="`${t('替换')} (Enter)`" side="bottom">
          <button
            type="button"
            class="icon-btn"
            :aria-label="t('替换')"
            :disabled="!state.query || !state.matchCount"
            @mousedown.prevent
            @click="actions.replaceOne()"
          >
            <Replace :size="14" />
          </button>
        </AppTooltip>
        <AppTooltip :text="`${t('全部替换')} (Ctrl+Alt+Enter)`" side="bottom">
          <button
            type="button"
            class="icon-btn"
            :aria-label="t('全部替换')"
            :disabled="!state.query || !state.matchCount"
            @mousedown.prevent
            @click="actions.replaceAll()"
          >
            <ReplaceAll :size="14" />
          </button>
        </AppTooltip>
      </div>
    </div>
  </div>
</template>

<style scoped>
.editor-search {
  position: absolute;
  top: 10px;
  right: var(--scrollbar-space);
  z-index: 35;
  width: min(444px, calc(100% - 2 * var(--scrollbar-space)));
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 6px;
  --popup-scale: 0.98;
  transform-origin: top right;
}
.search-row {
  display: flex;
  align-items: center;
  gap: 4px;
  min-width: 0;
}
.toggle-replace,
.toggle-spacer {
  flex: none;
  width: 24px;
  height: 24px;
}
.toggle-replace > svg {
  transition: transform 140ms var(--ease);
}
.toggle-replace.expanded > svg {
  transform: rotate(90deg);
}
.field {
  flex: 1;
  min-width: 0;
  display: flex;
  align-items: center;
  height: var(--control-height-sm);
  padding: 0 3px 0 9px;
  gap: 6px;
  background: var(--field-surface);
  border: 1px solid var(--input-border);
  border-radius: var(--control-radius-sm);
  color: var(--muted);
}
.field:focus-within {
  border-color: var(--accent);
  box-shadow: var(--focus-ring);
}
.field[data-invalid] {
  border-color: var(--error);
  box-shadow: 0 0 0 1px var(--error);
}
input {
  color: var(--ink);
  font: 13px/1.4 var(--font);
}
.inline-toggles,
.row-actions {
  display: inline-flex;
  align-items: center;
  gap: 1px;
  flex: none;
}
.editor-search .icon-btn {
  width: 26px;
  height: 26px;
  border-radius: 6px;
}
.editor-search .option-btn {
  width: 24px;
  height: 24px;
  border-radius: 5px;
}
.editor-search button[aria-pressed='true'] {
  background: var(--accent-soft);
  color: var(--accent);
}
.count {
  flex: none;
  min-width: 48px;
  padding: 0 4px;
  text-align: center;
  font-size: 12px;
  font-variant-numeric: tabular-nums;
  color: var(--label);
  white-space: nowrap;
}
.count.empty {
  color: var(--error);
}
.replace-actions {
  min-width: calc(48px + 4 * 26px + 3px + 4px);
  justify-content: flex-start;
  padding-inline-start: 2px;
}
@media (max-width: 520px) {
  .editor-search {
    right: 8px;
    width: calc(100% - 16px);
  }
  .replace-actions {
    min-width: auto;
  }
}
</style>
