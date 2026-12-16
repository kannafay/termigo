<script setup lang="ts">
import type { Component } from 'vue'
import { CircleAlert } from 'lucide-vue-next'
import AppDialog from './AppDialog.vue'

defineProps<{
  open: boolean
  title: string
  icon?: Component
  description: string
  confirmLabel: string
  primary?: boolean
  busy?: boolean
  error?: string
}>()
defineEmits<{ close: []; confirm: [] }>()
</script>

<template>
  <AppDialog
    :open="open"
    :title="title"
    :icon="icon ?? CircleAlert"
    :description="description"
    :busy="busy"
    :error="error"
    @close="$emit('close')"
  >
    <div class="actions">
      <button class="button" data-autofocus :disabled="busy" @click="$emit('close')">取消</button>
      <button
        class="button"
        :class="primary ? 'primary' : 'delete'"
        :disabled="busy"
        @click="$emit('confirm')"
      >
        {{ busy ? '处理中…' : confirmLabel }}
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
