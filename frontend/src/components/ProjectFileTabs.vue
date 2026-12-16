<script setup lang="ts">
import { t } from '../i18n.ts'
import { computed, nextTick, shallowRef, useTemplateRef } from 'vue'
import { CircleAlert, ExternalLink, FolderOpen, LoaderCircle, X } from 'lucide-vue-next'
import type { ProjectFile, ProjectFiles } from '../composables/useProjectFiles'
import { useTabScroll } from '../composables/useTabScroll'
import { projectFileIcon } from './projectFileIcon'
import ActionMenu from './ui/ActionMenu.vue'
import AppTooltip from './ui/AppTooltip.vue'
import ProjectSaveActions from './ProjectSaveActions.vue'

const { files, offline, blocked } = defineProps<{ files: ProjectFiles; offline: boolean; blocked: boolean }>()
const emit = defineEmits<{ close: [file: ProjectFile]; focus: []; openWith: [file: ProjectFile] }>()
const { tabs, selected, select } = files
const list = useTemplateRef('list')
const track = useTemplateRef('track')
const { onWheel, updateEdges, stop, edge } = useTabScroll(list, track, () => selected.value?.id ?? 0)

// Only show as much of the parent path as needed to distinguish names.
const parents = computed(() => {
  const labels = new Map<number, string>()
  for (const file of tabs.value) {
    const others = tabs.value.filter((tab) => tab !== file && tab.name === file.name)
    if (!others.length) continue
    let start = file.path.lastIndexOf('/')
    while (start > 0 && others.some((tab) => tab.path.endsWith(file.path.slice(start)))) {
      start = file.path.lastIndexOf('/', start - 1)
    }
    labels.set(file.id, file.path.slice(start + 1) || '/')
  }
  return labels
})
function activate(file: ProjectFile) {
  select(file)
  // Returning from the directory list reveals the editor after this update.
  void nextTick(() => emit('focus'))
}

function keydown(event: KeyboardEvent, index: number) {
  if (event.altKey || event.ctrlKey || event.metaKey || event.isComposing) return
  const total = tabs.value.length
  switch (event.key) {
    case 'ArrowLeft':
      index = (index + total - 1) % total
      break
    case 'ArrowRight':
      index = (index + 1) % total
      break
    case 'Home':
      index = 0
      break
    case 'End':
      index = total - 1
      break
    case 'Delete':
      if (!event.repeat) emit('close', tabs.value[index]!)
      event.preventDefault()
      return
    default:
      return
  }
  event.preventDefault()
  select(tabs.value[index])
  void nextTick(() =>
    track.value?.querySelector<HTMLElement>('[aria-selected="true"]')?.focus({ preventScroll: true }),
  )
}
const menu = shallowRef(false)
const contextFile = shallowRef<ProjectFile>()
function context(event: MouseEvent) {
  const element = (event.target as Element).closest<HTMLElement>('[data-file-id]')
  contextFile.value = tabs.value.find(file => file.id === Number(element?.dataset.fileId))
}
const actions = computed(() => {
  const file = contextFile.value
  if (!file || !tabs.value.includes(file)) return []
  return [
    {
      label: t('打开方式'),
      icon: ExternalLink,
      disabled: blocked || file.loading.value,
      run: () => emit('openWith', file),
    },
    { label: t('关闭文件'), icon: X, disabled: file.saving.value, run: () => emit('close', file) },
  ]
})

function retire(el: Element) {
  el.setAttribute('inert', '')
  el.removeAttribute('aria-current')
}
</script>

<template>
  <div class="file-tabs">
    <AppTooltip :text="t('目录列表')">
      <button
        class="icon-btn"
        :aria-label="t('目录列表')"
        :aria-pressed="!selected"
        :disabled="offline"
        @click="select()"
      >
        <FolderOpen :size="15" />
      </button>
    </AppTooltip>
    <div
      ref="list"
      class="strip"
      role="tablist"
      :aria-label="t('已打开的文件')"
      :style="{ scrollPaddingInline: edge + 'px' }"
      @wheel="onWheel"
      @scroll.passive="updateEdges"
      @pointerdown="stop"
    >
      <ActionMenu v-model:open="menu" context :label="t('文件操作')" :items="actions">
        <div ref="track" class="track" @contextmenu.capture="context">
          <TransitionGroup name="file" @before-leave="retire">
            <div
              v-for="(file, i) in tabs"
              :key="file.id"
              :data-file-id="file.id"
              class="tab"
              :aria-current="selected === file ? 'page' : undefined"
              @mousedown.middle.prevent
              @auxclick.middle="emit('close', file)"
            >
              <AppTooltip :text="file.fullPath" :disabled="menu">
                <button
                  class="name"
                  role="tab"
                  :aria-selected="selected === file"
                  :aria-label="file.fullPath"
                  :aria-description="file.dirty.value ? t('未保存') : undefined"
                  :tabindex="(selected ?? tabs[0]) === file ? 0 : -1"
                  @keydown="keydown($event, i)"
                  @click="activate(file)"
                >
                  <LoaderCircle v-if="file.loading.value || file.saving.value" class="spinner" :size="14" />
                  <CircleAlert v-else-if="file.error.value" class="failed" :size="14" />
                  <component :is="projectFileIcon(file.name)" v-else :size="14" />
                  <bdi class="truncate">{{ file.name }}</bdi>
                  <span v-if="parents.has(file.id)" class="parent truncate" dir="rtl"
                    ><bdi dir="ltr">{{ parents.get(file.id) }}</bdi></span
                  >
                </button>
              </AppTooltip>
              <AppTooltip :disabled="menu" :text="file.dirty.value ? t('未保存，关闭文件') : t('关闭文件')">
                <button
                  class="icon-btn close"
                  :aria-label="t('关闭文件 {0}', file.fullPath)"
                  :class="{ dirty: file.dirty.value }"
                  :disabled="file.saving.value"
                  @mousedown.left.prevent
                  @click="emit('close', file)"
                >
                  <X :size="13" />
                </button>
              </AppTooltip>
            </div>
          </TransitionGroup>
        </div>
      </ActionMenu>
    </div>
    <ProjectSaveActions :files="files" @focus="emit('focus')" />
    <slot />
  </div>
</template>

<style scoped>
.file-tabs,
.track,
.tab,
.name {
  display: flex;
  align-items: center;
}
.file-tabs {
  height: 32px;
  flex: none;
  gap: 4px;
  margin-inline: 12px;
  border-bottom: 1px solid var(--search-border);
}
.file-tabs > button {
  flex: none;
}
.file-tabs > button[aria-pressed='true'] {
  color: var(--accent);
  background: var(--accent-soft);
}
.strip {
  min-width: 0;
  overflow-x: auto;
  scrollbar-width: none;
}
.strip[data-overflow] {
  mask-image: linear-gradient(
    to right,
    transparent,
    black var(--fade-left),
    black calc(100% - var(--fade-right)),
    transparent
  );
}
.track {
  width: max-content;
}
.tab {
  max-width: 228px;
  color: var(--muted);
  height: 32px;
  position: relative;
  overflow: hidden;
  padding-right: 3px;
  border-radius: 6px 6px 0 0;
}
.tab:hover {
  background: var(--hover);
  color: var(--ink);
}
.tab[aria-current] {
  background: var(--accent-soft);
  color: var(--ink);
}
.tab[aria-current]::after {
  content: '';
  position: absolute;
  inset: auto 0 0;
  height: 2px;
  background: var(--accent);
  pointer-events: none;
}
.name {
  min-width: 0;
  gap: 6px;
  padding: 0 6px 0 10px;
  font-size: 13px;
  height: 100%;
  white-space: nowrap;
}
.name svg {
  color: var(--muted);
}
.tab[aria-current] .name svg {
  color: var(--accent);
}
.tab .name svg.failed {
  color: var(--error);
}
.parent {
  color: var(--muted);
  max-width: 78px;
  font-size: 12px;
}
.close {
  height: 24px;
  width: 24px;
  flex: none;
  position: relative;
}
.close.dirty:not(:hover, :focus-visible) svg {
  visibility: hidden;
}
.close.dirty:not(:hover, :focus-visible)::before {
  content: '';
  width: 7px;
  height: 7px;
  position: absolute;
  background: var(--accent);
  border-radius: 50%;
}
@media (prefers-reduced-motion: no-preference) {
  .file-enter-active,
  .file-leave-active {
    transition:
      max-width 150ms var(--ease),
      opacity 110ms var(--ease);
  }
  .file-enter-from,
  .file-leave-to {
    max-width: 0;
    opacity: 0;
  }
  .spinner {
    animation: spin 900ms linear infinite;
  }
  @keyframes spin {
    to {
      transform: rotate(360deg);
    }
  }
}
</style>
