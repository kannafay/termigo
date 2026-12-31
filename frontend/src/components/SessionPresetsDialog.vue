<script setup lang="ts">
import { t } from '../i18n.ts'
import { computed, shallowRef, watch } from 'vue'
import { Folder, LayoutGrid, Play, RefreshCw, Save, Trash2 } from 'lucide-vue-next'
import type { Host } from '../desktop'
import type { Tab } from '../composables/useTabs'
import { hostBadgeStyle } from '../hosts/appearance'
import { toast } from '../toast'
import {
  capturePresetTabs,
  deletePreset,
  describePreset,
  maxPresets,
  overwritePreset,
  savePreset,
  sessionPresets,
  type PresetTabEntry,
  type SessionPreset,
} from '../workspace/presets'
import { hostIconComponent } from './hostAppearance'
import { shellIcon } from './shellIcon'
import AppDialog from './ui/AppDialog.vue'
import AppTooltip from './ui/AppTooltip.vue'
import ScrollArea from './ui/ScrollArea.vue'

const props = defineProps<{ open: boolean; tabs: Tab[]; hosts: Host[] }>()
const emit = defineEmits<{ close: []; restore: [preset: SessionPreset] }>()

const name = shallowRef('')
const error = shallowRef('')
const captured = computed(() => capturePresetTabs(props.tabs))
const canSave = computed(() => captured.value.length > 0 && name.value.trim().length > 0)
const items = computed(() =>
  sessionPresets.value.map((preset) => {
    const info = describePreset(preset, props.hosts)
    const countLabel =
      info.paneCount > info.tabCount
        ? t('{0} 标签 · {1} 屏', info.tabCount, info.paneCount)
        : info.tabCount === 1
          ? t('1 个标签')
          : t('{0} 个标签', info.tabCount)
    const sole = info.tabCount === 1 && info.entries.length === 1 ? info.entries[0] : undefined
    return {
      preset,
      info,
      countLabel,
      sole,
      visibleEntries: info.entries.slice(0, 4),
      extraCount: Math.max(0, info.entries.length - 4),
    }
  }),
)

watch(
  () => props.open,
  (open) => {
    if (!open) return
    name.value = ''
    error.value = ''
  },
)

function entryIcon(entry: PresetTabEntry) {
  if (entry.kind === 'local') return shellIcon(entry.shell)
  if (entry.kind === 'sftp') return Folder
  return hostIconComponent(entry.hostIcon)
}

function badgeStyle(entry?: PresetTabEntry) {
  if (!entry) return undefined
  if (entry.kind === 'local') return { background: 'var(--host-brand-bg)' }
  if (entry.kind === 'host') return hostBadgeStyle(entry.hostColor, entry.hostIcon)
  return undefined
}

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

function update(preset: SessionPreset) {
  if (!captured.value.length) return
  if (!overwritePreset(preset.id, captured.value)) {
    error.value = t('无法保存会话预设，请检查本地存储空间')
    return
  }
  error.value = ''
  toast.success(t('已更新预设「{0}」', preset.name))
}

function removePreset(id: string) {
  if (!deletePreset(id)) {
    error.value = t('无法保存会话预设，请检查本地存储空间')
    return
  }
  error.value = ''
}

function launch(preset: SessionPreset, available: number) {
  if (!available) return
  emit('restore', preset)
  emit('close')
}
</script>

<template>
  <AppDialog
    :open="open"
    :title="t('会话预设')"
    :icon="LayoutGrid"
    :width="520"
    :error="error"
    @close="emit('close')"
  >
    <div class="presets">
      <form class="form save-row" novalidate @submit.prevent="create">
        <input
          v-model="name"
          data-autofocus
          :aria-label="t('预设名称')"
          :placeholder="t('保存当前工作区为预设')"
          maxlength="60"
          spellcheck="false"
          autocomplete="off"
          @input="error = ''"
        />
        <button type="submit" class="button save-btn" :class="{ primary: canSave }" :disabled="!canSave">
          <Save :size="14" aria-hidden="true" />
          {{ t('保存当前 ({0})', captured.length) }}
        </button>
      </form>

      <div v-if="items.length" class="list-card">
        <ScrollArea class="list-scroll" fade padding="0">
          <div class="list">
            <div
              v-for="{ preset, info, countLabel, sole, visibleEntries, extraCount } in items"
              :key="preset.id"
              class="preset-row"
              @dblclick="launch(preset, info.availableTabs)"
            >
              <div class="preset-main">
                <span class="preset-badge" :style="badgeStyle(sole)" aria-hidden="true">
                  <component :is="sole ? entryIcon(sole) : LayoutGrid" :size="15" />
                </span>
                <div class="preset-copy">
                  <div class="preset-top">
                    <span class="preset-name truncate">{{ preset.name }}</span>
                    <span class="preset-meta">{{ countLabel }}</span>
                    <span v-if="info.missingHosts" class="warn-tag">
                      {{ t('缺少 {0} 台主机', info.missingHosts) }}
                    </span>
                  </div>
                  <AppTooltip
                    v-if="visibleEntries.length"
                    :text="info.labels.join('\n')"
                    side="top"
                    :when-truncated="extraCount === 0"
                  >
                    <div class="preset-sessions">
                      <template v-for="(entry, idx) in visibleEntries" :key="idx">
                        <span v-if="idx > 0" class="session-sep" aria-hidden="true">·</span>
                        <span class="session-item">
                          <component v-if="!sole" :is="entryIcon(entry)" :size="12" class="session-icon" aria-hidden="true" />
                          <span class="truncate">{{ entry.label }}</span>
                        </span>
                      </template>
                      <span v-if="extraCount > 0" class="session-more">+{{ extraCount }}</span>
                    </div>
                  </AppTooltip>
                </div>
              </div>
              <div class="preset-actions" @dblclick.stop>
                <button
                  type="button"
                  class="restore-btn"
                  :aria-label="t('恢复预设')"
                  :disabled="!info.availableTabs"
                  @click="launch(preset, info.availableTabs)"
                >
                  <Play :size="11" aria-hidden="true" />
                  <span>{{ t('打开') }}</span>
                </button>
                <AppTooltip v-if="captured.length" :text="t('用当前标签覆盖')" side="top">
                  <button
                    type="button"
                    class="icon-btn action-btn"
                    :aria-label="t('用当前标签覆盖')"
                    @click="update(preset)"
                  >
                    <RefreshCw :size="13.5" />
                  </button>
                </AppTooltip>
                <AppTooltip :text="t('删除预设')" side="top">
                  <button
                    type="button"
                    class="icon-btn action-btn danger"
                    :aria-label="t('删除预设')"
                    @click="removePreset(preset.id)"
                  >
                    <Trash2 :size="13.5" />
                  </button>
                </AppTooltip>
              </div>
            </div>
          </div>
        </ScrollArea>
      </div>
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
  grid-template-columns: minmax(0, 1fr);
  gap: 12px;
}
.save-row {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  gap: 8px;
}
.save-btn {
  padding-inline: 14px;
  gap: 6px;
  font-size: 13px;
}
.list-card {
  border-radius: 10px;
  background: var(--group-surface);
  overflow: hidden;
}
.list-scroll {
  max-height: min(420px, 56vh);
}
.list {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  align-content: start;
}
.preset-row {
  position: relative;
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
  padding: 9px 12px 9px 14px;
}
.preset-row + .preset-row::before {
  content: '';
  position: absolute;
  top: 0;
  left: 14px;
  right: 14px;
  height: 0;
  border-top: 1px solid var(--group-divider);
  pointer-events: none;
}
.preset-row:hover {
  background: var(--hover);
}
.preset-main {
  flex: 1;
  min-width: 0;
  display: flex;
  align-items: center;
  gap: 10px;
}
.preset-badge {
  flex: none;
  display: grid;
  place-items: center;
  width: 28px;
  height: 28px;
  border-radius: 7px;
  background: var(--accent-soft);
  color: var(--accent);
}
.preset-copy {
  flex: 1;
  min-width: 0;
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 2px;
}
.preset-top {
  display: flex;
  align-items: center;
  gap: 7px;
  min-width: 0;
}
.preset-name {
  font-size: 13.5px;
  font-weight: 500;
  color: var(--ink);
  line-height: 1.3;
}
.preset-meta {
  flex: none;
  color: var(--muted);
  font-size: 11.5px;
  font-variant-numeric: tabular-nums;
  line-height: 1.3;
}
.warn-tag {
  flex: none;
  display: inline-flex;
  align-items: center;
  height: 18px;
  padding: 0 6px;
  border-radius: 4px;
  background: var(--danger-soft);
  color: var(--error);
  font-size: 11px;
  font-weight: 500;
  line-height: 1;
}
.preset-sessions {
  display: flex;
  align-items: center;
  gap: 5px;
  min-width: 0;
  overflow: hidden;
  color: var(--muted);
  font-size: 12px;
  line-height: 1.35;
}
.session-item {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  min-width: 0;
  max-width: 140px;
}
.session-icon {
  flex: none;
  color: var(--muted);
}
.session-sep {
  flex: none;
  opacity: 0.55;
}
.session-more {
  flex: none;
  font-size: 11px;
  font-variant-numeric: tabular-nums;
  opacity: 0.85;
}
.preset-actions {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  flex-shrink: 0;
}
.restore-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 4px;
  height: 26px;
  padding: 0 9px;
  border-radius: 6px;
  background: var(--accent-soft);
  color: var(--accent);
  font-size: 12px;
  font-weight: 500;
  white-space: nowrap;
}
.restore-btn:enabled:hover {
  background: var(--accent-fill);
  color: var(--accent-ink);
}
.action-btn {
  width: 26px;
  height: 26px;
  border-radius: 6px;
}
.action-btn.danger:enabled:hover {
  background: var(--danger-soft);
  color: var(--error);
}
.empty {
  display: grid;
  justify-items: center;
  gap: 8px;
  padding: 28px 16px;
  border-radius: 10px;
  background: var(--group-surface);
  color: var(--muted);
  font-size: 13px;
}
.empty-icon {
  stroke-width: 1.5;
}
</style>
