<script setup lang="ts">
import { computed, shallowRef, useTemplateRef } from 'vue'
import { ArrowDownToLine, FileWarning, RefreshCw, RotateCw } from 'lucide-vue-next'
import type { Updates } from '../composables/useUpdates'
import { t } from '../i18n'
import CrashLogs from './CrashLogs.vue'
import ProxyCoreUpdates from './ProxyCoreUpdates.vue'
import AppSwitch from './ui/AppSwitch.vue'

const props = defineProps<{ version: string; updates: Updates; saving: boolean }>()
defineEmits<{ install: [] }>()
const { phase, offered, failure, percent, disabled, automatic, background } = props.updates
const logs = shallowRef(false)
const coreUpdates = useTemplateRef('coreUpdates')

function checkAllUpdates() {
  props.updates.check()
  void coreUpdates.value?.checkAll(true)
}
const status = computed(() => {
  if (props.version === 'dev') return t('开发版不参与自动更新')
  switch (phase.value) {
    case 'checking': return t('正在检查更新…')
    case 'current': return t('已是最新版本')
    case 'available': return t('发现新版本 v{0}', offered.value)
    case 'downloading': return t('正在下载 v{0} · {1}%', offered.value, percent.value)
    case 'cancelling': return t('取消中…')
    case 'ready': return t('v{0} 已就绪', offered.value)
    case 'installing': return t('正在重启…')
    default: return t('稳定版')
  }
})
</script>

<template>
  <div class="about">
    <section class="pref-section">
      <h2>{{ t('版本与更新') }}</h2>
      <div class="pref-card">
        <div class="row">
          <div>
            <h3>Termigo {{ version === 'dev' ? t('开发版') : 'v' + version }}</h3>
            <p role="status">{{ status }}</p>
          </div>
          <button v-if="phase === 'available'" class="button primary compact-btn" @click="updates.download">
            <ArrowDownToLine :size="15" />{{ t('下载更新') }}
          </button>
          <button v-else-if="phase === 'downloading' || phase === 'cancelling'" class="button compact-btn" :disabled="phase === 'cancelling'" @click="updates.cancel">
            {{ t('取消') }}
          </button>
          <button v-else-if="phase === 'ready'" class="button primary compact-btn" :disabled="saving" @click="$emit('install')">
            <RotateCw :size="15" />{{ t('重启并更新') }}
          </button>
          <button v-else class="button compact-btn" :disabled="disabled" @click="checkAllUpdates">
            <RefreshCw :size="15" />{{ t('检查更新') }}
          </button>
        </div>
        <p v-if="failure" class="warning failure-note" role="alert">{{ failure }}</p>
        <div class="row">
          <span class="label">{{ t('自动检查更新') }}</span>
          <AppSwitch v-model="automatic" :aria-label="t('自动检查更新')" :disabled="version === 'dev'" />
        </div>
        <div class="row">
          <span class="label">{{ t('自动下载更新') }}</span>
          <AppSwitch v-model="background" :aria-label="t('自动下载更新')" :disabled="version === 'dev' || !automatic" />
        </div>
      </div>
    </section>

    <ProxyCoreUpdates ref="coreUpdates" />

    <section class="pref-section">
      <h2>{{ t('诊断') }}</h2>
      <div class="pref-card">
        <div class="row">
          <div>
            <h3>{{ t('崩溃日志') }}</h3>
            <p>{{ t('仅在本机保留最近 10 条记录') }}</p>
          </div>
          <button class="button compact-btn" @click="logs = true">
            <FileWarning :size="15" />{{ t('查看日志') }}
          </button>
        </div>
      </div>
    </section>

    <CrashLogs :open="logs" @close="logs = false" />
  </div>
</template>

<style scoped>
.about {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  align-content: start;
  gap: 18px;
}
.pref-section {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 6px;
}
.pref-section h2 {
  padding-inline: 14px;
  color: var(--muted);
  font-size: 12px;
  font-weight: 500;
  line-height: 1.3;
}
.pref-card {
  border-radius: 10px;
  background: var(--group-surface);
  overflow: hidden;
}
.row {
  position: relative;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--field-gap);
  min-height: 48px;
  padding: 10px 14px;
}
.row > div {
  min-width: 0;
}
.row + .row::before {
  content: '';
  position: absolute;
  top: 0;
  left: 14px;
  right: 14px;
  height: 0;
  border-top: 1px solid var(--group-divider);
  pointer-events: none;
}
h3 {
  font-size: 13.5px;
  font-weight: 500;
  color: var(--ink);
  margin-bottom: 3px;
}
.label {
  font-size: 13.5px;
  color: var(--ink);
}
.row p {
  color: var(--muted);
  font-size: 12.5px;
}
.failure-note {
  padding: 0 14px 10px;
}
</style>
