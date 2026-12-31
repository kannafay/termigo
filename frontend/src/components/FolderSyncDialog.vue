<script setup lang="ts">
import { computed, inject, ref, shallowRef, watch } from 'vue'
import { ArrowLeftRight, ArrowRight, LoaderCircle, RefreshCw } from 'lucide-vue-next'
import { t } from '../i18n.ts'
import { message, Sessions, type DirectoryDiff, type DirectoryDiffItem } from '../desktop'
import { formatPreviewBytes } from '../composables/filePreview'
import { transferKey } from '../composables/useTransfers'
import { projectEntryIcon } from './projectFileIcon'
import AppCheckbox from './ui/AppCheckbox.vue'
import AppDialog from './ui/AppDialog.vue'
import AppTooltip from './ui/AppTooltip.vue'
import ScrollArea from './ui/ScrollArea.vue'
import SegmentedControl from './ui/SegmentedControl.vue'

const props = defineProps<{
  open: boolean
  sessionId: string
  localDir: string
  remoteDir: string
}>()

const emit = defineEmits<{ close: [] }>()

const transfers = inject(transferKey)!
const direction = shallowRef<'upload' | 'download'>('upload')
const onlyDiff = shallowRef(true)
const diff = shallowRef<DirectoryDiff | null>(null)
const loading = shallowRef(false)
const errorText = shallowRef('')
const selected = ref<Set<string>>(new Set())
let loadSeq = 0

const directionItems = computed(() => [
  { value: 'upload', label: t('本地 → 远程') },
  { value: 'download', label: t('远程 → 本地') },
])

function isSyncableForDirection(item: DirectoryDiffItem, dir: 'upload' | 'download'): boolean {
  if (dir === 'upload') return item.status !== 'remoteOnly'
  return item.status !== 'localOnly'
}

function isRecommended(item: DirectoryDiffItem, dir: 'upload' | 'download'): boolean {
  if (dir === 'upload') {
    return item.status === 'localOnly' || item.status === 'localNewer' || item.status === 'different'
  }
  return item.status === 'remoteOnly' || item.status === 'remoteNewer' || item.status === 'different'
}

function applyDefaultSelection() {
  const next = new Set<string>()
  for (const item of diff.value?.items ?? []) {
    if (isRecommended(item, direction.value)) next.add(item.name)
  }
  selected.value = next
}

async function loadDiff() {
  const seq = ++loadSeq
  if (!props.open || !props.sessionId || !props.localDir || !props.remoteDir) return
  loading.value = true
  errorText.value = ''
  try {
    const result = await Sessions.CompareDirectories(props.sessionId, props.localDir, props.remoteDir)
    if (seq !== loadSeq || !props.open) return
    diff.value = result
    applyDefaultSelection()
  } catch (e) {
    if (seq !== loadSeq || !props.open) return
    errorText.value = message(e)
  } finally {
    if (seq === loadSeq) loading.value = false
  }
}

watch(
  () => [props.open, props.sessionId, props.localDir, props.remoteDir] as const,
  ([open]) => {
    if (!open) {
      loadSeq++
      diff.value = null
      selected.value = new Set()
      errorText.value = ''
      return
    }
    void loadDiff()
  },
  { immediate: true },
)

watch(direction, () => {
  applyDefaultSelection()
})

const visibleItems = computed(() => {
  const items = diff.value?.items ?? []
  return onlyDiff.value ? items.filter((item) => item.status !== 'same') : items
})

const selectedItems = computed(() =>
  (diff.value?.items ?? []).filter(
    (item) => selected.value.has(item.name) && isSyncableForDirection(item, direction.value),
  ),
)

function toggleItem(name: string, checked: boolean) {
  const next = new Set(selected.value)
  if (checked) next.add(name)
  else next.delete(name)
  selected.value = next
}

function statusLabel(status: string): string {
  switch (status) {
    case 'localOnly':
      return t('仅本地')
    case 'remoteOnly':
      return t('仅远程')
    case 'localNewer':
      return t('本地较新')
    case 'remoteNewer':
      return t('远程较新')
    case 'different':
      return t('有差异')
    default:
      return t('一致')
  }
}

function startSync() {
  if (!selectedItems.value.length || !diff.value) return
  const upload = direction.value === 'upload'
  const items = selectedItems.value.map((item) => ({
    name: item.name,
    replace: item.kind === 'file' && item.status !== (upload ? 'localOnly' : 'remoteOnly'),
  }))
  void transfers.sync(upload, items, diff.value.localPath, diff.value.remotePath)
  emit('close')
}
</script>

<template>
  <AppDialog
    :open="open"
    :title="t('目录对比与同步')"
    :icon="ArrowLeftRight"
    :width="680"
    flush
    :error="errorText"
    @close="emit('close')"
  >
    <div class="sync-shell">
      <div class="sync-head">
        <SegmentedControl v-model="direction" :label="t('同步方向')" :items="directionItems" fit />
        <div class="sync-controls">
          <label class="diff-toggle">
            <AppCheckbox v-model="onlyDiff" />
            <span>{{ t('仅显示差异') }}</span>
          </label>
          <AppTooltip :text="t('刷新')">
            <button type="button" class="icon-btn" :disabled="loading" :aria-label="t('刷新')" @click="loadDiff">
              <RefreshCw :size="14" :class="{ 'loading-spin': loading }" />
            </button>
          </AppTooltip>
        </div>
      </div>

      <div class="sync-paths">
        <span class="path-chip truncate">{{ localDir }}</span>
        <ArrowRight :size="13" class="path-arrow" :class="{ reverse: direction === 'download' }" aria-hidden="true" />
        <span class="path-chip truncate">{{ remoteDir }}</span>
      </div>

      <ScrollArea class="sync-scroll" padding="6px 14px" fade>
        <div v-if="loading && !diff" class="sync-state" role="status">
          <LoaderCircle :size="16" class="loading-spin" aria-hidden="true" />
          <span>{{ t('正在对比目录…') }}</span>
        </div>
        <p v-else-if="!visibleItems.length" class="sync-empty">
          {{ diff && !diff.localOnly && !diff.remoteOnly && !diff.modified ? t('两个目录当前完全一致') : t('暂无差异项') }}
        </p>
        <div v-else class="sync-list">
          <label
            v-for="item in visibleItems"
            :key="item.name"
            class="sync-row"
            :class="{ disabled: !isSyncableForDirection(item, direction) }"
          >
            <AppCheckbox
              :model-value="selected.has(item.name)"
              :disabled="!isSyncableForDirection(item, direction)"
              @update:model-value="(val) => toggleItem(item.name, val)"
            />
            <component :is="projectEntryIcon(item)" :size="16" class="sync-icon" aria-hidden="true" />
            <span class="sync-name truncate">{{ item.name }}</span>
            <span class="sync-status" :data-status="item.status">{{ statusLabel(item.status) }}</span>
            <span class="sync-sizes">
              <template v-if="item.kind === 'file'">
                <span>{{ item.status === 'remoteOnly' ? '—' : formatPreviewBytes(item.localSize ?? 0) }}</span>
                <span class="sep">/</span>
                <span>{{ item.status === 'localOnly' ? '—' : formatPreviewBytes(item.remoteSize ?? 0) }}</span>
              </template>
            </span>
          </label>
        </div>
      </ScrollArea>

      <div class="sync-foot">
        <span class="sync-count">{{ t('已选 {0} 项', selectedItems.length) }}</span>
        <div class="sync-actions">
          <button type="button" class="button" @click="emit('close')">{{ t('取消') }}</button>
          <button
            type="button"
            class="button primary"
            :disabled="loading || !selectedItems.length"
            @click="startSync"
          >
            {{ direction === 'upload' ? t('上传同步 ({0})', selectedItems.length) : t('下载同步 ({0})', selectedItems.length) }}
          </button>
        </div>
      </div>
    </div>
  </AppDialog>
</template>

<style scoped>
.sync-shell {
  display: flex;
  flex-direction: column;
  height: min(68vh, 520px);
  min-height: 320px;
}
.sync-head {
  flex: none;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 10px 16px;
  border-top: 1px solid var(--group-divider);
}
.sync-controls {
  display: inline-flex;
  align-items: center;
  gap: 10px;
}
.diff-toggle {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 12.5px;
  color: var(--label);
  cursor: pointer;
}
.sync-paths {
  flex: none;
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 0 16px 10px;
  border-bottom: 1px solid var(--group-divider);
}
.path-chip {
  flex: 1;
  min-width: 0;
  padding: 4px 8px;
  border-radius: 6px;
  background: var(--group-surface);
  font: 11.5px/1.3 var(--mono);
  color: var(--muted);
}
.path-arrow {
  flex: none;
  color: var(--accent);
  transition: transform 140ms var(--ease);
}
.path-arrow.reverse {
  transform: rotate(180deg);
}
.sync-scroll {
  flex: 1;
  min-height: 0;
}
.sync-state {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  padding: 36px 12px;
  color: var(--muted);
  font-size: 13px;
}
.sync-empty {
  padding: 36px 12px;
  text-align: center;
  color: var(--muted);
  font-size: 13px;
}
.sync-list {
  display: flex;
  flex-direction: column;
  gap: 1px;
}
.sync-row {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 34px;
  padding: 4px 8px;
  border-radius: 7px;
  cursor: pointer;
}
.sync-row:hover {
  background: var(--hover);
}
.sync-row.disabled {
  opacity: 0.45;
  cursor: default;
}
.sync-icon {
  flex: none;
  width: 16px;
  height: 16px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
}
.sync-icon :deep(svg) {
  width: 16px;
  height: 16px;
}
.sync-name {
  flex: 1;
  min-width: 0;
  font-size: 13px;
  color: var(--ink);
}
.sync-status {
  flex: none;
  padding: 1px 7px;
  border-radius: 5px;
  font-size: 11px;
  background: var(--group-surface);
  color: var(--muted);
}
.sync-status[data-status='localOnly'],
.sync-status[data-status='localNewer'] {
  background: var(--accent-soft);
  color: var(--accent);
}
.sync-status[data-status='remoteOnly'],
.sync-status[data-status='remoteNewer'] {
  background: color-mix(in srgb, var(--status-connected) 14%, transparent);
  color: var(--status-connected);
}
.sync-status[data-status='different'] {
  background: var(--broadcast-soft);
  color: var(--broadcast);
}
.sync-sizes {
  flex: none;
  display: inline-flex;
  align-items: center;
  gap: 4px;
  min-width: 112px;
  justify-content: flex-end;
  font: 11.5px/1.2 var(--mono);
  color: var(--muted);
  font-variant-numeric: tabular-nums;
}
.sync-sizes .sep {
  color: var(--placeholder);
}
.sync-foot {
  flex: none;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 12px 16px;
  border-top: 1px solid var(--group-divider);
}
.sync-count {
  font-size: 12.5px;
  color: var(--muted);
}
.sync-actions {
  display: inline-flex;
  align-items: center;
  gap: 8px;
}
</style>
