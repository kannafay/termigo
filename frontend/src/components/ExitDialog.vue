<script setup lang="ts">
import { computed } from 'vue'
import { Power, RotateCw } from 'lucide-vue-next'
import { t } from '../i18n.ts'
import type { useExitProtection } from '../composables/useExitProtection'
import ConfirmDialog from './ui/ConfirmDialog.vue'

const { exit, version } = defineProps<{ exit: ReturnType<typeof useExitProtection>; version: string }>()
const { pending, impact, description, confirm } = exit
const exitTitle = computed(() => {
  if (pending.value === 'update') return t('更新到 v{0}？', version)
  return pending.value === 'quit' ? t('退出 Termigo') : t('重启 Termigo')
})
const exitLabel = computed(() => {
  if (pending.value === 'update') return t('重启并更新')
  return pending.value === 'quit' ? t('退出') : t('重启')
})
</script>

<template>
  <ConfirmDialog
    :open="!!pending"
    :title="exitTitle"
    :icon="pending === 'quit' ? Power : RotateCw"
    :description="description"
    :confirm-label="exitLabel"
    :confirm-disabled="impact.blocked"
    :primary="pending === 'update' && !impact.needsConfirmation"
    @confirm="confirm"
    @close="pending = undefined"
  />
</template>
