<script setup lang="ts">
import { computed, shallowRef, watch, nextTick, useTemplateRef } from 'vue'
import { CaseSensitive, Replace, Search, Square, WholeWord } from 'lucide-vue-next'
import { Sessions } from '../desktop'
import { resultLimit, type Result, type Match } from '../editor/projectSearch'
import type { ProjectFiles } from '../composables/useProjectFiles'
import { useProjectSearch } from '../composables/useProjectSearch'
import AppTooltip from './ui/AppTooltip.vue'
import AppDialog from './ui/AppDialog.vue'
import AppCheckbox from './ui/AppCheckbox.vue'
import ConfirmDialog from './ui/ConfirmDialog.vue'
import ScrollArea from './ui/ScrollArea.vue'
import { useCoveredByDialog } from './ui/dialogLayer'
import ProjectMatches from './ProjectMatches.vue'

const { root, files, session, active } = defineProps<{
  root: string
  files: ProjectFiles
  session: string
  active?: boolean
}>()
const emit = defineEmits<{ reveal: []; edit: [id: number, text: string] }>()
const covered = useCoveredByDialog()
const visible = shallowRef(false)
const queryField = useTemplateRef('queryField')
const replaceField = useTemplateRef('replaceField')
const {
  term,
  replacement,
  matchCase,
  wholeWord,
  replacing,
  running,
  status,
  error,
  results,
  report,
  excluded,
  confirmation,
  eligible,
  plan,
  total,
  selectAll,
  allSelected,
  open,
  apply,
  search,
  stop,
} = useProjectSearch(root, () => session, files, Sessions)
const busy = computed(() => running.value || files.replacing.value)
const summary = computed(() => {
  if (files.stopRequested.value) return '正在完成当前文件…'
  if (status.value) return status.value
  if (report.value) {
    const { count, drafts, errors, remaining, interrupted } = report.value
    return (
      (interrupted ? '连接中断，请核对远程版本 · ' : '') +
      '已替换 ' +
      count +
      ' 处' +
      (drafts ? ' · ' + drafts + ' 个草稿待保存' : '') +
      (errors.length ? ' · ' + errors.length + ' 个文件失败' : '') +
      (remaining ? ' · ' + remaining + ' 个文件未处理' : '')
    )
  }
  if (!results.value) return root
  const { results: groups, skipped, count, limited } = results.value
  const matches = count
    ? limited
      ? '仅列出前 ' + resultLimit + ' 处'
      : groups.length + ' 个文件 · ' + count + ' 处匹配'
    : '未找到匹配项'
  return matches + (skipped ? ' · 跳过 ' + skipped + ' 项' : '')
})
const warning = computed(() => {
  const items = confirmation.value ?? []
  const drafts = items.filter((item) => item.result.draft).length
  const saved = items.length - drafts
  const parts = [
    replacement.value ? '替换选中的 ' + total.value + ' 处文本？' : '删除选中的 ' + total.value + ' 处文本？',
  ]
  if (saved) parts.push(saved + ' 个文件将直接保存到远程主机。')
  if (drafts) parts.push(drafts + ' 个文件仅更新未保存的草稿。')
  return parts.join('')
})
function show(replace = false) {
  if (!session || covered.value) return
  replacing.value = replace
  visible.value = true
}
function close() {
  if (files.replacing.value) return
  stop()
  visible.value = false
}
function visit(file: Result, hit: Match) {
  open(file, hit)
  close()
  emit('reveal')
}
function toggle(hit: Match, check: boolean) {
  if (check) excluded.delete(hit)
  else excluded.add(hit)
}
function focusField(replace: boolean) {
  if (busy.value) return
  replacing.value = replace
  void nextTick(() => (replace ? replaceField : queryField).value?.focus())
}
function shortcut(event: KeyboardEvent) {
  if (
    event.defaultPrevented ||
    covered.value ||
    (event.target instanceof Element && event.target.closest('[role="menu"], [role="dialog"]')) ||
    event.isComposing ||
    event.altKey ||
    event.metaKey ||
    !event.ctrlKey ||
    !event.shiftKey ||
    (event.code !== 'KeyF' && event.code !== 'KeyH')
  )
    return
  event.preventDefault()
  event.stopPropagation()
  if (!event.repeat) show(event.code === 'KeyH')
}
// The directory and the editor may both be unfocused just after opening a project.
watch(
  () => active && !!session,
  (enabled, _, onCleanup) => {
    if (!enabled) return
    window.addEventListener('keydown', shortcut, true)
    onCleanup(() => window.removeEventListener('keydown', shortcut, true))
  },
  { immediate: true },
)
watch(
  () => session,
  () => {
    if (!files.replacing.value) visible.value = false
  },
  { flush: 'sync' },
)
</script>

<template>
  <AppTooltip v-if="session" text="搜索项目 (Ctrl+Shift+F)">
    <button class="icon-btn" aria-label="搜索项目" aria-keyshortcuts="Control+Shift+F" @click="show()">
      <Search />
    </button>
  </AppTooltip>
  <AppDialog
    :open="visible"
    :width="704"
    :icon="Search"
    title="搜索项目"
    :busy="files.replacing.value"
    :error="error"
    @close="close"
  >
    <form
      class="form queries"
      @submit.prevent="search"
      @keydown.ctrl.shift.f.exact.prevent="focusField(false)"
      @keydown.ctrl.shift.h.exact.prevent="focusField(true)"
    >
      <div class="query">
        <input
          ref="queryField"
          v-model="term"
          aria-label="搜索内容"
          placeholder="搜索内容"
          data-autofocus
          :readonly="busy"
          autocomplete="off"
          spellcheck="false"
          maxlength="256"
        />
        <div class="options">
          <AppTooltip text="区分大小写">
            <button
              type="button"
              class="icon-btn"
              aria-label="区分大小写"
              :disabled="busy"
              :aria-pressed="matchCase"
              @click="matchCase = !matchCase"
            >
              <CaseSensitive :size="18" />
            </button>
          </AppTooltip>
          <AppTooltip text="全字匹配">
            <button
              type="button"
              class="icon-btn"
              aria-label="全字匹配"
              :disabled="busy"
              :aria-pressed="wholeWord"
              @click="wholeWord = !wholeWord"
            >
              <WholeWord />
            </button>
          </AppTooltip>
          <AppTooltip text="替换 (Ctrl+Shift+H)">
            <button
              type="button"
              class="icon-btn"
              aria-label="显示替换"
              :disabled="busy"
              :aria-pressed="replacing"
              @click="replacing = !replacing"
            >
              <Replace />
            </button>
          </AppTooltip>
        </div>
      </div>
      <button v-if="running" class="button" type="button" @click="stop"><Square :size="12" />停止</button>
      <button v-else class="button primary" type="submit" :disabled="!session || !term || files.saving.value">
        搜索
      </button>
      <input
        v-if="replacing"
        ref="replaceField"
        v-model="replacement"
        class="replacement"
        aria-label="替换为"
        placeholder="替换为，留空则删除匹配内容"
        :disabled="files.replacing.value"
        autocomplete="off"
        spellcheck="false"
        maxlength="2048"
      />
    </form>
    <ProjectMatches
      v-if="results?.count"
      :inert="files.replacing.value"
      :results="results.results"
      :replacing="replacing"
      :replacement="replacement"
      :excluded="excluded"
      @toggle="toggle"
      @open="visit"
    />
    <ScrollArea v-if="report?.errors.length" class="errors" fade>
      <p v-for="item in report.errors" :key="item.path" class="warning">
        <bdi>{{ item.path }}</bdi
        >{{ item.reason }}
      </p>
    </ScrollArea>
    <template #actions>
      <AppCheckbox
        v-if="replacing && results?.count && !files.replacing.value"
        :model-value="allSelected"
        :disabled="!eligible.length"
        @update:model-value="selectAll"
        >全选</AppCheckbox
      >
      <AppTooltip :text="summary" side="top">
        <span class="summary truncate" role="status">{{ summary }}</span>
      </AppTooltip>
      <button
        v-if="files.replacing.value"
        class="button"
        :disabled="files.stopRequested.value"
        @click="files.stopRequested.value = true"
      >
        <Square :size="12" />停止替换
      </button>
      <button
        v-else-if="replacing && results?.count"
        class="button primary"
        :disabled="!total || files.saving.value"
        @click="confirmation = plan"
      >
        替换所选{{ total ? ' (' + total + ')' : '' }}
      </button>
    </template>
  </AppDialog>
  <ConfirmDialog
    :open="!!confirmation"
    title="确认替换"
    :icon="Replace"
    :description="warning"
    confirm-label="确认替换"
    @close="confirmation = undefined"
    @confirm="apply((id, text) => emit('edit', id, text))"
  />
</template>

<style scoped>
.queries {
  grid-template-columns: minmax(0, 1fr) auto;
  gap: 10px;
}
.query {
  position: relative;
}
.query input {
  padding-right: 98px;
}
.options {
  position: absolute;
  right: 4px;
  top: 4px;
  display: flex;
  gap: 2px;
}
.options button[aria-pressed='true'] {
  color: var(--accent);
  background: var(--accent-soft);
}
.replacement {
  grid-column: 1/-1;
}
.summary {
  min-width: 0;
  margin-right: auto;
  font-size: 13px;
  color: var(--muted);
}
.errors {
  margin-top: var(--field-gap);
  max-height: 32vh;
}
.errors p {
  padding-block: 6px;
}
.errors bdi {
  display: block;
  color: var(--ink);
}
</style>
