<script setup lang="ts">
import AppDialog from './AppDialog.vue'

defineProps<{
  open: boolean
  title: string
  description: string
  confirmLabel: string
  busy?: boolean
  error?: string
}>()
defineEmits<{ close: []; confirm: [] }>()
</script>

<template>
  <AppDialog
    :open="open"
    :title="title"
    :description="description"
    :busy="busy"
    :error="error"
    @close="$emit('close')"
  >
    <div class="actions">
      <button class="button" data-autofocus :disabled="busy" @click="$emit('close')">取消</button>
      <button class="button delete" :disabled="busy" @click="$emit('confirm')">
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
