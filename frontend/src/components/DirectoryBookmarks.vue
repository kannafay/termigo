<script setup lang="ts">
import { computed, shallowRef } from 'vue'
import { Bookmark, Folder, Plus, Trash2 } from 'lucide-vue-next'
import { PopoverContent, PopoverPortal, PopoverRoot, PopoverTrigger } from 'reka-ui'
import { t } from '../i18n.ts'
import type { Host } from '../desktop'
import {
  bookmarkScopeKey,
  isBookmarked,
  listBookmarks,
  normalizeBookmarkPath,
  removeBookmark,
  shortBookmarkName,
  toggleBookmark,
} from '../composables/sftpBookmarks'
import AppTooltip from './ui/AppTooltip.vue'
import ScrollArea from './ui/ScrollArea.vue'

const props = defineProps<{
  host?: Host
  wslDistro?: string
  currentPath: string
  disabled?: boolean
}>()

const emit = defineEmits<{
  navigate: [path: string]
}>()

const open = shallowRef(false)
const scope = computed(() => bookmarkScopeKey(props.host, props.wslDistro))
const items = computed(() => listBookmarks(scope.value))
const normalizedCurrent = computed(() => normalizeBookmarkPath(props.currentPath))
const pinned = computed(() => isBookmarked(scope.value, props.currentPath))

function onToggleCurrent() {
  if (!normalizedCurrent.value) return
  toggleBookmark(scope.value, normalizedCurrent.value)
}

function jump(path: string) {
  open.value = false
  emit('navigate', path)
}
</script>

<template>
  <PopoverRoot v-model:open="open">
    <AppTooltip :text="t('目录书签')" :disabled="open">
      <PopoverTrigger as-child>
        <button
          type="button"
          class="icon-btn bookmark-trigger"
          :class="{ pinned }"
          :disabled="disabled"
          :aria-label="t('目录书签')"
        >
          <Bookmark :size="15" :fill="pinned ? 'currentColor' : 'none'" />
        </button>
      </PopoverTrigger>
    </AppTooltip>
    <PopoverPortal>
      <PopoverContent
        class="bookmark-popover popup popup-surface"
        align="end"
        :side-offset="6"
        :collision-padding="8"
      >
        <div class="bm-head">
          <span class="bm-title">{{ t('目录书签') }}</span>
          <button
            v-if="normalizedCurrent"
            type="button"
            class="bm-pin-btn"
            :class="{ pinned }"
            @click="onToggleCurrent"
          >
            <Plus v-if="!pinned" :size="13" aria-hidden="true" />
            <Bookmark v-else :size="12" fill="currentColor" aria-hidden="true" />
            {{ pinned ? t('取消收藏') : t('收藏当前') }}
          </button>
        </div>
        <ScrollArea class="bm-scroll" padding="4px" fade>
          <p v-if="!items.length" class="bm-empty">{{ t('暂无目录书签') }}</p>
          <div v-else class="bm-list">
            <div v-for="item in items" :key="item.path" class="bm-row">
              <button
                type="button"
                class="bm-item"
                :class="{ current: item.path === normalizedCurrent }"
                @click="jump(item.path)"
              >
                <Folder :size="14" class="bm-folder" aria-hidden="true" />
                <span class="bm-text">
                  <span class="bm-name truncate">{{ shortBookmarkName(item.path) }}</span>
                  <span class="bm-path truncate">{{ item.path }}</span>
                </span>
              </button>
              <button
                type="button"
                class="bm-remove"
                :aria-label="t('移除书签')"
                @click.stop="removeBookmark(scope, item.path)"
              >
                <Trash2 :size="13" />
              </button>
            </div>
          </div>
        </ScrollArea>
      </PopoverContent>
    </PopoverPortal>
  </PopoverRoot>
</template>

<style scoped>
.bookmark-trigger.pinned {
  color: var(--accent);
}
.bookmark-popover {
  z-index: 40;
  width: 280px;
  max-width: 90vw;
  display: flex;
  flex-direction: column;
  overflow: hidden;
}
.bm-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 8px 10px;
  border-bottom: 1px solid var(--group-divider);
}
.bm-title {
  font-size: 12px;
  font-weight: 500;
  color: var(--muted);
}
.bm-pin-btn {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  height: 24px;
  padding: 0 8px;
  border-radius: 6px;
  font-size: 12px;
  color: var(--accent);
  background: var(--accent-soft);
}
.bm-pin-btn:hover {
  background: color-mix(in srgb, var(--accent) 20%, transparent);
}
.bm-scroll {
  max-height: 240px;
}
.bm-empty {
  padding: 18px 10px;
  text-align: center;
  font-size: 12.5px;
  color: var(--muted);
}
.bm-list {
  display: flex;
  flex-direction: column;
  gap: 1px;
}
.bm-row {
  display: flex;
  align-items: center;
  gap: 2px;
  border-radius: 6px;
}
.bm-row:hover {
  background: var(--hover);
}
.bm-item {
  flex: 1;
  min-width: 0;
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 6px 8px;
  text-align: left;
  color: var(--ink);
}
.bm-item.current .bm-folder,
.bm-item.current .bm-name {
  color: var(--accent);
}
.bm-folder {
  flex: none;
  color: var(--muted);
}
.bm-text {
  min-width: 0;
  flex: 1;
  display: flex;
  flex-direction: column;
  gap: 1px;
}
.bm-name {
  font-size: 12.5px;
  line-height: 1.3;
}
.bm-path {
  font: 11px/1.2 var(--mono);
  color: var(--muted);
}
.bm-remove {
  flex: none;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 26px;
  height: 26px;
  margin-right: 4px;
  border-radius: 5px;
  color: var(--muted);
  opacity: 0;
}
.bm-row:hover .bm-remove,
.bm-remove:focus-visible {
  opacity: 1;
}
.bm-remove:hover {
  color: var(--error);
  background: var(--danger-soft);
}
</style>
