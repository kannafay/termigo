<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, shallowRef, useTemplateRef } from 'vue'
import type { Host } from '../desktop'
import DirectoryPane from './DirectoryPane.vue'
import SftpPicker from './SftpPicker.vue'
import SftpRemote from './SftpRemote.vue'
import ResizeHandle from './ui/ResizeHandle.vue'

defineProps<{ host: Host | null; hosts: Host[]; active: boolean }>()
defineEmits<{ choose: [host: Host | null] }>()
const surface = useTemplateRef('surface')
const width = shallowRef(0)
const height = shallowRef(0)
const stacked = computed(() => width.value < 488)
const available = computed(() => (stacked.value ? height.value : width.value) - 8)
const min = computed(() => Math.min(stacked.value ? 212 : 240, Math.max(0, available.value / 2)))
const max = computed(() => available.value - min.value)
const preview = shallowRef<number>()
const ratio = shallowRef(0.5)
const split = computed(() =>
  Math.min(max.value, Math.max(min.value, preview.value ?? available.value * ratio.value)),
)

function change(size?: number) {
  preview.value = undefined
  ratio.value = size === undefined ? 0.5 : size / available.value
}
function measure() {
  if (!surface.value) return
  width.value = surface.value.clientWidth
  height.value = surface.value.clientHeight
}
const observer = new ResizeObserver(measure)
onMounted(() => {
  measure()
  observer.observe(surface.value!)
})
onBeforeUnmount(() => observer.disconnect())
</script>

<template>
  <div
    ref="surface"
    class="file-browser"
    :class="{ stacked }"
    :style="{ '--split': split + 'px' }"
    :inert="!active"
  >
    <DirectoryPane />
    <ResizeHandle
      v-if="available > 0"
      aria-label="调整文件面板大小"
      :split="stacked ? 'y' : 'x'"
      :style="
        stacked
          ? { top: 'var(--split)', width: '100%', height: '8px' }
          : { left: 'var(--split)', height: '100%', width: '8px' }
      "
      :min="min"
      :max="max"
      :size="split"
      @preview="preview = $event"
      @change="change"
    />
    <SftpRemote v-if="host" :active="active" :host="host" @change="$emit('choose', null)" />
    <SftpPicker v-else :hosts="hosts" @choose="$emit('choose', $event)" />
  </div>
</template>

<style scoped>
.file-browser {
  container-type: size;
  position: absolute;
  inset: 0;
  display: grid;
  grid-template: minmax(0, 1fr) / var(--split) minmax(0, 1fr);
  gap: 8px;
}
.file-browser.stacked {
  grid-template: var(--split) minmax(0, 1fr) / minmax(0, 1fr);
}
.file-browser[inert] {
  visibility: hidden;
}
</style>
