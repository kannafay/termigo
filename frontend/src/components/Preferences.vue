<script setup lang="ts">
import { shallowRef } from 'vue'
import { Archive, Keyboard, SlidersHorizontal, SquareTerminal } from 'lucide-vue-next'
import type { Profile } from '../desktop'
import GeneralPreferences from './GeneralPreferences.vue'
import TerminalPreferences from './TerminalPreferences.vue'
import ShortcutPreferences from './ShortcutPreferences.vue'
import AppTabs from './ui/AppTabs.vue'

defineProps<{ profile: Profile }>()
const autoReconnect = defineModel<boolean>('autoReconnect', { required: true })
const pages = [
  { value: 'general', label: '常规', icon: SlidersHorizontal },
  { value: 'terminal', label: '终端', icon: SquareTerminal },
  { value: 'shortcuts', label: '快捷键', icon: Keyboard, scroll: false },
  { value: 'backup', label: '配置', icon: Archive },
] as const
const page = shallowRef<(typeof pages)[number]['value']>('general')
</script>

<template>
  <AppTabs v-model="page" :items="pages" label="设置分类" variant="form" class="preferences">
    <template #default="{ value }">
      <GeneralPreferences v-if="value === 'general'" v-model:auto-reconnect="autoReconnect" :profile="profile" />
      <TerminalPreferences v-else-if="value === 'terminal'" />
      <ShortcutPreferences v-else-if="value === 'shortcuts'" />
      <slot v-else />
    </template>
  </AppTabs>
</template>

<style scoped>
.preferences {
  height: clamp(260px, calc(94vh - 160px), 432px);
}
</style>
