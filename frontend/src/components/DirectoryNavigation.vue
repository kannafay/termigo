<script setup lang="ts">
import { computed, nextTick, shallowRef, useTemplateRef, watch } from 'vue'
import { ArrowLeft, ArrowRight, ArrowUp, FolderOpen, HardDrive, House, Monitor, RefreshCw, Server, Wallpaper, X } from 'lucide-vue-next'
import { t } from '../i18n.ts'
import { matchShortcut, shortcutHint } from '../shortcuts'
import type { Host } from '../desktop'
import type { useDirectory } from '../composables/useDirectory'
import { formatTarget } from '../composables/useHosts'
import { wslUncPath } from '../terminal/cwd'
import AppTooltip from './ui/AppTooltip.vue'
import ProjectPath from './ProjectPath.vue'

const { directory, label, host, wslDistro, projectRoot, offline, embedded = false } = defineProps<{
  directory: ReturnType<typeof useDirectory>
  label: string
  host?: Host
  wslDistro?: string
  projectRoot?: string
  offline: boolean
  embedded?: boolean
}>()
const address = defineModel<string>('address', { required: true })
const emit = defineEmits<{ browse: [path: string]; retry: [] }>()
const { current, loading, error, canBack, canForward, navigate, back, forward, up, refresh } = directory
const editingPath = shallowRef(false)
const input = useTemplateRef('input')
const displayedAddress = computed({
  get: () => !host && address.value === '此电脑' ? t('此电脑') : address.value,
  set: (value: string) => (address.value = value),
})

const navControls = computed(() => [
  { icon: ArrowLeft, text: t('后退'), command: 'back' as const, run: back, disabled: !canBack.value },
  { icon: ArrowRight, text: t('前进'), command: 'forward' as const, run: forward, disabled: !canForward.value },
  { icon: ArrowUp, text: t('上一级'), command: 'up' as const, run: up, disabled: !current.value?.parent },
  ...(!host
    ? [
        {
          icon: HardDrive,
          text: t('此电脑'),
          run: () => navigate('此电脑'),
          disabled: current.value?.path === '此电脑',
        },
        {
          icon: Wallpaper,
          text: t('桌面'),
          run: () => navigate('桌面'),
        },
      ]
    : []),
  ...(projectRoot
    ? []
    : [
        {
          icon: House,
          text: t('主目录'),
          run: () => navigate(wslDistro ? wslUncPath(wslDistro) : ''),
        },
      ]),
])

const refreshControl = computed(() => ({
  icon: RefreshCw,
  text: t('刷新'),
  command: 'refresh' as const,
  run: refresh,
  disabled: loading.value,
}))

const controls = computed(() => [...navControls.value, refreshControl.value])

function navigateByKey(event: KeyboardEvent) {
  const command = matchShortcut(event, 'back', 'forward', 'up', 'refresh', 'address')
  if (!command) return
  event.preventDefault()
  if (event.repeat || offline) return
  if (command === 'address') return void focusAddress()
  const control = controls.value.find((item) => 'command' in item && item.command === command)
  if (control && !control.disabled) void control.run()
}

function reset() {
  editingPath.value = false
  address.value = current.value?.path ?? projectRoot ?? ''
  if (current.value) error.value = ''
}
function submit() {
  if (!address.value) return reset()
  emit('browse', address.value)
}
async function focusAddress() {
  editingPath.value = true
  await nextTick()
  input.value?.focus()
  input.value?.select()
}

watch([current, () => offline], () => {
  editingPath.value = false
})

defineExpose({ navigateByKey })
</script>

<template>
  <div class="toolbar" :class="{ embedded }">
    <AppTooltip
      v-if="!embedded"
      :text="host ? host.name + '\n' + formatTarget(host) : wslDistro ? `WSL · ${wslDistro}` : t('本地')"
      :disabled="!host && !wslDistro"
    >
      <h2>
        <component :is="host ? Server : Monitor" />
        <span class="truncate">{{ host?.name ?? (wslDistro ? `WSL · ${wslDistro}` : t('本地')) }}</span>
      </h2>
    </AppTooltip>
    <div v-if="embedded && !offline" class="nav-group">
      <AppTooltip
        v-for="control in navControls"
        :key="control.text"
        :text="'command' in control && control.command ? shortcutHint(control.command, control.text) : control.text"
      >
        <button
          class="icon-btn"
          :aria-label="t('{0}，{1}', label, control.text)"
          :disabled="control.disabled"
          @click="control.run()"
        >
          <component :is="control.icon" />
        </button>
      </AppTooltip>
    </div>
    <div class="tool-group">
      <slot />
      <template v-if="!offline">
        <AppTooltip
          v-for="control in embedded ? [refreshControl] : controls"
          :key="control.text"
          :text="'command' in control && control.command ? shortcutHint(control.command, control.text) : control.text"
        >
          <button
            class="icon-btn"
            :aria-label="t('{0}，{1}', label, control.text)"
            :disabled="control.disabled"
            @click="control.run()"
          >
            <component :is="control.icon" :class="{ 'loading-spin': loading && control.icon === RefreshCw }" />
          </button>
        </AppTooltip>
      </template>
    </div>
  </div>
  <ProjectPath
    v-if="projectRoot && !editingPath && !offline"
    class="path"
    :root="projectRoot"
    :path="current?.path ?? address"
    @navigate="emit('browse', $event)"
    @edit="focusAddress"
  />
  <form v-else-if="!offline" class="form path" @submit.prevent="submit">
    <FolderOpen />
    <input
      ref="input"
      v-model="displayedAddress"
      :aria-label="t('{0}路径', label)"
      autocomplete="off"
      spellcheck="false"
      :placeholder="loading ? t('正在读取…') : t('输入目录路径')"
      @focus="input?.select()"
      @blur="projectRoot && address === current?.path && (editingPath = false)"
      @keydown.esc.prevent="reset"
    />
    <button v-if="address && address !== current?.path" class="icon-btn" type="submit" :aria-label="t('前往{0}目录', label)">
      <ArrowRight />
    </button>
  </form>
  <div v-if="error && !offline" class="failure" role="alert">
    <p class="warning">{{ error }}</p>
    <button class="link" @click="emit('retry')">{{ t('重试') }}</button>
    <button v-if="current" class="icon-btn" :aria-label="t('收起提示')" @click="reset"><X /></button>
  </div>
</template>

<style scoped>
.toolbar,
.toolbar h2,
.nav-group,
.tool-group,
.failure {
  display: flex;
  align-items: center;
  min-width: 0;
}
.toolbar,
.path,
.failure {
  flex: none;
  margin-inline: 14px;
}
.toolbar.embedded {
  justify-content: space-between;
  gap: 4px;
  margin-inline: 10px;
}
.toolbar.embedded + .path {
  margin-inline: 10px;
  margin-block: 6px 8px;
}
.nav-group {
  flex: none;
}
.tool-group {
  flex: 0 1 auto;
}
.toolbar h2 {
  margin-right: auto;
  padding-right: 8px;
  font-weight: 600;
  gap: 8px;
}
h2 svg {
  color: var(--accent);
}
.path {
  position: relative;
  margin-block: 10px;
}
.path input {
  background: var(--quick);
  border-color: var(--search-border);
  font-size: 13px;
  padding-inline: 36px;
  text-overflow: ellipsis;
}
.path input:focus {
  text-overflow: clip;
  border-color: var(--accent);
}
.path > svg {
  pointer-events: none;
  position: absolute;
  top: 10px;
  left: 12px;
  color: var(--muted);
}
.path:focus-within > svg,
.path button {
  color: var(--accent);
}
.path button {
  position: absolute;
  top: 4px;
  right: 4px;
}
.failure {
  gap: 6px;
  margin-bottom: 8px;
  font-size: 13px;
}
.failure p {
  margin-right: auto;
}
.failure button {
  flex: none;
}
@container (width < 420px) {
  .toolbar:not(.embedded) {
    flex-wrap: wrap;
    row-gap: 4px;
  }
  .toolbar:not(.embedded) h2 {
    flex: 1 0 100%;
    padding-right: 0;
  }
  .toolbar:not(.embedded) .tool-group {
    width: 100%;
    justify-content: flex-end;
  }
}
@container (width < 284px) {
  .toolbar {
    margin-inline: 10px;
  }
  .toolbar h2 {
    gap: 4px;
    padding-right: 2px;
  }
}
@container (height < 300px) {
  .path {
    margin-block: 4px;
  }
  .failure {
    margin-bottom: 2px;
  }
}
</style>
