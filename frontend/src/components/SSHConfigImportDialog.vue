<script setup lang="ts">
import { language, t } from '../i18n.ts'
import { computed, reactive, shallowRef, watch } from 'vue'
import { FileCode2, FileDown, Folder, FolderOpen, KeyRound, Network } from 'lucide-vue-next'
import { Hosts, type Host, type SSHConfigEntry, type SSHConfigPreview } from '../desktop'
import { useErrorMessage } from '../errors'
import { formatTarget } from '../composables/useHosts'
import AppCheckbox from './ui/AppCheckbox.vue'
import AppCombobox from './ui/AppCombobox.vue'
import AppDialog from './ui/AppDialog.vue'
import AppTooltip from './ui/AppTooltip.vue'
import ScrollArea from './ui/ScrollArea.vue'

const props = defineProps<{ open: boolean; groups: string[] }>()
const emit = defineEmits<{ close: []; imported: [hosts: Host[], group: string, added: number] }>()

const busy = shallowRef(false)
const scanning = shallowRef(false)
const error = useErrorMessage()
const preview = shallowRef<SSHConfigPreview>()
const targetGroup = shallowRef('')
const selected = reactive(new Set<string>())

const entries = computed(() => preview.value?.entries ?? [])
const importable = computed(() => entries.value.filter((entry) => !entry.duplicate))
const selectedList = computed(() =>
  importable.value.filter((entry) => selected.has(entry.alias)).map((entry) => entry.alias),
)

watch(
  () => props.open,
  (open) => {
    if (!open) return
    error.value = ''
    targetGroup.value = ''
    void scan(false)
  },
)

async function scan(pickFile: boolean) {
  if (scanning.value || busy.value) return
  scanning.value = true
  error.value = ''
  try {
    const result = await Hosts.PreviewSSHConfig(pickFile, language.value === 'en')
    if (result.cancelled) return
    preview.value = result
    selected.clear()
    for (const entry of result.entries ?? []) {
      if (!entry.duplicate) selected.add(entry.alias)
    }
  } catch (e) {
    error.value = e
  } finally {
    scanning.value = false
  }
}

function toggle(entry: SSHConfigEntry, value?: boolean) {
  if (entry.duplicate) return
  const next = value ?? !selected.has(entry.alias)
  if (next) selected.add(entry.alias)
  else selected.delete(entry.alias)
}

function selectAll() {
  for (const entry of importable.value) selected.add(entry.alias)
}

function clearSelection() {
  selected.clear()
}

async function confirmImport() {
  const current = preview.value
  if (!current?.token || !selectedList.value.length || busy.value) return
  busy.value = true
  error.value = ''
  try {
    const rawGroup = targetGroup.value.trim()
    const group = rawGroup === t('未分组') && !props.groups.includes(rawGroup) ? '' : rawGroup
    const result = await Hosts.ImportSSHConfig(current.token, selectedList.value, group)
    emit('imported', result.hosts ?? [], group, result.added)
  } catch (e) {
    error.value = e
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <AppDialog
    :open="open"
    :title="t('导入 ~/.ssh/config')"
    :icon="FileDown"
    :width="560"
    :busy="busy"
    :error="error"
    @close="emit('close')"
  >
    <div class="ssh-import">
      <div class="source-bar">
        <AppTooltip v-if="preview?.source" :text="preview.source" side="top">
          <span class="source-path truncate">{{ preview.source }}</span>
        </AppTooltip>
        <span v-else class="source-path truncate">~/.ssh/config</span>
        <button type="button" class="button compact-btn" :disabled="scanning || busy" @click="scan(true)">
          <FolderOpen :size="14" aria-hidden="true" />
          {{ t('选择文件…') }}
        </button>
      </div>

      <p v-if="scanning && !preview" class="empty-state" role="status">{{ t('正在解析 SSH 配置…') }}</p>

      <div v-else-if="preview?.missing || !entries.length" class="empty-state">
        <FileCode2 :size="26" class="empty-icon" aria-hidden="true" />
        <p role="status">
          {{ preview?.missing ? t('未找到 ~/.ssh/config') : t('未在配置中发现可导入的主机') }}
        </p>
        <button type="button" class="button compact-btn" :disabled="scanning || busy" @click="scan(true)">
          <FolderOpen :size="14" aria-hidden="true" />
          {{ t('选择其他配置文件…') }}
        </button>
      </div>

      <template v-else>
        <div class="controls">
          <div class="group-picker form">
            <AppCombobox
              v-model="targetGroup"
              :label="t('导入到分组')"
              :placeholder="t('未分组')"
              :empty-label="t('未分组')"
              :icon="Folder"
              :items="groups"
              :maxlength="40"
            />
          </div>
          <div class="selection-btns">
            <button
              type="button"
              class="text-btn"
              :disabled="!importable.length || selectedList.length === importable.length || busy"
              @click="selectAll"
            >
              {{ t('全选') }}
            </button>
            <button type="button" class="text-btn" :disabled="!selectedList.length || busy" @click="clearSelection">
              {{ t('清空') }}
            </button>
          </div>
        </div>

        <ScrollArea class="entries-scroll" fade>
          <div class="entries" role="group" :aria-label="t('发现的 SSH 主机')">
            <div
              v-for="entry in entries"
              :key="entry.alias"
              class="entry"
              :class="{ duplicate: entry.duplicate, checked: selected.has(entry.alias) }"
              @click="toggle(entry)"
            >
              <AppCheckbox
                :model-value="selected.has(entry.alias)"
                :disabled="entry.duplicate || busy"
                :aria-label="entry.alias"
                @click.stop
                @update:model-value="toggle(entry, $event)"
              />
              <div class="entry-main">
                <div class="entry-top">
                  <span class="entry-alias truncate">{{ entry.alias }}</span>
                  <span v-if="entry.duplicate" class="pill muted">{{ t('已存在') }}</span>
                  <span v-if="entry.host.auth === 'key'" class="pill">
                    <KeyRound :size="11" aria-hidden="true" />
                    {{ t('私钥') }}
                  </span>
                  <span v-if="entry.jumpAliases?.length" class="pill">
                    <Network :size="11" aria-hidden="true" />
                    {{ entry.jumpAliases.join(' → ') }}
                  </span>
                  <span v-if="entry.host.forwards?.length" class="pill">
                    {{ t('转发 ×{0}', entry.host.forwards.length) }}
                  </span>
                  <span v-if="entry.host.agentForward" class="pill">Agent</span>
                </div>
                <span class="entry-target truncate">{{ formatTarget(entry.host) }}</span>
              </div>
            </div>
          </div>
        </ScrollArea>
      </template>
    </div>

    <template #actions>
      <span v-if="entries.length" class="summary-count">
        {{ t('已选 {0} / {1}', selectedList.length, importable.length) }}
      </span>
      <button type="button" class="button" :disabled="busy" @click="emit('close')">{{ t('取消') }}</button>
      <button
        type="button"
        class="button primary"
        :disabled="busy || scanning || !selectedList.length"
        @click="confirmImport"
      >
        {{ busy ? t('导入中…') : t('导入所选（{0}）', selectedList.length) }}
      </button>
    </template>
  </AppDialog>
</template>

<style scoped>
.ssh-import {
  display: grid;
  gap: 12px;
}
.source-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 8px 10px 8px 12px;
  border-radius: 8px;
  border: 1px solid var(--separator);
  background: var(--surface-card);
}
.source-path {
  flex: 1;
  min-width: 0;
  font: 12px/1.4 var(--mono);
  color: var(--muted);
}
.compact-btn {
  height: 30px;
  padding-inline: 10px;
  font-size: 12.5px;
  flex-shrink: 0;
}
.controls {
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  gap: 12px;
}
.group-picker {
  flex: 1;
  min-width: 0;
  max-width: 240px;
}
.selection-btns {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  height: var(--control-height);
}
.text-btn {
  height: 28px;
  padding: 0 8px;
  border-radius: 6px;
  font-size: 12.5px;
  color: var(--label);
}
.text-btn:hover:not(:disabled) {
  background: var(--hover);
  color: var(--ink);
}
.text-btn:disabled {
  opacity: 0.4;
}
.entries-scroll {
  max-height: min(260px, 42vh);
  border: 1px solid var(--separator);
  border-radius: 10px;
  background: var(--surface-card);
}
.entries {
  display: grid;
  align-content: start;
  padding: 4px;
  gap: 2px;
}
.entry {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 6px 10px 6px 6px;
  border-radius: 7px;
  cursor: pointer;
}
.entry:hover:not(.duplicate) {
  background: var(--hover);
}
.entry.checked {
  background: color-mix(in srgb, var(--accent-soft) 55%, transparent);
}
.entry.duplicate {
  opacity: 0.55;
  cursor: default;
}
.entry-main {
  flex: 1;
  min-width: 0;
  display: grid;
  gap: 2px;
}
.entry-top {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
}
.entry-alias {
  font-size: 13px;
  font-weight: 500;
  color: var(--ink);
}
.entry-target {
  font: 12px/1.35 var(--mono);
  color: var(--muted);
}
.pill {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  height: 19px;
  padding: 0 6px;
  border-radius: 999px;
  background: var(--highlight);
  color: var(--accent);
  font-size: 11px;
  line-height: 1;
}
.pill.muted {
  background: var(--hover);
  color: var(--muted);
}
.empty-state {
  display: grid;
  justify-items: center;
  gap: 10px;
  padding: 28px 16px;
  border: 1px dashed var(--border);
  border-radius: 10px;
  color: var(--muted);
  font-size: 13px;
}
.empty-icon {
  stroke-width: 1.5;
}
.summary-count {
  margin-right: auto;
  font-size: 12.5px;
  color: var(--muted);
  font-variant-numeric: tabular-nums;
}
</style>
