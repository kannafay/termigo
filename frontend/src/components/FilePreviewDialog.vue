<script setup lang="ts">
import { computed, onBeforeUnmount, shallowRef, watch } from 'vue'
import {
  ChevronLeft,
  ChevronRight,
  Code2,
  FileText,
  Film,
  Image,
  LoaderCircle,
  Maximize2,
  Music,
  RotateCw,
  ZoomIn,
  ZoomOut,
} from 'lucide-vue-next'
import { t } from '../i18n.ts'
import { message, Sessions, type Entry } from '../desktop'
import {
  adjacentPreviewEntry,
  createPreviewBlobUrl,
  formatPreviewBytes,
  isSvgImage,
  previewableEntries,
  previewKind,
  type PreviewKind,
} from '../composables/filePreview'
import AppDialog from './ui/AppDialog.vue'
import AppTooltip from './ui/AppTooltip.vue'

const props = defineProps<{
  open: boolean
  remote?: { id: string }
  dir: string
  entry?: Entry
  entries: Entry[]
}>()

const emit = defineEmits<{
  close: []
  editText: [entry: Entry]
}>()

const currentEntry = shallowRef<Entry>()
const blobUrl = shallowRef('')
const activeKind = shallowRef<PreviewKind>('image')
const fileSize = shallowRef(0)
const naturalWidth = shallowRef(0)
const naturalHeight = shallowRef(0)
const loading = shallowRef(false)
const errorText = shallowRef('')
const scale = shallowRef<number | null>(null)
const rotation = shallowRef(0)
const panX = shallowRef(0)
const panY = shallowRef(0)
let dragStart: { x: number; y: number; ox: number; oy: number } | undefined
let loadSeq = 0

const siblings = computed(() => previewableEntries(props.entries))
const currentIndex = computed(() =>
  currentEntry.value ? siblings.value.findIndex((item) => item.name === currentEntry.value?.name) : -1,
)
const hasMultiple = computed(() => siblings.value.length > 1)
const isSvg = computed(() => !!currentEntry.value && isSvgImage(currentEntry.value.name))
const isImage = computed(() => activeKind.value === 'image')
const zoomLabel = computed(() => (scale.value === null ? t('适应') : `${Math.round(scale.value * 100)}%`))

const dialogIcon = computed(() => {
  switch (activeKind.value) {
    case 'pdf':
      return FileText
    case 'audio':
      return Music
    case 'video':
      return Film
    default:
      return Image
  }
})

const imageStyle = computed(() => {
  const transforms: string[] = []
  if (panX.value || panY.value) transforms.push(`translate(${panX.value}px, ${panY.value}px)`)
  if (rotation.value) transforms.push(`rotate(${rotation.value}deg)`)
  if (scale.value !== null) {
    return {
      width: naturalWidth.value ? `${naturalWidth.value * scale.value}px` : undefined,
      height: naturalHeight.value ? `${naturalHeight.value * scale.value}px` : undefined,
      maxWidth: 'none',
      maxHeight: 'none',
      transform: transforms.join(' ') || undefined,
    }
  }
  return {
    transform: transforms.join(' ') || undefined,
  }
})

function revokeUrl() {
  if (blobUrl.value) {
    URL.revokeObjectURL(blobUrl.value)
    blobUrl.value = ''
  }
}

function resetView() {
  scale.value = null
  rotation.value = 0
  panX.value = 0
  panY.value = 0
}

async function loadFile(entry: Entry | undefined) {
  const seq = ++loadSeq
  revokeUrl()
  errorText.value = ''
  naturalWidth.value = 0
  naturalHeight.value = 0
  fileSize.value = entry?.size ?? 0
  activeKind.value = (entry && previewKind(entry.name)) || 'image'
  resetView()
  if (!props.open || !entry || !props.dir) {
    loading.value = false
    return
  }
  loading.value = true
  try {
    const doc = props.remote
      ? await Sessions.ReadRemotePreview(props.remote.id, props.dir, entry.name)
      : await Sessions.ReadLocalPreview(props.dir, entry.name)
    if (seq !== loadSeq || !props.open) return
    fileSize.value = doc.size
    if (doc.kind === 'image' || doc.kind === 'pdf' || doc.kind === 'audio' || doc.kind === 'video') {
      activeKind.value = doc.kind
    }
    blobUrl.value = createPreviewBlobUrl(doc.dataBase64, doc.mime)
  } catch (e) {
    if (seq !== loadSeq || !props.open) return
    errorText.value = message(e)
  } finally {
    if (seq === loadSeq) loading.value = false
  }
}

watch(
  () => [props.open, props.entry?.name, props.dir, props.remote?.id] as const,
  ([open]) => {
    if (!open) {
      loadSeq++
      currentEntry.value = undefined
      revokeUrl()
      errorText.value = ''
      loading.value = false
      return
    }
    currentEntry.value = props.entry
    void loadFile(props.entry)
  },
  { immediate: true },
)

function step(delta: -1 | 1) {
  if (!currentEntry.value || !hasMultiple.value) return
  const next = adjacentPreviewEntry(props.entries, currentEntry.value.name, delta)
  if (!next || next.name === currentEntry.value.name) return
  currentEntry.value = next
  void loadFile(next)
}

function zoomBy(factor: number) {
  if (!isImage.value) return
  const base = scale.value ?? 1
  const next = Math.min(8, Math.max(0.1, Math.round(base * factor * 100) / 100))
  scale.value = next
}

function toggleActualSize() {
  if (!isImage.value) return
  if (scale.value === 1) {
    resetView()
  } else {
    scale.value = 1
    panX.value = 0
    panY.value = 0
  }
}

function rotate() {
  if (!isImage.value) return
  rotation.value = (rotation.value + 90) % 360
}

function onImageLoad(event: Event) {
  const img = event.target as HTMLImageElement | null
  if (!img) return
  naturalWidth.value = img.naturalWidth
  naturalHeight.value = img.naturalHeight
}

function onVideoMeta(event: Event) {
  const video = event.target as HTMLVideoElement | null
  if (!video) return
  naturalWidth.value = video.videoWidth
  naturalHeight.value = video.videoHeight
}

function onWheel(event: WheelEvent) {
  if (!blobUrl.value || !isImage.value) return
  event.preventDefault()
  zoomBy(event.deltaY < 0 ? 1.15 : 1 / 1.15)
}

function onPointerDown(event: PointerEvent) {
  if (event.button !== 0 || !blobUrl.value || !isImage.value) return
  const target = event.currentTarget as HTMLElement
  target.setPointerCapture(event.pointerId)
  dragStart = { x: event.clientX, y: event.clientY, ox: panX.value, oy: panY.value }
}

function onPointerMove(event: PointerEvent) {
  if (!dragStart) return
  panX.value = dragStart.ox + (event.clientX - dragStart.x)
  panY.value = dragStart.oy + (event.clientY - dragStart.y)
}

function onPointerUp(event: PointerEvent) {
  if (!dragStart) return
  dragStart = undefined
  const target = event.currentTarget as HTMLElement
  if (target.hasPointerCapture(event.pointerId)) target.releasePointerCapture(event.pointerId)
}

function onKeydown(event: KeyboardEvent) {
  if (!props.open) return
  const tag = (event.target as Element | null)?.tagName
  if (tag === 'VIDEO' || tag === 'AUDIO' || tag === 'IFRAME') return
  if (event.key === 'ArrowLeft') {
    event.preventDefault()
    step(-1)
  } else if (event.key === 'ArrowRight') {
    event.preventDefault()
    step(1)
  } else if (isImage.value && (event.key === '+' || event.key === '=')) {
    event.preventDefault()
    zoomBy(1.2)
  } else if (isImage.value && event.key === '-') {
    event.preventDefault()
    zoomBy(1 / 1.2)
  } else if (isImage.value && event.key === '0') {
    event.preventDefault()
    resetView()
  }
}

watch(
  () => props.open,
  (open) => {
    if (open) window.addEventListener('keydown', onKeydown)
    else window.removeEventListener('keydown', onKeydown)
  },
  { immediate: true },
)

onBeforeUnmount(() => {
  loadSeq++
  window.removeEventListener('keydown', onKeydown)
  revokeUrl()
})
</script>

<template>
  <AppDialog
    :open="open"
    :title="currentEntry?.name || t('快速预览')"
    :icon="dialogIcon"
    wide
    flush
    @close="emit('close')"
  >
    <div class="preview-shell">
      <div v-if="isImage || hasMultiple || isSvg" class="preview-toolbar">
        <div class="toolbar-group">
          <template v-if="isImage">
            <AppTooltip :text="t('缩小')">
              <button type="button" class="icon-btn" :aria-label="t('缩小')" :disabled="!blobUrl" @click="zoomBy(1 / 1.25)">
                <ZoomOut :size="15" />
              </button>
            </AppTooltip>
            <span class="zoom-readout">{{ zoomLabel }}</span>
            <AppTooltip :text="t('放大')">
              <button type="button" class="icon-btn" :aria-label="t('放大')" :disabled="!blobUrl" @click="zoomBy(1.25)">
                <ZoomIn :size="15" />
              </button>
            </AppTooltip>
            <button type="button" class="tool-pill" :disabled="!blobUrl" @click="toggleActualSize">
              {{ scale === 1 ? t('适应窗口') : '1:1' }}
            </button>
            <AppTooltip :text="t('旋转 90°')">
              <button type="button" class="icon-btn" :aria-label="t('旋转 90°')" :disabled="!blobUrl" @click="rotate">
                <RotateCw :size="15" />
              </button>
            </AppTooltip>
            <AppTooltip :text="t('重置视图')">
              <button type="button" class="icon-btn" :aria-label="t('重置视图')" :disabled="!blobUrl" @click="resetView">
                <Maximize2 :size="14" />
              </button>
            </AppTooltip>
          </template>
        </div>
        <div class="toolbar-group">
          <button
            v-if="isSvg && currentEntry"
            type="button"
            class="tool-pill"
            @click="emit('editText', currentEntry)"
          >
            <Code2 :size="14" aria-hidden="true" />
            {{ t('编辑源码') }}
          </button>
          <template v-if="hasMultiple">
            <AppTooltip :text="t('上一项')">
              <button type="button" class="icon-btn" :aria-label="t('上一项')" @click="step(-1)">
                <ChevronLeft :size="16" />
              </button>
            </AppTooltip>
            <span class="index-readout">{{ currentIndex >= 0 ? `${currentIndex + 1} / ${siblings.length}` : '' }}</span>
            <AppTooltip :text="t('下一项')">
              <button type="button" class="icon-btn" :aria-label="t('下一项')" @click="step(1)">
                <ChevronRight :size="16" />
              </button>
            </AppTooltip>
          </template>
        </div>
      </div>

      <div
        class="preview-stage"
        :class="{
          checkerboard: isImage,
          media: activeKind === 'video' || activeKind === 'audio',
          pdf: activeKind === 'pdf',
          grabbing: !!dragStart,
        }"
        @wheel="onWheel"
        @pointerdown="onPointerDown"
        @pointermove="onPointerMove"
        @pointerup="onPointerUp"
        @pointercancel="onPointerUp"
        @dblclick="toggleActualSize"
      >
        <div v-if="loading" class="stage-state" role="status">
          <LoaderCircle :size="18" class="loading-spin" aria-hidden="true" />
          <span>{{ t('正在读取…') }}</span>
        </div>
        <p v-else-if="errorText" class="stage-error" role="alert">{{ errorText }}</p>
        <img
          v-else-if="blobUrl && activeKind === 'image'"
          :src="blobUrl"
          :alt="currentEntry?.name || ''"
          class="preview-image"
          :style="imageStyle"
          draggable="false"
          @load="onImageLoad"
        />
        <iframe
          v-else-if="blobUrl && activeKind === 'pdf'"
          :src="blobUrl"
          :title="currentEntry?.name || 'PDF'"
          class="preview-pdf"
        />
        <video
          v-else-if="blobUrl && activeKind === 'video'"
          :src="blobUrl"
          controls
          class="preview-video"
          @loadedmetadata="onVideoMeta"
        />
        <div v-else-if="blobUrl && activeKind === 'audio'" class="audio-card">
          <Music :size="32" class="audio-icon" aria-hidden="true" />
          <span class="audio-name truncate">{{ currentEntry?.name }}</span>
          <audio :src="blobUrl" controls class="preview-audio" />
        </div>
      </div>

      <div class="preview-meta">
        <span v-if="naturalWidth && naturalHeight">{{ naturalWidth }} × {{ naturalHeight }}</span>
        <span>{{ formatPreviewBytes(fileSize) }}</span>
      </div>
    </div>
  </AppDialog>
</template>

<style scoped>
.preview-shell {
  display: flex;
  flex-direction: column;
  height: min(76vh, 680px);
  min-height: 360px;
}
.preview-toolbar {
  flex: none;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 6px 14px;
  border-top: 1px solid var(--group-divider);
  border-bottom: 1px solid var(--group-divider);
}
.toolbar-group {
  display: inline-flex;
  align-items: center;
  gap: 4px;
}
.zoom-readout,
.index-readout {
  min-width: 44px;
  text-align: center;
  font-size: 12px;
  color: var(--muted);
  font-variant-numeric: tabular-nums;
}
.tool-pill {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  height: 26px;
  padding: 0 9px;
  border-radius: 6px;
  font-size: 12px;
  color: var(--label);
}
.tool-pill:enabled:hover {
  background: var(--hover);
  color: var(--ink);
}
.preview-stage {
  position: relative;
  flex: 1;
  min-height: 0;
  overflow: hidden;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 20px;
  background-color: var(--canvas);
}
.preview-stage.checkerboard {
  cursor: grab;
  user-select: none;
  background-image:
    linear-gradient(45deg, var(--group-surface) 25%, transparent 25%),
    linear-gradient(-45deg, var(--group-surface) 25%, transparent 25%),
    linear-gradient(45deg, transparent 75%, var(--group-surface) 75%),
    linear-gradient(-45deg, transparent 75%, var(--group-surface) 75%);
  background-size: 20px 20px;
  background-position: 0 0, 0 10px, 10px -10px, -10px 0;
}
.preview-stage.pdf {
  padding: 0;
}
.preview-stage.grabbing {
  cursor: grabbing;
}
.preview-image {
  max-width: 100%;
  max-height: 100%;
  object-fit: contain;
  border-radius: 2px;
  box-shadow: 0 2px 16px rgb(0 0 0 / 0.16);
}
.preview-pdf {
  width: 100%;
  height: 100%;
  border: 0;
  background: var(--canvas);
}
.preview-video {
  max-width: 100%;
  max-height: 100%;
  border-radius: 8px;
  background: #000;
  outline: none;
}
.audio-card {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 14px;
  width: min(420px, 90%);
  padding: 28px 24px;
  border-radius: 12px;
  background: var(--group-surface);
}
.audio-icon {
  color: var(--accent);
}
.audio-name {
  max-width: 100%;
  font-size: 13.5px;
  color: var(--ink);
}
.preview-audio {
  width: 100%;
}
.stage-state {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  color: var(--muted);
  font-size: 13px;
}
.stage-error {
  color: var(--error);
  font-size: 13px;
  max-width: 420px;
  text-align: center;
}
.preview-meta {
  flex: none;
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 14px;
  padding: 6px 16px;
  border-top: 1px solid var(--group-divider);
  font-size: 12px;
  color: var(--muted);
  font-variant-numeric: tabular-nums;
}
</style>
