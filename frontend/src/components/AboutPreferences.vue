<script setup lang="ts">
import { computed, shallowRef } from 'vue'
import { ArrowDownToLine, FileWarning, RefreshCw, RotateCw } from 'lucide-vue-next'
import type { Updates } from '../composables/useUpdates'
import { t } from '../i18n'
import CrashLogs from './CrashLogs.vue'
import AppSwitch from './ui/AppSwitch.vue'
import ConfirmDialog from './ui/ConfirmDialog.vue'

const props = defineProps<{ version: string; updates: Updates; saving: boolean }>()
const { phase, offered, failure, percent, disabled, automatic, background } = props.updates
const confirming = shallowRef(false)
const logs = shallowRef(false)
const status = computed(() => {
  if (props.version === 'dev') return t('开发版不参与自动更新')
  switch (phase.value) {
    case 'checking': return t('正在检查更新…')
    case 'current': return t('已是最新版本')
    case 'available': return t('发现新版本 v{0}', offered.value)
    case 'downloading': return t('正在下载 v{0} · {1}%', offered.value, percent.value)
    case 'ready': return t('v{0} 已就绪', offered.value)
    case 'installing': return t('正在重启…')
    default: return t('稳定版')
  }
})

function confirm() {
  if (props.saving) return
  confirming.value = false
  void props.updates.install()
}
</script>

<template>
  <section class="about">
    <div class="row version">
      <div>
        <h3>Termigo {{ version === 'dev' ? t('开发版') : 'v' + version }}</h3>
        <p role="status">{{ status }}</p>
      </div>
      <button v-if="phase === 'available'" class="button primary" @click="updates.download">
        <ArrowDownToLine :size="15" />{{ t('下载更新') }}
      </button>
      <button v-else-if="phase === 'downloading'" class="button" @click="updates.cancel">{{ t('取消') }}</button>
      <button v-else-if="phase === 'ready'" class="button primary" :disabled="saving" @click="confirming = true">
        <RotateCw :size="15" />{{ t('重启并更新') }}
      </button>
      <button v-else class="button" :disabled="disabled" @click="updates.check()">
        <RefreshCw :size="15" />{{ t('检查更新') }}
      </button>
    </div>
    <p v-if="failure" class="warning" role="alert">{{ failure }}</p>
    <div class="row">
      <span>{{ t('自动检查更新') }}</span>
      <AppSwitch v-model="automatic" :aria-label="t('自动检查更新')" :disabled="version === 'dev'" />
    </div>
    <div class="row">
      <span>{{ t('自动下载更新') }}</span>
      <AppSwitch v-model="background" :aria-label="t('自动下载更新')" :disabled="version === 'dev' || !automatic" />
    </div>
    <div class="row logs">
      <div>
        <h3>{{ t('崩溃日志') }}</h3>
        <p>{{ t('仅在本机保留最近 10 条记录') }}</p>
      </div>
      <button class="button" @click="logs = true">
        <FileWarning :size="15" />{{ t('查看日志') }}
      </button>
    </div>
    <CrashLogs v-if="logs" @close="logs = false" />
    <ConfirmDialog
      :open="confirming"
      :title="t('更新到 v{0}？', offered)"
      :icon="RotateCw"
      :description="t('所有会话将关闭，未保存的更改将丢失。')"
      :confirm-label="t('重启并更新')"
      :busy="saving"
      primary
      @confirm="confirm"
      @close="confirming = false"
    />
  </section>
</template>

<style scoped>
.row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--field-gap);
  min-height: 44px;
}
.version {
  padding: 8px 0 20px;
  margin-bottom: 12px;
  border-bottom: 1px solid var(--separator);
}
h3 {
  font-weight: 600;
  margin-bottom: 5px;
}
.logs {
  border-top: 1px solid var(--separator);
  padding-top: 20px;
  margin-top: 12px;
}
.row p,
.row > span {
  color: var(--muted);
}
.row p {
  font-size: 13px;
}
</style>
