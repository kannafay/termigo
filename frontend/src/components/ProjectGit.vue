<script setup lang="ts">
import { remotePath, splitRemotePath } from '../filePaths.ts'
import { t } from '../i18n.ts'
import { ariaShortcuts, shortcutHint } from '../shortcuts'
import { computed, shallowRef, watch } from 'vue'
import {
  ArrowDown,
  ArrowDownToLine,
  ArrowUp,
  ArrowUpFromLine,
  Check,
  ChevronDown,
  CircleCheck,
  CloudDownload,
  GitBranch,
  GitBranchPlus,
  GitCommitHorizontal,
  GitFork,
  History,
  Minus,
  Plus,
  RefreshCw,
  SquarePen,
  Undo2,
} from 'lucide-vue-next'
import { Sessions } from '../desktop'
import { useProjectGit, type GitRow } from '../composables/useProjectGit'
import type { ProjectFiles } from '../composables/useProjectFiles'
import { useProjectShortcut } from '../composables/useProjectShortcut'
import { projectFileIcon } from './projectFileIcon'
import ProjectGitDiff from './ProjectGitDiff.vue'
import ActionMenu, { type Action } from './ui/ActionMenu.vue'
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
  tab,
  status,
  branches,
  commits,
  selected,
  selectedCommit,
  patch,
  patchError,
  commitPatch,
  commitPatchError,
  notice,
  message,
  confirmation,
  discardTarget,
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
  openTab,
  refresh,
  inspectCommit,
  preview,
  write,
  discard,
  syncRemote,
  checkout,
} = useProjectGit(root, () => session, files, Sessions)

useProjectShortcut(
  () => !!active && !!session,
  ['git'],
  () => void show(),
)

const limit = shallowRef(80)
const newBranchOpen = shallowRef(false)
const newBranchName = shallowRef('')
const newBranchError = shallowRef('')

watch(visible, () => {
  limit.value = 80
  newBranchOpen.value = false
  newBranchName.value = ''
  newBranchError.value = ''
})

const branch = computed(() => {
  const s = status.value
  if (!s) return ''
  return s.branch === '(detached)' ? 'HEAD · ' + s.head.slice(0, 8) : s.branch
})

const branchMenuItems = computed<Action[]>(() => {
  const locals = branches.value.filter((b) => !b.remote)
  const remotes = branches.value.filter((b) => b.remote)
  const items: Action[] = []
  for (const item of locals) {
    items.push({
      label: item.name,
      icon: GitBranch,
      checked: item.current,
      disabled: busy.value || item.current || !!conflicts.value,
      run: () => void checkout(item.name),
    })
  }
  for (let i = 0; i < remotes.length; i++) {
    const item = remotes[i]!
    items.push({
      label: item.name,
      icon: GitBranch,
      separatorBefore: i === 0 && locals.length > 0,
      disabled: busy.value || !!conflicts.value,
      run: () => void checkout(item.name, { remote: true }),
    })
  }
  items.push({
    label: t('新建分支…'),
    icon: GitBranchPlus,
    separatorBefore: items.length > 0,
    disabled: busy.value || !!conflicts.value,
    run: () => {
      newBranchName.value = ''
      newBranchError.value = ''
      newBranchOpen.value = true
    },
  })
  return items
})

const prompt = computed(() => {
  const drafts = files.dirty.value ? t('未保存的草稿不会包含在提交中。') : ''
  return t('将 {0} 个已暂存文件提交到 {1}。{2}', staged.value, branch.value, drafts)
})
const discardDescription = computed(() => {
  const row = discardTarget.value
  if (!row) return ''
  return row.code === '?'
    ? t('删除未跟踪文件「{0}」？此操作不可撤销。', row.path)
    : t('丢弃「{0}」的未暂存更改？此操作不可撤销。', row.path)
})
const labels: Record<string, string> = {
  get M() { return t('已修改') },
  get A() { return t('新增') },
  get D() { return t('已删除') },
  get T() { return t('类型变更') },
  get '?'() { return t('未跟踪') },
}
function action(row: GitRow) {
  if (row.staged) return t('取消暂存')
  return dirty(row) ? t('请先保存草稿') : t('暂存更改')
}
function reload() {
  notice.value = ''
  void refresh()
}
function openFile(row: GitRow) {
  const { path, name } = splitRemotePath(remotePath(root, row.path))
  close()
  emit('edit', path, name)
}
async function submitNewBranch() {
  const name = newBranchName.value.trim()
  if (!name) {
    newBranchError.value = t('请输入新分支名称')
    return
  }
  newBranchError.value = ''
  newBranchOpen.value = false
  await checkout(name, { createBranch: true })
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
        <ActionMenu v-if="status" :label="t('切换分支')" align="start" :items="branchMenuItems">
          <template #trigger>
            <button type="button" class="branch-picker" :disabled="busy" :aria-label="t('切换分支')">
              <GitBranch :size="15" aria-hidden="true" />
              <bdi class="branch truncate">{{ branch || root }}</bdi>
              <ChevronDown :size="13" aria-hidden="true" />
            </button>
          </template>
        </ActionMenu>
        <template v-else>
          <GitBranch :size="16" />
          <AppTooltip :text="root">
            <bdi class="branch truncate">{{ root }}</bdi>
          </AppTooltip>
        </template>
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
        <div class="bar-right">
          <div
            v-if="status"
            class="view-switch"
            :style="{ '--tab-idx': tab === 'history' ? 1 : 0 }"
            role="tablist"
            :aria-label="t('Git 视图')"
          >
            <span class="view-slider" aria-hidden="true" />
            <button
              type="button"
              role="tab"
              class="view-tab"
              :aria-selected="tab === 'changes'"
              @click="openTab('changes')"
            >
              {{ t('更改') }}
            </button>
            <button
              type="button"
              role="tab"
              class="view-tab"
              :aria-selected="tab === 'history'"
              @click="openTab('history')"
            >
              <History :size="13" aria-hidden="true" />
              {{ t('历史') }}
            </button>
          </div>
          <template v-if="status">
            <AppTooltip :text="t('获取远端 (Fetch)')">
              <button
                type="button"
                class="icon-btn"
                :aria-label="t('获取远端 (Fetch)')"
                :disabled="busy"
                @click="syncRemote('fetch')"
              >
                <CloudDownload :size="16" />
              </button>
            </AppTooltip>
            <AppTooltip :text="t('拉取 (Pull)')">
              <button
                type="button"
                class="icon-btn"
                :class="{ highlight: status.behind > 0 }"
                :aria-label="t('拉取 (Pull)')"
                :disabled="busy || !!conflicts"
                @click="syncRemote('pull')"
              >
                <ArrowDownToLine :size="16" />
              </button>
            </AppTooltip>
            <AppTooltip :text="t('推送 (Push)')">
              <button
                type="button"
                class="icon-btn"
                :class="{ highlight: status.ahead > 0 }"
                :aria-label="t('推送 (Push)')"
                :disabled="busy || !!conflicts || status.branch === '(detached)'"
                @click="syncRemote('push')"
              >
                <ArrowUpFromLine :size="16" />
              </button>
            </AppTooltip>
          </template>
          <AppTooltip :text="t('刷新 Git 状态')">
            <button type="button" class="icon-btn" :aria-label="t('刷新 Git 状态')" :disabled="busy" @click="reload">
              <RefreshCw :class="{ 'loading-spin-slow': loading }" />
            </button>
          </AppTooltip>
        </div>
      </div>

      <template v-if="tab === 'changes'">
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
                    <AppTooltip
                      v-if="!row.staged && !row.conflict && !row.path.endsWith('/')"
                      :text="dirty(row) ? t('请先保存草稿') : t('丢弃更改')"
                    >
                      <button
                        type="button"
                        class="icon-btn discard-btn"
                        :aria-label="t('丢弃更改') + ' ' + row.path"
                        :disabled="writing || busy || dirty(row)"
                        @click="discardTarget = row"
                      >
                        <Undo2 :size="14" />
                      </button>
                    </AppTooltip>
                    <AppTooltip v-if="!row.conflict && !row.path.endsWith('/')" :text="action(row)">
                      <button
                        type="button"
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
              <AppTooltip :text="selected.path"><bdi class="truncate">{{ selected.path }}</bdi></AppTooltip>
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
      </template>

      <template v-else>
        <div v-if="commits.length" class="changes">
          <ScrollArea class="file-list" :aria-label="t('提交历史')" fade>
            <div class="commit-list">
              <button
                v-for="item in commits"
                :key="item.hash"
                type="button"
                class="commit-row"
                :class="{ current: selectedCommit?.hash === item.hash }"
                :aria-pressed="selectedCommit?.hash === item.hash"
                @click="inspectCommit(item)"
              >
                <span class="commit-top">
                  <code class="commit-hash">{{ item.short }}</code>
                  <span v-if="item.refs" class="commit-ref truncate">{{ item.refs }}</span>
                  <span class="commit-date">{{ item.date }}</span>
                </span>
                <span class="commit-subject truncate">{{ item.subject }}</span>
                <small class="commit-author truncate">{{ item.author }}</small>
              </button>
            </div>
          </ScrollArea>
          <div class="preview" :aria-busy="loading">
            <header v-if="selectedCommit">
              <code class="commit-hash">{{ selectedCommit.short }}</code>
              <AppTooltip :text="selectedCommit.subject">
                <bdi class="truncate">{{ selectedCommit.subject }}</bdi>
              </AppTooltip>
              <span>{{ selectedCommit.author }} · {{ selectedCommit.date }}</span>
            </header>
            <p v-if="commitPatchError" class="center warning" role="alert">{{ commitPatchError }}</p>
            <ProjectGitDiff v-else-if="commitPatch" :patch="commitPatch" />
            <p v-else class="center">{{ loading ? t('正在读取差异…') : t('选择一次提交以查看差异') }}</p>
          </div>
        </div>
        <div v-else-if="!error" class="center empty" role="status">
          {{ loading ? t('正在读取提交历史…') : t('暂无提交记录') }}
        </div>
      </template>

      <p v-if="error" class="warning" role="alert" tabindex="-1">{{ error }}</p>
      <p v-else-if="conflicts && tab === 'changes'" class="warning">{{ t('请在终端解决合并冲突后刷新。') }}</p>
      <p v-else-if="files.dirty.value && status && tab === 'changes'" class="draft">
        {{ t('Git 只读取已保存的内容，未保存的草稿保留在编辑器中。') }}
      </p>
    </div>
    <template #actions v-if="status && tab === 'changes'">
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
  <ConfirmDialog
    :open="!!discardTarget"
    :icon="Undo2"
    :title="t('丢弃更改')"
    :description="discardDescription"
    :confirm-label="t('丢弃')"
    @close="discardTarget = undefined"
    @confirm="discard()"
  />
  <AppDialog
    :open="newBranchOpen"
    :title="t('新建分支')"
    :icon="GitBranchPlus"
    :width="400"
    :busy="writing"
    @close="newBranchOpen = false"
  >
    <form class="form" novalidate @submit.prevent="submitNewBranch">
      <label>
        {{ t('分支名称') }}
        <input
          v-model.trim="newBranchName"
          :placeholder="t('例如：feat/new-feature')"
          maxlength="200"
          data-autofocus
          spellcheck="false"
          autocomplete="off"
          :aria-invalid="!!newBranchError"
          @input="newBranchError = ''"
        />
        <span v-if="newBranchError" class="warning" role="alert">{{ newBranchError }}</span>
      </label>
      <div class="actions">
        <button type="button" class="button" @click="newBranchOpen = false">{{ t('取消') }}</button>
        <button type="submit" class="button primary">{{ t('创建并切换') }}</button>
      </div>
    </form>
  </AppDialog>
</template>

<style scoped>
.repository {
  display: grid;
  gap: 12px;
  grid-template-columns: minmax(0, 1fr);
  font-size: 13px;
}
.branchbar,
.bar-right,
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
.branch-picker {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  max-width: 220px;
  height: 30px;
  padding: 0 9px;
  border-radius: var(--control-radius);
  border: 1px solid var(--border);
  background: var(--field-surface);
  color: var(--ink);
  font-size: 13px;
}
.branch-picker:hover:not(:disabled) {
  background: var(--hover);
  border-color: color-mix(in srgb, var(--border) 60%, var(--muted));
}
.branch-picker svg:first-child {
  color: var(--accent);
  flex-shrink: 0;
}
.branch-picker svg:last-child {
  color: var(--muted);
  flex-shrink: 0;
}
.bar-right {
  margin-left: auto;
  gap: 4px;
  flex-shrink: 0;
}
.view-switch {
  --switch-gap: 2px;
  position: relative;
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--switch-gap);
  padding: 2px;
  margin-right: 4px;
  border-radius: 7px;
  border: 1px solid var(--separator);
  background: var(--segment-track, var(--hover));
}
.view-slider {
  position: absolute;
  grid-area: 1 / 1 / 2 / 2;
  inset: 0;
  border-radius: 5px;
  background: var(--slider, var(--panel));
  box-shadow: var(--slider-shadow);
  transform: translateX(calc(var(--tab-idx, 0) * (100% + var(--switch-gap))));
  pointer-events: none;
}
.view-tab {
  position: relative;
  z-index: 1;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 4px;
  height: 26px;
  padding: 0 10px;
  border-radius: 5px;
  font-size: 12px;
  font-weight: 500;
  color: var(--muted);
  white-space: nowrap;
}
.view-tab:hover {
  color: var(--label);
}
.view-tab[aria-selected='true'] {
  color: var(--strong);
}
.icon-btn.highlight {
  color: var(--accent);
}
.branch {
  color: var(--ink);
  font-weight: 600;
}
.upstream {
  max-width: 22%;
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
.discard-btn:hover:not(:disabled) {
  color: var(--error);
  background: var(--danger-soft);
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
.commit-list {
  display: flex;
  flex-direction: column;
  gap: 3px;
}
.commit-row {
  display: flex;
  flex-direction: column;
  gap: 3px;
  width: 100%;
  flex: none;
  padding: 8px 10px;
  border-radius: 6px;
  text-align: left;
  color: var(--label);
}
.commit-row:hover {
  background: var(--hover);
}
.commit-row.current {
  background: var(--accent-soft);
  color: var(--ink);
}
.commit-top {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
}
.commit-hash {
  font: 600 11.5px/1.2 var(--mono);
  color: var(--accent);
  flex-shrink: 0;
}
.commit-ref {
  font-size: 11px;
  padding: 1px 5px;
  border-radius: 999px;
  background: var(--highlight);
  color: var(--accent);
  max-width: 110px;
}
.commit-date {
  margin-left: auto;
  font-size: 11px;
  color: var(--muted);
  flex-shrink: 0;
}
.commit-subject {
  font-size: 12.5px;
  color: var(--ink);
}
.commit-author {
  font-size: 11.5px;
  color: var(--muted);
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
  .view-slider {
    transition: transform var(--motion-tab) var(--motion-tab-ease);
  }
  .file,
  .commit-row {
    transition: background-color 100ms var(--ease);
  }
}
</style>
