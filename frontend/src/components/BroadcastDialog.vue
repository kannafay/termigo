<script setup lang="ts">
import { t } from '../i18n.ts'
import { computed, shallowRef, watch } from 'vue'
import { CircleOff, Columns2, ListChecks, Radio } from 'lucide-vue-next'
import { useBroadcastContext, type BroadcastMode } from '../composables/useBroadcast'
import AppCheckbox from './ui/AppCheckbox.vue'
import AppDialog from './ui/AppDialog.vue'
import ScrollArea from './ui/ScrollArea.vue'
import SegmentedControl from './ui/SegmentedControl.vue'

const broadcast = useBroadcastContext()
const draftMode = shallowRef<BroadcastMode>('off')
const picked = shallowRef<Set<string>>(new Set())

const modeOptions = computed(() => [
  { value: 'off', label: t('关闭'), icon: CircleOff },
  { value: 'tab', label: t('当前页签'), icon: Columns2 },
  { value: 'selected', label: t('多选会话'), icon: ListChecks },
])

const currentTabTargets = computed(() => {
  const tabKey = broadcast.dialogTabKey.value
  if (tabKey === null) return []
  return broadcast.targets.value.filter((item) => item.tabKey === tabKey && item.ready())
})

const groupedTargets = computed(() => {
  const groups = new Map<
    number,
    { tabKey: number; title: string; detail: string; items: { id: string; paneKey: number; index: number }[] }
  >()
  for (const item of broadcast.targets.value) {
    if (!item.ready()) continue
    let entry = groups.get(item.tabKey)
    if (!entry) {
      entry = { tabKey: item.tabKey, title: item.title, detail: item.detail, items: [] }
      groups.set(item.tabKey, entry)
    }
    entry.items.push({ id: item.id, paneKey: item.paneKey, index: entry.items.length + 1 })
  }
  return [...groups.values()]
})

const allLiveIds = computed(() => groupedTargets.value.flatMap((group) => group.items.map((item) => item.id)))

const canApply = computed(() => {
  if (draftMode.value === 'off') return true
  if (draftMode.value === 'tab') return currentTabTargets.value.length >= 2
  return picked.value.size > 0
})

function prunePicked(liveIds: readonly string[]) {
  const liveSet = new Set(liveIds)
  const filtered = [...picked.value].filter((id) => liveSet.has(id))
  if (filtered.length !== picked.value.size) {
    picked.value = new Set(filtered)
  }
}

watch(
  () => broadcast.dialogOpen.value,
  (open) => {
    if (!open) return
    const currentMode = broadcast.mode.value
    const tabKey = broadcast.dialogTabKey.value
    const liveSet = new Set(allLiveIds.value)
    if (currentMode === 'selected') {
      draftMode.value = 'selected'
      picked.value = new Set([...broadcast.selectedIds.value].filter((id) => liveSet.has(id)))
    } else if (currentMode === 'tab' && broadcast.scopeTabKey.value === tabKey) {
      draftMode.value = 'tab'
      picked.value = new Set()
    } else if (currentTabTargets.value.length >= 2) {
      draftMode.value = 'tab'
      picked.value = new Set()
    } else {
      draftMode.value = 'selected'
      picked.value = new Set(allLiveIds.value)
    }
  },
)

watch(allLiveIds, (liveIds) => {
  if (broadcast.dialogOpen.value) prunePicked(liveIds)
})

function toggleId(id: string, checked: boolean) {
  const next = new Set(picked.value)
  if (checked) next.add(id)
  else next.delete(id)
  picked.value = next
}

function selectAll() {
  picked.value = new Set(allLiveIds.value)
}

function clearAll() {
  picked.value = new Set()
}

function apply() {
  if (!canApply.value) return
  if (draftMode.value === 'off') {
    broadcast.stop()
  } else if (draftMode.value === 'tab') {
    const tabKey = broadcast.dialogTabKey.value
    if (tabKey !== null) broadcast.setTabBroadcast(tabKey)
  } else {
    broadcast.setSelectedBroadcast(picked.value)
  }
  broadcast.closeDialog()
}
</script>

<template>
  <AppDialog
    :open="broadcast.dialogOpen.value"
    :title="t('广播输入')"
    :icon="Radio"
    :width="520"
    @close="broadcast.closeDialog()"
  >
    <div class="broadcast-body">
      <SegmentedControl v-model="draftMode" :label="t('广播范围')" :items="modeOptions" />
      <p v-if="draftMode === 'off'" class="note">
        {{ t('仅向当前聚焦的终端发送输入。') }}
      </p>
      <div v-else-if="draftMode === 'tab'" class="panel-note">
        <p v-if="currentTabTargets.length >= 2" class="note">
          {{ t('将同时向当前页签内的 {0} 个活跃分屏发送键盘输入和粘贴内容。', currentTabTargets.length) }}
        </p>
        <p v-else class="warning" role="status">
          {{ t('当前页签仅有 1 个活跃终端，请先分屏或切换到「多选会话」。') }}
        </p>
      </div>
      <div v-else class="selection">
        <div class="selection-bar">
          <span class="selection-count">{{ t('已选 {0} / {1} 个会话', picked.size, allLiveIds.length) }}</span>
          <div class="selection-actions">
            <button type="button" class="text-action link-btn" :disabled="!allLiveIds.length" @click="selectAll">
              {{ t('全选') }}
            </button>
            <button type="button" class="text-action link-btn" :disabled="!picked.size" @click="clearAll">
              {{ t('清空') }}
            </button>
          </div>
        </div>
        <ScrollArea v-if="groupedTargets.length" class="target-scroll" fade padding="2px">
          <div class="target-list">
            <div v-for="group in groupedTargets" :key="group.tabKey" class="target-group">
              <div v-for="item in group.items" :key="item.id" class="target-row">
                <AppCheckbox
                  :model-value="picked.has(item.id)"
                  @update:model-value="toggleId(item.id, $event)"
                >
                  <span class="target-info">
                    <span class="target-name truncate">
                      {{ group.title }}
                      <span v-if="group.items.length > 1" class="pane-tag">{{ t('分屏 {0}', item.index) }}</span>
                    </span>
                    <small v-if="group.detail" class="target-detail truncate">{{ group.detail }}</small>
                  </span>
                </AppCheckbox>
              </div>
            </div>
          </div>
        </ScrollArea>
        <p v-else class="empty" role="status">{{ t('暂无可广播的活跃终端') }}</p>
      </div>
      <small v-if="draftMode !== 'off'" class="safety-hint">
        {{ t('只有在广播列表内的终端才会同步输入；切换到其他页签不会误发。') }}
      </small>
      <div class="actions">
        <button
          v-if="broadcast.mode.value !== 'off'"
          type="button"
          class="button stop-btn"
          @click="broadcast.stop(), broadcast.closeDialog()"
        >
          {{ t('停止广播') }}
        </button>
        <button type="button" class="button" @click="broadcast.closeDialog()">{{ t('取消') }}</button>
        <button type="button" class="button primary" data-autofocus :disabled="!canApply" @click="apply">
          {{ draftMode === 'off' ? t('确定') : t('开始广播') }}
        </button>
      </div>
    </div>
  </AppDialog>
</template>

<style scoped>
.broadcast-body {
  display: grid;
  gap: 14px;
}
.note,
.panel-note {
  padding: 12px 14px;
  border-radius: 10px;
  border: 1px solid var(--separator);
  background: var(--surface-card);
}
.panel-note .note {
  padding: 0;
  border: 0;
  background: transparent;
}
.note {
  color: var(--label);
  font-size: 13px;
  line-height: 1.55;
  margin: 0;
}
.selection {
  display: grid;
  gap: 8px;
}
.selection-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}
.selection-count {
  font-size: 12px;
  color: var(--muted);
}
.selection-actions {
  display: flex;
  align-items: center;
  gap: 10px;
}
.link-btn {
  font-size: 12px;
  color: var(--accent);
  padding: 2px 4px;
  border-radius: 5px;
}
.link-btn:enabled:hover {
  background: var(--accent-soft);
}
.target-scroll {
  max-height: min(240px, 38vh);
  border-radius: 10px;
  border: 1px solid var(--separator);
  background: var(--surface-card);
}
.target-list {
  display: grid;
  align-content: start;
  padding: 4px;
  gap: 2px;
}
.target-row {
  display: flex;
  align-items: center;
  padding: 2px 6px;
  border-radius: 7px;
}
.target-row:hover {
  background: var(--hover);
}
.target-row :deep(.checkbox) {
  flex: 1;
  min-width: 0;
  justify-content: flex-start;
  padding: 4px 0;
  text-align: left;
}
.target-info {
  display: grid;
  min-width: 0;
  flex: 1;
}
.target-name {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  color: var(--ink);
  font-size: 13px;
}
.pane-tag {
  font-size: 11px;
  color: var(--muted);
  padding: 0 5px;
  border-radius: 4px;
  background: var(--key-surface);
  border: 1px solid var(--separator);
}
.target-detail {
  color: var(--muted);
  font-size: 12px;
  font-family: var(--mono);
}
.safety-hint {
  color: var(--muted);
  font-size: 12px;
  line-height: 1.45;
}
.empty {
  padding: 20px 0;
  text-align: center;
  color: var(--muted);
  font-size: 13px;
}
.stop-btn {
  margin-inline-end: auto;
}
</style>
