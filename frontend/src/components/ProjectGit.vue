<script setup lang="ts">
import { t } from '../i18n.ts'
import { ariaShortcuts, shortcutHint } from '../shortcuts'
import { computed, shallowRef, watch } from 'vue'
import {
  ArrowDown,
  ArrowUp,
  Check,
  CircleCheck,
  GitBranch,
  GitCommitHorizontal,
  GitFork,
  Minus,
  Plus,
  RefreshCw,
  SquarePen,
} from 'lucide-vue-next'
import { Sessions } from '../desktop'
import { useProjectGit, type GitRow } from '../composables/useProjectGit'
import type { ProjectFiles } from '../composables/useProjectFiles'
import { useProjectShortcut } from '../composables/useProjectShortcut'
import { projectFileIcon } from './projectFileIcon'
import ProjectGitDiff from './ProjectGitDiff.vue'
import AppDialog from './ui/AppDialog.vue'
import ConfirmDialog from './ui/ConfirmDialog.vue'
import AppTooltip from './ui/AppTooltip.vue'
import ScrollArea from './ui/ScrollArea.vue'

const { root, session, files, active } = defineProps<{
  root: string
  session: string
  files: ProjectFiles
  active?: boolean
}>()
const emit = defineEmits<{ edit: [path: string, name: string] }>()
const {
  visible,
  status,
  selected,
  patch,
  patchError,
  notice,
  message,
  confirmation,
  error,
  writing,
  loading,
  busy,
  groups,
  staged,
  conflicts,
  canCommit,
  dirty,
  show,
  close,
  refresh,
  preview,
  write,
} = useProjectGit(root, () => session, files, Sessions)

useProjectShortcut(
  () => !!active && !!session,
  ['git'],
  () => void show(),
)

const limit = shallowRef(80)
watch(visible, () => {
  limit.value = 80
})
const branch = computed(() => {
  const s = status.value
  if (!s) return ''
  return s.branch === '(detached)' ? 'HEAD · ' + s.head.slice(0, 8) : s.branch
})
const prompt = computed(() => {
  const drafts = files.dirty.value ? t('未保存的草稿不会包含在提交中。') : ''
  return t('将 {0} 个已暂存文件提交到 {1}。{2}', staged.value, branch.value, drafts)
})
const labels: Record<string, string> = { get M() { return t('已修改') }, get A() { return t('新增') }, get D() { return t('已删除') }, get T() { return t('类型变更') }, get '?'() { return t('未跟踪') } }
function action(row: GitRow) {
  if (row.staged) return t('取消暂存')
  return dirty(row) ? t('请先保存草稿') : t('暂存更改')
}
function reload() {
  notice.value = ''
  void refresh()
}
function openFile(row: GitRow) {
  const cut = row.path.lastIndexOf('/')
  const dir = cut < 0 ? root : root.replace(/\/$/, '') + '/' + row.path.slice(0, cut)
  close()
  emit('edit', dir, row.path.slice(cut + 1))
}
</script>

<template>
  <AppTooltip v-if="session" :text="shortcutHint('git')">
    <button
      class="icon-btn"
      :aria-label="t('源代码管理')"
      :aria-keyshortcuts="ariaShortcuts('git')"
      :disabled="files.saving.value"
      @click="show"
    >
      <GitFork />
    </button>
  </AppTooltip>
  <AppDialog :open="visible" :title="t('源代码管理')" :icon="GitFork" :width="886" :busy="writing" @close="close">
    <div class="repository">
      <div class="branchbar">
        <GitBranch :size="16" />
        <AppTooltip :text="branch + '\n' + root">
          <bdi class="branch truncate">{{ branch || root }}</bdi>
        </AppTooltip>
        <template v-if="status?.upstream">
          <bdi class="upstream truncate">{{ status.upstream }}</bdi>
          <span v-if="status.ahead" class="distance" :aria-label="t('领先 {0} 次提交', status.ahead)"
            ><ArrowUp :size="13" />{{ status.ahead }}</span
          >
          <span v-if="status.behind" class="distance" :aria-label="t('落后 {0} 次提交', status.behind)"
            ><ArrowDown :size="13" />{{ status.behind }}</span
          >
        </template>
        <span v-if="notice" role="status" class="success"><Check :size="14" />{{ notice }}</span>
        <AppTooltip :text="t('刷新 Git 状态')">
          <button class="icon-btn" :aria-label="t('刷新 Git 状态')" :disabled="busy" @click="reload">
            <RefreshCw :class="{ spinning: loading }" />
          </button>
        </AppTooltip>
      </div>
      <div v-if="status?.files?.length" class="changes">
        <ScrollArea class="file-list" :aria-label="t('Git 文件变更')" fade>
          <div>
            <template v-for="group in groups" :key="group.title">
              <section v-if="group.rows.length" :aria-label="group.title">
                <h3>
                  {{ group.title }}<span>{{ group.rows.length }}</span>
                </h3>
                <div
                  v-for="row in group.rows.slice(0, limit)"
                  :key="row.path"
                  class="file"
                  :class="{ current: selected === row }"
                >
                  <AppTooltip :text="row.path + '\n' + (labels[row.code] ?? t('合并冲突'))" side="right">
                    <button
                      class="file-path"
                      :aria-label="group.title + ' ' + row.path"
                      :aria-pressed="selected === row"
                      :aria-disabled="busy"
                      @click="preview(row)"
                    >
                      <component :is="projectFileIcon(row.path)" :size="15" />
                      <bdi class="truncate">{{ row.path }}</bdi>
                      <span v-if="dirty(row)" class="unsaved" :aria-label="t('未保存')"></span>
                      <span
                        class="code"
                        :class="{
                          added: row.code === 'A' || row.code === '?',
                          removed: row.code === 'D' || row.conflict,
                        }"
                        >{{ row.code }}</span
                      >
                    </button>
                  </AppTooltip>
                  <AppTooltip v-if="!row.conflict && !row.path.endsWith('/')" :text="action(row)">
                    <button
                      class="icon-btn"
                      :aria-label="action(row) + ' ' + row.path"
                      :aria-disabled="busy || (!row.staged && dirty(row))"
                      :disabled="writing || (!row.staged && dirty(row))"
                      @click="write(row)"
                    >
                      <Minus v-if="row.staged" /><Plus v-else />
                    </button>
                  </AppTooltip>
                </div>
                <button v-if="group.rows.length > limit" class="link more" @click="limit += 80">
                  {{ t('显示更多') }}
                </button>
              </section>
            </template>
          </div>
        </ScrollArea>
        <div class="preview" :aria-busy="loading">
          <header v-if="selected">
            <AppTooltip :text="selected.path"
              ><bdi class="truncate">{{ selected.path }}</bdi></AppTooltip
            >
            <span>{{ selected.conflict ? t('合并冲突') : selected.staged ? t('已暂存') : t('工作区') }}</span>
            <AppTooltip v-if="selected.code !== 'D' && !selected.path.endsWith('/')" :text="t('在编辑器打开')">
              <button class="icon-btn" :aria-label="t('在编辑器打开')" :disabled="busy" @click="openFile(selected)">
                <SquarePen />
              </button>
            </AppTooltip>
          </header>
          <p v-if="patchError" class="center warning" role="alert">{{ patchError }}</p>
          <ProjectGitDiff v-else-if="patch" :patch="patch" />
          <p v-else class="center">{{ loading ? t('正在读取差异…') : t('没有可显示的文本差异') }}</p>
        </div>
      </div>
      <div v-else-if="!error" class="center empty" role="status">
        <template v-if="status"><CircleCheck :size="26" />{{ t('工作区干净') }}</template>
        <template v-else>{{ t('正在读取 Git 状态…') }}</template>
      </div>
      <p v-if="error" class="warning" role="alert" tabindex="-1">{{ error }}</p>
      <p v-else-if="conflicts" class="warning">{{ t('请在终端解决合并冲突后刷新。') }}</p>
      <p v-else-if="files.dirty.value && status" class="draft">
        {{ t('Git 只读取已保存的内容，未保存的草稿保留在编辑器中。') }}
      </p>
    </div>
    <template #actions v-if="status">
      <form class="form commit" @submit.prevent="canCommit && (confirmation = true)">
        <input
          v-model="message"
          :aria-label="t('提交说明')"
          maxlength="1024"
          :placeholder="t('提交说明')"
          :disabled="writing"
          autocomplete="off"
        />
        <button class="button primary" type="submit" :disabled="!canCommit">
          <GitCommitHorizontal :size="17" />{{ t('提交{0}', staged ? ' (' + staged + ')' : '') }}
        </button>
      </form>
    </template>
  </AppDialog>
  <ConfirmDialog
    :open="confirmation"
    :icon="GitCommitHorizontal"
    :title="t('确认提交')"
    :description="prompt"
    :confirm-label="t('提交')"
    primary
    @close="confirmation = false"
    @confirm="write()"
  />
</template>

<style scoped>
.repository {
  display: grid;
  gap: 12px;
  grid-template-columns: minmax(0, 1fr);
  font-size: 13px;
}
.branchbar,
.success,
.distance,
.file,
.file-path,
header,
h3 {
  display: flex;
  align-items: center;
  min-width: 0;
  gap: 8px;
}
.branchbar {
  color: var(--muted);
}
.branchbar > svg {
  color: var(--accent);
}
.branchbar .icon-btn {
  margin-left: auto;
}
.branch {
  color: var(--ink);
  font-weight: 600;
}
.upstream {
  max-width: 34%;
}
.distance,
.success {
  gap: 2px;
  white-space: nowrap;
}
.success {
  gap: 5px;
}
.success,
.added,
.empty svg {
  color: var(--code-string);
}
.changes {
  display: grid;
  grid-template-columns: minmax(210px, 32%) minmax(0, 1fr);
  gap: 14px;
  height: clamp(162px, calc(100vh - 294px), 420px);
  grid-template-rows: minmax(0, 1fr);
}
.file-list {
  margin-right: calc(-1 * var(--scrollbar-space));
}
section + section {
  margin-top: 10px;
}
h3 {
  padding: 0 8px 4px;
  font-weight: 600;
  color: var(--label);
  height: 28px;
}
h3 span,
header span,
.draft {
  font-size: 12px;
  color: var(--muted);
  font-weight: 400;
}
.file {
  height: 33px;
  gap: 0;
  padding-right: 3px;
  border-radius: 6px;
  color: var(--label);
}
.file:hover {
  background: var(--hover);
}
.file.current {
  background: var(--accent-soft);
  color: var(--ink);
}
.file-path {
  height: 100%;
  flex: 1;
  padding: 0 5px 0 8px;
  border-radius: 6px;
}
.file-path svg {
  color: var(--muted);
  flex: none;
}
.unsaved {
  border-radius: 50%;
  background: var(--accent);
  width: 6px;
  height: 6px;
  flex: none;
}
.code {
  margin-left: auto;
  font: 600 12px var(--mono);
}
.code:not(.added, .removed) {
  color: var(--code-number);
}
.removed {
  color: var(--error);
}
.more {
  height: 30px;
  padding: 0 8px;
}
.preview {
  display: flex;
  flex-direction: column;
  overflow: hidden;
  border: 1px solid var(--border);
  border-radius: var(--control-radius);
  background: var(--field-surface);
}
header {
  padding: 4px 8px 4px 12px;
  min-height: 37px;
  flex: none;
  border-bottom: 1px solid var(--separator);
}
header span {
  margin-left: auto;
  white-space: nowrap;
}
.center {
  min-height: 0;
  flex: 1;
  display: grid;
  align-content: center;
  justify-items: center;
  gap: 10px;
  padding: 12px;
  color: var(--muted);
}
.center.warning {
  color: var(--error);
}
.empty {
  height: 160px;
}
.commit {
  flex: 1;
  grid-template-columns: minmax(0, 1fr) auto;
  gap: 10px;
}
.warning {
  white-space: pre-wrap;
}
@media (max-height: 540px) {
  .changes {
    height: clamp(148px, calc(100vh - 294px), 242px);
  }
  .repository {
    gap: 8px;
  }
}
@media (prefers-reduced-motion: no-preference) {
  .file {
    transition: background-color 100ms var(--ease);
  }
  .spinning {
    animation: spin 1s linear infinite;
  }
  @keyframes spin {
    to {
      transform: rotate(360deg);
    }
  }
}
</style>
