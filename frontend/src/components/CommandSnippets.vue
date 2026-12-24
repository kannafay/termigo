<script setup lang="ts">
import { t } from '../i18n.ts'
import { computed, nextTick, shallowRef, useId, useTemplateRef, watch } from 'vue'
import {
  CornerDownLeft,
  Folder,
  Pencil,
  Play,
  Plus,
  Search,
  SquareTerminal,
  TextCursorInput,
  Trash2,
  X,
} from 'lucide-vue-next'
import { useLocalList } from '../composables/useLocalList'
import {
  commandPreview,
  filterSnippets,
  normalizeCommand,
  prepareSnippetInput,
  snippetGroups,
  ungroupedFilter,
  validCommand,
  validGroup,
  validSnippet,
  type Snippet,
} from '../terminal/snippets'
import AppCheckbox from './ui/AppCheckbox.vue'
import AppCombobox from './ui/AppCombobox.vue'
import AppDialog from './ui/AppDialog.vue'
import AppTooltip from './ui/AppTooltip.vue'
import ConfirmDialog from './ui/ConfirmDialog.vue'
import ScrollArea from './ui/ScrollArea.vue'

const props = defineProps<{ open: boolean }>()
const emit = defineEmits<{ close: []; insert: [text: string, execute: boolean] }>()
const { entries, error, load, save } = useLocalList('terminalSnippets', '命令片段', validSnippet)
const editing = shallowRef<Snippet | null>()
const removing = shallowRef<Snippet>()
const confirming = shallowRef(false)
const name = shallowRef('')
const group = shallowRef('')
const command = shallowRef('')
const autoRun = shallowRef(false)
const query = shallowRef('')
const activeGroup = shallowRef('')
const activeIndex = shallowRef(0)
const nameField = useTemplateRef('nameField')
const commandField = useTemplateRef('commandField')
const searchField = useTemplateRef('searchField')
const listEl = useTemplateRef('listEl')
const issue = shallowRef('')
const issueId = useId()
const invalid = shallowRef<'name' | 'group' | 'command'>()

const groups = computed(() => snippetGroups(entries.value))
const hasUngrouped = computed(() => entries.value.some((item) => !item.group?.trim()))
const visible = computed(() => filterSnippets(entries.value, query.value, activeGroup.value))
const previews = computed(() =>
  visible.value.map((item) => ({
    item,
    preview: commandPreview(item.command),
  })),
)

watch([visible], ([items]) => {
  if (!items.length) activeIndex.value = 0
  else if (activeIndex.value >= items.length) activeIndex.value = items.length - 1
})

watch(groups, (list) => {
  if (activeGroup.value && activeGroup.value !== ungroupedFilter && !list.includes(activeGroup.value)) {
    activeGroup.value = ''
  }
})

function edit(item: Snippet | null) {
  editing.value = item
  name.value = item?.name ?? ''
  group.value = item?.group ?? (activeGroup.value && activeGroup.value !== ungroupedFilter ? activeGroup.value : '')
  command.value = item ? normalizeCommand(item.command) : ''
  autoRun.value = !!item?.autoRun
  error.value = issue.value = ''
  invalid.value = undefined
  void nextTick(() => nameField.value?.focus())
}

function read() {
  editing.value = undefined
  removing.value = undefined
  query.value = ''
  activeIndex.value = 0
  if (load() && !entries.value.length) edit(null)
  else void nextTick(() => searchField.value?.focus())
}

watch(
  () => props.open,
  (open) => {
    if (open) read()
    else confirming.value = false
  },
)

function reject(field: 'name' | 'group' | 'command', text: string) {
  invalid.value = field
  issue.value = text
  if (field === 'name') nameField.value?.focus()
  else if (field === 'command') commandField.value?.focus()
}

function checkPaste(event: ClipboardEvent) {
  const text = event.clipboardData?.getData('text/plain')
  if (text && !validCommand(text)) {
    event.preventDefault()
    reject('command', t('命令中包含不支持的控制字符'))
  }
}

function back() {
  if (!entries.value.length) return emit('close')
  editing.value = undefined
  error.value = ''
  void nextTick(() => searchField.value?.focus())
}

function submit() {
  const trimmedName = name.value.trim()
  const trimmedGroup = group.value.trim()
  const normalized = normalizeCommand(command.value)
  if (!trimmedName) return reject('name', t('请输入片段名称'))
  if ([...trimmedName].length > 80 || /\p{Cc}/u.test(trimmedName))
    return reject('name', t('片段名称不能超过 80 个字符且不能包含控制字符'))
  if (entries.value.some((entry) => entry !== editing.value && entry.name === trimmedName))
    return reject('name', t('片段名称已存在'))
  if (!validGroup(trimmedGroup))
    return reject('group', t('分组名称不能超过 40 个字符且不能包含控制字符'))
  if (!validCommand(normalized)) return reject('command', t('请输入命令或脚本，且不要包含控制字符'))
  const item: Snippet = {
    name: trimmedName,
    command: normalized,
    ...(trimmedGroup ? { group: trimmedGroup } : {}),
    ...(autoRun.value ? { autoRun: true } : {}),
  }
  const next = editing.value
    ? entries.value.map((entry) => (entry === editing.value ? item : entry))
    : [item, ...entries.value]
  if (save(next)) back()
}

function confirm(item: Snippet) {
  removing.value = item
  confirming.value = true
}

function remove() {
  const item = removing.value
  confirming.value = false
  if (save(entries.value.filter((entry) => entry !== item))) {
    if (!entries.value.length) edit(null)
    else void nextTick(() => searchField.value?.focus())
  }
}

function apply(item: Snippet, execute = !!item.autoRun) {
  emit('insert', prepareSnippetInput(item.command, execute), execute)
}

function scrollActiveIntoView() {
  void nextTick(() => {
    listEl.value?.querySelector<HTMLElement>('.snippet.active')?.scrollIntoView({ block: 'nearest' })
  })
}

function onSearchKeydown(event: KeyboardEvent) {
  if (event.isComposing) return
  if (event.key === 'Escape' && query.value) {
    event.preventDefault()
    event.stopPropagation()
    query.value = ''
    return
  }
  const items = visible.value
  if (!items.length) return
  if (event.key === 'ArrowDown') {
    event.preventDefault()
    activeIndex.value = (activeIndex.value + 1) % items.length
    scrollActiveIntoView()
  } else if (event.key === 'ArrowUp') {
    event.preventDefault()
    activeIndex.value = (activeIndex.value - 1 + items.length) % items.length
    scrollActiveIntoView()
  } else if (event.key === 'Enter') {
    event.preventDefault()
    const item = items[activeIndex.value] ?? items[0]
    if (item) apply(item, event.shiftKey ? !item.autoRun : !!item.autoRun)
  }
}
</script>

<template>
  <AppDialog
    :open="open"
    :title="editing === undefined ? t('命令片段') : editing ? t('编辑命令片段') : t('新建命令片段')"
    :icon="SquareTerminal"
    :width="580"
    :error="error"
    @close="emit('close')"
  >
    <form
      v-if="editing !== undefined"
      class="form"
      autocomplete="off"
      @submit.prevent="submit"
      @input="issue = ''"
    >
      <label>
        {{ t('名称') }}
        <input
          ref="nameField"
          v-model="name"
          data-autofocus
          maxlength="80"
          :placeholder="t('片段名称')"
          :aria-invalid="!!issue && invalid === 'name'"
          :aria-describedby="issue && invalid === 'name' ? issueId : undefined"
        />
      </label>
      <AppCombobox
        v-model="group"
        :label="t('分组')"
        :placeholder="t('未分组')"
        :empty-label="t('未分组')"
        :items="groups"
        :maxlength="40"
        :icon="Folder"
      />
      <label>
        {{ t('命令') }}
        <textarea
          ref="commandField"
          v-model="command"
          class="command-area"
          rows="4"
          spellcheck="false"
          :placeholder="t('输入单行命令或多行脚本')"
          :aria-invalid="!!issue && invalid === 'command'"
          :aria-describedby="issue && invalid === 'command' ? issueId : undefined"
          @paste="checkPaste"
        />
      </label>
      <div class="auto-run-row">
        <AppCheckbox v-model="autoRun">{{ t('插入后自动回车执行') }}</AppCheckbox>
      </div>
      <p v-if="issue" :id="issueId" class="warning" role="alert">{{ issue }}</p>
      <small v-else class="hint">{{ t('片段以明文保存在本地，请勿填写密码或密钥。') }}</small>
      <div class="actions">
        <button type="button" class="button" @click="back">{{ t('取消') }}</button>
        <button class="button primary" type="submit">{{ t('保存') }}</button>
      </div>
    </form>
    <div v-else-if="entries.length" class="palette">
      <div class="search-field input-group">
        <label>
          <Search :size="15" />
          <input
            ref="searchField"
            v-model="query"
            data-autofocus
            :placeholder="t('搜索片段名称、分组或命令')"
            :aria-label="t('搜索片段名称、分组或命令')"
            autocomplete="off"
            spellcheck="false"
            @keydown="onSearchKeydown"
          />
        </label>
        <AppTooltip v-if="query" :text="t('清除搜索')">
          <button
            type="button"
            class="icon-btn"
            :aria-label="t('清除搜索')"
            @click="(query = ''), searchField?.focus()"
          >
            <X :size="14" />
          </button>
        </AppTooltip>
      </div>
      <div v-if="groups.length" class="group-bar" role="tablist" :aria-label="t('分组')">
        <button
          type="button"
          role="tab"
          class="group-pill"
          :aria-selected="activeGroup === ''"
          @click="activeGroup = ''"
        >
          {{ t('全部') }}
        </button>
        <button
          v-for="name in groups"
          :key="name"
          type="button"
          role="tab"
          class="group-pill"
          :aria-selected="activeGroup === name"
          @click="activeGroup = name"
        >
          {{ name }}
        </button>
        <button
          v-if="hasUngrouped"
          type="button"
          role="tab"
          class="group-pill"
          :aria-selected="activeGroup === ungroupedFilter"
          @click="activeGroup = ungroupedFilter"
        >
          {{ t('未分组') }}
        </button>
      </div>
      <ScrollArea v-if="previews.length" class="snippet-scroll" fade padding="2px">
        <div ref="listEl" class="snippet-list">
          <div
            v-for="({ item, preview }, index) in previews"
            :key="item.name"
            class="snippet"
            :class="{ active: index === activeIndex }"
            @pointerenter="activeIndex = index"
          >
            <AppTooltip :text="item.command" side="right">
              <button
                type="button"
                class="insert"
                :aria-label="item.autoRun ? t('执行 {0}', item.name) : t('插入 {0}', item.name)"
                @click="apply(item)"
              >
                <span class="snippet-head">
                  <span class="snippet-name truncate">{{ item.name }}</span>
                  <span v-if="item.group" class="tag truncate">{{ item.group }}</span>
                  <span v-if="preview.extraLines" class="tag">{{ t('+{0} 行', preview.extraLines) }}</span>
                  <CornerDownLeft v-if="item.autoRun" class="autorun-icon" :size="13" aria-hidden="true" />
                </span>
                <code class="snippet-code truncate">{{ preview.firstLine }}</code>
              </button>
            </AppTooltip>
            <AppTooltip :text="item.autoRun ? t('仅填入，不执行') : t('立即执行')">
              <button
                type="button"
                class="icon-btn"
                :aria-label="item.autoRun ? t('插入 {0}', item.name) : t('执行 {0}', item.name)"
                @click="apply(item, !item.autoRun)"
              >
                <TextCursorInput v-if="item.autoRun" :size="15" />
                <Play v-else :size="14" />
              </button>
            </AppTooltip>
            <AppTooltip :text="t('编辑')">
              <button type="button" class="icon-btn" :aria-label="t('编辑 {0}', item.name)" @click="edit(item)">
                <Pencil />
              </button>
            </AppTooltip>
            <AppTooltip :text="t('删除')">
              <button type="button" class="icon-btn remove" :aria-label="t('删除 {0}', item.name)" @click="confirm(item)">
                <Trash2 />
              </button>
            </AppTooltip>
          </div>
        </div>
      </ScrollArea>
      <p v-else class="empty" role="status">{{ t('未找到匹配的命令片段') }}</p>
      <div class="actions palette-actions">
        <small class="palette-hint">{{ t('Enter 触发，Shift+Enter 切换是否自动执行') }}</small>
        <button type="button" class="button primary" @click="edit(null)"><Plus />{{ t('新建片段') }}</button>
      </div>
    </div>
    <button v-else type="button" class="button" @click="read">{{ t('重试') }}</button>
  </AppDialog>
  <ConfirmDialog
    :open="confirming"
    :icon="Trash2"
    :title="t('删除命令片段')"
    :description="t('删除「{0}」？', removing?.name)"
    :confirm-label="t('删除')"
    @close="confirming = false"
    @confirm="remove"
  />
</template>

<style scoped>
.palette {
  display: grid;
  gap: 10px;
}
.search-field {
  display: flex;
  align-items: center;
  height: var(--control-height);
  padding: 0 4px 0 11px;
  gap: 8px;
  background: var(--field-surface);
  border: 1px solid var(--input-border);
  border-radius: var(--control-radius);
  color: var(--muted);
}
.search-field:focus-within {
  border-color: var(--accent);
  box-shadow: var(--focus-ring);
}
.search-field input {
  color: var(--ink);
  font-size: 13px;
}
.group-bar {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}
.group-pill {
  height: 26px;
  padding: 0 10px;
  border-radius: 6px;
  font-size: 12px;
  color: var(--muted);
  background: var(--field-surface);
  border: 1px solid var(--separator);
  max-width: 150px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.group-pill:hover {
  color: var(--ink);
  border-color: var(--input-border);
}
.group-pill[aria-selected='true'] {
  color: var(--accent);
  background: var(--accent-soft);
  border-color: color-mix(in srgb, var(--accent) 45%, transparent);
}
.snippet-scroll {
  max-height: min(320px, 46vh);
  border-radius: 10px;
  border: 1px solid var(--separator);
  background: var(--surface-card);
}
.snippet-list {
  display: grid;
  align-content: start;
  padding: 4px;
  gap: 2px;
}
.snippet {
  display: flex;
  align-items: center;
  gap: 2px;
  border-radius: 7px;
  padding-right: 6px;
}
.snippet:hover,
.snippet.active {
  background: var(--hover);
}
.snippet.active {
  box-shadow: inset 2px 0 var(--accent);
}
.insert {
  flex: 1;
  min-width: 0;
  display: grid;
  gap: 3px;
  padding: 8px 10px;
  border-radius: inherit;
  text-align: left;
}
.snippet-head {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
}
.snippet-name {
  font-size: 13px;
  font-weight: 500;
  color: var(--ink);
}
.tag {
  flex: none;
  max-width: 110px;
  padding: 0 6px;
  border-radius: 5px;
  font-size: 11px;
  line-height: 18px;
  color: var(--muted);
  background: var(--key-surface);
  border: 1px solid var(--separator);
}
.autorun-icon {
  flex: none;
  color: var(--accent);
}
.command-area {
  width: 100%;
  min-width: 0;
  min-height: 92px;
  max-height: 220px;
  resize: vertical;
  padding: 9px 12px;
  border: 1px solid var(--input-border);
  border-radius: var(--control-radius);
  background: var(--field-surface);
  color: var(--ink);
  font: 13px/1.5 var(--mono);
  user-select: text;
}
.command-area:hover:not(:focus, [aria-invalid='true']) {
  border-color: color-mix(in srgb, var(--input-border) 70%, var(--muted));
}
.command-area:focus {
  outline: none;
  border-color: var(--accent);
  box-shadow: var(--focus-ring);
}
.command-area[aria-invalid='true'] {
  border-color: var(--error);
}
.command-area[aria-invalid='true']:focus {
  box-shadow: 0 0 0 1px var(--error);
}
.auto-run-row {
  display: flex;
  align-items: center;
}
.snippet-code {
  font-family: var(--mono);
  color: var(--muted);
  font-size: 12px;
}
.hint,
.palette-hint {
  color: var(--muted);
  font-size: 12px;
}
.palette-actions {
  justify-content: space-between;
}
.empty {
  padding: 28px 0;
  text-align: center;
  color: var(--muted);
  font-size: 13px;
}
.remove:hover {
  color: var(--error);
  background: var(--danger-soft);
}
</style>
