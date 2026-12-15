<script setup lang="ts">
import { computed, nextTick, reactive, shallowRef, useTemplateRef, watch } from 'vue'
import { ChevronDown, Pencil, Plus, Search, Server, Settings2, Star, Trash2, X } from 'lucide-vue-next'
import ActionMenu from './ui/ActionMenu.vue'
import { formatTarget } from '../composables/useHosts'
import type { Host } from '../desktop'

const props = defineProps<{ hosts: Host[]; selected?: string; mode: string; error: string }>()
const emit = defineEmits<{
  create: []
  edit: [host: Host]
  remove: [host: Host]
  favorite: [host: Host]
  connect: [host: Host]
  settings: []
  reload: []
}>()
const input = useTemplateRef('input')
const query = shallowRef('')
const favorites = shallowRef(false)
const hiddenGroups = reactive(new Set<string>())
const hiddenMatches = reactive(new Set<string>())
const collapsed = computed(() => (query.value.trim() ? hiddenMatches : hiddenGroups))
watch(query, () => hiddenMatches.clear())

function hostActions(host: Host) {
  return [
    { label: '编辑主机', icon: Pencil, run: () => emit('edit', host) },
    { label: host.favorite ? '取消收藏' : '收藏主机', icon: Star, run: () => emit('favorite', host) },
    { label: '删除主机', icon: Trash2, danger: true, run: () => emit('remove', host) },
  ]
}
const groups = computed(() => {
  const buckets = new Map<string, Host[]>()
  const needle = query.value.toLowerCase().trim()
  for (const host of props.hosts) {
    if (favorites.value && !host.favorite) continue
    if (![host.name, host.address, host.user, host.group].some((x) => x.toLowerCase().includes(needle)))
      continue
    if (!buckets.has(host.group)) buckets.set(host.group, [])
    buckets.get(host.group)!.push(host)
  }
  return [...buckets].sort(([a], [b]) => a.localeCompare(b, 'zh-CN'))
})
function toggleGroup(group: string) {
  if (!collapsed.value.delete(group)) collapsed.value.add(group)
}
function clearSearch() {
  query.value = ''
  void nextTick(() => input.value?.focus())
}
function resetFilters() {
  query.value = ''
  favorites.value = false
  hiddenGroups.clear()
}
defineExpose({ focus: () => input.value?.focus({ preventScroll: true }), resetFilters })
</script>

<template>
  <aside>
    <div class="search input-group">
      <label>
        <Search />
        <input
          ref="input"
          v-model="query"
          placeholder="搜索主机"
          aria-label="搜索主机"
          spellcheck="false"
          @keydown.esc="clearSearch"
        />
        <kbd v-if="!query">Ctrl F</kbd>
      </label>
      <button v-if="query" class="icon-btn" title="清除搜索" aria-label="清除搜索" @click="clearSearch">
        <X :size="14" />
      </button>
    </div>
    <div class="heading">
      <h2>{{ favorites ? '我的收藏' : '主机库' }}</h2>
      <button
        class="icon-btn"
        :class="{ gold: favorites }"
        :aria-pressed="favorites"
        aria-label="只看收藏"
        :title="favorites ? '显示全部主机' : '只看收藏'"
        @click="favorites = !favorites"
      >
        <Star :fill="favorites ? 'currentColor' : 'none'" />
      </button>
      <button class="icon-btn" aria-label="新建主机" title="新建主机 (Ctrl+N)" @click="$emit('create')">
        <Plus :size="18" />
      </button>
    </div>
    <div class="library">
      <div v-if="error" class="warning px-2" role="alert">
        {{ error }}
        <button class="link" @click="$emit('reload')">重新加载</button>
      </div>
      <p v-else-if="!groups.length" class="empty" role="status">
        {{ query.trim() ? '没有匹配的主机' : favorites ? '还没有收藏主机' : '暂无保存的主机' }}
      </p>
      <section v-for="[group, items] in groups" :key="group">
        <button class="group-title" :aria-expanded="!collapsed.has(group)" @click="toggleGroup(group)">
          <ChevronDown :size="14" :class="{ '-rotate-90': collapsed.has(group) }" />
          <span class="truncate">{{ group || '未分组' }}</span>
          <span class="ml-auto">{{ items.length }}</span>
        </button>
        <div class="group-body" :inert="collapsed.has(group)">
          <div class="rows">
            <div v-for="h in items" :key="h.id" class="host" :class="{ selected: selected === h.id }">
              <button
                class="open-host"
                :title="h.name + ' · ' + formatTarget(h)"
                :aria-label="'连接 ' + h.name + ' ' + formatTarget(h)"
                @click="$emit('connect', h)"
              >
                <span class="server"><Server :size="17" /></span>
                <span class="min-w-0">
                  <span class="name">
                    <span class="truncate">{{ h.name }}</span>
                    <Star v-if="h.favorite" :size="11" class="gold" fill="currentColor" />
                  </span>
                  <small class="block truncate">{{ formatTarget(h, false) }}</small>
                </span>
              </button>
              <ActionMenu :label="h.name + ' 更多操作'" :items="hostActions(h)" />
            </div>
          </div>
        </div>
      </section>
    </div>
    <button class="settings" @click="$emit('settings')">
      <Settings2 />
      设置
      <span>{{ mode }}</span>
    </button>
  </aside>
</template>

<style scoped>
aside {
  display: flex;
  flex-direction: column;
  flex: none;
  width: var(--rail);
  margin-inline-start: calc(-1 * var(--rail) * var(--rail-fold));
  background: var(--sidebar);
  padding: 17px 12px 10px;
  min-height: 0;
}
aside[inert] {
  --rail-fold: 1;
  opacity: 0;
}
.search,
.heading,
.group-title,
.host,
.open-host,
.name,
.settings {
  display: flex;
  align-items: center;
}
.search {
  gap: 8px;
  background: var(--search);
  border: 1px solid var(--search-border);
  border-radius: var(--control-radius);
  padding: 0 10px;
  height: var(--control-height);
  color: var(--muted);
  margin: 0 3px;
  flex: none;
}
.search:focus-within {
  border-color: var(--accent);
  box-shadow: var(--focus-ring);
}
.search input {
  color: var(--ink);
}
.search kbd {
  border: none;
  background: none;
  padding: 0;
}
.search button {
  margin-right: -6px;
}
.heading {
  padding: 17px 0 7px 10px;
  gap: 2px;
}
h2 {
  flex: 1;
  font-size: 14px;
  font-weight: 600;
}
.library {
  overflow-y: auto;
  flex: 1;
}
.empty {
  font-size: 12px;
  color: var(--muted);
  margin: 5px 10px;
}
.group-title {
  width: 100%;
  gap: 7px;
  padding: 11px 10px;
  color: var(--muted);
  font-size: 12px;
}
.group-title:hover {
  color: white;
}
.group-body {
  display: grid;
  grid-template-rows: 1fr;
}
.group-body[inert] {
  grid-template-rows: 0fr;
  opacity: 0;
}
.rows {
  min-width: 0;
  min-height: 0;
  overflow: clip;
}
.host {
  border-radius: 8px;
  padding: 0 5px 0 10px;
  margin-bottom: 2px;
}
.host:hover,
.host:focus-within {
  background: var(--hover);
}
.host.selected {
  background: var(--selected);
}
.host.selected:hover {
  background: var(--selected-hover);
}
.open-host {
  gap: 8px;
  border-radius: var(--control-radius);
  text-align: left;
  flex: 1;
  min-width: 0;
  padding: 9px 0;
}
.server {
  display: grid;
  place-items: center;
  width: 32px;
  height: 32px;
  flex: none;
  background: var(--accent-soft);
  color: var(--accent);
  border-radius: 8px;
}
.name {
  font-size: 14px;
  font-weight: 520;
  gap: 6px;
}
.open-host small {
  color: var(--muted);
  font-size: 12px;
  margin-top: 1px;
}
.settings {
  gap: 11px;
  padding: 10px 11px;
  border-radius: 7px;
  color: #d0d1df;
}
.settings:hover {
  background: var(--hover);
}
.settings span {
  margin-left: auto;
  font-size: 12px;
  color: var(--muted);
}
.gold {
  color: var(--favorite);
}
@media (prefers-reduced-motion: no-preference) {
  aside {
    transition:
      var(--rail-motion),
      opacity 200ms var(--ease);
  }
  .group-body {
    transition:
      grid-template-rows 200ms var(--ease),
      opacity 160ms var(--ease);
  }
  .group-title svg {
    transition: rotate 180ms var(--ease);
  }
  .name .gold {
    transition:
      scale 220ms var(--settle),
      opacity 140ms var(--ease);
  }
  @starting-style {
    .name .gold {
      opacity: 0;
      scale: 0.5;
    }
  }
}
</style>
