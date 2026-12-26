<script setup lang="ts">
import { t } from '../../i18n.ts'
import { shallowRef, watch, type Component } from 'vue'
import { CircleAlert } from 'lucide-vue-next'
import AppCheckbox from './AppCheckbox.vue'
import AppDialog from './AppDialog.vue'

const props = defineProps<{
  open: boolean
  title: string
  icon?: Component
  description: string
  confirmLabel: string
  confirmDisabled?: boolean
  dontAskLabel?: string
  primary?: boolean
  busy?: boolean
  error?: string
}>()
defineEmits<{ close: []; confirm: [dontAsk: boolean] }>()

const dontAsk = shallowRef(false)
watch(
  () => props.open,
  (visible) => {
    if (visible) dontAsk.value = false
  },
)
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
      <span v-if="dontAskLabel" class="dont-ask">
        <AppCheckbox v-model="dontAsk">{{ dontAskLabel }}</AppCheckbox>
      </span>
      <button class="button" data-autofocus :disabled="busy" @click="$emit('close')">{{ t('取消') }}</button>
      <button
        class="button"
        :class="primary ? 'primary' : 'delete'"
        :disabled="busy || confirmDisabled"
        @click="$emit('confirm', dontAsk)"
      >
        {{ busy ? t('处理中…') : confirmLabel }}
      </button>
    </div>
  </AppDialog>
</template>

<style scoped>
.dont-ask {
  margin-right: auto;
  display: inline-flex;
  align-items: center;
}
.dont-ask :deep(.checkbox) {
  justify-content: flex-start;
  padding-inline: 0 4px;
}
.button[data-autofocus]:focus {
  outline: 2px solid var(--accent);
  outline-offset: 2px;
}
</style>
