<script setup lang="ts">
import { t, type Message } from '../i18n.ts'
import { fail, useErrorMessage } from '../errors'
import { computed, shallowRef, useTemplateRef } from 'vue'
import { Download, FileDown, FileJson, LockKeyhole, ShieldCheck, Upload } from 'lucide-vue-next'
import { Config, Hosts, type Host } from '../desktop'
import {
  applyConfig,
  exportClientBundle,
  exportConfig,
  isEncryptedConfig,
  maxBackupSize,
  readClientBundle,
  readConfig,
  type Backup,
  type ClientBundle,
} from '../configuration'
import AppDialog from './ui/AppDialog.vue'
import AppCheckbox from './ui/AppCheckbox.vue'
import VaultDialog from './VaultDialog.vue'

const props = defineProps<{ groups: string[]; hosts?: Host[] }>()
const emit = defineEmits<{ imported: [items: Host[], preferences?: Backup['preferences']]; importSsh: [] }>()
const busy = defineModel<boolean>('busy', { required: true })
const picker = useTemplateRef('picker')
const error = useErrorMessage()
const notice = shallowRef<Message>()
const restore = shallowRef(true)
const restoreSnippets = shallowRef(true)
const vault = shallowRef<{ create: boolean; next: 'export' | 'import' }>()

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

// Encrypted import dialog state
const decryptPrompt = shallowRef<{ name: string; raw: string }>()
const decryptPromptView = computed<typeof decryptPrompt.value>((prev) => decryptPrompt.value ?? prev)
const decryptPass = shallowRef('')
const decryptError = useErrorMessage()
const encryptedPending = shallowRef<{
  name: string
  raw: string
  passphrase: string
  bundle: ClientBundle
  result: Awaited<ReturnType<typeof Hosts.PreviewEncryptedBackup>>
}>()
const encryptedPendingView = computed<typeof encryptedPending.value>((prev) => encryptedPending.value ?? prev)

async function run(work: () => Promise<void>, targetError = error) {
  if (busy.value) return
  busy.value = true
  targetError.value = ''
  notice.value = undefined
  try {
    await work()
  } catch (e) {
    targetError.value = e
  } finally {
    busy.value = false
  }
}

function download() {
  void run(async () => {
    if (!props.hosts) return
    const saved = await Config.SaveBackup(exportConfig(props.hosts, props.groups, localStorage))
    if (saved) notice.value = '配置已导出'
  })
}

async function openEncryptedExport() {
  if (busy.value || !props.hosts) return
  error.value = ''
  notice.value = undefined
  if (props.hosts.some((h) => h.hasSecret)) {
    try {
      const state = await Hosts.VaultState()
      if (state !== 'open') {
        vault.value = { create: state === 'new', next: 'export' }
        return
      }
    } catch (e) {
      error.value = e
      return
    }
  }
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
    if (saved) notice.value = '加密配置已导出'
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
    encryptedPending.value = {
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
    notice.value = '配置已导入'
  })
}

async function acceptEncrypted() {
  const transfer = encryptedPending.value
  if (!transfer || busy.value) return
  if (transfer.result.secrets > 0) {
    try {
      const state = await Hosts.VaultState()
      if (state !== 'open') {
        vault.value = { create: state === 'new', next: 'import' }
        return
      }
    } catch (e) {
      error.value = e
      return
    }
  }
  void run(async () => {
    const { raw, passphrase, bundle, result } = transfer
    const occupied = new Set((result.hosts ?? []).map((item) => item.group))
    const empty = [...new Set([...props.groups, ...bundle.groups])].filter((name) => !occupied.has(name))
    const prefs = restore.value ? bundle.preferences : undefined
    const snippets = restoreSnippets.value ? bundle.snippets : undefined
    const merged = await applyConfig(
      localStorage,
      empty,
      prefs,
      () => Hosts.ImportEncryptedBackup(raw, passphrase),
      snippets,
    )
    emit('imported', merged.hosts ?? [], prefs)
    encryptedPending.value = undefined
    notice.value = '加密配置已导入'
  })
}

function onVaultUnlocked() {
  const next = vault.value?.next
  vault.value = undefined
  if (next === 'export') {
    exportPass.value = ''
    exportConfirm.value = ''
    exportError.value = ''
    exportDialog.value = true
  } else if (next === 'import') {
    void acceptEncrypted()
  }
}

function cancel() {
  pending.value = undefined
  encryptedPending.value = undefined
  decryptPrompt.value = undefined
  exportDialog.value = false
  exportPass.value = ''
  exportConfirm.value = ''
  decryptPass.value = ''
  error.value = ''
  exportError.value = ''
  decryptError.value = ''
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
            <p>{{ t('将主机、分组和偏好设置保存为 JSON 文件。') }}</p>
          </div>
          <button class="button compact-btn" :disabled="busy || !hosts" @click="download">
            <Download :size="15" />{{ t('导出') }}
          </button>
        </div>
        <div class="row">
          <div>
            <h3>{{ t('加密导出配置') }}</h3>
            <p>{{ t('使用口令加密导出主机、已保存凭据和命令片段。') }}</p>
          </div>
          <button class="button compact-btn" :disabled="busy || !hosts" @click="openEncryptedExport">
            <LockKeyhole :size="15" />{{ t('加密导出') }}
          </button>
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

    <p class="note">{{ t('明文配置不含密码和私钥；跨设备迁移凭据与命令片段请使用加密导出。') }}</p>
    <p v-if="!hosts" class="warning" role="alert">{{ t('请先加载主机库') }}</p>
    <p v-else-if="error && !pending && !encryptedPending" class="warning" role="alert">{{ error }}</p>
    <p v-else-if="notice" class="success" role="status">{{ t(notice) }}</p>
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
        <input
          v-model="exportPass"
          type="password"
          :placeholder="t('至少 8 个字符')"
          autocomplete="new-password"
          data-autofocus
          @input="exportError = ''"
        />
      </label>
      <label>
        {{ t('确认口令') }}
        <input
          v-model="exportConfirm"
          type="password"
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
        <input
          v-model="decryptPass"
          type="password"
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
    :open="!!encryptedPending"
    :width="460"
    :title="t('导入加密配置')"
    :icon="ShieldCheck"
    :busy="busy"
    :error="error"
    @close="cancel"
  >
    <div v-if="encryptedPendingView" class="summary">
      <bdi>{{ encryptedPendingView.name }}</bdi>
      <p>
        {{
          t(
            '新增 {0} 台主机（含 {1} 项凭据），跳过 {2} 台重复主机。',
            encryptedPendingView.result.added,
            encryptedPendingView.result.secrets,
            encryptedPendingView.result.skipped,
          )
        }}
      </p>
      <p v-if="encryptedPendingView.result.keys" class="warning">
        {{ t('{0} 台主机将改用密码认证，请重新选择私钥。', encryptedPendingView.result.keys) }}
      </p>
      <AppCheckbox v-if="encryptedPendingView.bundle.snippets.length" v-model="restoreSnippets" :disabled="busy">
        {{ t('合并 {0} 条命令片段', encryptedPendingView.bundle.snippets.length) }}
      </AppCheckbox>
      <AppCheckbox v-model="restore" :disabled="busy">{{ t('覆盖本机偏好设置') }}</AppCheckbox>
    </div>
    <template #actions>
      <button class="button" data-autofocus :disabled="busy" @click="cancel">{{ t('取消') }}</button>
      <button class="button primary" :disabled="busy" @click="acceptEncrypted">{{ t('确认导入') }}</button>
    </template>
  </AppDialog>

  <VaultDialog :open="!!vault" :create="vault?.create" @close="vault = undefined" @unlocked="onVaultUnlocked" />
</template>

<style scoped>
.transfer {
  display: grid;
  align-content: start;
  gap: 18px;
}
.summary {
  display: grid;
  align-content: start;
  gap: 14px;
  justify-items: start;
}
.pref-section {
  display: grid;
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
.row + .row::before {
  content: '';
  position: absolute;
  top: 0;
  left: 14px;
  right: 14px;
  height: 1px;
  background: var(--group-divider);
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
.compact-btn {
  height: 32px;
  padding-inline: 12px;
  gap: 6px;
  font-size: 13px;
  flex-shrink: 0;
}
.success {
  color: var(--accent);
}
</style>
