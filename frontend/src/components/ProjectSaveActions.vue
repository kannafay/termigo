<script setup lang="ts">
import { t } from '../i18n.ts'
import { ariaShortcuts, shortcutHint } from '../shortcuts'
import { computed, nextTick, shallowRef, watch } from 'vue'
import { Check, ChevronRight, CircleAlert, SaveAll } from 'lucide-vue-next'
import type { ProjectFile, ProjectFiles } from '../composables/useProjectFiles'
import AppDialog from './ui/AppDialog.vue'
import AppTooltip from './ui/AppTooltip.vue'

const { files } = defineProps<{ files: ProjectFiles }>()
const emit = defineEmits<{ focus: [] }>()
const { progress, dirty, failures, canSaveAll } = files
const details = shallowRef(false)
const saved = shallowRef(false)
const status = computed(() => {
  if (progress.value) return t('正在保存 {0}/{1}', progress.value.current, progress.value.total)
  if (failures.value.length) return t('{0} 个文件保存失败', failures.value.length)
  return saved.value && !dirty.value ? t('已全部保存') : ''
})

watch(progress, (current, previous, onCleanup) => {
  saved.value = !current && !!previous && !dirty.value
  if (!saved.value) return
  const timer = window.setTimeout(() => (saved.value = false), 1500)
  onCleanup(() => window.clearTimeout(timer))
})

function save(retry = false) {
  details.value = false
  if (retry) void files.retryFailed()
  else void files.saveAll()
  void nextTick(() => emit('focus'))
}
function inspect(file: ProjectFile) {
  details.value = false
  files.select(file)
  void nextTick(() => emit('focus'))
}
</script>

<template>
  <div class="save-actions">
    <span class="sr-only" role="status">{{ status }}</span>
    <AppTooltip v-if="failures.length && !progress" :text="status">
      <button class="icon-btn issues" :aria-label="t('查看保存失败的文件')" @click="details = true">
        <CircleAlert :size="15" />{{ failures.length }}
      </button>
    </AppTooltip>
    <AppTooltip :text="progress ? status : shortcutHint('saveAll')">
      <button
        class="icon-btn save-all"
        :aria-label="t('全部保存')"
        :aria-keyshortcuts="ariaShortcuts('saveAll')"
        :aria-busy="!!progress"
        :disabled="!canSaveAll"
        @click="save()"
      >
        <span v-if="progress" class="counter">{{ progress.current }}/{{ progress.total }}</span>
        <Check v-else-if="saved && !dirty" :size="15" />
        <SaveAll v-else :size="15" />
      </button>
    </AppTooltip>
    <AppDialog :open="details" :title="t('保存失败')" :icon="CircleAlert" @close="details = false">
      <button v-for="file in failures" :key="file.id" class="issue" @click="inspect(file)">
        <bdi>{{ file.fullPath }}</bdi>
        <span>{{ file.saveError.value }}</span>
        <ChevronRight :size="15" />
      </button>
      <template #actions>
        <button class="button" data-autofocus @click="details = false">{{ t('取消') }}</button>
        <button class="button primary" :disabled="!canSaveAll || !failures.length" @click="save(true)">
          {{ t('重试失败项') }}
        </button>
      </template>
    </AppDialog>
  </div>
</template>

<style scoped>
.save-actions {
  flex: none;
  display: flex;
  align-items: center;
  gap: 4px;
  margin-left: auto;
}
.save-all {
  min-width: var(--icon-button-size);
  width: auto;
}
.save-all:enabled,
.save-all[aria-busy='true'] {
  opacity: 1;
  color: var(--accent);
}
.issues,
.counter {
  font-size: 12px;
  font-variant-numeric: tabular-nums;
}
.issues {
  display: inline-flex;
  width: auto;
  padding-inline: 6px;
  gap: 5px;
  color: var(--error);
}
.issue {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  gap: 4px 10px;
  width: 100%;
  text-align: left;
  padding: 10px;
  border-radius: var(--control-radius);
  overflow-wrap: anywhere;
  font-size: 13px;
}
.issue:hover {
  background: var(--hover);
}
.issue span,
.issue svg {
  color: var(--muted);
}
.issue svg {
  grid-area: 1 / 2 / 3 / 3;
  align-self: center;
}
</style>
