<script setup lang="ts">
import { t } from '../i18n.ts'
import { shallowRef, watch } from 'vue'
import { CircleCheck, GitCompareArrows } from 'lucide-vue-next'
import { Sessions, message, type FileDiff } from '../desktop'
import FileDiffView from './FileDiffView.vue'
import AppDialog from './ui/AppDialog.vue'
import AppTooltip from './ui/AppTooltip.vue'

export type CompareRequest = {
  session: string
  localDir: string
  localName: string
  remoteDir: string
  remoteName: string
}

const props = defineProps<{ request?: CompareRequest }>()
const emit = defineEmits<{ close: [] }>()

const loading = shallowRef(false)
const error = shallowRef('')
const diff = shallowRef<FileDiff>()

watch(
  () => props.request,
  async (req) => {
    if (!req) return
    diff.value = undefined
    error.value = ''
    loading.value = true
    try {
      const result = await Sessions.CompareFiles(
        req.session,
        req.localDir,
        req.localName,
        req.remoteDir,
        req.remoteName,
      )
      if (props.request === req) diff.value = result
    } catch (e) {
      if (props.request === req) error.value = message(e)
    } finally {
      if (props.request === req) loading.value = false
    }
  },
)
</script>

<template>
  <AppDialog
    :open="!!request"
    :title="t('本地与远程文件对比')"
    :icon="GitCompareArrows"
    :width="860"
    :error="error"
    @close="emit('close')"
  >
    <div class="diff-view">
      <div v-if="diff" class="diff-meta">
        <AppTooltip :text="diff.localPath" side="top" when-truncated>
          <span class="path truncate">{{ t('本地') }}: {{ diff.localPath }}</span>
        </AppTooltip>
        <AppTooltip :text="diff.remotePath" side="top" when-truncated>
          <span class="path truncate">{{ t('远程') }}: {{ diff.remotePath }}</span>
        </AppTooltip>
        <span v-if="!diff.identical" class="counts">
          <span class="added">+{{ diff.added }}</span>
          <span class="removed">-{{ diff.removed }}</span>
        </span>
      </div>
      <div v-if="loading" class="center" role="status">{{ t('正在对比文件内容…') }}</div>
      <div v-else-if="diff?.identical" class="center same" role="status">
        <CircleCheck :size="24" aria-hidden="true" />
        {{ t('本地与远程文件内容完全一致') }}
      </div>
      <div v-else-if="diff?.patch" class="patch-box">
        <FileDiffView :patch="diff.patch" />
      </div>
    </div>
  </AppDialog>
</template>

<style scoped>
.diff-view {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 12px;
}
.diff-meta {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px 16px;
  padding: 9px 14px;
  border-radius: 10px;
  background: var(--group-surface);
  font: 12px/1.4 var(--mono);
  color: var(--muted);
}
.path {
  max-width: 340px;
}
.counts {
  margin-left: auto;
  display: inline-flex;
  gap: 8px;
  font-weight: 600;
}
.added {
  color: var(--code-string);
}
.removed {
  color: var(--error);
}
.patch-box {
  display: flex;
  flex-direction: column;
  height: clamp(220px, calc(82vh - 220px), 480px);
  border: 1px solid var(--border);
  border-radius: var(--control-radius);
  background: var(--field-surface);
  overflow: hidden;
}
.center {
  display: grid;
  place-items: center;
  gap: 8px;
  min-height: 160px;
  color: var(--muted);
  font-size: 13px;
}
.center.same svg {
  color: var(--code-string);
}
</style>
