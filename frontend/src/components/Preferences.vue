<script setup lang="ts">
import { t } from '../i18n.ts'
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
  { value: 'general', get label() { return t('常规') }, icon: SlidersHorizontal },
  { value: 'terminal', get label() { return t('终端') }, icon: SquareTerminal },
  { value: 'shortcuts', get label() { return t('快捷键') }, icon: Keyboard, scroll: false },
  { value: 'backup', get label() { return t('配置') }, icon: Archive },
] as const
const page = shallowRef<(typeof pages)[number]['value']>('general')
</script>

<template>
  <AppTabs v-model="page" :items="pages" :label="t('设置分类')" variant="form" class="preferences">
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
