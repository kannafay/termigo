<script setup lang="ts">
import { t } from '../i18n.ts'
import { ariaShortcuts, shortcutHint, shortcutLabel } from '../shortcuts'
import { computed, nextTick, reactive, shallowRef, useTemplateRef, watch } from 'vue'
import {
  ChevronDown,
  Folder,
  FolderPlus,
  Layers,
  Plus,
  Search,
  Server,
  Settings2,
  Star,
  X,
} from 'lucide-vue-next'
import { emptyHost } from '../composables/useHosts'
import type { Host } from '../desktop'
import AppTabs from './ui/AppTabs.vue'
import AppTooltip from './ui/AppTooltip.vue'
import HostRow from './HostRow.vue'

const props = defineProps<{
  hosts: Host[] | undefined
  groups: string[]
  selected?: string
  mode: string
  updateAvailable: boolean
  error: string
}>()
const emit = defineEmits<{
  create: [host: Host]
  createGroup: []
  removeEmptyGroup: [name: string]
  edit: [host: Host]
  move: [host: Host]
  remove: [host: Host]
  favorite: [host: Host]
  connect: [host: Host]
  files: [host: Host]
  project: [host: Host]
  importSsh: []
  settings: []
  reload: []
}>()
const views = [
  { value: 'hosts', get label() { return t('主机库') }, icon: Server },
  {
    value: 'favorites',
    get label() { return t('我的收藏') },
    icon: Star,
    activeIconColor: 'var(--favorite-outline)',
    activeIconFill: 'var(--favorite)',
  },
] as const
const view = shallowRef<'hosts' | 'favorites'>('hosts')
const favorites = computed(() => view.value === 'favorites')
const input = useTemplateRef('input')
const tabs = useTemplateRef('tabs')
const groupHeaders = useTemplateRef('groupHeaders')
const query = shallowRef('')
const needle = computed(() => query.value.trim().toLowerCase())
const hiddenGroups = reactive(new Set<string>())
const hiddenMatches = reactive(new Set<string>())
const collapsed = computed(() => (needle.value ? hiddenMatches : hiddenGroups))
watch(needle, () => hiddenMatches.clear())

const sections = computed(() => {
  if (!props.hosts) return { hosts: [], favorites: [] }
  const buckets = new Map<string, Host[]>()
  const starred: Host[] = []
  const matches = (text: string) => text.toLowerCase().includes(needle.value)
  for (const name of props.groups) buckets.set(name, [])
  for (const host of props.hosts) {
    if (needle.value && ![host.name, host.address, host.user, host.group || t('未分组')].some(matches)) continue
    if (host.favorite) starred.push(host)
    if (!buckets.has(host.group)) buckets.set(host.group, [])
    buckets.get(host.group)!.push(host)
  }
  const hosts = [...buckets]
    .filter(([name, items]) => items.length || matches(name))
    .map(([name, items]) => ({ name, items, folded: collapsed.value.has(name) }))
  return { hosts, favorites: starred.length ? [{ name: '', items: starred, folded: false }] : [] }
})

const emptyState = computed(() => {
  if (needle.value) {
    const noMatch = { icon: Search, message: t('没有匹配的主机'), action: t('清除搜索'), run: clearSearch }
    return { hosts: noMatch, favorites: noMatch }
  }
  return {
    hosts: { icon: Server, message: t('暂无保存的主机'), action: t('新建主机'), run: () => create() },
    favorites: { icon: Star, message: t('还没有收藏主机'), action: t('显示全部'), run: showAll },
  }
})

function create(group = '') {
  emit('create', { ...emptyHost(), group, favorite: favorites.value })
}
function toggleGroup(group: string) {
  if (!collapsed.value.delete(group)) collapsed.value.add(group)
}
function clearSearch() {
  query.value = ''
  void nextTick(() => input.value?.focus())
}
function showAll() {
  view.value = 'hosts'
  void nextTick(() => tabs.value?.focus())
}
function reveal(group: string, favorite = false) {
  query.value = ''
  if (!favorite) view.value = 'hosts'
  hiddenGroups.delete(group)
  void nextTick(() => {
    const header = groupHeaders.value?.find((el) => el.dataset.group === group)
    header?.scrollIntoView({ block: 'nearest' })
  })
}
defineExpose({ focus: () => input.value?.focus({ preventScroll: true }), reveal })
</script>

<template>
  <aside>
    <div class="search input-group">
      <label @pointerdown.left.self.prevent="input?.focus()">
        <Search />
        <input
          ref="input"
          v-model="query"
          :placeholder="t('搜索主机')"
          :aria-label="t('搜索主机')"
          spellcheck="false"
          @keydown.esc="clearSearch"
        />
        <kbd v-if="!query && shortcutLabel('findHost')">{{ shortcutLabel('findHost', ' ') }}</kbd>
      </label>
      <AppTooltip v-if="query" :text="t('清除搜索')" side="right">
        <button class="icon-btn" :aria-label="t('清除搜索')" @click="clearSearch">
          <X :size="14" />
        </button>
      </AppTooltip>
    </div>
    <AppTabs ref="tabs" v-model="view" :label="t('主机视图')" :items="views">
      <template #actions>
        <div class="group-action" :inert="favorites" :aria-hidden="favorites">
          <AppTooltip :text="t('新建分组')" side="right" :side-offset="48" :disabled="favorites">
            <button class="icon-btn" :disabled="!hosts" :aria-label="t('新建分组')" @click="emit('createGroup')">
              <FolderPlus :size="17" />
            </button>
          </AppTooltip>
        </div>
        <AppTooltip :text="shortcutHint('newHost')" side="right">
          <button class="icon-btn" :aria-label="t('新建主机')" @click="create()">
            <Plus :size="18" />
          </button>
        </AppTooltip>
      </template>
      <template #default="{ value }">
        <div class="library" :aria-busy="!hosts && !error">
          <div v-if="error" class="warning px-2" role="alert">
            {{ error }}
            <button class="link" @click="emit('reload')">{{ t('重新加载') }}</button>
          </div>
          <Transition v-else name="empty">
            <div v-if="hosts && !sections[value].length" class="empty">
              <component :is="emptyState[value].icon" :size="26" class="empty-icon" aria-hidden="true" />
              <p role="status">{{ emptyState[value].message }}</p>
              <button class="link" @click="emptyState[value].run">{{ emptyState[value].action }}</button>
              <button v-if="value === 'hosts' && !needle" class="link secondary-link" @click="emit('importSsh')">
                {{ t('从 ~/.ssh/config 导入') }}
              </button>
            </div>
          </Transition>
          <section v-for="{ name, items, folded } in sections[value]" :key="name">
            <div v-if="value === 'hosts'" ref="groupHeaders" class="group-header" :data-group="name">
              <AppTooltip :text="name || t('未分组')" side="right" :side-offset="48">
                <button class="group-title" :aria-expanded="!folded" @click="toggleGroup(name)">
                  <ChevronDown :size="14" :class="{ '-rotate-90': folded }" />
                  <Folder v-if="name" />
                  <Layers v-else />
                  <span class="truncate">{{ name || t('未分组') }}</span>
                  <span class="count">{{ items.length }}</span>
                </button>
              </AppTooltip>
              <AppTooltip v-if="!items.length" :text="t('移除空分组')" side="right">
                <button
                  class="icon-btn remove-group"
                  :aria-label="t('移除空分组 {0}', name)"
                  @click="emit('removeEmptyGroup', name)"
                >
                  <X :size="14" />
                </button>
              </AppTooltip>
              <AppTooltip v-else :text="t('在此分组新建主机')" side="right">
                <button
                  class="icon-btn"
                  :aria-label="t('在{0}中新建主机', name || t('未分组'))"
                  @click="create(name)"
                >
                  <Plus />
                </button>
              </AppTooltip>
            </div>
            <div class="group-body" :inert="folded">
              <div class="rows">
                <button
                  v-if="!items.length"
                  class="link text-action add-to-group"
                  :aria-label="t('在{0}中新建主机', name)"
                  @click="create(name)"
                >
                  <Plus :size="14" /> {{ t('添加主机') }}
                </button>
                <HostRow
                  v-for="host in items"
                  :key="host.id"
                  :host="host"
                  :selected="selected === host.id"
                  :in-favorites="value === 'favorites'"
                  @connect="emit('connect', host)"
                  @files="emit('files', host)"
                  @project="emit('project', host)"
                  @edit="emit('edit', host)"
                  @move="emit('move', host)"
                  @favorite="emit('favorite', host)"
                  @remove="emit('remove', host)"
                />
              </div>
            </div>
          </section>
        </div>
      </template>
    </AppTabs>
    <button class="settings" :aria-keyshortcuts="ariaShortcuts('settings')" @click="emit('settings')">
      <Settings2 />
      {{ t('设置') }}
      <span v-if="updateAvailable" class="update">{{ t('有新版本') }}</span>
      <span v-else>{{ mode }}</span>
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
  padding: 12px;
  min-height: 0;
}
aside[inert] {
  --rail-fold: 1;
  opacity: 0;
}
.search,
.group-header,
.group-title,
.settings {
  display: flex;
  align-items: center;
}
.search,
.settings {
  flex: none;
  height: var(--control-height);
  gap: 8px;
  border-radius: var(--control-radius);
}
.search {
  background: var(--search);
  border: 1px solid var(--search-border);
  padding: 0 10px;
  color: var(--muted);
  margin-bottom: 10px;
}
.search:focus-within {
  border-color: var(--accent);
  box-shadow: var(--focus-ring);
}
.search input {
  color: var(--ink);
}
.search kbd {
  max-width: 50%;
  overflow: hidden;
  text-overflow: ellipsis;
  border: none;
  background: none;
  padding: 0;
}
.search button {
  margin-right: -6px;
}
.group-action {
  display: flex;
}
.group-action[inert] {
  opacity: 0;
  visibility: hidden;
}
.library {
  padding-block: 8px;
}
.empty {
  display: grid;
  justify-items: center;
  padding: 24px 10px;
  font-size: 12px;
  color: var(--muted);
}
.empty-icon {
  margin-bottom: 10px;
  stroke-width: 1.5;
}
.empty-leave-active {
  display: none;
}
.link {
  height: var(--control-height);
  padding: 0 10px;
  border-radius: var(--control-radius);
  font-size: 13px;
}
.link:hover {
  color: var(--accent-hover);
  background-color: var(--accent-soft);
}
.empty .link {
  /* Keep the 36px hit target while insetting the hover fill. */
  margin-top: 4px;
  border: 4px solid transparent;
  padding-inline: 6px;
  border-radius: 10px;
  background-clip: padding-box;
  outline-offset: -4px;
}
.empty .secondary-link {
  margin-top: 0;
  color: var(--muted);
}
.empty .secondary-link:hover {
  color: var(--accent-hover);
}
.group-header {
  gap: 2px;
  padding-right: 4px;
}
.remove-group:enabled:hover {
  background: var(--danger-soft);
  color: var(--error);
}
.group-title {
  flex: 1;
  min-width: 0;
  height: var(--control-height);
  gap: 7px;
  padding: 0 8px;
  border-radius: var(--control-radius);
  color: var(--label);
  font-size: 13px;
  font-weight: 550;
}
.group-title:hover {
  background: var(--hover);
  color: var(--ink);
}
.group-title svg,
.count {
  color: var(--muted);
}
.count {
  margin-left: auto;
  font-size: 12px;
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
.rows {
  min-width: 0;
  min-height: 0;
  overflow: clip;
}
.add-to-group {
  margin-left: 20px;
}
.settings {
  padding-inline: 11px;
  color: var(--action-ink);
}
.settings:hover {
  background: var(--hover);
}
.settings .update {
  color: var(--accent);
}
.settings span {
  margin-left: auto;
  font-size: 12px;
  color: var(--muted);
}
@media (prefers-reduced-motion: no-preference) {
  .group-action {
    transition: opacity 140ms var(--ease);
  }
  .group-action[inert] {
    transition-property: opacity, visibility;
  }
  .group-action .icon-btn:active > svg {
    scale: none;
  }
  .empty-enter-active {
    transition: opacity 150ms var(--ease);
  }
  .empty-enter-from {
    opacity: 0;
  }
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
}
</style>
