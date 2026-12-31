<script setup lang="ts">
import { t } from '../i18n.ts'
import { computed, shallowRef } from 'vue'
import { ChevronDown, ChevronUp, Search, X } from 'lucide-vue-next'
import type { Host } from '../desktop'
import { formatTarget } from '../composables/useHosts'
import { maxJumpHops, validateJumpSelection } from '../hosts/jumpChain'
import type { HostPickerItem } from '../hosts/picker'
import HostPickerList from './HostPickerList.vue'
import AppTooltip from './ui/AppTooltip.vue'

const props = defineProps<{ hosts: Host[]; allHosts: Host[]; currentId: string }>()
const selected = defineModel<string[]>({ required: true })
const query = shallowRef('')

const byId = computed(() => new Map(props.allHosts.map((h) => [h.id, h])))
const chain = computed(() => selected.value.map((id) => ({ id, host: byId.value.get(id) })))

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

function onSelect(item: HostPickerItem) {
  if (item.kind === 'host') toggle(item.host.id)
}

function isRowSelected(item: HostPickerItem) {
  return item.kind === 'host' && hopPosition(item.host.id) >= 0
}

function isRowDisabled(item: HostPickerItem) {
  return item.kind === 'host' && !canAppend(item.host.id)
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
    <div v-if="chain.length" class="chain-card">
      <ol class="chain" :aria-label="t('跳板链顺序')">
          <li v-for="(hop, index) in chain" :key="hop.id" class="hop">
            <span class="step">{{ index + 1 }}</span>
            <span class="hop-info">
              <span class="hop-name truncate">{{ hop.host ? hop.host.name : t('主机不可用') }}</span>
              <small v-if="hop.host" class="hop-target truncate">{{ formatTarget(hop.host, false) }}</small>
            </span>
            <span class="hop-actions">
              <template v-if="chain.length > 1">
                <AppTooltip :text="t('上移')">
                  <button
                    type="button"
                    class="hop-btn"
                    :aria-label="t('上移')"
                    :disabled="index === 0"
                    @click="move(index, -1)"
                  >
                    <ChevronUp :size="14" aria-hidden="true" />
                  </button>
                </AppTooltip>
                <AppTooltip :text="t('下移')">
                  <button
                    type="button"
                    class="hop-btn"
                    :aria-label="t('下移')"
                    :disabled="index === chain.length - 1"
                    @click="move(index, 1)"
                  >
                    <ChevronDown :size="14" aria-hidden="true" />
                  </button>
                </AppTooltip>
              </template>
              <AppTooltip :text="t('移除')">
                <button type="button" class="hop-btn danger" :aria-label="t('移除')" @click="remove(hop.id)">
                  <X :size="14" aria-hidden="true" />
                </button>
              </AppTooltip>
            </span>
          </li>
        </ol>
    </div>

    <div class="jump-card">
      <div class="filter-bar">
        <div class="search-box">
          <Search :size="14" class="search-icon" aria-hidden="true" />
          <input
            v-model="query"
            type="text"
            class="search-input"
            :aria-label="t('搜索跳板机')"
            :placeholder="t('搜索跳板机')"
            spellcheck="false"
            @keydown.enter.prevent
          />
          <button
            v-if="query"
            type="button"
            class="search-clear"
            :aria-label="t('清除搜索')"
            @click="query = ''"
          >
            <X :size="13" aria-hidden="true" />
          </button>
        </div>
      </div>

      <HostPickerList
        class="choices"
        :hosts="hosts"
        :query="query"
        :scroll="false"
        role="group"
        :label="t('选择跳板机')"
        :empty-text="t('未找到匹配的主机')"
        :is-selected="isRowSelected"
        :is-disabled="isRowDisabled"
        padding="6px 8px 8px"
        @select="onSelect"
      >
        <template #trailing="{ item }">
          <span
            v-if="item.kind === 'host' && hopPosition(item.host.id) >= 0"
            class="step active"
          >
            {{ hopPosition(item.host.id) + 1 }}
          </span>
        </template>
      </HostPickerList>
    </div>
  </div>
</template>

<style scoped>
.picker {
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.chain-card {
  border-radius: 10px;
  background: var(--group-surface);
  overflow: hidden;
}
.chain {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  padding: 0;
  margin: 0;
  list-style: none;
}
.hop {
  position: relative;
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  min-height: 36px;
  padding: 4px 10px 4px 12px;
}
.hop + .hop::before {
  content: '';
  position: absolute;
  top: 0;
  left: 12px;
  right: 12px;
  height: 0;
  border-top: 1px solid var(--group-divider);
  pointer-events: none;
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
  overflow: hidden;
}
.hop-name {
  flex: 0 1 auto;
  min-width: 0;
  color: var(--ink);
  font-size: 13px;
  font-weight: 500;
  line-height: 1.3;
}
.hop-target {
  flex: 1 1 auto;
  min-width: 0;
  color: var(--muted);
  font: 11.5px/1.3 var(--mono);
}
.hop-actions {
  flex: none;
  display: inline-flex;
  align-items: center;
  gap: 2px;
}
.hop-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 24px;
  height: 24px;
  border-radius: 6px;
  color: var(--muted);
}
.hop-btn:enabled:hover {
  background: var(--hover);
  color: var(--ink);
}
.hop-btn.danger:enabled:hover {
  background: var(--danger-soft);
  color: var(--error);
}
.hop-btn:disabled {
  opacity: 0.35;
}
.step {
  flex: none;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 19px;
  height: 19px;
  padding: 0 5px;
  border-radius: 999px;
  background: var(--accent-soft);
  color: var(--accent);
  font: 600 11px/1 var(--mono);
}
.step.active {
  background: var(--accent-fill);
  color: var(--accent-ink);
}
.jump-card {
  min-width: 0;
  display: flex;
  flex-direction: column;
  border-radius: 10px;
  background: var(--group-surface);
  overflow: hidden;
}
.filter-bar {
  flex: none;
  padding: 10px 12px;
  border-bottom: 1px solid var(--group-divider);
}
.search-box {
  position: relative;
  display: flex;
  align-items: center;
}
.search-icon {
  position: absolute;
  left: 10px;
  color: var(--muted);
  pointer-events: none;
}
.search-input {
  width: 100%;
  height: 32px;
  padding: 0 28px 0 30px;
  border: 1px solid var(--input-border);
  border-radius: 7px;
  background: var(--field-surface);
  color: var(--ink);
  font-size: 13px;
}
.search-input:focus-visible {
  outline: none;
  border-color: var(--accent);
  box-shadow: var(--focus-ring);
}
.search-clear {
  position: absolute;
  right: 5px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 22px;
  height: 22px;
  border-radius: 5px;
  color: var(--muted);
}
.search-clear:hover {
  background: var(--hover);
  color: var(--ink);
}
.choices {
  min-width: 0;
}
</style>
