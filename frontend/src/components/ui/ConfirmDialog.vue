<script setup lang="ts">
import { t } from '../../i18n.ts'
import type { Component } from 'vue'
import { CircleAlert } from 'lucide-vue-next'
import AppDialog from './AppDialog.vue'

defineProps<{
  open: boolean
  title: string
  icon?: Component
  description: string
  confirmLabel: string
  confirmDisabled?: boolean
  primary?: boolean
  busy?: boolean
  error?: string
}>()
defineEmits<{ close: []; confirm: [] }>()
</script>

<template>
  <AppDialog
    :open="open"
    :width="440"
    :title="title"
    :icon="icon ?? CircleAlert"
    :description="description"
    :busy="busy"
    :error="error"
    @close="$emit('close')"
  >
    <div class="actions">
      <button class="button" data-autofocus :disabled="busy" @click="$emit('close')">{{ t('取消') }}</button>
      <button
        class="button"
        :class="primary ? 'primary' : 'delete'"
        :disabled="busy || confirmDisabled"
        @click="$emit('confirm')"
      >
        {{ busy ? t('处理中…') : confirmLabel }}
      </button>
    </div>
  </AppDialog>
</template>

<style scoped>
.button[data-autofocus]:focus {
  outline: 2px solid var(--accent);
  outline-offset: 2px;
}
</style>
