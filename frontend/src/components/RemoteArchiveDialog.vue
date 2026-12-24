<script setup lang="ts">
import { t } from '../i18n.ts'
import { shallowRef, watch } from 'vue'
import { FileArchive, Package } from 'lucide-vue-next'
import { Sessions, message } from '../desktop'
import AppDialog from './ui/AppDialog.vue'
import SegmentedControl from './ui/SegmentedControl.vue'

const props = defineProps<{
  target?: { session: string; dir: string; names: string[] }
}>()
const emit = defineEmits<{ close: []; done: [archive: string] }>()

const format = shallowRef<'tar.gz' | 'zip'>('tar.gz')
const archiveName = shallowRef('')
const busy = shallowRef(false)
const error = shallowRef('')

const formats = [
  { label: 'tar.gz', value: 'tar.gz', icon: Package },
  { label: 'zip', value: 'zip', icon: FileArchive },
] as const

function defaultName(names: string[], fmt: 'tar.gz' | 'zip') {
  const base = names.length === 1 ? names[0]!.replace(/\.+$/, '') : 'archive'
  return `${base || 'archive'}.${fmt}`
}

watch(
  () => props.target,
  (target) => {
    if (!target) return
    format.value = 'tar.gz'
    archiveName.value = defaultName(target.names, 'tar.gz')
    error.value = ''
  },
)

function changeFormat(next: string) {
  const fmt = next === 'zip' ? 'zip' : 'tar.gz'
  const prev = format.value
  format.value = fmt
  if (archiveName.value.endsWith('.' + prev)) {
    archiveName.value = archiveName.value.slice(0, -(prev.length + 1)) + '.' + fmt
  }
}

async function submit() {
  const current = props.target
  if (!current || busy.value) return
  const name = archiveName.value.trim()
  if (!name) {
    error.value = t('请输入压缩包名称')
    return
  }
  busy.value = true
  error.value = ''
  try {
    await Sessions.CompressRemote(current.session, {
      dir: current.dir,
      format: format.value,
      archive: name,
      names: current.names,
    })
    emit('done', name)
  } catch (e) {
    error.value = message(e)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <AppDialog
    :open="!!target"
    :title="t('远程打包压缩')"
    :icon="FileArchive"
    :width="460"
    :busy="busy"
    :error="error"
    @close="emit('close')"
  >
    <form class="form" novalidate @submit.prevent="submit">
      <div class="field">
        <span>{{ t('压缩格式') }}</span>
        <SegmentedControl
          :model-value="format"
          :label="t('压缩格式')"
          :items="formats"
          @update:model-value="changeFormat"
        />
      </div>
      <label>
        {{ t('压缩包名称') }}
        <input
          v-model="archiveName"
          maxlength="255"
          spellcheck="false"
          autocomplete="off"
          data-autofocus
          :readonly="busy"
          @input="error = ''"
        />
      </label>
      <div class="actions">
        <button type="button" class="button" :disabled="busy" @click="emit('close')">{{ t('取消') }}</button>
        <button type="submit" class="button primary" :disabled="busy || !archiveName.trim()">
          {{ busy ? t('压缩中…') : t('开始压缩') }}
        </button>
      </div>
    </form>
  </AppDialog>
</template>
