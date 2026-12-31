<script setup lang="ts">
import { computed, nextTick, reactive, shallowRef, useTemplateRef, watch } from 'vue'
import { ChevronDown, Folder, ServerOff, Star } from 'lucide-vue-next'
import type { Host } from '../desktop'
import { formatTarget } from '../composables/useHosts'
import { hostBadgeStyle } from '../hosts/appearance'
import {
  allHostPickerItems,
  buildHostPickerSections,
  visibleHostPickerItems,
  type HostPickerExtraSection,
  type HostPickerItem,
} from '../hosts/picker'
import { hostIconComponent } from './hostAppearance'
import AppTooltip from './ui/AppTooltip.vue'
import ScrollArea from './ui/ScrollArea.vue'

const {
  hosts,
  query = '',
  extraSections = [],
  label,
  emptyText,
  role = 'listbox',
  showFavorite = false,
  scroll = true,
  padding = '6px 10px 10px',
  isSelected,
  isDisabled,
  itemAriaLabel,
} = defineProps<{
  hosts: readonly Host[]
  query?: string
  extraSections?: readonly HostPickerExtraSection[]
  label: string
  emptyText: string
  role?: 'listbox' | 'group'
  showFavorite?: boolean
  scroll?: boolean
  padding?: string
  isSelected?: (item: HostPickerItem) => boolean
  isDisabled?: (item: HostPickerItem) => boolean
  itemAriaLabel?: (item: HostPickerItem) => string
}>()

const emit = defineEmits<{
  select: [item: HostPickerItem]
}>()

defineSlots<{
  trailing?: (props: { item: HostPickerItem; active: boolean; selected: boolean }) => unknown
}>()

const listEl = useTemplateRef<HTMLElement>('listEl')
const expanded = reactive(new Set<string>())
const searchCollapsed = reactive(new Set<string>())
const activeKey = shallowRef('')

const needle = computed(() => query.trim().toLowerCase())

watch(needle, () => {
  searchCollapsed.clear()
  activeKey.value = ''
})

const sections = computed(() =>
  buildHostPickerSections({
    hosts,
    query,
    extraSections,
    expanded,
    searchCollapsed,
  }),
)

const visibleItems = computed(() => visibleHostPickerItems(sections.value))
const enabledVisibleItems = computed(() => visibleItems.value.filter((item) => !rowDisabled(item)))

watch(enabledVisibleItems, (items) => {
  if (activeKey.value && !items.some((item) => item.key === activeKey.value)) {
    activeKey.value = ''
  }
})

function toggleSection(sectionKey: string, defaultExpanded = false) {
  if (needle.value || defaultExpanded) {
    if (searchCollapsed.has(sectionKey)) searchCollapsed.delete(sectionKey)
    else searchCollapsed.add(sectionKey)
    return
  }
  if (expanded.has(sectionKey)) expanded.delete(sectionKey)
  else expanded.add(sectionKey)
}

function revealActive() {
  void nextTick(() => {
    listEl.value?.querySelector<HTMLElement>('.picker-row[data-active]')?.scrollIntoView({ block: 'nearest' })
  })
}

function moveActive(delta: 1 | -1) {
  const items = enabledVisibleItems.value
  const total = items.length
  if (!total) return false
  const current = items.findIndex((item) => item.key === activeKey.value)
  const nextIndex = delta > 0 ? (current + 1) % total : current <= 0 ? total - 1 : current - 1
  activeKey.value = items[nextIndex]!.key
  revealActive()
  return true
}

function clearActive() {
  activeKey.value = ''
}

function reset() {
  expanded.clear()
  searchCollapsed.clear()
  activeKey.value = ''
}

function activeItem(): HostPickerItem | undefined {
  if (!activeKey.value) return undefined
  return enabledVisibleItems.value.find((item) => item.key === activeKey.value)
}

function singleMatch(): HostPickerItem | undefined {
  const enabled = allHostPickerItems(sections.value).filter((item) => !rowDisabled(item))
  return enabled.length === 1 ? enabled[0] : undefined
}

function tooltipText(item: HostPickerItem) {
  if (item.kind === 'host') {
    return [item.host.name, item.host.group, formatTarget(item.host)].filter(Boolean).join('\n')
  }
  return item.detail && item.detail !== item.label ? `${item.label}\n${item.detail}` : item.label
}

function hasDefaultExpanded(sectionKey: string) {
  return extraSections.some((section) => `extra:${section.key}` === sectionKey && !!section.defaultExpanded)
}

function rowSelected(item: HostPickerItem) {
  return isSelected ? isSelected(item) : item.key === activeKey.value
}

function rowDisabled(item: HostPickerItem) {
  return isDisabled ? isDisabled(item) : false
}

function onSelect(item: HostPickerItem) {
  if (rowDisabled(item)) return
  emit('select', item)
}

defineExpose({
  moveActive,
  clearActive,
  reset,
  activeItem,
  singleMatch,
})
</script>

<template>
  <div class="host-picker-list" :class="{ inline: !scroll }">
    <component
      :is="scroll ? ScrollArea : 'div'"
      v-if="sections.length"
      :class="scroll ? 'picker-scroll' : 'picker-inline'"
      :fade="scroll ? true : undefined"
      :padding="scroll ? padding : undefined"
      :style="scroll ? undefined : { padding }"
    >
      <div ref="listEl" class="picker-sections" :role="role" :aria-label="label">
        <section
          v-for="(section, index) in sections"
          :key="section.key"
          class="picker-section"
          :class="{
            'picker-section-divided':
              index > 0 && (section.kind === 'ungrouped' || section.kind === 'extra'),
          }"
        >
          <button
            v-if="section.collapsible"
            type="button"
            class="group-toggle"
            :aria-expanded="!section.folded"
            @click="toggleSection(section.key, hasDefaultExpanded(section.key))"
          >
            <ChevronDown
              :size="14"
              class="group-chevron"
              :class="{ folded: section.folded }"
              aria-hidden="true"
            />
            <component :is="section.icon ?? Folder" :size="15" class="group-icon" aria-hidden="true" />
            <span class="group-name truncate">{{ section.label }}</span>
            <span class="group-count">{{ section.items.length }}</span>
          </button>

          <div class="group-body" :inert="section.folded">
            <div class="group-rows" :class="{ grouped: section.collapsible }">
              <AppTooltip
                v-for="item in section.items"
                :key="item.key"
                :text="tooltipText(item)"
                side="top"
                when-truncated
              >
                <button
                  type="button"
                  class="picker-row"
                  :role="role === 'listbox' ? 'option' : undefined"
                  :aria-selected="role === 'listbox' ? rowSelected(item) : undefined"
                  :aria-pressed="role === 'group' ? rowSelected(item) : undefined"
                  :aria-label="itemAriaLabel?.(item)"
                  :data-active="item.key === activeKey ? '' : undefined"
                  :data-selected="rowSelected(item) ? '' : undefined"
                  :disabled="rowDisabled(item)"
                  @click="onSelect(item)"
                >
                  <span
                    v-if="item.kind === 'host'"
                    class="row-badge"
                    :style="hostBadgeStyle(item.host.color, item.host.icon)"
                    aria-hidden="true"
                  >
                    <component :is="hostIconComponent(item.host.icon)" :size="15" />
                  </span>
                  <span v-else class="row-badge row-badge-extra" aria-hidden="true">
                    <component :is="item.extra.icon" v-if="item.extra.icon" :size="15" />
                  </span>

                  <span class="row-copy">
                    <span class="row-name-line">
                      <Star
                        v-if="showFavorite && item.kind === 'host' && item.host.favorite"
                        :size="11.5"
                        class="row-star"
                        fill="currentColor"
                        aria-hidden="true"
                      />
                      <span class="row-name truncate">{{ item.label }}</span>
                    </span>
                    <small class="row-meta truncate">{{ item.detail }}</small>
                  </span>

                  <slot
                    name="trailing"
                    :item="item"
                    :active="item.key === activeKey"
                    :selected="rowSelected(item)"
                  />
                </button>
              </AppTooltip>
            </div>
          </div>
        </section>
      </div>
    </component>
    <div v-else class="picker-empty" role="status">
      <ServerOff :size="22" aria-hidden="true" />
      <span>{{ emptyText }}</span>
    </div>
  </div>
</template>

<style scoped>
.host-picker-list {
  display: flex;
  flex-direction: column;
  flex: 1;
  min-width: 0;
  min-height: 0;
}
.host-picker-list.inline {
  flex: none;
}
.picker-scroll {
  flex: 1;
  min-height: 0;
}
.picker-inline {
  min-width: 0;
}
.picker-sections {
  display: flex;
  flex-direction: column;
}
.picker-section {
  min-width: 0;
}
.picker-section-divided {
  margin-top: 4px;
}
.group-toggle {
  display: flex;
  align-items: center;
  width: 100%;
  min-width: 0;
  height: 34px;
  gap: 7px;
  padding: 0 10px 0 8px;
  border-radius: 7px;
  color: var(--label);
  font-size: 13px;
  font-weight: 400;
  text-align: left;
}
.group-toggle:hover {
  background: var(--hover);
  color: var(--ink);
}
.group-chevron,
.group-icon,
.group-count {
  flex: none;
  color: var(--muted);
}
.group-chevron.folded {
  rotate: -90deg;
}
.group-name {
  min-width: 0;
}
.group-count {
  margin-inline-start: auto;
  font-size: 12px;
  font-weight: 400;
  font-variant-numeric: tabular-nums;
}
.group-body {
  display: grid;
  grid-template-rows: 1fr;
}
.group-body[inert] {
  grid-template-rows: 0fr;
  opacity: 0;
}
.group-rows {
  min-width: 0;
  min-height: 0;
  overflow: clip;
  display: grid;
  grid-template-columns: minmax(0, 1fr);
}
.group-rows.grouped {
  padding-inline-start: 10px;
}
.picker-row {
  --line: 15px;
  display: flex;
  align-items: center;
  width: 100%;
  min-width: 0;
  gap: 9px;
  padding: 7px 8px 7px 7px;
  border-radius: 7px;
  text-align: left;
  line-height: var(--line);
  outline-offset: -2px;
}
.picker-row:enabled:hover {
  background: var(--hover);
}
.picker-row[data-selected],
.picker-row[data-active] {
  background: var(--accent-soft);
}
.picker-row:disabled {
  opacity: 0.45;
  cursor: not-allowed;
}
.row-badge {
  flex: none;
  display: grid;
  place-items: center;
  width: 28px;
  height: 28px;
  border-radius: 7px;
  background: var(--accent-soft);
  color: var(--accent);
}
.row-badge-extra {
  background: var(--host-brand-bg);
  color: var(--label);
}
.row-copy {
  flex: 1;
  min-width: 0;
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  row-gap: 1px;
}
.row-name-line {
  display: flex;
  align-items: center;
  gap: 5px;
  min-width: 0;
}
.row-star {
  flex: none;
  color: var(--favorite);
}
.row-name {
  color: var(--ink);
  font-size: 13px;
  font-weight: 400;
}
.picker-row[data-active] .row-name {
  color: var(--accent);
}
.row-meta {
  color: var(--muted);
  font: 11.5px/var(--line) var(--mono);
}
.picker-empty {
  flex: 1;
  display: grid;
  place-content: center;
  justify-items: center;
  gap: 8px;
  padding: 28px 16px;
  color: var(--muted);
  font-size: 13px;
  text-align: center;
}
@media (prefers-reduced-motion: no-preference) {
  .group-toggle,
  .picker-row {
    transition: background-color 120ms var(--ease);
  }
  .group-body {
    transition:
      grid-template-rows 200ms var(--ease),
      opacity 160ms var(--ease);
  }
  .group-chevron {
    transition: rotate 180ms var(--ease);
  }
}
</style>
