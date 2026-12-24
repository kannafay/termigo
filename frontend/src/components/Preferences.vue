<script setup lang="ts">
import { t } from '../i18n.ts'
import { computed, shallowRef, useTemplateRef } from 'vue'
import { Archive, Info, Keyboard, SlidersHorizontal, SquareTerminal } from 'lucide-vue-next'
import type { Profile } from '../desktop'
import type { Updates } from '../composables/useUpdates'
import AboutPreferences from './AboutPreferences.vue'
import GeneralPreferences from './GeneralPreferences.vue'
import TerminalPreferences from './TerminalPreferences.vue'
import ShortcutPreferences from './ShortcutPreferences.vue'
import ScrollArea from './ui/ScrollArea.vue'

const props = defineProps<{ profile: Profile; updates: Updates; saving: boolean }>()
defineEmits<{ install: [] }>()
const autoReconnect = defineModel<boolean>('autoReconnect', { required: true })
const pages = [
  { value: 'general', get label() { return t('常规') }, icon: SlidersHorizontal },
  { value: 'terminal', get label() { return t('终端') }, icon: SquareTerminal },
  { value: 'shortcuts', get label() { return t('快捷键') }, icon: Keyboard, scroll: false },
  { value: 'backup', get label() { return t('配置') }, icon: Archive },
  { value: 'about', get label() { return t('关于') }, icon: Info },
] as const
type Page = (typeof pages)[number]['value']
const page = shallowRef<Page>(props.updates.offered.value ? 'about' : 'general')
const nav = useTemplateRef('nav')
const current = computed(() => pages.find((item) => item.value === page.value) ?? pages[0])

function onNavKeydown(event: KeyboardEvent, index: number) {
  let next = -1
  if (event.key === 'ArrowDown' || event.key === 'ArrowRight') next = (index + 1) % pages.length
  else if (event.key === 'ArrowUp' || event.key === 'ArrowLeft') next = (index - 1 + pages.length) % pages.length
  else if (event.key === 'Home') next = 0
  else if (event.key === 'End') next = pages.length - 1
  if (next < 0) return
  event.preventDefault()
  page.value = pages[next]!.value
  nav.value?.querySelectorAll<HTMLButtonElement>('[role="tab"]')[next]?.focus({ preventScroll: true })
}
</script>

<template>
  <div class="preferences">
    <nav ref="nav" class="pref-nav" role="tablist" aria-orientation="vertical" :aria-label="t('设置分类')">
      <button
        v-for="(item, index) in pages"
        :key="item.value"
        type="button"
        role="tab"
        class="nav-item"
        :aria-selected="page === item.value"
        :tabindex="page === item.value ? 0 : -1"
        @click="page = item.value"
        @keydown="onNavKeydown($event, index)"
      >
        <component :is="item.icon" :size="16" aria-hidden="true" />
        <span>{{ item.label }}</span>
      </button>
    </nav>
    <div class="pref-content" role="tabpanel" :aria-label="current.label">
      <ShortcutPreferences v-if="page === 'shortcuts'" class="pref-shortcuts" />
      <ScrollArea v-else class="pref-scroll" fade padding="20px 24px 24px">
        <GeneralPreferences v-if="page === 'general'" v-model:auto-reconnect="autoReconnect" :profile="profile" />
        <TerminalPreferences v-else-if="page === 'terminal'" />
        <AboutPreferences
          v-else-if="page === 'about'"
          :version="profile.version"
          :updates="updates"
          :saving="saving"
          @install="$emit('install')"
        />
        <slot v-else />
      </ScrollArea>
    </div>
  </div>
</template>

<style scoped>
.preferences {
  container-type: inline-size;
  display: flex;
  height: clamp(320px, calc(86vh - var(--titlebar-height) - 62px), 540px);
  min-height: 0;
}
.pref-nav {
  flex: none;
  width: 176px;
  display: flex;
  flex-direction: column;
  gap: 3px;
  padding: 12px 10px;
  background: color-mix(in srgb, var(--sidebar) 76%, transparent);
  border-right: 1px solid var(--separator);
}
.nav-item {
  display: flex;
  align-items: center;
  gap: 10px;
  height: 36px;
  padding: 0 12px;
  border-radius: 8px;
  font-size: 13.5px;
  line-height: 1.2;
  color: var(--muted);
  text-align: left;
  white-space: nowrap;
}
.nav-item:hover {
  color: var(--ink);
  background: var(--hover);
}
.nav-item[aria-selected='true'] {
  color: var(--strong);
  font-weight: 500;
  background: var(--accent-soft);
}
.nav-item[aria-selected='true'] :deep(svg) {
  color: var(--accent);
}
.pref-content {
  flex: 1;
  min-width: 0;
  min-height: 0;
  display: flex;
  flex-direction: column;
}
.pref-scroll {
  flex: 1;
  min-height: 0;
}
.pref-scroll :deep(.scroll-content) {
  align-content: start;
}
.pref-shortcuts {
  padding: 4px 20px 12px 24px;
}
@container (max-width: 560px) {
  .preferences {
    flex-direction: column;
  }
  .pref-nav {
    width: auto;
    flex-direction: row;
    overflow-x: auto;
    padding: 8px 12px;
    border-right: 0;
    border-bottom: 1px solid var(--separator);
  }
  .nav-item {
    height: 32px;
    padding: 0 10px;
    font-size: 13px;
  }
}
</style>
