<script setup lang="ts">
import { t } from '../i18n.ts'
import { computed, nextTick, shallowRef, useTemplateRef } from 'vue'
import { RotateCcw, Search, X } from 'lucide-vue-next'
import {
  binding,
  commandIds,
  commands,
  eventChord,
  formatChord,
  resetBindings,
  setBinding,
  shortcutLabel,
  type ShortcutId,
} from '../shortcuts'
import AppTooltip from './ui/AppTooltip.vue'
import ConfirmDialog from './ui/ConfirmDialog.vue'
import ScrollArea from './ui/ScrollArea.vue'

const query = shallowRef('')
const search = useTemplateRef('search')
const recording = shallowRef<ShortcutId>()
const issue = shallowRef<{ id?: ShortcutId; text: string }>()
const confirm = shallowRef(false)
const modified = computed(() => commandIds.filter((id) => binding(id) !== commands[id].key))
const scopes = [...new Set(commandIds.map((id) => commands[id].scope))]
const sections = computed(() => {
  const needle = query.value.toLowerCase().replace(/[+\s]/g, '')
  return scopes.map((scope) => ({
    scope,
    ids: commandIds.filter((id) => {
      const item = commands[id]
      if (item.scope !== scope) return false
      const text = [t(scope), item.label, binding(id), shortcutLabel(id)].join(' ')
      return text.toLowerCase().replace(/[+\s]/g, '').includes(needle)
    }),
  })).filter((section) => section.ids.length)
})

function listen(id?: ShortcutId) {
  recording.value = id
  issue.value = undefined
}
function record(id: ShortcutId, e: KeyboardEvent) {
  if (recording.value !== id || e.isComposing || e.key === 'Tab') return
  e.stopPropagation()
  e.preventDefault()
  if (e.repeat || ['Control', 'Shift', 'Alt', 'Meta'].includes(e.key)) return
  if (e.key === 'Escape') return listen()
  if (e.key === 'Backspace') return change(id, '')
  const chord = eventChord(e)
  if (chord) change(id, chord)
  else issue.value = { id, text: t('不支持这个按键') }
}
function filterBy(value: string) {
  query.value = value
  void nextTick(() => {
    search.value?.focus({ preventScroll: true })
    search.value?.select()
  })
}

function change(id: ShortcutId, chord: string, reset?: MouseEvent) {
  const error = setBinding(id, chord)
  if (error) {
    issue.value = { id, text: error }
    return
  }
  listen()
  // Follow the edited command only when the old shortcut was its last match.
  if (!sections.value.some(({ ids }) => ids.includes(id))) {
    filterBy(shortcutLabel(id) || commands[id].label)
  } else if (reset?.currentTarget instanceof HTMLElement) {
    reset.currentTarget.closest('.command')?.querySelector<HTMLButtonElement>('.binding')?.focus()
  }
}
function resetAll() {
  confirm.value = false
  const error = resetBindings()
  issue.value = error ? { text: error } : undefined
  if (!error) filterBy(sections.value.length ? query.value : '')
}
</script>

<template>
  <div class="shortcut-settings">
    <div class="toolbar">
      <div class="field input-group">
        <label>
          <Search :size="15" />
          <input
            ref="search"
            v-model="query"
            :aria-label="t('搜索操作或按键')"
            :placeholder="t('搜索操作或按键')"
            spellcheck="false"
            @keydown.esc="query && ($event.preventDefault(), query = '')"
          />
        </label>
        <button v-if="query" class="icon-btn" :aria-label="t('清除快捷键搜索')" @click="filterBy('')"><X :size="14" /></button>
      </div>
      <button class="text-action" :disabled="!modified.length" @click="confirm = true">
        <RotateCcw :size="14" />{{ t('全部重置') }}
      </button>
    </div>
    <p v-if="issue && !issue.id" class="warning" role="alert">{{ issue.text }}</p>
    <ScrollArea class="commands" fade padding="14px 24px 24px">
      <p v-if="!sections.length" class="empty" role="status">{{ t('未找到匹配的快捷键') }}</p>
      <section v-for="{ scope, ids } in sections" :key="scope">
        <h3>{{ t(scope) }}</h3>
        <div class="pref-card">
          <div v-for="id in ids" :key="id" class="command">
            <span class="command-label truncate">{{ commands[id].label }}</span>
            <span class="help" role="status">
              <span v-if="issue?.id === id" class="warning">{{ issue.text }}</span>
              <span v-else-if="recording === id">{{ t('Esc 取消 · Backspace 清除') }}</span>
            </span>
            <AppTooltip
              v-if="modified.includes(id)"
              :text="t('恢复默认{0}', commands[id].key ? ' · ' + formatChord(commands[id].key) : '')"
            >
              <button
                class="icon-btn"
                :aria-label="t('重置{0}快捷键', commands[id].label)"
                @click="change(id, commands[id].key, $event)"
                @blur="issue?.id === id && listen()"
              ><RotateCcw :size="14" /></button>
            </AppTooltip>
            <button
              class="binding"
              :class="{ listening: recording === id }"
              :aria-label="t('修改{0}快捷键', commands[id].label)"
              :aria-pressed="recording === id"
              @click="listen(recording === id ? undefined : id)"
              @keydown="record(id, $event)"
              @blur="recording === id && listen()"
            >
              <span v-if="recording === id">{{ t('按下组合键') }}</span>
              <kbd v-else-if="binding(id)">{{ shortcutLabel(id) }}</kbd>
              <span v-else>{{ t('未设置') }}</span>
            </button>
          </div>
        </div>
      </section>
    </ScrollArea>
    <ConfirmDialog
      :open="confirm"
      :title="t('重置全部快捷键？')"
      :icon="RotateCcw"
      :description="t('将恢复 {0} 项自定义快捷键的默认设置。', modified.length)"
      primary
      :confirm-label="t('重置')"
      @confirm="resetAll"
      @close="confirm = false"
    />
  </div>
</template>

<style scoped>
.shortcut-settings {
  height: 100%;
  min-height: 0;
  display: flex;
  flex-direction: column;
}
.toolbar {
  flex: none;
  padding: 10px 24px 2px;
}
.commands {
  flex: 1;
  min-height: 0;
}
.toolbar,
.field,
.command {
  display: flex;
  align-items: center;
  gap: 8px;
}
.field {
  flex: 1;
  min-width: 0;
  height: var(--control-height-sm);
  padding: 0 4px 0 10px;
  background: var(--field-surface);
  border: 1px solid var(--input-border);
  border-radius: var(--control-radius-sm);
  color: var(--muted);
}
.field:focus-within {
  border-color: var(--accent);
  box-shadow: var(--focus-ring);
}
.field input {
  color: var(--ink);
  font-size: 13px;
}
.toolbar .text-action {
  height: var(--control-height-sm);
  padding-inline: 10px;
  border: 1px solid var(--input-border);
  border-radius: var(--control-radius-sm);
  background: var(--field-surface);
  font-size: 13px;
  color: var(--ink);
}
.toolbar .text-action:enabled:hover {
  background: var(--field-hover);
  border-color: var(--input-border-hover);
}
.binding:hover {
  background: var(--hover);
  color: var(--ink);
}
section + section {
  margin-top: 18px;
}
h3 {
  padding-inline: 14px;
  color: var(--muted);
  font-size: 12px;
  font-weight: 500;
  line-height: 1.3;
  margin-bottom: 6px;
}
.pref-card {
  border-radius: 10px;
  background: var(--group-surface);
  overflow: hidden;
}
.command {
  position: relative;
  min-height: 44px;
  min-width: 0;
  padding: 4px 10px 4px 14px;
  font-size: 13.5px;
}
.command:hover {
  background: var(--hover);
}
.command-label {
  min-width: 0;
  color: var(--ink);
}
.command + .command::before {
  content: '';
  position: absolute;
  top: 0;
  left: 14px;
  right: 14px;
  height: 0;
  border-top: 1px solid var(--group-divider);
  pointer-events: none;
}
.binding {
  flex-shrink: 0;
  color: var(--muted);
  padding: 4px 7px;
  min-height: 30px;
  min-width: 66px;
  border-radius: 6px;
  text-align: right;
}
.binding:hover kbd,
.binding:focus-visible kbd {
  color: var(--ink);
}
.binding.listening {
  color: var(--accent);
  background: var(--accent-soft);
  box-shadow: 0 0 0 1px var(--accent);
}
.help,
.empty {
  color: var(--muted);
  font-size: 12px;
}
.help {
  flex: 1;
  text-align: right;
  line-height: 16px;
}
.empty {
  padding: 32px 0;
  text-align: center;
}
</style>
