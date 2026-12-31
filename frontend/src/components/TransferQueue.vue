<script setup lang="ts">
import { t } from '../i18n.ts'
import { message } from '../errors'
import { computed, inject, shallowRef } from 'vue'
import {
  ArrowDown,
  ArrowUp,
  Check,
  ChevronDown,
  ChevronUp,
  ListChecks,
  ListX,
  Pause,
  Play,
  RotateCw,
  X,
} from 'lucide-vue-next'
import { transferKey, type TransferJob } from '../composables/useTransfers'
import AppTooltip from './ui/AppTooltip.vue'
import ScrollArea from './ui/ScrollArea.vue'

const {
  waiting,
  history,
  current,
  paused,
  stopping,
  togglePause,
  cancel,
  retry,
  canResumeFailed,
  resumeFailed,
  clear,
  connected,
} = inject(transferKey)!
const expanded = shallowRef(false)
const limit = shallowRef(50)
const count = computed(() => waiting.value.length + (current.value ? 1 : 0))
const rows = computed(() =>
  [...(current.value ? [current.value] : []), ...waiting.value.slice(0, limit.value), ...history.value].slice(
    0,
    limit.value,
  ),
)
const failed = computed(() => history.value.filter((job) => job.state === 'failed').length)
const title = computed(() => {
  if (paused.value) return current.value ? t('当前任务完成后暂停') : t('已暂停')
  if (current.value) return expanded.value ? '' : current.value.request.name
  if (failed.value) return t('{0} 项失败', failed.value)
  return ''
})
const labels = {
  get waiting() { return t('等待中') },
  get running() { return t('正在统计…') },
  get conflict() { return t('等待确认') },
  get done() { return t('已完成') },
  get cancelled() { return t('已取消') },
  get skipped() { return t('已跳过') },
  get failed() { return t('失败') },
}
function clearHistory() {
  clear()
  limit.value = 50
  if (!count.value) expanded.value = false
}
function bytes(value: number) {
  const units = ['B', 'KB', 'MB', 'GB', 'TB', 'PB']
  const power = Math.min(Math.floor(Math.log2(Math.max(1, value)) / 10), units.length - 1)
  return Number((value / 1024 ** power).toFixed(1)) + ' ' + units[power]
}
function progress(job: TransferJob) {
  if (job.error) return message(job.error)
  if (job.state === 'running' && stopping.value) return t('取消中…')
  if (job.state === 'running' && job.total !== undefined) {
    if (job.bytes >= job.total) return t('正在完成…')
    return (
      bytes(job.bytes) + ' / ' + bytes(job.total) + '  ' + Math.floor((job.bytes / job.total) * 100) + '%'
    )
  }
  if (job.state === 'done' && job.total !== undefined) {
    return job.resumed
      ? t('{0} · 已续传 {1}', bytes(job.total), bytes(job.resumed))
      : t('{0} · 已完成', bytes(job.total))
  }
  return labels[job.state]
}
function description(job: TransferJob) {
  const { local, remote, name, upload } = job.request
  return [t(upload ? '上传 {0}' : '下载 {0}', name), t('本地 {0}', local), t('远程 {0}', remote), job.error && message(job.error)]
    .filter(Boolean)
    .join('\n')
}
</script>
<template>
  <section v-if="count || history.length" class="queue" :aria-label="t('传输队列')">
    <div class="bar">
      <button class="toggle" :aria-label="t('传输队列')" :aria-expanded="expanded" @click="expanded = !expanded">
        <component :is="expanded ? ChevronDown : ChevronUp" :size="15" />
        {{ t('传输队列') }} <span v-if="count" class="badge">{{ count }}</span>
      </button>
      <span class="truncate summary" :class="{ error: failed && !current }">{{ title }}</span>
      <span v-if="current && !expanded" class="metric">{{ progress(current) }}</span>
      <AppTooltip v-if="waiting.length" :text="paused ? t('恢复队列') : t('暂停后续任务')" side="top">
        <button class="icon-btn" :aria-label="paused ? t('恢复队列') : t('暂停后续任务')" @click="togglePause()">
          <component :is="paused ? Play : Pause" :size="15" />
        </button>
      </AppTooltip>
      <AppTooltip v-if="count" :text="t('全部取消')" side="top">
        <button class="icon-btn" :aria-label="t('全部取消')" @click="cancel()"><ListX /></button>
      </AppTooltip>
      <AppTooltip v-if="history.length" :text="t('清除结束记录')" side="top">
        <button class="icon-btn" :aria-label="t('清除结束记录')" @click="clearHistory">
          <ListChecks />
        </button>
      </AppTooltip>
    </div>
    <progress
      v-if="current"
      :value="current.total ? Math.min(current.bytes, current.total) : undefined"
      :max="current.total || 1"
      :aria-label="t('传输进度')"
    />
    <ScrollArea v-if="expanded" class="records" padding="4px 12px 8px" fade>
      <div>
        <div v-for="job in rows" :key="job.id" class="record">
          <component
            :is="job.request.upload ? ArrowUp : ArrowDown"
            :size="15"
            class="direction"
            :aria-label="job.request.upload ? t('上传') : t('下载')"
          />
          <AppTooltip :text="description(job)" side="top">
            <span class="truncate name">{{ job.savedName ?? job.request.name }}</span>
          </AppTooltip>
          <AppTooltip :text="progress(job)" side="top" when-truncated>
            <span class="metric truncate" :class="{ error: job.error }">{{
              progress(job)
            }}</span>
          </AppTooltip>
          <AppTooltip v-if="job.state === 'waiting' || current === job" :text="t('取消传输')" side="top">
            <button
              class="icon-btn"
              :disabled="current === job && stopping"
              :aria-label="t('取消传输 {0}', job.request.name)"
              @click="cancel(job)"
            >
              <X />
            </button>
          </AppTooltip>
          <AppTooltip
            v-else-if="['failed', 'cancelled'].includes(job.state) && connected(job)"
            :text="t('重试')"
            side="top"
          >
            <button
              class="icon-btn"
              :aria-label="t('重试 {0}', job.request.name)"
              @click="retry(job)"
            >
              <RotateCw :size="14" />
            </button>
          </AppTooltip>
          <AppTooltip
            v-else-if="canResumeFailed(job)"
            :text="t('断点续传')"
            side="top"
          >
            <button
              class="icon-btn"
              :aria-label="t('断点续传 {0}', job.request.name)"
              @click="resumeFailed(job)"
            >
              <Play :size="14" />
            </button>
          </AppTooltip>
          <span v-else class="result"><Check v-if="job.state === 'done'" :size="14" /></span>
        </div>
        <button v-if="rows.length < count + history.length" class="link" @click="limit += 50">
          {{ t('显示更多') }}
        </button>
      </div>
    </ScrollArea>
  </section>
</template>
<style scoped>
.queue {
  display: grid;
  grid-template-rows: auto auto minmax(0, auto);
  font-size: 12px;
  color: var(--muted);
  border-top: 1px solid var(--group-divider);
  background: var(--sidebar);
  position: relative;
  min-height: 0;
  max-height: min(216px, 38%);
}
.bar,
.toggle,
.record,
.result {
  display: flex;
  align-items: center;
}
.bar {
  gap: 4px;
  padding: 4px 12px;
}
.toggle {
  color: var(--ink);
  gap: 7px;
  font-size: 13px;
  height: 28px;
  padding-inline: 5px;
  border-radius: 6px;
  flex: none;
}
.toggle:hover {
  background: var(--hover);
}
.badge {
  color: var(--accent);
  background: var(--accent-soft);
  padding-inline: 6px;
  border-radius: 10px;
  font-size: 12px;
}
.summary,
.name {
  flex: 1;
  min-width: 0;
}
.summary {
  padding-inline: 6px;
}
.metric {
  font-variant-numeric: tabular-nums;
  white-space: pre;
  margin-inline: 4px;
  max-width: 48%;
}
progress {
  position: absolute;
  width: 100%;
  height: 2px;
  top: 0;
  appearance: none;
}
progress::-webkit-progress-bar {
  background: var(--border);
}
progress::-webkit-progress-value {
  background: var(--accent);
}
.records {
  grid-row: 3;
}
.record {
  height: 34px;
  padding: 0 4px 0 6px;
  border-radius: 6px;
  gap: 8px;
}
.record:hover {
  background: var(--hover);
}
.name {
  color: var(--ink);
  font-size: 13px;
}
.direction,
.result {
  color: var(--accent);
}
.result {
  width: var(--icon-button-size);
  justify-content: center;
}
.error {
  color: var(--error);
}
@container (width < 410px) {
  .bar {
    gap: 0;
    padding-inline: 4px;
  }
  .bar .metric {
    display: none;
  }
}
</style>
