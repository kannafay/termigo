<script setup lang="ts">
import { t } from '../i18n.ts'
import { computed } from 'vue'
import ScrollArea from './ui/ScrollArea.vue'

const { patch } = defineProps<{ patch: string }>()
const maxLines = 2000
const diff = computed(() => {
  const lines = patch.replace(/\n$/, '').split('\n', maxLines + 1)
  const hunks = lines.findIndex((line) => line.startsWith('@@ '))
  let old = 0,
    next = 0
  const rows = lines.slice(Math.max(hunks, 0), maxLines).map((line) => {
    const hunk = /^@@ -(\d+)(?:,\d+)? \+(\d+)/.exec(line)
    if (hunk) {
      old = Number(hunk[1])
      next = Number(hunk[2])
    }
    if (hunks < 0 || hunk || line.startsWith('\\')) return { line, kind: 'meta' }
    const added = line.startsWith('+')
    const removed = line.startsWith('-')
    return {
      line,
      kind: added ? 'add' : removed ? 'remove' : 'context',
      before: added ? '' : old++,
      after: removed ? '' : next++,
    }
  })
  const gutter = Math.max(4, String(Math.max(old, next)).length + 1) + 'ch'
  return { rows, gutter, clipped: lines.length > maxLines }
})
</script>

<template>
  <ScrollArea class="patch" :aria-label="t('代码差异')" fade>
    <div class="lines" :style="{ '--gutter': diff.gutter }">
      <div v-for="(row, i) in diff.rows" :key="i" class="line" :class="row.kind">
        <span aria-hidden="true">{{ row.before }}</span>
        <span aria-hidden="true">{{ row.after }}</span>
        <code>{{ row.line }}</code>
      </div>
      <p v-if="diff.clipped" class="limit">{{ t('仅显示前 {0} 行差异', maxLines) }}</p>
    </div>
  </ScrollArea>
</template>

<style scoped>
.patch {
  flex: 1;
  margin-right: calc(-1 * var(--scrollbar-space));
}
.lines {
  font: 13px/21px var(--mono);
  padding-block: 8px;
  user-select: text;
}
.line {
  display: grid;
  grid-template-columns: repeat(2, var(--gutter)) minmax(0, 1fr);
  padding-inline: 6px 10px;
  color: var(--label);
}
.line span {
  text-align: right;
  color: var(--muted);
  padding-right: 6px;
  font-size: 11px;
  user-select: none;
}
code {
  font: inherit;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  tab-size: 4;
}
.meta {
  color: var(--accent);
  background: var(--accent-soft);
}
.meta span {
  display: none;
}
.meta code {
  grid-column: 1/-1;
  padding-inline: 6px;
}
.add {
  color: var(--code-string);
  background: color-mix(in srgb, var(--code-string) 10%, transparent);
}
.remove {
  color: var(--error);
  background: color-mix(in srgb, var(--error) 10%, transparent);
}
.limit {
  text-align: center;
  color: var(--muted);
  padding-block: 8px;
}
</style>
