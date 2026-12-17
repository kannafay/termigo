<script setup lang="ts">
import { remoteName, splitRemotePath } from '../filePaths.ts'
import { t } from '../i18n.ts'
import { shortcutHint } from '../shortcuts'
import { computed } from 'vue'
import { ChevronRight, FolderCode, Pencil } from 'lucide-vue-next'
import AppTooltip from './ui/AppTooltip.vue'

const { root, path } = defineProps<{ root: string; path: string }>()
defineEmits<{ navigate: [path: string]; edit: [] }>()

const crumbs = computed(() => {
  const base = { name: remoteName(root), path: root }
  const parents = []
  let folder = path
  while (folder !== root && parents.length < 3) {
    const parent = splitRemotePath(folder)
    parents.unshift({ name: parent.name, path: folder })
    folder = parent.path
  }
  if (folder !== root) parents[0]!.name = '…'
  return [base, ...parents]
})
</script>

<template>
  <nav class="breadcrumbs" :aria-label="t('项目路径')">
    <FolderCode :size="16" />
    <template v-for="(item, index) in crumbs" :key="item.path">
      <ChevronRight v-if="index" :size="13" />
      <AppTooltip :text="item.path">
        <button
          class="crumb truncate"
          :class="{ gap: item.name === '…' }"
          :aria-current="path === item.path ? 'location' : undefined"
          :aria-label="item.path"
          @click="$emit('navigate', item.path)"
        >
          {{ item.name }}
        </button>
      </AppTooltip>
    </template>
    <AppTooltip :text="shortcutHint('address')">
      <button class="icon-btn" :aria-label="t('编辑项目路径')" @click="$emit('edit')"><Pencil :size="14" /></button>
    </AppTooltip>
  </nav>
</template>

<style scoped>
.breadcrumbs {
  display: flex;
  align-items: center;
  height: 36px;
  min-width: 0;
  padding: 0 4px 0 12px;
  font-size: 13px;
  color: var(--muted);
  border: 1px solid var(--search-border);
  border-radius: var(--control-radius);
  background: var(--quick);
}
.breadcrumbs > svg {
  flex: none;
}
.breadcrumbs > svg:first-child {
  color: var(--accent);
  margin-right: 4px;
}
.crumb {
  min-width: 0;
  padding-inline: 6px;
  height: 26px;
  border-radius: 5px;
}
.crumb:first-of-type:not([aria-current]),
.crumb[aria-current]:not(:first-of-type) {
  flex-shrink: 0;
  max-width: 26%;
}
.crumb.gap {
  flex: none;
  padding-inline: 2px;
}
.crumb[aria-current] {
  color: var(--ink);
  font-weight: 600;
}
.crumb:hover {
  color: var(--ink);
  background: var(--hover);
}
.icon-btn {
  flex: none;
  margin-left: auto;
}
@media (prefers-reduced-motion: no-preference) {
  .crumb {
    transition:
      background-color 120ms var(--ease),
      color 120ms var(--ease);
  }
}
</style>
