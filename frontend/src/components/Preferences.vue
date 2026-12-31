<script setup lang="ts">
import { t } from '../i18n.ts'
import { shallowRef, watch } from 'vue'
import { Archive, Info, Keyboard, KeyRound, Network, SlidersHorizontal, SquareTerminal } from 'lucide-vue-next'
import type { Host, Profile } from '../desktop'
import type { Updates } from '../composables/useUpdates'
import { settingsTarget } from '../settingsNav'
import AboutPreferences from './AboutPreferences.vue'
import GeneralPreferences from './GeneralPreferences.vue'
import ProxyPreferences from './ProxyPreferences.vue'
import SSHKeysManager from './SSHKeysManager.vue'
import TerminalPreferences from './TerminalPreferences.vue'
import ShortcutPreferences from './ShortcutPreferences.vue'
import AppTabs from './ui/AppTabs.vue'

const props = defineProps<{ profile: Profile; hosts?: Host[]; updates: Updates; saving: boolean }>()
defineEmits<{ install: [] }>()
const autoReconnect = defineModel<boolean>('autoReconnect', { required: true })
const pages = [
  { value: 'general', get label() { return t('常规') }, icon: SlidersHorizontal },
  { value: 'terminal', get label() { return t('终端') }, icon: SquareTerminal },
  { value: 'keys', get label() { return t('SSH 密钥') }, icon: KeyRound },
  { value: 'proxy', get label() { return t('代理') }, icon: Network },
  { value: 'shortcuts', get label() { return t('快捷键') }, icon: Keyboard, scroll: false },
  { value: 'backup', get label() { return t('配置') }, icon: Archive },
  { value: 'about', get label() { return t('关于') }, icon: Info },
] as const
type Page = (typeof pages)[number]['value']
const page = shallowRef<Page>(settingsTarget.value?.page ?? (props.updates.offered.value ? 'about' : 'general'))

watch(settingsTarget, (target) => {
  if (target) page.value = target.page
})
</script>

<template>
  <AppTabs v-model="page" variant="rail" class="preferences" :items="pages" :label="t('设置分类')">
    <template #default="{ value }">
      <GeneralPreferences v-if="value === 'general'" v-model:auto-reconnect="autoReconnect" :profile="profile" />
      <TerminalPreferences v-else-if="value === 'terminal'" />
      <SSHKeysManager v-else-if="value === 'keys'" :hosts="hosts ?? []" />
      <ProxyPreferences v-else-if="value === 'proxy'" />
      <ShortcutPreferences v-else-if="value === 'shortcuts'" class="pref-shortcuts" />
      <AboutPreferences
        v-else-if="value === 'about'"
        :version="profile.version"
        :updates="updates"
        :saving="saving"
        @install="$emit('install')"
      />
      <slot v-else />
    </template>
  </AppTabs>
</template>

<style scoped>
.preferences {
  height: clamp(320px, calc(86vh - var(--titlebar-height) - 62px), 640px);
}
.pref-shortcuts {
  padding: 0;
}
</style>
