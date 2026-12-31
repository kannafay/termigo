<script setup lang="ts">
import { t } from '../i18n.ts'
import { fail, message, useErrorMessage } from '../errors'
import { toast } from '../toast'
import { computed, onBeforeUnmount, shallowRef, useTemplateRef } from 'vue'
import { Download, FileDown, FileJson, LockKeyhole, RotateCcw, ShieldCheck, Upload } from 'lucide-vue-next'
import { Config, Hosts, type Host } from '../desktop'
import { loadCredentialEncryption } from '../credentials'
import { resetGlobalProxy } from '../proxy'
import {
  applyConfig,
  exportClientBundle,
  isEncryptedConfig,
  isPlainBundleConfig,
  maxBackupSize,
  readClientBundle,
  readConfig,
  resetConfigStorage,
  type Backup,
  type ClientBundle,
  type ResetScope,
} from '../configuration'
import AppDialog from './ui/AppDialog.vue'
import AppCheckbox from './ui/AppCheckbox.vue'
import PasswordInput from './ui/PasswordInput.vue'
import VaultDialog from './VaultDialog.vue'

const props = defineProps<{ groups: string[]; hosts?: Host[] }>()
const emit = defineEmits<{
  imported: [items: Host[], preferences?: Backup['preferences']]
  importSsh: []
  reset: [scope: ResetScope]
}>()
const busy = defineModel<boolean>('busy', { required: true })
const picker = useTemplateRef('picker')
const error = useErrorMessage()
const restore = shallowRef(true)
const restoreSnippets = shallowRef(true)
const vault = shallowRef<{ create: boolean; next: 'exportPlain' | 'exportEncrypted' | 'importBundle' }>()
let unmounted = false
onBeforeUnmount(() => {
  unmounted = true
})

const pending = shallowRef<{
  name: string
  data: Backup
  result: Awaited<ReturnType<typeof Hosts.ImportHosts>>
}>()
// Preserve displayed content while secondary dialogs play their exit animation.
const pendingView = computed<typeof pending.value>((prev) => pending.value ?? prev)

// Encrypted export dialog state
const exportDialog = shallowRef(false)
const exportPass = shallowRef('')
const exportConfirm = shallowRef('')
const exportError = useErrorMessage()

// Bundle import dialog state (v2 plain with credentials or encrypted)
const decryptPrompt = shallowRef<{ name: string; raw: string }>()
const decryptPromptView = computed<typeof decryptPrompt.value>((prev) => decryptPrompt.value ?? prev)
const decryptPass = shallowRef('')
const decryptError = useErrorMessage()
const bundlePending = shallowRef<{
  mode: 'plain' | 'encrypted'
  name: string
  raw: string
  passphrase: string
  bundle: ClientBundle
  result: Awaited<ReturnType<typeof Hosts.PreviewBackup>>
}>()
const bundlePendingView = computed<typeof bundlePending.value>((prev) => bundlePending.value ?? prev)

// Selective reset dialog state
const resetDialog = shallowRef(false)
const resetPreferences = shallowRef(true)
const resetHosts = shallowRef(false)
const resetSnippets = shallowRef(false)
const resetHistory = shallowRef(false)
const resetError = useErrorMessage()
const hasResetSelection = computed(
  () => resetPreferences.value || resetHosts.value || resetSnippets.value || resetHistory.value,
)
const resetHasDestructiveData = computed(() => resetHosts.value || resetSnippets.value || resetHistory.value)

async function run(work: () => Promise<void>, targetError?: typeof error) {
  if (busy.value) return
  busy.value = true
  if (targetError) targetError.value = ''
  try {
    await work()
  } catch (e) {
    if (targetError) targetError.value = e
    else toast.error(message(e))
  } finally {
    busy.value = false
  }
}

async function ensureVaultReady(
  next: 'exportPlain' | 'exportEncrypted' | 'importBundle',
  targetError?: typeof error,
): Promise<boolean> {
  busy.value = true
  try {
    const encrypted = await loadCredentialEncryption()
    if (unmounted) return false
    if (encrypted) {
      const state = await Hosts.VaultState()
      if (unmounted) return false
      if (state !== 'open') {
        vault.value = { create: state === 'new', next }
        return false
      }
    }
    return true
  } catch (e) {
    if (!unmounted) {
      if (targetError) targetError.value = e
      else toast.error(message(e))
    }
    return false
  } finally {
    busy.value = false
  }
}

function performPlainExport() {
  void run(async () => {
    if (!props.hosts) return
    const bundle = exportClientBundle(props.groups, localStorage)
    const raw = await Hosts.ExportBackup(bundle)
    const saved = await Config.SaveBackup(raw)
    if (saved) toast.success(t('配置已导出'))
  })
}

async function download() {
  if (busy.value || !props.hosts) return
  if (props.hosts.some((h) => h.hasSecret)) {
    const ok = await ensureVaultReady('exportPlain')
    if (!ok || unmounted) return
  }
  performPlainExport()
}

async function openEncryptedExport() {
  if (busy.value || !props.hosts) return
  if (props.hosts.some((h) => h.hasSecret)) {
    const ok = await ensureVaultReady('exportEncrypted')
    if (!ok || unmounted) return
  }
  if (unmounted) return
  exportPass.value = ''
  exportConfirm.value = ''
  exportError.value = ''
  exportDialog.value = true
}

function confirmEncryptedExport() {
  if ([...exportPass.value].length < 8) {
    exportError.value = '备份口令至少需要 8 个字符，最多 1024 字节'
    return
  }
  if (exportPass.value !== exportConfirm.value) {
    exportError.value = '两次输入的备份口令不一致'
    return
  }
  void run(async () => {
    if (!props.hosts) return
    const bundle = exportClientBundle(props.groups, localStorage)
    const sealed = await Hosts.ExportEncryptedBackup(exportPass.value, bundle)
    const saved = await Config.SaveBackup(sealed)
    exportPass.value = ''
    exportConfirm.value = ''
    exportDialog.value = false
    if (saved) toast.success(t('加密配置已导出'))
  }, exportError)
}

function preview() {
  const input = picker.value!
  const file = input.files?.[0]
  input.value = ''
  if (!file) return
  void run(async () => {
    if (file.size > maxBackupSize) fail('配置文件不能超过 8 MiB')
    const raw = await file.text()
    if (isEncryptedConfig(raw)) {
      decryptPass.value = ''
      decryptError.value = ''
      decryptPrompt.value = { name: file.name, raw }
      return
    }
    if (isPlainBundleConfig(raw)) {
      const result = await Hosts.PreviewBackup(raw)
      const bundle = readClientBundle(result.clientData)
      restore.value = true
      restoreSnippets.value = true
      bundlePending.value = {
        mode: 'plain',
        name: file.name,
        raw,
        passphrase: '',
        bundle,
        result,
      }
      return
    }
    const data = readConfig(raw)
    const result = await Hosts.ImportHosts(JSON.stringify(data.hosts), false)
    restore.value = true
    pending.value = { name: file.name, data, result }
  })
}

function unlockEncryptedImport() {
  const item = decryptPrompt.value
  if (!item || !decryptPass.value) {
    decryptError.value = '请输入有效的备份口令'
    return
  }
  void run(async () => {
    const result = await Hosts.PreviewEncryptedBackup(item.raw, decryptPass.value)
    const bundle = readClientBundle(result.clientData)
    restore.value = true
    restoreSnippets.value = true
    bundlePending.value = {
      mode: 'encrypted',
      name: item.name,
      raw: item.raw,
      passphrase: decryptPass.value,
      bundle,
      result,
    }
    decryptPrompt.value = undefined
    decryptPass.value = ''
  }, decryptError)
}

function accept() {
  const transfer = pending.value
  if (!transfer) return
  void run(async () => {
    const { result, data } = transfer
    const occupied = new Set((result.hosts ?? []).map((item) => item.group))
    const empty = [...new Set([...props.groups, ...data.groups])].filter((name) => !occupied.has(name))
    const prefs = restore.value ? data.preferences : undefined
    const merged = await applyConfig(localStorage, empty, prefs, () =>
      Hosts.ImportHosts(JSON.stringify(data.hosts), true),
    )
    emit('imported', merged.hosts ?? [], prefs)
    pending.value = undefined
    toast.success(t('配置已导入'))
  }, error)
}

async function acceptBundle() {
  const transfer = bundlePending.value
  if (!transfer || busy.value) return
  if (transfer.result.secrets > 0) {
    const ok = await ensureVaultReady('importBundle', error)
    if (!ok || unmounted || bundlePending.value !== transfer) return
  }
  if (unmounted || bundlePending.value !== transfer) return
  void run(async () => {
    const { mode, raw, passphrase, bundle, result } = transfer
    const occupied = new Set((result.hosts ?? []).map((item) => item.group))
    const empty = [...new Set([...props.groups, ...bundle.groups])].filter((name) => !occupied.has(name))
    const prefs = restore.value ? bundle.preferences : undefined
    const snippets = restoreSnippets.value ? bundle.snippets : undefined
    const merged = await applyConfig(
      localStorage,
      empty,
      prefs,
      () =>
        mode === 'encrypted'
          ? Hosts.ImportEncryptedBackup(raw, passphrase)
          : Hosts.ImportBackup(raw),
      snippets,
    )
    emit('imported', merged.hosts ?? [], prefs)
    bundlePending.value = undefined
    toast.success(mode === 'encrypted' ? t('加密配置已导入') : t('配置已导入'))
  }, error)
}

function onVaultUnlocked() {
  const next = vault.value?.next
  vault.value = undefined
  if (next === 'exportPlain') {
    performPlainExport()
  } else if (next === 'exportEncrypted') {
    exportPass.value = ''
    exportConfirm.value = ''
    exportError.value = ''
    exportDialog.value = true
  } else if (next === 'importBundle') {
    void acceptBundle()
  }
}

function openResetDialog() {
  if (busy.value) return
  resetPreferences.value = true
  resetHosts.value = false
  resetSnippets.value = false
  resetHistory.value = false
  resetError.value = ''
  resetDialog.value = true
}

function confirmReset() {
  if (!hasResetSelection.value) return
  const scope: ResetScope = {
    preferences: resetPreferences.value,
    hosts: resetHosts.value,
    snippets: resetSnippets.value,
    history: resetHistory.value,
  }
  const prefsOnly = scope.preferences && !scope.hosts && !scope.snippets && !scope.history
  void run(async () => {
    if (scope.preferences) {
      await resetGlobalProxy()
    }
    if (scope.hosts) {
      await Hosts.ResetAll()
      await loadCredentialEncryption()
    }
    resetConfigStorage(localStorage, scope)
    emit('reset', scope)
    resetDialog.value = false
    toast.success(prefsOnly ? t('已恢复默认应用设置') : t('已重置所选配置'))
  }, resetError)
}

function cancel() {
  pending.value = undefined
  bundlePending.value = undefined
  decryptPrompt.value = undefined
  exportDialog.value = false
  resetDialog.value = false
  exportPass.value = ''
  exportConfirm.value = ''
  decryptPass.value = ''
  error.value = ''
  exportError.value = ''
  decryptError.value = ''
  resetError.value = ''
}
</script>

<template>
  <div class="transfer">
    <section class="pref-section">
      <h2>{{ t('备份与恢复') }}</h2>
      <div class="pref-card">
        <div class="row">
          <div>
            <h3>{{ t('导出配置') }}</h3>
            <p>{{ t('导出主机、已保存凭据、命令片段与偏好设置。') }}</p>
          </div>
          <div class="row-actions">
            <button class="button compact-btn" :disabled="busy || !hosts" @click="download">
              <Download :size="15" />{{ t('导出') }}
            </button>
            <button class="button compact-btn" :disabled="busy || !hosts" @click="openEncryptedExport">
              <LockKeyhole :size="15" />{{ t('加密导出') }}
            </button>
          </div>
        </div>
        <div class="row">
          <div>
            <h3>{{ t('导入配置') }}</h3>
            <p>{{ t('支持明文与加密备份，预览后合并到主机库。') }}</p>
          </div>
          <input ref="picker" type="file" accept=".json,application/json" hidden @change="preview" />
          <button class="button compact-btn" :disabled="busy || !hosts" @click="picker?.click()">
            <Upload :size="15" />{{ t('导入') }}
          </button>
        </div>
      </div>
    </section>

    <section class="pref-section">
      <h2>{{ t('外部配置') }}</h2>
      <div class="pref-card">
        <div class="row">
          <div>
            <h3>{{ t('导入 ~/.ssh/config') }}</h3>
            <p>{{ t('扫描本机 SSH 配置文件，预览并选择主机导入。') }}</p>
          </div>
          <button class="button compact-btn" :disabled="busy || !hosts" @click="emit('importSsh')">
            <FileDown :size="15" />{{ t('导入') }}
          </button>
        </div>
      </div>
    </section>

    <section class="pref-section">
      <h2>{{ t('重置') }}</h2>
      <div class="pref-card">
        <div class="row">
          <div>
            <h3>{{ t('重置配置') }}</h3>
            <p>{{ t('将应用偏好恢复为默认值，并可按需清理主机、凭据、命令片段与连接记录。') }}</p>
          </div>
          <button class="button compact-btn danger-btn" :disabled="busy" @click="openResetDialog">
            <RotateCcw :size="15" />{{ t('重置配置') }}
          </button>
        </div>
      </div>
    </section>

    <p class="note">{{ t('默认导出含已保存凭据，请妥善保管；跨设备传输建议使用加密导出。') }}</p>
    <p v-if="!hosts" class="warning" role="alert">{{ t('请先加载主机库') }}</p>
  </div>

  <AppDialog
    :open="exportDialog"
    :width="440"
    :title="t('加密导出配置')"
    :icon="ShieldCheck"
    :busy="busy"
    :error="exportError"
    @close="cancel"
  >
    <form class="form" novalidate autocomplete="off" @submit.prevent="confirmEncryptedExport">
      <label>
        {{ t('备份口令') }}
        <PasswordInput
          v-model="exportPass"
          :placeholder="t('至少 8 个字符')"
          autocomplete="new-password"
          data-autofocus
          @input="exportError = ''"
        />
      </label>
      <label>
        {{ t('确认口令') }}
        <PasswordInput
          v-model="exportConfirm"
          :placeholder="t('再次输入备份口令')"
          autocomplete="new-password"
          @input="exportError = ''"
        />
      </label>
      <div class="actions">
        <button type="button" class="button" :disabled="busy" @click="cancel">{{ t('取消') }}</button>
        <button type="submit" class="button primary" :disabled="busy">
          {{ busy ? t('加密中…') : t('加密并导出') }}
        </button>
      </div>
    </form>
  </AppDialog>

  <AppDialog
    :open="!!decryptPrompt"
    :width="440"
    :title="t('解密加密备份')"
    :description="decryptPromptView?.name"
    :icon="LockKeyhole"
    :busy="busy"
    :error="decryptError"
    @close="cancel"
  >
    <form class="form" novalidate autocomplete="off" @submit.prevent="unlockEncryptedImport">
      <label>
        {{ t('备份口令') }}
        <PasswordInput
          v-model="decryptPass"
          :placeholder="t('输入导出时设置的口令')"
          autocomplete="new-password"
          data-autofocus
          @input="decryptError = ''"
        />
      </label>
      <div class="actions">
        <button type="button" class="button" :disabled="busy" @click="cancel">{{ t('取消') }}</button>
        <button type="submit" class="button primary" :disabled="busy || !decryptPass">
          {{ busy ? t('解密中…') : t('下一步') }}
        </button>
      </div>
    </form>
  </AppDialog>

  <AppDialog
    :open="!!pending"
    :width="460"
    :title="t('导入配置')"
    :icon="FileJson"
    :busy="busy"
    :error="error"
    @close="cancel"
  >
    <div v-if="pendingView" class="summary">
      <bdi>{{ pendingView.name }}</bdi>
      <p>{{ t('新增 {0} 台主机，跳过 {1} 台重复主机。', pendingView.result.added, pendingView.result.skipped) }}</p>
      <p v-if="pendingView.result.keys" class="warning">{{ t('{0} 台主机将改用密码认证，请重新选择私钥。', pendingView.result.keys) }}</p>
      <AppCheckbox v-model="restore" :disabled="busy">{{ t('覆盖本机偏好设置') }}</AppCheckbox>
    </div>
    <template #actions>
      <button class="button" data-autofocus :disabled="busy" @click="cancel">{{ t('取消') }}</button>
      <button class="button primary" :disabled="busy" @click="accept">{{ t('确认导入') }}</button>
    </template>
  </AppDialog>

  <AppDialog
    :open="!!bundlePending"
    :width="460"
    :title="bundlePendingView?.mode === 'encrypted' ? t('导入加密配置') : t('导入配置')"
    :icon="bundlePendingView?.mode === 'encrypted' ? ShieldCheck : FileJson"
    :busy="busy"
    :error="error"
    @close="cancel"
  >
    <div v-if="bundlePendingView" class="summary">
      <bdi>{{ bundlePendingView.name }}</bdi>
      <p>
        {{
          bundlePendingView.result.secrets > 0
            ? t(
                '新增 {0} 台主机 (含 {1} 项凭据)，跳过 {2} 台重复主机。',
                bundlePendingView.result.added,
                bundlePendingView.result.secrets,
                bundlePendingView.result.skipped,
              )
            : t(
                '新增 {0} 台主机，跳过 {1} 台重复主机。',
                bundlePendingView.result.added,
                bundlePendingView.result.skipped,
              )
        }}
      </p>
      <p v-if="bundlePendingView.result.keys" class="warning">
        {{ t('{0} 台主机将改用密码认证，请重新选择私钥。', bundlePendingView.result.keys) }}
      </p>
      <AppCheckbox v-if="bundlePendingView.bundle.snippets.length" v-model="restoreSnippets" :disabled="busy">
        {{ t('合并 {0} 条命令片段', bundlePendingView.bundle.snippets.length) }}
      </AppCheckbox>
      <AppCheckbox v-model="restore" :disabled="busy">{{ t('覆盖本机偏好设置') }}</AppCheckbox>
    </div>
    <template #actions>
      <button class="button" data-autofocus :disabled="busy" @click="cancel">{{ t('取消') }}</button>
      <button class="button primary" :disabled="busy" @click="acceptBundle">{{ t('确认导入') }}</button>
    </template>
  </AppDialog>

  <AppDialog
    :open="resetDialog"
    :width="460"
    :title="t('重置配置')"
    :icon="RotateCcw"
    :busy="busy"
    :error="resetError"
    @close="cancel"
  >
    <div class="reset-body">
      <div class="reset-list">
        <div class="reset-row">
          <AppCheckbox v-model="resetPreferences" :disabled="busy">
            <span class="reset-copy">
              <span class="reset-title">{{ t('应用设置') }}</span>
              <span class="reset-desc">{{ t('外观、语言、终端样式、全局代理、快捷键与常规偏好') }}</span>
            </span>
          </AppCheckbox>
        </div>
        <div class="reset-row">
          <AppCheckbox v-model="resetHosts" :disabled="busy">
            <span class="reset-copy">
              <span class="reset-title">{{ t('主机、分组与凭据库') }}</span>
              <span class="reset-desc">{{ t('清空全部已保存主机、分组、已保存凭据及本地加密草稿') }}</span>
            </span>
          </AppCheckbox>
        </div>
        <div class="reset-row">
          <AppCheckbox v-model="resetSnippets" :disabled="busy">
            <span class="reset-copy">
              <span class="reset-title">{{ t('命令片段与会话预设') }}</span>
              <span class="reset-desc">{{ t('清空全部已保存的命令片段和工作区会话预设') }}</span>
            </span>
          </AppCheckbox>
        </div>
        <div class="reset-row">
          <AppCheckbox v-model="resetHistory" :disabled="busy">
            <span class="reset-copy">
              <span class="reset-title">{{ t('最近连接记录') }}</span>
              <span class="reset-desc">{{ t('清空工作台显示的最近连接历史记录') }}</span>
            </span>
          </AppCheckbox>
        </div>
      </div>
      <p class="reset-hint" :class="{ danger: resetHasDestructiveData }">
        {{
          resetHasDestructiveData
            ? t('所选数据清空后无法撤销，建议先导出备份。')
            : t('仅恢复默认设置，保留已保存的主机、凭据、命令片段与连接记录。')
        }}
      </p>
    </div>
    <template #actions>
      <button class="button" data-autofocus :disabled="busy" @click="cancel">{{ t('取消') }}</button>
      <button
        class="button delete"
        :disabled="busy || !hasResetSelection"
        @click="confirmReset"
      >
        {{ busy ? t('重置中…') : t('确认重置') }}
      </button>
    </template>
  </AppDialog>

  <VaultDialog :open="!!vault" :create="vault?.create" @close="vault = undefined" @unlocked="onVaultUnlocked" />
</template>

<style scoped>
.transfer {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  align-content: start;
  gap: 18px;
}
.summary {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  align-content: start;
  gap: 14px;
  justify-items: start;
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
  gap: var(--field-gap);
  align-items: center;
  justify-content: space-between;
  padding: 12px 14px;
}
.row > div {
  min-width: 0;
}
.row-actions {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  flex-wrap: wrap;
  gap: 8px;
  flex: none;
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
.row h3 {
  font-size: 13.5px;
  font-weight: 500;
  color: var(--ink);
  margin-bottom: 3px;
}
.row p,
.note,
.summary bdi {
  color: var(--muted);
  font-size: 12.5px;
  line-height: 1.55;
  overflow-wrap: anywhere;
}
.note {
  padding-inline: 14px;
}
.danger-btn {
  color: var(--error);
  background: var(--danger-soft);
}
.danger-btn:enabled:hover {
  background: color-mix(in srgb, var(--danger-soft) 100%, var(--danger) 12%);
}
.reset-body {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 12px;
}
.reset-list {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  border-radius: 10px;
  background: var(--group-surface);
  overflow: hidden;
}
.reset-row {
  position: relative;
  display: flex;
}
.reset-row + .reset-row::before {
  content: '';
  position: absolute;
  top: 0;
  left: 14px;
  right: 14px;
  height: 0;
  border-top: 1px solid var(--group-divider);
  pointer-events: none;
}
.reset-row :deep(.checkbox) {
  flex: 1;
  min-width: 0;
  width: 100%;
  display: flex;
  justify-content: flex-start;
  align-items: flex-start;
  gap: 10px;
  padding: 11px 14px;
  border-radius: 0;
  text-align: left;
}
.reset-row :deep(.checkbox:enabled:hover) {
  background: var(--hover);
}
.reset-row :deep(.box) {
  margin-top: 2px;
  flex: none;
}
.reset-copy {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 2px;
  min-width: 0;
  flex: 1;
  text-align: left;
}
.reset-title {
  color: var(--ink);
  font-size: 13.5px;
  font-weight: 500;
  line-height: 18px;
}
.reset-desc {
  color: var(--muted);
  font-size: 12px;
  line-height: 18px;
}
.reset-hint {
  margin: 0;
  padding-inline: 2px;
  color: var(--muted);
  font-size: 12.5px;
  line-height: 1.45;
}
.reset-hint.danger {
  color: var(--error);
}
</style>
