<script setup lang="ts">
import { t } from '../i18n.ts'
import { ariaShortcuts, matchShortcut, shortcutHint } from '../shortcuts'
import { computed, shallowRef, watch, nextTick, useTemplateRef } from 'vue'
import { CaseSensitive, Replace, Search, Square, WholeWord } from 'lucide-vue-next'
import { Sessions } from '../desktop'
import { resultLimit, type Result, type Match } from '../editor/projectSearch'
import type { ProjectFiles } from '../composables/useProjectFiles'
import { useProjectShortcut } from '../composables/useProjectShortcut'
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
  if (files.stopRequested.value) return t('正在完成当前文件…')
  if (status.value) return status.value
  if (report.value) {
    const { count, drafts, errors, remaining, interrupted } = report.value
    return (
      t('{0}已替换 {1} 处{2}{3}{4}', interrupted ? t('连接中断，请核对远程版本 · ') : '', count, drafts ? t(' · {0} 个草稿待保存', drafts) : '', errors.length ? t(' · {0} 个文件失败', errors.length) : '', remaining ? t(' · {0} 个文件未处理', remaining) : '')
    )
  }
  if (!results.value) return root
  const { results: groups, skipped, count, limited } = results.value
  const matches = count
    ? limited
      ? t('仅列出前 {0} 处', resultLimit)
      : t('{0} 个文件 · {1} 处匹配', groups.length, count)
    : t('未找到匹配项')
  return matches + (skipped ? t(' · 跳过 {0} 项', skipped) : '')
})
const warning = computed(() => {
  const items = confirmation.value ?? []
  const drafts = items.filter((item) => item.result.draft).length
  const saved = items.length - drafts
  const parts = [
    replacement.value ? t('替换选中的 {0} 处文本？', total.value) : t('删除选中的 {0} 处文本？', total.value),
  ]
  if (saved) parts.push(t('{0} 个文件将直接保存到远程主机。', saved))
  if (drafts) parts.push(t('{0} 个文件仅更新未保存的草稿。', drafts))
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
function focusByKey(event: KeyboardEvent) {
  const command = matchShortcut(event, 'findProject', 'replaceProject')
  if (!command) return
  event.preventDefault()
  focusField(command === 'replaceProject')
}
useProjectShortcut(
  () => !!active && !!session,
  ['findProject', 'replaceProject'],
  (command) => show(command === 'replaceProject'),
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
  <AppTooltip v-if="session" :text="shortcutHint('findProject')">
    <button class="icon-btn" :aria-label="t('搜索项目')" :aria-keyshortcuts="ariaShortcuts('findProject')" @click="show()">
      <Search />
    </button>
  </AppTooltip>
  <AppDialog
    :open="visible"
    :width="704"
    :icon="Search"
    :title="t('搜索项目')"
    :busy="files.replacing.value"
    :error="error"
    @close="close"
  >
    <form
      class="form queries"
      @submit.prevent="search"
      @keydown="focusByKey"
    >
      <div class="query">
        <input
          ref="queryField"
          v-model="term"
          :aria-label="t('搜索内容')"
          :placeholder="t('搜索内容')"
          data-autofocus
          :readonly="busy"
          autocomplete="off"
          spellcheck="false"
          maxlength="256"
        />
        <div class="options">
          <AppTooltip :text="t('区分大小写')">
            <button
              type="button"
              class="icon-btn"
              :aria-label="t('区分大小写')"
              :disabled="busy"
              :aria-pressed="matchCase"
              @click="matchCase = !matchCase"
            >
              <CaseSensitive :size="18" />
            </button>
          </AppTooltip>
          <AppTooltip :text="t('全字匹配')">
            <button
              type="button"
              class="icon-btn"
              :aria-label="t('全字匹配')"
              :disabled="busy"
              :aria-pressed="wholeWord"
              @click="wholeWord = !wholeWord"
            >
              <WholeWord />
            </button>
          </AppTooltip>
          <AppTooltip :text="shortcutHint('replaceProject', t('替换'))">
            <button
              type="button"
              class="icon-btn"
              :aria-label="t('显示替换')"
              :disabled="busy"
              :aria-pressed="replacing"
              @click="replacing = !replacing"
            >
              <Replace />
            </button>
          </AppTooltip>
        </div>
      </div>
      <button v-if="running" class="button" type="button" @click="stop"><Square :size="12" />{{ t('停止') }}</button>
      <button v-else class="button primary" type="submit" :disabled="!session || !term || files.saving.value">
        {{ t('搜索') }}
      </button>
      <input
        v-if="replacing"
        ref="replaceField"
        v-model="replacement"
        class="replacement"
        :aria-label="t('替换为')"
        :placeholder="t('替换为，留空则删除匹配内容')"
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
        >{{ t('全选') }}</AppCheckbox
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
        <Square :size="12" />{{ t('停止替换') }}
      </button>
      <button
        v-else-if="replacing && results?.count"
        class="button primary"
        :disabled="!total || files.saving.value"
        @click="confirmation = plan"
      >
        {{ t('替换所选{0}', total ? ' (' + total + ')' : '') }}
      </button>
    </template>
  </AppDialog>
  <ConfirmDialog
    :open="!!confirmation"
    :title="t('确认替换')"
    :icon="Replace"
    :description="warning"
    :confirm-label="t('确认替换')"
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
