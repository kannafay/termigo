<script setup lang="ts">
import { Clipboard } from '@wailsio/runtime'
import { Check, Copy, RefreshCw } from 'lucide-vue-next'
import { t } from '../i18n.ts'
import { useEditorCopy } from '../composables/useEditorActions'
import type { RemoteText } from '../composables/useRemoteText'
import AppTooltip from './ui/AppTooltip.vue'

const { file } = defineProps<{ file: RemoteText }>()
defineEmits<{ reload: [] }>()
const { copied, copy } = useEditorCopy(() => file, Clipboard.SetText)
</script>

<template>
  <button
    v-if="file.recovery.available.value && file.source.value && !file.source.value.readOnly"
    class="link"
    :disabled="file.dirty.value || file.loading.value || file.saving.value"
    @click="file.recovery.restore()"
  >
    {{ t('恢复草稿') }}
  </button>
  <AppTooltip v-if="file.source.value" :text="copied ? t('已复制') : t('复制全文')" side="top">
    <button class="icon-btn" :aria-label="t('复制全文')" @click="copy">
      <component :is="copied ? Check : Copy" :size="15" />
    </button>
  </AppTooltip>
  <AppTooltip :text="t('重新加载')" side="top">
    <button
      class="icon-btn"
      :aria-label="t('重新加载')"
      :disabled="file.loading.value || file.saving.value || !file.connected.value"
      @click="$emit('reload')"
    >
      <RefreshCw :size="15" />
    </button>
  </AppTooltip>
</template>
