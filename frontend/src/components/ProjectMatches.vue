<script setup lang="ts">
import { t } from '../i18n.ts'
import { computed, shallowRef } from 'vue'
import { ChevronRight } from 'lucide-vue-next'
import { projectFileIcon } from './projectFileIcon'
import type { Match, Result } from '../editor/projectSearch'
import AppCheckbox from './ui/AppCheckbox.vue'
import AppTooltip from './ui/AppTooltip.vue'
import ScrollArea from './ui/ScrollArea.vue'

const { results, replacing, replacement, excluded } = defineProps<{
  results: Result[]
  replacing: boolean
  replacement: string
  excluded: ReadonlySet<Match>
}>()
defineEmits<{ open: [file: Result, hit: Match]; toggle: [hit: Match, checked: boolean] }>()

function included(file: Result, hit: Match) {
  return !file.readOnly && hit.value !== replacement && !excluded.has(hit)
}

const limit = shallowRef(80)
const groups = computed(() => {
  const rows = []
  let remaining = limit.value
  for (const file of results) {
    if (remaining <= 0) break
    rows.push({ file, hits: file.matches.slice(0, remaining) })
    remaining -= file.matches.length
  }
  return { rows, more: results.reduce((n, file) => n + file.matches.length, 0) > limit.value }
})
</script>

<template>
  <ScrollArea class="matches" :aria-label="t('项目搜索结果')" fade>
    <section v-for="{ file, hits } in groups.rows" :key="file.relative">
      <header>
        <component :is="projectFileIcon(file.name)" :size="15" />
        <AppTooltip :text="file.relative">
          <bdi class="truncate">{{ file.relative }}</bdi>
        </AppTooltip>
        <span v-if="file.draft">{{ t('草稿') }}</span>
        <span v-if="file.readOnly">{{ t('只读') }}</span>
        <span class="count">{{ file.matches.length }}</span>
      </header>
      <div v-for="hit in hits" :key="hit.offset" class="row">
        <AppCheckbox
          v-if="replacing"
          :disabled="!!file.readOnly || hit.value === replacement"
          :model-value="included(file, hit)"
          :aria-label="t('选择 {0} 第 {1} 行第 {2} 列', file.relative, hit.line, hit.column)"
          @update:model-value="$emit('toggle', hit, $event)"
        />
        <button
          class="match"
          :aria-label="t('{0} 第 {1} 行第 {2} 列', file.relative, hit.line, hit.column)"
          @click="$emit('open', file, hit)"
        >
          <span class="line">{{ hit.line }}</span>
          <code :class="{ preview: replacing && included(file, hit) }">
            <span class="before" dir="rtl"
              ><bdi dir="ltr">{{ hit.before }}</bdi></span
            ><mark>{{ hit.value }}</mark
            ><ins v-if="replacing && included(file, hit) && replacement">{{ replacement }}</ins
            ><span class="after">{{ hit.after }}</span>
          </code>
          <ChevronRight :size="13" />
        </button>
      </div>
    </section>
    <button v-if="groups.more" class="link more" @click="limit += 80">{{ t('显示更多') }}</button>
  </ScrollArea>
</template>

<style scoped>
.matches {
  max-height: clamp(120px, calc(86vh - 296px), 420px);
  margin-right: calc(-1 * var(--scrollbar-space));
  margin-top: var(--field-gap);
}
header,
.row,
.match,
code {
  display: flex;
  align-items: center;
  min-width: 0;
}
header {
  height: 32px;
  padding: 0 8px;
  gap: 8px;
  font-size: 13px;
  font-weight: 600;
}
header svg {
  color: var(--accent);
}
header span,
.line,
.more {
  color: var(--muted);
  font-size: 12px;
  font-weight: 400;
  flex: none;
}
.count {
  margin-left: auto;
}
.row {
  border-radius: 6px;
}
.row:hover,
.row:focus-within {
  background: var(--hover);
}
.match {
  height: 30px;
  flex: 1;
  gap: 10px;
  padding: 0 8px;
  border-radius: 6px;
}
.match svg {
  margin-left: auto;
  color: var(--muted);
  opacity: 0;
}
.match:is(:hover, :focus-visible) svg {
  opacity: 1;
}
.line {
  text-align: right;
  font-variant-numeric: tabular-nums;
  min-width: 3ch;
}
code {
  flex: 1;
  overflow: hidden;
  font: 13px/20px var(--mono);
  white-space: pre;
  color: var(--label);
}
.before,
mark,
ins {
  max-width: 35%;
  flex: none;
  overflow: hidden;
  text-overflow: ellipsis;
}
.after {
  overflow: hidden;
  text-overflow: ellipsis;
}
.before {
  max-width: 26%;
}
mark,
ins {
  border-radius: 3px;
  background: var(--accent-soft);
  color: var(--accent-hover);
  text-decoration: none;
}
.preview mark {
  background: var(--danger-soft);
  color: var(--error);
  text-decoration: line-through;
}
ins {
  color: var(--code-string);
  background: color-mix(in srgb, var(--code-string) 13%, transparent);
  margin-left: 4px;
}
.more {
  height: 32px;
  color: var(--accent);
}
</style>
