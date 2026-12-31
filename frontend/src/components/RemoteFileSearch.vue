<script setup lang="ts">
import { t } from '../i18n.ts'
import { nextTick, shallowRef, useTemplateRef, watch } from 'vue'
import { Search } from 'lucide-vue-next'
import { Sessions, message, type RemoteSearchHit } from '../desktop'
import { projectFileIcon, projectFolderIcon } from './projectFileIcon'
import AppDialog from './ui/AppDialog.vue'
import ScrollArea from './ui/ScrollArea.vue'

const props = defineProps<{ open: boolean; session: string; dir: string }>()
const emit = defineEmits<{ close: []; select: [hit: RemoteSearchHit] }>()

const query = shallowRef('')
const searching = shallowRef(false)
const searched = shallowRef(false)
const error = shallowRef('')
const hits = shallowRef<RemoteSearchHit[]>([])
const input = useTemplateRef('input')
let searchGen = 0

watch(
  [() => props.open, () => props.session, () => props.dir],
  async ([open], [wasOpen]) => {
    searchGen++
    searching.value = false
    if (!open) return
    error.value = ''
    hits.value = []
    searched.value = false
    if (!wasOpen) {
      await nextTick()
      input.value?.focus()
      input.value?.select()
    }
  },
)

async function runSearch() {
  const q = query.value.trim()
  if (!q || !props.session || searching.value) return
  const gen = ++searchGen
  searching.value = true
  error.value = ''
  try {
    const result = (await Sessions.SearchRemoteFiles(props.session, props.dir, q, 100)) ?? []
    if (gen !== searchGen) return
    hits.value = result
    searched.value = true
  } catch (e) {
    if (gen !== searchGen) return
    error.value = message(e)
  } finally {
    if (gen === searchGen) searching.value = false
  }
}
</script>

<template>
  <AppDialog
    :open="open"
    :title="t('搜索远程文件')"
    :description="dir"
    :icon="Search"
    :width="560"
    :error="error"
    @close="emit('close')"
  >
    <div class="remote-search">
      <form class="form search-bar" @submit.prevent="runSearch">
        <input
          ref="input"
          v-model="query"
          :aria-label="t('搜索远程文件')"
          :placeholder="t('输入文件名关键词或通配符，如 *.conf')"
          maxlength="200"
          spellcheck="false"
          autocomplete="off"
        />
        <button type="submit" class="button primary" :disabled="searching || !query.trim()">
          {{ searching ? t('搜索中…') : t('搜索') }}
        </button>
      </form>

      <div v-if="hits.length" class="results-card">
        <ScrollArea class="results-scroll" fade padding="0">
          <div class="results">
            <button
              v-for="hit in hits"
              :key="hit.dir + '/' + hit.name"
              type="button"
              class="hit-row"
              @click="emit('select', hit)"
            >
              <component
                :is="hit.kind === 'directory' ? projectFolderIcon(hit.name) : projectFileIcon(hit.name)"
                :size="16"
                class="hit-icon"
                aria-hidden="true"
              />
              <span class="hit-info">
                <span class="hit-name truncate">{{ hit.name }}</span>
                <small class="hit-dir truncate">{{ hit.dir }}</small>
              </span>
            </button>
          </div>
        </ScrollArea>
      </div>
      <p v-else-if="searched && !searching" class="empty-msg" role="status">{{ t('未找到匹配的远程文件') }}</p>
    </div>
  </AppDialog>
</template>

<style scoped>
.remote-search {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 12px;
}
.search-bar {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  gap: 8px;
}
.results-card {
  border-radius: 10px;
  background: var(--group-surface);
  overflow: hidden;
}
.results-scroll {
  max-height: min(420px, 56vh);
}
.results {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  align-content: start;
}
.hit-row {
  position: relative;
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
  padding: 9px 14px;
  text-align: left;
}
.hit-row + .hit-row::before {
  content: '';
  position: absolute;
  top: 0;
  left: 14px;
  right: 14px;
  height: 0;
  border-top: 1px solid var(--group-divider);
  pointer-events: none;
}
.hit-row:hover {
  background: var(--hover);
}
.hit-icon {
  color: var(--accent);
  flex-shrink: 0;
}
.hit-info {
  flex: 1;
  min-width: 0;
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 2px;
}
.hit-name {
  font-size: 13.5px;
  font-weight: 500;
  color: var(--ink);
}
.hit-dir {
  font: 11.5px/1.35 var(--mono);
  color: var(--muted);
}
.empty-msg {
  padding: 24px 14px;
  border-radius: 10px;
  background: var(--group-surface);
  text-align: center;
  font-size: 13px;
  color: var(--muted);
}
</style>
