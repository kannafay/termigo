<script setup lang="ts">
import { onBeforeUnmount, onMounted, useTemplateRef, watch } from 'vue'
import { scrollFadeSize, updateScrollFade } from '../../composables/scrollFade'
import { sidebarFolding } from '../../composables/sidebarMotion'
import { createScrollbar } from '../../scrollbar'

const props = defineProps<{ fade?: boolean; padding?: string }>()
const host = useTemplateRef('host')
const viewport = useTemplateRef('viewport')
defineExpose({ viewport })
const content = useTemplateRef('content')
let instance: ReturnType<typeof createScrollbar> | undefined
let lastHeight = -1
let wasHidden = false
let pendingUpdate = false
let frame = 0

function updateEdges() {
  if (props.fade && viewport.value) updateScrollFade(viewport.value, 'vertical')
}

function flushUpdate() {
  frame = 0
  if (!instance || sidebarFolding.value) return
  pendingUpdate = false
  instance.update(true)
}

function scheduleUpdate() {
  if (sidebarFolding.value) {
    pendingUpdate = true
    return
  }
  if (frame) return
  frame = requestAnimationFrame(flushUpdate)
}

// A CSS grid transition changes the content height without another DOM mutation.
const observer = new ResizeObserver((entries) => {
  const entry = entries[entries.length - 1]
  const height = Math.round(
    entry?.borderBoxSize?.[0]?.blockSize ?? content.value?.offsetHeight ?? 0,
  )
  if (height <= 0) {
    wasHidden = true
    return
  }
  if (!wasHidden && height === lastHeight) return
  wasHidden = false
  lastHeight = height
  scheduleUpdate()
})
watch(sidebarFolding, (folding) => {
  if (!folding && pendingUpdate) scheduleUpdate()
})
onMounted(() => {
  instance = createScrollbar(host.value!, viewport.value!)
  instance.on('updated', updateEdges)
  lastHeight = Math.round(content.value?.offsetHeight ?? 0)
  observer.observe(content.value!)
  updateEdges()
})
onBeforeUnmount(() => {
  if (frame) cancelAnimationFrame(frame)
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
</style>
