<script setup lang="ts">
import { t } from '../i18n.ts'
import { computed, shallowRef } from 'vue'
import { Check, Search, Server } from 'lucide-vue-next'
import type { Host } from '../desktop'
import { formatTarget } from '../composables/useHosts'
import ScrollArea from './ui/ScrollArea.vue'
import AppTooltip from './ui/AppTooltip.vue'

const { hosts } = defineProps<{ hosts: Host[] }>()
const selected = defineModel<string>({ required: true })
const query = shallowRef('')
const matches = computed(() => {
  const q = query.value.trim().toLowerCase()
  return hosts.filter((h) => [h.name, h.group, formatTarget(h)].some((v) => v.toLowerCase().includes(q)))
})
</script>

<template>
  <div class="picker">
    <label class="filter">
      <Search :size="15" aria-hidden="true" />
      <input
        v-model="query"
        :aria-label="t('搜索跳板机')"
        :placeholder="t('搜索跳板机')"
        spellcheck="false"
        @keydown.enter.prevent
      />
    </label>
    <ScrollArea v-if="matches.length" class="choices" fade>
      <div class="rows" role="group" :aria-label="t('选择跳板机')">
        <AppTooltip
          v-for="h in matches"
          :key="h.id"
          :text="[h.name, h.group, formatTarget(h)].filter(Boolean).join('\n')"
          side="right"
        >
          <button type="button" class="row" :aria-pressed="selected === h.id" @click="selected = h.id">
            <Server :size="16" aria-hidden="true" />
            <span class="identity">
              <span class="truncate">{{ h.name }}</span>
              <small class="truncate">{{ formatTarget(h, false) }}</small>
            </span>
            <Check v-if="selected === h.id" :size="16" aria-hidden="true" />
          </button>
        </AppTooltip>
      </div>
    </ScrollArea>
    <p v-else role="status">{{ t('未找到匹配的主机') }}</p>
  </div>
</template>

<style scoped>
.picker {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 8px;
}
.filter {
  position: relative;
}
.filter svg {
  position: absolute;
  top: 50%;
  left: 12px;
  translate: 0 -50%;
  color: var(--muted);
  pointer-events: none;
}
.filter input {
  padding-left: 36px;
}
.choices {
  max-height: min(220px, 36vh);
  margin-inline-end: calc(-1 * var(--scrollbar-space));
}
.rows,
.identity {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
}
.rows {
  gap: 2px;
}
.identity {
  flex: 1;
  min-width: 0;
}
.row {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 6px 12px;
  text-align: left;
  border-radius: var(--control-radius);
  outline-offset: -2px;
}
.row:hover {
  background: var(--hover);
}
.row[aria-pressed='true'] {
  background: var(--highlight);
}
.row svg {
  color: var(--accent);
}
.row small,
p {
  color: var(--muted);
  font-size: 12px;
}
p {
  padding: 14px;
  text-align: center;
}
</style>
