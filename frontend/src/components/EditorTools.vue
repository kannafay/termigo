<script setup lang="ts">
import { Clipboard } from '@wailsio/runtime'
import { Check, Copy, RefreshCw } from 'lucide-vue-next'
import { t } from '../i18n.ts'
import { useEditorCopy } from '../composables/useEditorActions'
import type { RemoteText } from '../composables/useRemoteText'
import AppTooltip from './ui/AppTooltip.vue'

const props = withDefaults(
  defineProps<{
    file: RemoteText
    tooltipSide?: 'top' | 'bottom'
    compact?: boolean
  }>(),
  { tooltipSide: 'top', compact: false },
)
defineEmits<{ reload: [] }>()
const { copied, copy } = useEditorCopy(() => props.file, Clipboard.SetText)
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
  <AppTooltip v-if="file.source.value" :text="copied ? t('已复制') : t('复制全文')" :side="tooltipSide">
    <button
      type="button"
      class="icon-btn"
      :class="{ compact, copied }"
      :aria-label="t('复制全文')"
      @click="copy"
    >
      <component :is="copied ? Check : Copy" :size="compact ? 14 : 15" aria-hidden="true" />
    </button>
  </AppTooltip>
  <AppTooltip :text="t('重新加载')" :side="tooltipSide">
    <button
      type="button"
      class="icon-btn"
      :class="{ compact }"
      :aria-label="t('重新加载')"
      :disabled="file.loading.value || file.saving.value || !file.connected.value"
      @click="$emit('reload')"
    >
      <RefreshCw :size="compact ? 14 : 15" :class="{ 'loading-spin': file.loading.value }" aria-hidden="true" />
    </button>
  </AppTooltip>
</template>

<style scoped>
.compact {
  width: 26px;
  height: 26px;
}
.copied {
  color: var(--accent);
}
</style>
