<script setup lang="ts">
import { t } from '../i18n.ts'
import { nextTick, shallowRef, useTemplateRef, watch } from 'vue'
import { File, Folder, Search } from 'lucide-vue-next'
import { Sessions, message, type RemoteSearchHit } from '../desktop'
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

watch(
  () => props.open,
  async (open) => {
    if (!open) return
    error.value = ''
    hits.value = []
    searched.value = false
    await nextTick()
    input.value?.focus()
    input.value?.select()
  },
)

async function runSearch() {
  const q = query.value.trim()
  if (!q || !props.session || searching.value) return
  searching.value = true
  error.value = ''
  try {
    hits.value = (await Sessions.SearchRemoteFiles(props.session, props.dir, q, 100)) ?? []
    searched.value = true
  } catch (e) {
    error.value = message(e)
  } finally {
    searching.value = false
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

      <ScrollArea v-if="hits.length" class="results-scroll" fade>
        <div class="results">
          <button
            v-for="hit in hits"
            :key="hit.dir + '/' + hit.name"
            type="button"
            class="hit-row"
            @click="emit('select', hit)"
          >
            <component :is="hit.kind === 'directory' ? Folder : File" :size="15" class="hit-icon" aria-hidden="true" />
            <span class="hit-info">
              <span class="hit-name truncate">{{ hit.name }}</span>
              <small class="hit-dir truncate">{{ hit.dir }}</small>
            </span>
          </button>
        </div>
      </ScrollArea>
      <p v-else-if="searched && !searching" class="empty-msg" role="status">{{ t('未找到匹配的远程文件') }}</p>
    </div>
  </AppDialog>
</template>

<style scoped>
.remote-search {
  display: grid;
  gap: 12px;
}
.search-bar {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  gap: 8px;
}
.results-scroll {
  max-height: min(300px, 46vh);
  border: 1px solid var(--separator);
  border-radius: 10px;
  background: var(--surface-card);
}
.results {
  display: grid;
  align-content: start;
  padding: 4px;
  gap: 2px;
}
.hit-row {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 7px 10px;
  border-radius: 7px;
  text-align: left;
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
  gap: 1px;
}
.hit-name {
  font-size: 13px;
  color: var(--ink);
}
.hit-dir {
  font: 11.5px/1.3 var(--mono);
  color: var(--muted);
}
.empty-msg {
  padding: 24px 12px;
  text-align: center;
  font-size: 13px;
  color: var(--muted);
}
</style>
