<script setup lang="ts">
import { language, languages, t } from '../i18n.ts'
import { computed, onBeforeUnmount, onMounted, shallowRef } from 'vue'
import { AppWindow, Check, Copy, FolderOpen, Languages, Monitor, Moon, PanelTop, Sun } from 'lucide-vue-next'
import { Clipboard } from '@wailsio/runtime'
import { Opener, type Profile } from '../desktop'
import {
  encryptCredentials,
  isVaultLockedError,
  loadCredentialEncryption,
  setCredentialEncryption,
} from '../credentials'
import { message } from '../errors'
import { toast } from '../toast'
import { recoverDrafts } from '../composables/useDraftRecovery'
import { confirmCloseTab, setConfirmCloseTab } from '../composables/useTabActions'
import { fileOpenMode, fileOpenModeOptions, parseFileOpenMode, setFileOpenMode } from '../editor/preferences'
import { accentColor, accentOptions, themeMode, themeOptions } from '../appearance'
import AppSelect from './ui/AppSelect.vue'
import SegmentedControl from './ui/SegmentedControl.vue'
import AppSwitch from './ui/AppSwitch.vue'
import AppTooltip from './ui/AppTooltip.vue'
import VaultDialog from './VaultDialog.vue'

const props = defineProps<{ profile: Profile }>()
const autoReconnect = defineModel<boolean>('autoReconnect', { required: true })
const themeIcons = { dark: Moon, light: Sun, system: Monitor } as const
const themeItems = computed(() => themeOptions.map((item) => ({ ...item, icon: themeIcons[item.value] })))
const fileOpenIcons = { window: AppWindow, tab: PanelTop } as const
const fileOpenItems = computed(() =>
  fileOpenModeOptions.map((item) => ({ ...item, icon: fileOpenIcons[item.value] })),
)
const copied = shallowRef(false)
const savingEncryption = shallowRef(false)
const pendingEncryption = shallowRef<boolean>()
const vaultOpen = shallowRef(false)
let copyTimer: ReturnType<typeof setTimeout> | undefined
let unmounted = false

function splitLocalPath(fullPath: string): [string, string] | null {
  const trimmed = fullPath.replace(/[\\/]+$/, '')
  const sep = Math.max(trimmed.lastIndexOf('\\'), trimmed.lastIndexOf('/'))
  if (sep < 0) return null
  const name = trimmed.slice(sep + 1)
  if (!name) return null
  const rawDir = trimmed.slice(0, sep)
  const dir = /^[a-zA-Z]:$/.test(rawDir) ? `${rawDir}\\` : rawDir
  return [dir, name]
}

const directoryTarget = computed(() => splitLocalPath(props.profile.directory))

onMounted(() => {
  void loadCredentialEncryption()
})

onBeforeUnmount(() => {
  unmounted = true
  if (copyTimer !== undefined) clearTimeout(copyTimer)
})

async function toggleEncryption(enabled: boolean) {
  if (savingEncryption.value) return
  savingEncryption.value = true
  try {
    await setCredentialEncryption(enabled)
    if (!unmounted) {
      toast.success(
        enabled
          ? t('已开启加密存储，本地已保存密码已加密')
          : t('已切换为明文存储，本地已保存密码已转为明文'),
      )
    }
  } catch (e) {
    if (unmounted) return
    if (isVaultLockedError(e)) {
      pendingEncryption.value = enabled
      vaultOpen.value = true
      return
    }
    toast.error(message(e))
  } finally {
    savingEncryption.value = false
  }
}

function resumeEncryption() {
  const next = pendingEncryption.value
  pendingEncryption.value = undefined
  vaultOpen.value = false
  if (next !== undefined) void toggleEncryption(next)
}

function cancelVault() {
  pendingEncryption.value = undefined
  vaultOpen.value = false
}

function toggleRecovery(enabled: boolean) {
  try {
    localStorage.setItem('recoverDrafts', String(enabled))
    recoverDrafts.value = enabled
  } catch {
    toast.error(t('未能保存恢复副本，请检查凭据库和本地空间'))
  }
}

async function copyPath(path: string) {
  copied.value = false
  if (copyTimer !== undefined) {
    clearTimeout(copyTimer)
    copyTimer = undefined
  }
  try {
    await Clipboard.SetText(path)
    copied.value = true
    toast.success(t('已复制路径'))
    copyTimer = setTimeout(() => {
      copied.value = false
      copyTimer = undefined
    }, 1800)
  } catch (e) {
    toast.error(message(e))
  }
}

async function openDirectory() {
  const target = directoryTarget.value
  if (!target) return
  try {
    await Opener.Open(target[0], target[1], 'directory', 'explorer')
  } catch (e) {
    toast.error(message(e))
  }
}
</script>

<template>
  <div class="general-prefs">
    <section class="pref-section">
      <h3>{{ t('外观') }}</h3>
      <div class="pref-card">
        <div class="pref">
          <span class="pref-label">{{ t('外观主题') }}</span>
          <SegmentedControl v-model="themeMode" class="theme" :label="t('外观主题')" :items="themeItems" fit />
        </div>
        <div class="pref">
          <span class="pref-label">{{ t('主题色') }}</span>
          <AppSelect
            v-model="accentColor"
            class="pref-select"
            :label="t('主题色')"
            :items="accentOptions"
            hide-label
            compact
          />
        </div>
        <div class="pref">
          <span class="pref-label">{{ t('语言') }}</span>
          <AppSelect
            v-model="language"
            class="pref-select"
            :label="t('语言')"
            :items="languages"
            :icon="Languages"
            hide-label
            compact
          />
        </div>
      </div>
    </section>

    <section class="pref-section">
      <h3>{{ t('会话与安全') }}</h3>
      <div class="pref-card">
        <div class="pref">
          <span class="pref-label">{{ t('文件打开方式') }}</span>
          <AppTooltip :text="t('设置双击或按 Enter 编辑文件时的默认打开方式，也可通过右键菜单临时选择')" side="left">
            <SegmentedControl
              :model-value="fileOpenMode"
              class="theme"
              :label="t('文件打开方式')"
              :items="fileOpenItems"
              fit
              @update:model-value="(value) => setFileOpenMode(parseFileOpenMode(value))"
            />
          </AppTooltip>
        </div>
        <div class="pref">
          <span class="pref-label">{{ t('关闭页签前确认') }}</span>
          <AppTooltip :text="t('关闭终端或 SFTP 页签前弹出确认提示，避免误关运行中的会话')" side="left">
            <AppSwitch
              :model-value="confirmCloseTab"
              :aria-label="t('关闭页签前确认')"
              @update:model-value="setConfirmCloseTab"
            />
          </AppTooltip>
        </div>
        <div class="pref">
          <span class="pref-label">{{ t('已保存凭据的主机断线重连') }}</span>
          <AppTooltip :text="t('自动尝试最多 3 次，重连后开启新会话')" side="left">
            <AppSwitch v-model="autoReconnect" :aria-label="t('已保存凭据的主机断线重连')" />
          </AppTooltip>
        </div>
        <div class="pref">
          <span class="pref-label">{{ t('本地密码加密存储') }}</span>
          <AppTooltip
            :text="t('关闭时以明文保存本地主机与代理密码 (默认)，开启后使用 Windows 系统保护加密存储；切换会立即转换已保存凭据')"
            side="left"
          >
            <AppSwitch
              :model-value="encryptCredentials"
              :disabled="savingEncryption"
              :aria-label="t('本地密码加密存储')"
              @update:model-value="toggleEncryption"
            />
          </AppTooltip>
        </div>
        <div class="pref">
          <span class="pref-label">{{ t('加密草稿恢复') }}</span>
          <AppTooltip :text="t('在本地保留加密副本，重新打开同一文件可恢复')" side="left">
            <AppSwitch
              :model-value="recoverDrafts"
              :aria-label="t('加密草稿恢复')"
              @update:model-value="toggleRecovery"
            />
          </AppTooltip>
        </div>
      </div>
    </section>

    <section class="pref-section">
      <h3>{{ t('存储') }}</h3>
      <div class="pref-card">
        <div class="pref">
          <span class="pref-label">{{ t('运行模式') }}</span>
          <span class="pref-value">{{ profile.portable ? t('便携模式') : t('标准模式') }}</span>
        </div>
        <div class="pref path-row">
          <div class="path-info">
            <span class="pref-label">{{ t('数据目录') }}</span>
            <p class="path">{{ profile.directory }}</p>
          </div>
          <div class="path-actions">
            <button
              type="button"
              class="icon-btn path-copy"
              :class="{ copied }"
              :aria-label="copied ? t('已复制') : t('复制路径')"
              @click="copyPath(profile.directory)"
            >
              <Check v-if="copied" :size="15" aria-hidden="true" />
              <Copy v-else :size="15" aria-hidden="true" />
            </button>
            <button
              type="button"
              class="button compact-btn"
              :disabled="!directoryTarget"
              @click="openDirectory"
            >
              <FolderOpen :size="14" aria-hidden="true" />
              {{ t('打开') }}
            </button>
            <span class="sr-only" role="status">{{ copied ? t('已复制路径') : '' }}</span>
          </div>
        </div>
      </div>
    </section>
  </div>
  <VaultDialog :open="vaultOpen" @unlocked="resumeEncryption" @close="cancelVault" />
</template>

<style scoped>
.general-prefs {
  display: grid;
  align-content: start;
  gap: 18px;
}
.pref-section {
  display: grid;
  gap: 6px;
}
.pref-section h3 {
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
.pref {
  position: relative;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  min-height: 48px;
  padding: 8px 14px;
}
.pref + .pref::before {
  content: '';
  position: absolute;
  top: 0;
  left: 14px;
  right: 14px;
  height: 0;
  border-top: 1px solid var(--group-divider);
  pointer-events: none;
}
.pref-label {
  color: var(--ink);
  font-size: 13.5px;
  line-height: 1.3;
}
.pref-value {
  color: var(--muted);
  font-size: 13px;
}
.theme,
.pref-select {
  width: auto;
  max-width: 100%;
  flex: none;
}
.pref-select {
  min-width: 150px;
}
.compact-btn {
  height: 32px;
  padding-inline: 12px;
  gap: 6px;
  font-size: 13px;
}
.path-row {
  align-items: center;
  padding-block: 10px;
}
.path-info {
  display: grid;
  gap: 3px;
  min-width: 0;
  flex: 1;
}
.path {
  color: var(--muted);
  font: 12px/1.45 var(--mono);
  overflow-wrap: anywhere;
  user-select: text;
  margin: 0;
}
.path-actions {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  flex: none;
}
.path-copy {
  width: 32px;
  height: 32px;
  border-radius: var(--control-radius);
}
.path-copy.copied {
  color: var(--accent);
}
</style>
