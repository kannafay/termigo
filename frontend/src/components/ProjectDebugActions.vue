<script setup lang="ts">
import { computed, shallowRef, watch } from 'vue'
import {
  ArrowDownToLine,
  ArrowUpFromLine,
  BugPlay,
  CornerRightDown,
  Pause,
  Play,
  Square,
} from 'lucide-vue-next'
import type { ProjectDebug } from '../composables/useProjectDebug'
import type { ProjectFiles } from '../composables/useProjectFiles'
import type { DebugTarget } from '../editor/debug'
import AppTooltip from './ui/AppTooltip.vue'
import ConfirmDialog from './ui/ConfirmDialog.vue'

const { debug, files } = defineProps<{ debug: ProjectDebug; files: ProjectFiles }>()
const emit = defineEmits<{ focus: []; breakpoint: [] }>()
const { candidate, phase, canStart, running, busy } = debug
const requested = shallowRef<DebugTarget>()
const saving = shallowRef(false)
const error = shallowRef('')
const paused = computed(() => phase.value === 'paused')
const steps = [
  { command: 'next', key: 'F10', label: '单步跳过', icon: CornerRightDown },
  { command: 'stepIn', key: 'F11', label: '单步进入', icon: ArrowDownToLine },
  { command: 'stepOut', key: 'Shift+F11', label: '单步跳出', icon: ArrowUpFromLine },
] as const
const description = computed(() => {
  const target = requested.value
  if (!target) return ''
  const text =
    target.adapter === 'debugpy'
      ? '运行 Python 文件'
      : target.mode === 'test'
        ? '运行 Go 包测试'
        : '构建并运行 Go 包'
  const count = files.dirty.value
  return (
    (count ? '先保存 ' + count + ' 个已修改的文件，再' : '') +
    '在远端' +
    text +
    '「' +
    target.program +
    '」。'
  )
})
function ask() {
  if (!canStart.value) return
  error.value = ''
  requested.value = candidate.value
}
watch(canStart, (ok) => {
  if (!ok && !saving.value) requested.value = undefined
})
async function start() {
  const entry = requested.value
  if (!entry || saving.value || !canStart.value) return
  if (files.dirty.value) {
    saving.value = true
    try {
      await files.saveAll()
    } finally {
      saving.value = false
    }
    if (files.dirty.value) {
      error.value = '仍有未保存的文件，未启动调试。'
      return
    }
  }
  requested.value = undefined
  if (!canStart.value || entry.file !== candidate.value?.file) return
  void debug.launch(entry)
  emit('focus')
}

function shortcut(e: KeyboardEvent) {
  if (
    e.ctrlKey ||
    e.metaKey ||
    e.altKey ||
    !(e.target instanceof Element) ||
    !e.target.closest('.project-editor')
  )
    return
  const key = (e.shiftKey ? 'Shift+' : '') + e.code
  const step = steps.find((item) => item.key === key)
  if (
    !(key === 'F5' && (running.value || candidate.value)) &&
    !(key === 'Shift+F5' && running.value) &&
    !(key === 'F9' && candidate.value) &&
    !(step && running.value)
  )
    return
  e.preventDefault()
  e.stopPropagation()
  if (e.repeat) return
  if (key === 'F9') emit('breakpoint')
  else if (key === 'Shift+F5') void debug.stop()
  else if (step) void debug.control(step.command)
  else if (paused.value) void debug.control('continue')
  else if (!running.value) ask()
}
defineExpose({ shortcut })
</script>
<template>
  <div class="tools" v-if="running || candidate">
    <template v-if="running">
      <AppTooltip :text="paused ? '继续 (F5)' : '暂停'" side="bottom">
        <button
          class="icon-btn run"
          :aria-label="paused ? '继续' : '暂停'"
          :disabled="busy || (!paused && phase !== 'running')"
          @click="debug.control(paused ? 'continue' : 'pause')"
        >
          <component :is="paused ? Play : Pause" :size="15" />
        </button>
      </AppTooltip>
      <AppTooltip v-for="step in steps" :key="step.command" :text="step.label + ' (' + step.key + ')'">
        <button
          class="icon-btn"
          :aria-label="step.label"
          :disabled="busy || !paused"
          @click="debug.control(step.command)"
        >
          <component :is="step.icon" :size="15" />
        </button>
      </AppTooltip>
      <AppTooltip text="停止调试 (Shift+F5)">
        <button
          class="icon-btn stop"
          aria-label="停止调试"
          :disabled="phase === 'stopping'"
          @click="debug.stop"
        >
          <Square :size="13" fill="currentColor" />
        </button>
      </AppTooltip>
    </template>
    <AppTooltip
      v-else
      :text="
        '启动远程调试 (F5)\n' + (candidate?.adapter === 'dlv' ? 'Delve' : 'debugpy') + ' · 切换断点 (F9)'
      "
    >
      <button class="icon-btn run" aria-label="启动远程调试" :disabled="!canStart" @click="ask">
        <BugPlay :size="16" />
      </button>
    </AppTooltip>
    <ConfirmDialog
      :open="!!requested"
      title="启动远程调试？"
      :icon="BugPlay"
      :description="description"
      :busy="saving"
      :error="error"
      :confirm-label="files.dirty.value ? '全部保存并调试' : '启动调试'"
      primary
      @close="requested = undefined"
      @confirm="start"
    />
  </div>
</template>

<style scoped>
.tools {
  display: flex;
  align-items: center;
  flex: none;
}
.run:enabled {
  color: var(--code-string);
}
.stop:enabled {
  color: var(--error);
}
.stop:enabled:hover {
  background: var(--danger-soft);
}
</style>
