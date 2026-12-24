<script setup lang="ts">
import { t } from '../i18n.ts'
import { computed, shallowRef, watch } from 'vue'
import { LayoutGrid, Play, RefreshCw, Save, Trash2 } from 'lucide-vue-next'
import type { Host } from '../desktop'
import type { Tab } from '../composables/useTabs'
import {
  capturePresetTabs,
  deletePreset,
  describePreset,
  maxPresets,
  overwritePreset,
  savePreset,
  sessionPresets,
  type SessionPreset,
} from '../workspace/presets'
import AppDialog from './ui/AppDialog.vue'
import AppTooltip from './ui/AppTooltip.vue'
import ScrollArea from './ui/ScrollArea.vue'

const props = defineProps<{ open: boolean; tabs: Tab[]; hosts: Host[] }>()
const emit = defineEmits<{ close: []; restore: [preset: SessionPreset] }>()

const name = shallowRef('')
const error = shallowRef('')
const captured = computed(() => capturePresetTabs(props.tabs))
const items = computed(() =>
  sessionPresets.value.map((preset) => ({
    preset,
    info: describePreset(preset, props.hosts),
  })),
)

watch(
  () => props.open,
  (open) => {
    if (!open) return
    name.value = ''
    error.value = ''
  },
)

function create() {
  const trimmed = name.value.trim()
  if (!trimmed) {
    error.value = t('请输入预设名称')
    return
  }
  if (!captured.value.length) {
    error.value = t('当前没有可保存的已打开会话')
    return
  }
  if (sessionPresets.value.length >= maxPresets) {
    error.value = t('最多保存 {0} 个会话预设', maxPresets)
    return
  }
  if (!savePreset(trimmed, captured.value)) {
    error.value = t('无法保存会话预设，请检查本地存储空间')
    return
  }
  name.value = ''
  error.value = ''
}

function update(id: string) {
  if (!captured.value.length) return
  if (!overwritePreset(id, captured.value)) {
    error.value = t('无法保存会话预设，请检查本地存储空间')
  }
}

function launch(preset: SessionPreset) {
  emit('restore', preset)
  emit('close')
}
</script>

<template>
  <AppDialog
    :open="open"
    :title="t('会话预设')"
    :icon="LayoutGrid"
    :width="560"
    :error="error"
    @close="emit('close')"
  >
    <div class="presets">
      <form class="form save-row" novalidate @submit.prevent="create">
        <input
          v-model="name"
          :aria-label="t('预设名称')"
          :placeholder="t('保存当前工作区为预设…')"
          maxlength="60"
          spellcheck="false"
          autocomplete="off"
          @input="error = ''"
        />
        <button type="submit" class="button primary" :disabled="!captured.length || !name.trim()">
          <Save :size="14" aria-hidden="true" />
          {{ t('保存当前（{0}）', captured.length) }}
        </button>
      </form>

      <ScrollArea v-if="items.length" class="list-scroll" fade>
        <div class="list">
          <div v-for="{ preset, info } in items" :key="preset.id" class="preset-card">
            <div class="preset-main">
              <div class="preset-top">
                <span class="preset-name truncate">{{ preset.name }}</span>
                <span class="pill">{{ t('{0} 标签 · {1} 屏', info.tabCount, info.paneCount) }}</span>
                <span v-if="info.missingHosts" class="pill warn">
                  {{ t('缺少 {0} 台主机', info.missingHosts) }}
                </span>
              </div>
              <div v-if="info.labels.length" class="chips">
                <span v-for="(label, idx) in info.labels.slice(0, 5)" :key="idx" class="chip truncate">
                  {{ label }}
                </span>
                <span v-if="info.labels.length > 5" class="chip">+{{ info.labels.length - 5 }}</span>
              </div>
            </div>
            <div class="preset-actions">
              <button
                type="button"
                class="button primary compact-btn"
                :disabled="!info.availableTabs"
                @click="launch(preset)"
              >
                <Play :size="13" aria-hidden="true" />
                {{ t('恢复预设') }}
              </button>
              <AppTooltip v-if="captured.length" :text="t('用当前标签覆盖')" side="top">
                <button
                  type="button"
                  class="icon-btn"
                  :aria-label="t('用当前标签覆盖')"
                  @click="update(preset.id)"
                >
                  <RefreshCw :size="14" />
                </button>
              </AppTooltip>
              <AppTooltip :text="t('删除预设')" side="top">
                <button
                  type="button"
                  class="icon-btn danger-btn"
                  :aria-label="t('删除预设')"
                  @click="deletePreset(preset.id)"
                >
                  <Trash2 :size="14" />
                </button>
              </AppTooltip>
            </div>
          </div>
        </div>
      </ScrollArea>
      <div v-else class="empty" role="status">
        <LayoutGrid :size="24" class="empty-icon" aria-hidden="true" />
        <p>{{ t('暂无保存的会话预设') }}</p>
      </div>
    </div>
  </AppDialog>
</template>

<style scoped>
.presets {
  display: grid;
  gap: 14px;
}
.save-row {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  gap: 8px;
}
.list-scroll {
  max-height: min(320px, 48vh);
  margin-inline-end: calc(-1 * var(--scrollbar-space));
}
.list {
  display: grid;
  align-content: start;
  gap: 8px;
}
.preset-card {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 10px 12px;
  border-radius: 10px;
  border: 1px solid var(--separator);
  background: var(--surface-card);
}
.preset-main {
  flex: 1;
  min-width: 0;
  display: grid;
  gap: 6px;
}
.preset-top {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
}
.preset-name {
  font-size: 13.5px;
  font-weight: 500;
  color: var(--ink);
}
.pill {
  display: inline-flex;
  align-items: center;
  height: 19px;
  padding: 0 7px;
  border-radius: 999px;
  background: var(--highlight);
  color: var(--accent);
  font-size: 11px;
  line-height: 1;
}
.pill.warn {
  background: var(--danger-soft);
  color: var(--error);
}
.chips {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
}
.chip {
  max-width: 150px;
  padding: 2px 7px;
  border-radius: 5px;
  background: var(--hover);
  color: var(--muted);
  font: 11.5px/1.3 var(--mono);
}
.preset-actions {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  flex-shrink: 0;
}
.compact-btn {
  height: 30px;
  padding-inline: 10px;
  font-size: 12.5px;
}
.danger-btn:hover {
  background: var(--danger-soft);
  color: var(--error);
}
.empty {
  display: grid;
  justify-items: center;
  gap: 8px;
  padding: 28px 16px;
  border: 1px dashed var(--border);
  border-radius: 10px;
  color: var(--muted);
  font-size: 13px;
}
.empty-icon {
  stroke-width: 1.5;
}
</style>
