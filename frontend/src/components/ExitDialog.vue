<script setup lang="ts">
import { computed } from 'vue'
import { Power, RotateCw } from 'lucide-vue-next'
import { t } from '../i18n.ts'
import type { useExitProtection } from '../composables/useExitProtection'
import ConfirmDialog from './ui/ConfirmDialog.vue'

const { exit, version } = defineProps<{ exit: ReturnType<typeof useExitProtection>; version: string }>()
const { pending, impact, description, confirm } = exit
// Keep title, icon, and description stable while the dialog plays its leave animation.
const kind = computed<typeof pending.value>((prev) => pending.value ?? prev)
const detail = computed<string>((prev) => (pending.value ? description.value : prev ?? description.value))
const exitTitle = computed(() => {
  if (kind.value === 'update') return t('更新到 v{0}？', version)
  return kind.value === 'quit' ? t('退出 Termigo') : t('重启 Termigo')
})
const exitLabel = computed(() => {
  if (kind.value === 'update') return t('重启并更新')
  return kind.value === 'quit' ? t('退出') : t('重启')
})
</script>

<template>
  <ConfirmDialog
    :open="!!pending"
    :title="exitTitle"
    :icon="kind === 'quit' ? Power : RotateCw"
    :description="detail"
    :confirm-label="exitLabel"
    :confirm-disabled="impact.blocked"
    :primary="kind === 'update' && !impact.needsConfirmation"
    @confirm="confirm"
    @close="pending = undefined"
  />
</template>
