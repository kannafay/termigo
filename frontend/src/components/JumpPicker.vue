<script setup lang="ts">
import { t } from '../i18n.ts'
import { computed, shallowRef } from 'vue'
import { ChevronDown, ChevronUp, Search, X } from 'lucide-vue-next'
import type { Host } from '../desktop'
import { formatTarget } from '../composables/useHosts'
import { hostIconColorStyle } from '../hosts/appearance'
import { maxJumpHops, validateJumpSelection } from '../hosts/jumpChain'
import { hostIconComponent } from './hostAppearance'
import ScrollArea from './ui/ScrollArea.vue'
import AppTooltip from './ui/AppTooltip.vue'

const props = defineProps<{ hosts: Host[]; allHosts: Host[]; currentId: string }>()
const selected = defineModel<string[]>({ required: true })
const query = shallowRef('')

const byId = computed(() => new Map(props.allHosts.map((h) => [h.id, h])))
const chain = computed(() =>
  selected.value.map((id) => byId.value.get(id)).filter((h): h is Host => !!h),
)
const matches = computed(() => {
  const q = query.value.trim().toLowerCase()
  return props.hosts.filter((h) => [h.name, h.group, formatTarget(h)].some((v) => v.toLowerCase().includes(q)))
})

function hopPosition(id: string) {
  return selected.value.indexOf(id)
}

function canAppend(id: string) {
  if (selected.value.includes(id)) return true
  if (selected.value.length >= maxJumpHops) return false
  return validateJumpSelection(props.allHosts, props.currentId, [...selected.value, id]).ok
}

function toggle(id: string) {
  const index = selected.value.indexOf(id)
  if (index >= 0) {
    selected.value = selected.value.filter((item) => item !== id)
    return
  }
  if (!canAppend(id)) return
  selected.value = [...selected.value, id]
}

function move(index: number, delta: number) {
  const target = index + delta
  if (target < 0 || target >= selected.value.length) return
  const next = [...selected.value]
  const [item] = next.splice(index, 1)
  next.splice(target, 0, item!)
  selected.value = next
}

function remove(id: string) {
  selected.value = selected.value.filter((item) => item !== id)
}
</script>

<template>
  <div class="picker">
    <ScrollArea v-if="chain.length" class="chain-scroll" padding="5px" fade>
      <ol class="chain" :aria-label="t('跳板链顺序')">
        <li v-for="(hop, index) in chain" :key="hop.id" class="hop">
          <span class="step">{{ index + 1 }}</span>
          <span class="hop-info">
            <span class="truncate">{{ hop.name }}</span>
            <small class="truncate">{{ formatTarget(hop, false) }}</small>
          </span>
          <span class="hop-actions">
            <template v-if="chain.length > 1">
              <button
                type="button"
                class="hop-btn"
                :aria-label="t('上移')"
                :disabled="index === 0"
                @click="move(index, -1)"
              >
                <ChevronUp :size="14" aria-hidden="true" />
              </button>
              <button
                type="button"
                class="hop-btn"
                :aria-label="t('下移')"
                :disabled="index === chain.length - 1"
                @click="move(index, 1)"
              >
                <ChevronDown :size="14" aria-hidden="true" />
              </button>
            </template>
            <button type="button" class="hop-btn" :aria-label="t('移除')" @click="remove(hop.id)">
              <X :size="14" aria-hidden="true" />
            </button>
          </span>
        </li>
      </ol>
    </ScrollArea>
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
          <button
            type="button"
            class="row"
            :aria-pressed="hopPosition(h.id) >= 0"
            :disabled="!canAppend(h.id)"
            @click="toggle(h.id)"
          >
            <component :is="hostIconComponent(h.icon)" :size="15" :style="hostIconColorStyle(h.color, h.icon)" aria-hidden="true" />
            <span class="identity">
              <span class="truncate">{{ h.name }}</span>
              <small class="truncate">{{ formatTarget(h, false) }}</small>
            </span>
            <span v-if="hopPosition(h.id) >= 0" class="step">{{ hopPosition(h.id) + 1 }}</span>
          </button>
        </AppTooltip>
      </div>
    </ScrollArea>
    <p v-else class="empty" role="status">{{ t('未找到匹配的主机') }}</p>
  </div>
</template>

<style scoped>
.picker {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.chain-scroll {
  flex: none;
  max-height: min(116px, 38%);
  border-radius: var(--control-radius);
  background: var(--group-surface);
}
.chain {
  display: grid;
  gap: 3px;
  padding: 0;
  margin: 0;
  list-style: none;
}
.hop {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 30px;
  padding: 2px 4px 2px 6px;
  border-radius: 6px;
}
.hop:hover {
  background: var(--hover);
}
.hop-info {
  flex: 1;
  min-width: 0;
  display: flex;
  align-items: baseline;
  gap: 6px;
  font-size: 13px;
}
.hop-info small {
  color: var(--muted);
  font-size: 12px;
}
.hop-actions {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  flex-shrink: 0;
}
.hop-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 24px;
  height: 24px;
  border-radius: 5px;
  color: var(--muted);
}
.hop-btn:hover:not(:disabled) {
  background: var(--button);
  color: var(--ink);
}
.hop-btn:disabled {
  opacity: 0.35;
}
.step {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 19px;
  height: 19px;
  padding: 0 5px;
  border-radius: 999px;
  background: var(--highlight);
  color: var(--accent);
  font: 600 11px/1 var(--mono);
  flex-shrink: 0;
}
.filter {
  flex: none;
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
  flex: 1;
  min-height: 0;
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
  gap: 10px;
  padding: 6px 10px;
  text-align: left;
  border-radius: var(--control-radius);
  outline-offset: -2px;
}
.row:hover:not(:disabled) {
  background: var(--hover);
}
.row:disabled {
  opacity: 0.45;
  cursor: default;
}
.row[aria-pressed='true'] {
  background: var(--highlight);
}
.row svg {
  color: var(--accent);
  flex-shrink: 0;
}
.row small,
.empty {
  color: var(--muted);
  font-size: 12px;
}
.empty {
  flex: 1;
  display: grid;
  place-items: center;
  margin: 0;
  padding: 14px;
  text-align: center;
}
</style>
