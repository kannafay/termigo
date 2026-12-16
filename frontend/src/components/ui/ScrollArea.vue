<script setup lang="ts">
import { onBeforeUnmount, onMounted, useTemplateRef } from 'vue'
import { scrollFadeSize, updateScrollFade } from '../../composables/scrollFade'
import { createScrollbar } from '../../scrollbar'

const props = defineProps<{ fade?: boolean; padding?: string }>()
const host = useTemplateRef('host')
const viewport = useTemplateRef('viewport')
defineExpose({ viewport })
const content = useTemplateRef('content')
let instance: ReturnType<typeof createScrollbar> | undefined

function updateEdges() {
  if (props.fade && viewport.value) updateScrollFade(viewport.value, 'vertical')
}

// A CSS grid transition changes the content height without another DOM mutation.
const observer = new ResizeObserver(() => instance?.update(true))
onMounted(() => {
  instance = createScrollbar(host.value!, viewport.value!)
  instance.on('updated', updateEdges)
  observer.observe(content.value!)
  updateEdges()
})
onBeforeUnmount(() => {
  observer.disconnect()
  instance?.destroy()
})
</script>

<template>
  <div ref="host" class="scroll-area" data-overlayscrollbars-initialize>
    <div
      ref="viewport"
      tabindex="-1"
      :style="{ scrollPaddingBlock: fade ? scrollFadeSize + 'px' : undefined }"
      :class="{ 'fade-edges': fade }"
      @scroll.passive="updateEdges"
    >
      <div ref="content" class="scroll-content" :style="{ padding }"><slot /></div>
    </div>
  </div>
</template>

<style scoped>
.scroll-area {
  min-width: 0;
  min-height: 0;
  display: grid;
  grid-template: minmax(0, 1fr) / minmax(0, 1fr);
}
.scroll-content {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  min-height: 100%;
  padding-inline-end: var(--scrollbar-space);
}
.fade-edges[data-overflow] {
  mask-image: linear-gradient(
    to bottom,
    transparent,
    black var(--fade-top),
    black calc(100% - var(--fade-bottom)),
    transparent
  );
}
</style>
