<script setup lang="ts">
import { windowsPath } from '../filePaths.ts'
import { computed, inject } from 'vue'
import { Dialogs } from '@wailsio/runtime'
import { AppWindow, Check, ExternalLink, FolderOpen, Monitor, NotebookPen, Plus } from 'lucide-vue-next'
import { t } from '../i18n.ts'
import { Opener } from '../desktop'
import type { OpenTarget } from '../composables/fileActions'
import { transferKey } from '../composables/useTransfers'
import { useOpenWith } from '../composables/useOpenWith'
import { projectFileIcon, projectFolderIcon } from './projectFileIcon'
import AppDialog from './ui/AppDialog.vue'
import AppTooltip from './ui/AppTooltip.vue'

const props = defineProps<{ target?: OpenTarget }>()
const emit = defineEmits<{ close: [] }>()
const transfers = inject(transferKey)!
const { current, stopping } = transfers
const item = computed<OpenTarget | undefined>(previous => props.target ?? previous)

function chooseFolder(initial: string) {
  return Dialogs.OpenFile({
    Title: t('选择下载目录'),
    CanChooseDirectories: true,
    CanChooseFiles: false,
    CanCreateDirectories: true,
    AllowsMultipleSelection: false,
    Directory: initial,
  })
}

const { program, folder, saved, recent, phase, busy, error, browse, open, cancel } = useOpenWith(
  () => props.target, transfers, Opener, chooseFolder, () => emit('close'),
)
const directory = computed(() => item.value?.kind === 'directory')
const choices = computed(() => {
  const apps = directory.value
    ? [{ id: 'explorer', name: t('文件资源管理器'), icon: FolderOpen }]
    : [
        { id: 'windows', name: t('从 Windows 应用中选择'), icon: Monitor },
        { id: 'notepad', name: t('记事本'), icon: NotebookPen },
      ]
  const app = recent.value
  if (app) apps.push({ id: app.id, name: app.path.split('\\').at(-1)!, icon: AppWindow })
  return apps
})
const download = computed(() => !!item.value?.session && !saved.value)
const note = computed(() => directory.value
  ? t('将下载整个目录，修改需手动上传。')
  : t('仅下载已保存的远程版本，修改需手动上传。'))
const progress = computed(() => {
  const job = current.value
  if (!job?.total) return t('正在下载…')
  return t('正在下载 {0}%', Math.min(100, Math.floor(job.bytes * 100 / job.total)))
})
</script>

<template>
  <AppDialog :open="!!target" :title="t('打开方式')" :icon="ExternalLink" :busy="busy" :error="error" @close="emit('close')">
    <div v-if="item" class="form">
      <div class="subject">
        <component :is="directory ? projectFolderIcon(item.name) : projectFileIcon(item.name)" :size="17" aria-hidden="true" />
        <AppTooltip :text="[item.name, item.path].join('\n')">
          <bdi class="truncate">{{ item.name }}</bdi>
        </AppTooltip>
      </div>
      <div class="programs">
        <AppTooltip v-for="app in choices" :key="app.id" :text="recent?.path ?? ''" :disabled="app.id !== recent?.id">
          <button
            class="choice"
            :aria-pressed="program === app.id"
            :disabled="busy"
            @click="program = app.id"
          >
            <component :is="app.icon" :size="16" />
            <bdi class="truncate">{{ app.name }}</bdi>
            <Check v-if="program === app.id" class="check" :size="16" />
          </button>
        </AppTooltip>
        <button class="choice browse" :disabled="busy" @click="browse(true)">
          <Plus :size="16" />{{ t('选择其他程序') }}
        </button>
      </div>
      <div v-if="item.session" class="field">
        <span>{{ saved ? t('本地副本') : t('下载到') }}</span>
        <AppTooltip :text="folder" :disabled="!folder || !!saved" when-truncated>
          <button v-if="!saved" class="destination" :disabled="busy" @click="browse(false)">
            <bdi class="truncate">{{ folder || t('选择下载目录') }}</bdi><FolderOpen :size="16" />
          </button>
          <p v-else class="copy">{{ windowsPath(folder, saved) }}</p>
        </AppTooltip>
        <p class="hint" role="status">
          {{ phase === 'downloading' ? progress : note }}
        </p>
      </div>
    </div>
    <template #actions>
      <button v-if="phase === 'downloading'" class="button" :disabled="stopping" @click="cancel">
        {{ stopping ? t('取消中…') : t('取消下载') }}
      </button>
      <button v-else class="button" :disabled="busy" @click="emit('close')">{{ t('取消') }}</button>
      <button class="button primary" :disabled="busy || (download && !folder)" @click="open">
        {{ download ? t('下载并打开') : t('打开') }}
      </button>
    </template>
  </AppDialog>
</template>

<style scoped>
.subject,
.choice,
.destination {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}
.subject {
  font-weight: 600;
}
svg {
  flex: none;
  color: var(--muted);
}
.subject svg,
.choice[aria-pressed='true'] svg,
.browse,
.browse svg {
  color: var(--accent);
}
.programs {
  border-radius: 10px;
  background: var(--group-surface);
  overflow: hidden;
  display: grid;
  grid-template-columns: minmax(0, 1fr);
}
.destination {
  border: 1px solid var(--input-border);
  background: var(--field-surface);
  border-radius: var(--control-radius);
}
.choice,
.destination {
  width: 100%;
  padding: 0 14px;
  text-align: left;
}
.choice {
  position: relative;
  height: 40px;
  font-size: 13.5px;
  color: var(--ink);
}
.choice + .choice::before {
  content: '';
  position: absolute;
  top: 0;
  left: 14px;
  right: 14px;
  height: 0;
  border-top: 1px solid var(--group-divider);
  pointer-events: none;
}
.destination {
  height: var(--control-height);
  padding: 0 10px;
}
.choice:not([aria-pressed='true']):enabled:hover,
.destination:enabled:hover {
  background: var(--hover);
}
.choice[aria-pressed='true'] {
  background: var(--accent-soft);
  color: var(--accent);
}
.check,
.destination svg {
  margin-left: auto;
}
.copy {
  user-select: text;
  overflow-wrap: anywhere;
}
.hint {
  font-size: 12px;
  color: var(--muted);
}
</style>
