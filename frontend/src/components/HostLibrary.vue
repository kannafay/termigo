<script setup lang="ts">
import { computed, shallowRef, useTemplateRef } from 'vue'
import {
  ChevronDown,
  Ellipsis,
  Pencil,
  Plus,
  Search,
  Server,
  Settings2,
  Star,
  Trash2,
  X,
} from 'lucide-vue-next'
import {
  DropdownMenuRoot,
  DropdownMenuTrigger,
  DropdownMenuPortal,
  DropdownMenuContent,
  DropdownMenuItem,
} from 'reka-ui'
import type { Host } from '../desktop'

const props = defineProps<{ hosts: Host[]; selected?: string; mode: string; error: string }>()
defineEmits<{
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
const collapsed = shallowRef<string[]>([])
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
  collapsed.value = collapsed.value.includes(group)
    ? collapsed.value.filter((x) => x !== group)
    : [...collapsed.value, group]
}
function resetFilters() {
  query.value = ''
  favorites.value = false
  collapsed.value = []
}
defineExpose({ focus: () => input.value?.focus(), resetFilters })
</script>

<template>
  <aside>
    <div class="search">
      <Search />
      <input ref="input" v-model="query" placeholder="搜索主机" aria-label="搜索主机" spellcheck="false" />
      <button v-if="query" title="清除" @click="query = ''"><X :size="14" /></button>
      <kbd v-else>Ctrl F</kbd>
    </div>
    <div class="heading">
      <h2>{{ favorites ? '我的收藏' : '主机库' }}</h2>
      <button
        class="icon-btn"
        :class="{ gold: favorites }"
        :aria-pressed="favorites"
        :title="favorites ? '显示全部主机' : '只看收藏'"
        @click="favorites = !favorites"
      >
        <Star :fill="favorites ? 'currentColor' : 'none'" />
      </button>
      <button class="icon-btn" title="新建主机 (Ctrl+N)" @click="$emit('create')"><Plus :size="18" /></button>
    </div>
    <div class="library">
      <div v-if="error" class="warning px-2">
        {{ error }} <button class="link" @click="$emit('reload')">重新加载</button>
      </div>
      <p v-else-if="!groups.length" class="empty">
        {{ query ? '没有匹配的主机' : favorites ? '还没有收藏主机' : '暂无保存的主机' }}
      </p>
      <section v-for="[group, items] in groups" :key="group">
        <button class="group-title" :aria-expanded="!collapsed.includes(group)" @click="toggleGroup(group)">
          <ChevronDown :size="14" :class="{ '-rotate-90': collapsed.includes(group) }" />
          <span class="truncate">{{ group || '未分组' }}</span
          ><span class="ml-auto">{{ items.length }}</span>
        </button>
        <div v-if="!collapsed.includes(group) || query">
          <div v-for="h in items" :key="h.id" class="host" :class="{ selected: selected === h.id }">
            <button
              class="open-host"
              :title="'连接 ' + h.user + '@' + h.address + ':' + h.port"
              @click="$emit('connect', h)"
            >
              <span class="server"><Server :size="17" /></span>
              <span class="min-w-0">
                <span class="name"
                  ><span class="truncate">{{ h.name }}</span
                  ><Star v-if="h.favorite" :size="11" class="gold" fill="currentColor"
                /></span>
                <small class="block truncate">{{ h.user }}@{{ h.address }}</small>
              </span>
            </button>
            <DropdownMenuRoot>
              <DropdownMenuTrigger class="icon-btn" :aria-label="h.name + ' 更多操作'"
                ><Ellipsis
              /></DropdownMenuTrigger>
              <DropdownMenuPortal>
                <DropdownMenuContent class="menu" align="start" :side-offset="4" :collision-padding="10">
                  <DropdownMenuItem @select="$emit('edit', h)"><Pencil />编辑主机</DropdownMenuItem>
                  <DropdownMenuItem @select="$emit('favorite', h)"
                    ><Star />{{ h.favorite ? '取消收藏' : '收藏主机' }}</DropdownMenuItem
                  >
                  <DropdownMenuItem class="danger" @select="$emit('remove', h)"
                    ><Trash2 />删除主机</DropdownMenuItem
                  >
                </DropdownMenuContent>
              </DropdownMenuPortal>
            </DropdownMenuRoot>
          </div>
        </div>
      </section>
    </div>
    <button class="settings" @click="$emit('settings')">
      <Settings2 />设置<span>{{ mode }}</span>
    </button>
  </aside>
</template>

<style scoped>
aside {
  display: flex;
  flex-direction: column;
  flex: none;
  width: var(--rail);
  background: #1f212b;
  padding: 17px 12px 10px;
  min-height: 0;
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
  gap: 9px;
  background: #2b2d39;
  border: 1px solid #323543;
  border-radius: 8px;
  padding: 0 10px;
  height: 35px;
  color: var(--muted);
  margin: 0 3px;
  flex: none;
}
.search:focus-within {
  border-color: var(--accent);
}
.search input {
  flex: 1;
  min-width: 0;
  outline: none;
  color: var(--ink);
}
.search kbd {
  border: none;
  background: none;
  padding: 0;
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
  font-size: 12.5px;
  color: #969aaf;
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
  background: #38324e;
}
.open-host {
  gap: 10px;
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
  background: #aea0ff1a;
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
  color: #ffc96b;
}
</style>
