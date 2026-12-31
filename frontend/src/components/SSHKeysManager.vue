<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, shallowRef, useTemplateRef } from 'vue'
import { Clipboard, Dialogs } from '@wailsio/runtime'
import {
  Check,
  ClipboardPaste,
  Copy,
  Download,
  FileUp,
  FolderOpen,
  FolderSearch,
  KeyRound,
  LoaderCircle,
  LockKeyhole,
  Pencil,
  Plus,
  Send,
  Trash2,
} from 'lucide-vue-next'
import { t } from '../i18n.ts'
import {
  Hosts,
  message,
  Sessions,
  type Host,
  type LocalSSHKeyCandidate,
  type Login,
  type OpenResult,
  type SSHKey,
} from '../desktop'
import { isVaultLockedError } from '../credentials'
import { formatTarget } from '../composables/useHosts'
import { mergeLogin } from '../hosts/jumpChain'
import { toast } from '../toast'
import AppCheckbox from './ui/AppCheckbox.vue'
import AppDialog from './ui/AppDialog.vue'
import AppSelect from './ui/AppSelect.vue'
import AppTooltip from './ui/AppTooltip.vue'
import ConfirmDialog from './ui/ConfirmDialog.vue'
import PasswordInput from './ui/PasswordInput.vue'
import ScrollArea from './ui/ScrollArea.vue'
import SegmentedControl from './ui/SegmentedControl.vue'
import SessionLogin from './SessionLogin.vue'
import VaultDialog from './VaultDialog.vue'

const props = defineProps<{ hosts: Host[] }>()

const keys = shallowRef<SSHKey[]>([])
const loading = shallowRef(false)
const busy = shallowRef(false)
const loadError = shallowRef('')
const copiedId = shallowRef('')
let copyTimer: ReturnType<typeof setTimeout> | undefined
let unmounted = false

// Vault unlock retry hook
const vaultOpen = shallowRef(false)
const pendingVaultAction = shallowRef<(() => void) | null>(null)

// Generate modal state
const generateOpen = shallowRef(false)
const genName = shallowRef('')
const genAlg = shallowRef<'ed25519' | 'rsa2048' | 'rsa4096'>('ed25519')
const genComment = shallowRef('')
const genError = shallowRef('')

// Import modal state
const importOpen = shallowRef(false)
const importName = shallowRef('')
const importMode = shallowRef<'file' | 'paste'>('file')
const importPath = shallowRef('')
const importText = shallowRef('')
const importPass = useTemplateRef('importPass')
const importError = shallowRef('')

// Rename modal state
const renameTarget = shallowRef<SSHKey | null>(null)
const renameValue = shallowRef('')
const renameError = shallowRef('')

// Delete modal state
const deleteTarget = shallowRef<SSHKey | null>(null)
const deleteError = shallowRef('')

// Deploy modal state
const deployKey = shallowRef<SSHKey | null>(null)
const deployHostId = shallowRef('')
const deployBusy = shallowRef(false)
const deployError = shallowRef('')
const deployPrompt = shallowRef<OpenResult>()
let deployLogin: Login = {}

// Export modal state
const exportTarget = shallowRef<SSHKey | null>(null)
const exportKind = shallowRef<'public' | 'private'>('public')
const exportPass = useTemplateRef('exportPass')
const exportError = shallowRef('')

// Scan ~/.ssh modal state
const scanOpen = shallowRef(false)
const scanLoading = shallowRef(false)
const scanError = shallowRef('')
const scanCandidates = shallowRef<LocalSSHKeyCandidate[]>([])
const scanSelected = ref<Set<string>>(new Set())
const scanPassphrases = reactive<Record<string, string>>({})

const exportKindItems = computed(() => [
  { value: 'public', label: t('公钥 (.pub)') },
  { value: 'private', label: t('私钥 (OpenSSH)') },
])

const algorithmItems = [
  { value: 'ed25519', label: 'Ed25519' },
  { value: 'rsa2048', label: 'RSA 2048' },
  { value: 'rsa4096', label: 'RSA 4096' },
]

const importModeItems = computed(() => [
  { value: 'file', label: t('导入文件'), icon: FileUp },
  { value: 'paste', label: t('粘贴私钥'), icon: ClipboardPaste },
])

const hostOptions = computed(() =>
  props.hosts.map((h) => ({
    value: h.id,
    label: h.name,
    detail: formatTarget(h),
  })),
)

const selectedDeployHost = computed(() => props.hosts.find((h) => h.id === deployHostId.value) ?? null)

async function loadKeys() {
  loading.value = true
  loadError.value = ''
  try {
    const list = await Hosts.ListSSHKeys()
    if (!unmounted) keys.value = list ?? []
  } catch (e) {
    if (!unmounted) loadError.value = message(e)
  } finally {
    if (!unmounted) loading.value = false
  }
}

onMounted(() => void loadKeys())
onBeforeUnmount(() => {
  unmounted = true
  if (copyTimer !== undefined) clearTimeout(copyTimer)
})

function requestVaultUnlock(retry: () => void) {
  pendingVaultAction.value = retry
  vaultOpen.value = true
}

function onVaultUnlocked() {
  const retry = pendingVaultAction.value
  pendingVaultAction.value = null
  vaultOpen.value = false
  retry?.()
}

function cancelVault() {
  pendingVaultAction.value = null
  vaultOpen.value = false
}

async function copyPublicKey(key: SSHKey) {
  try {
    await Clipboard.SetText(key.publicKey)
    copiedId.value = key.id
    toast.success(t('已复制公钥'))
    if (copyTimer !== undefined) clearTimeout(copyTimer)
    copyTimer = setTimeout(() => {
      copiedId.value = ''
      copyTimer = undefined
    }, 1800)
  } catch (e) {
    toast.error(message(e))
  }
}

function openGenerate() {
  genName.value = ''
  genAlg.value = 'ed25519'
  genComment.value = ''
  genError.value = ''
  generateOpen.value = true
}

async function submitGenerate() {
  if (busy.value) return
  if (!genName.value.trim()) {
    genError.value = t('请输入密钥名称')
    return
  }
  busy.value = true
  genError.value = ''
  try {
    await Hosts.GenerateSSHKey({
      name: genName.value.trim(),
      algorithm: genAlg.value,
      comment: genComment.value.trim(),
    })
    generateOpen.value = false
    await loadKeys()
    toast.success(t('已生成 SSH 密钥'))
  } catch (e) {
    if (isVaultLockedError(e)) {
      requestVaultUnlock(() => void submitGenerate())
      return
    }
    genError.value = message(e)
  } finally {
    busy.value = false
  }
}

function openImport() {
  importName.value = ''
  importMode.value = 'file'
  importPath.value = ''
  importText.value = ''
  importError.value = ''
  importOpen.value = true
}

async function pickImportFile() {
  try {
    const file = await Dialogs.OpenFile({
      Title: t('选择 SSH 私钥'),
      CanChooseFiles: true,
      ShowHiddenFiles: true,
    })
    if (file) {
      importPath.value = file
      if (!importName.value.trim()) {
        const base = file.split(/[\\/]/).pop() ?? ''
        importName.value = base.replace(/\.(pem|key)$/i, '') || base
      }
      importError.value = ''
    }
  } catch (e) {
    importError.value = message(e)
  }
}

async function pasteImportKey() {
  try {
    const raw = await Clipboard.Text()
    if (raw) {
      importText.value = raw
      importError.value = ''
    }
  } catch {
    importError.value = t('无法读取剪贴板，请按 Ctrl+V 粘贴')
  }
}

async function submitImport() {
  if (busy.value) return
  if (!importName.value.trim()) {
    importError.value = t('请输入密钥名称')
    return
  }
  if (importMode.value === 'file' ? !importPath.value.trim() : !importText.value.trim()) {
    importError.value = importMode.value === 'file' ? t('请选择私钥文件') : t('请粘贴完整的 SSH 私钥')
    return
  }
  busy.value = true
  importError.value = ''
  try {
    await Hosts.ImportSSHKey({
      name: importName.value.trim(),
      path: importMode.value === 'file' ? importPath.value.trim() : '',
      privateKey: importMode.value === 'paste' ? importText.value : '',
      passphrase: importPass.value?.value ?? '',
    })
    importOpen.value = false
    await loadKeys()
    toast.success(t('已导入 SSH 密钥'))
  } catch (e) {
    if (isVaultLockedError(e)) {
      requestVaultUnlock(() => void submitImport())
      return
    }
    importError.value = message(e)
  } finally {
    busy.value = false
  }
}

function openRename(key: SSHKey) {
  renameTarget.value = key
  renameValue.value = key.name
  renameError.value = ''
}

async function submitRename() {
  if (busy.value || !renameTarget.value) return
  if (!renameValue.value.trim()) {
    renameError.value = t('请输入密钥名称')
    return
  }
  busy.value = true
  renameError.value = ''
  try {
    keys.value = (await Hosts.RenameSSHKey(renameTarget.value.id, renameValue.value.trim())) ?? []
    renameTarget.value = null
  } catch (e) {
    renameError.value = message(e)
  } finally {
    busy.value = false
  }
}

function openDelete(key: SSHKey) {
  deleteTarget.value = key
  deleteError.value = ''
}

async function confirmDelete() {
  if (busy.value || !deleteTarget.value) return
  busy.value = true
  deleteError.value = ''
  try {
    keys.value = (await Hosts.DeleteSSHKey(deleteTarget.value.id)) ?? []
    deleteTarget.value = null
    toast.success(t('已删除 SSH 密钥'))
  } catch (e) {
    deleteError.value = message(e)
  } finally {
    busy.value = false
  }
}

function openDeploy(key: SSHKey) {
  deployKey.value = key
  deployHostId.value = props.hosts[0]?.id ?? ''
  deployError.value = ''
  deployPrompt.value = undefined
  deployLogin = {}
}

function closeDeploy() {
  if (deployBusy.value) return
  deployKey.value = null
  deployPrompt.value = undefined
  deployError.value = ''
  deployLogin = {}
}

async function runDeploy() {
  const key = deployKey.value
  const host = selectedDeployHost.value
  if (!key || !host || deployBusy.value) return
  deployBusy.value = true
  deployError.value = ''
  deployPrompt.value = undefined
  try {
    const result = await Sessions.DeployPublicKeyToHost(host, key.id, { ...deployLogin })
    if (result.offline) {
      deployLogin = {}
      deployError.value = message(result.offline)
      return
    }
    if (result.step) {
      deployPrompt.value = result
      return
    }
    deployLogin = {}
    deployKey.value = null
    if (result.id === 'exists') {
      toast.info(t('「{0}」已存在该公钥', host.name))
    } else {
      toast.success(t('已将公钥部署到「{0}」', host.name))
    }
  } catch (e) {
    deployLogin = {}
    deployError.value = message(e)
  } finally {
    deployBusy.value = false
  }
}

function resumeDeploy(reply: Login) {
  deployLogin = mergeLogin(deployLogin, deployPrompt.value, reply, undefined, undefined)
  void runDeploy()
}

function cancelDeployLogin() {
  deployPrompt.value = undefined
  deployLogin = {}
}

function openExport(key: SSHKey) {
  exportTarget.value = key
  exportKind.value = 'public'
  exportError.value = ''
}

function safeFileBase(name: string): string {
  return name.replace(/[<>:"/\\|?*\x00-\x1f]/g, '_').trim() || 'id_key'
}

async function submitExport() {
  const key = exportTarget.value
  if (!key || busy.value) return
  exportError.value = ''
  const isPub = exportKind.value === 'public'
  const base = safeFileBase(key.name)
  try {
    const dest = await Dialogs.SaveFile({
      Title: isPub ? t('导出公钥') : t('导出私钥'),
      Filename: isPub ? `${base}.pub` : base,
    })
    if (!dest) return
    busy.value = true
    await Hosts.ExportSSHKey({
      id: key.id,
      kind: exportKind.value,
      path: dest,
      passphrase: isPub ? '' : (exportPass.value?.value ?? ''),
    })
    exportTarget.value = null
    toast.success(isPub ? t('已导出公钥') : t('已导出私钥'))
  } catch (e) {
    if (isVaultLockedError(e)) {
      requestVaultUnlock(() => void submitExport())
      return
    }
    exportError.value = message(e)
  } finally {
    busy.value = false
  }
}

async function openScan() {
  scanOpen.value = true
  scanLoading.value = true
  scanError.value = ''
  scanCandidates.value = []
  scanSelected.value = new Set()
  for (const k of Object.keys(scanPassphrases)) delete scanPassphrases[k]
  try {
    const list = (await Hosts.ScanLocalSSHKeys()) ?? []
    scanCandidates.value = list
    const initial = new Set<string>()
    for (const item of list) {
      if (!item.imported && !item.encrypted) initial.add(item.path)
    }
    scanSelected.value = initial
  } catch (e) {
    scanError.value = message(e)
  } finally {
    scanLoading.value = false
  }
}

function toggleScanCandidate(path: string, checked: boolean) {
  const next = new Set(scanSelected.value)
  if (checked) next.add(path)
  else next.delete(path)
  scanSelected.value = next
}

async function submitScanImport() {
  if (busy.value) return
  const chosen = scanCandidates.value.filter((item) => !item.imported && scanSelected.value.has(item.path))
  if (!chosen.length) return
  busy.value = true
  scanError.value = ''
  let importedCount = 0
  try {
    for (const item of chosen) {
      const name = item.name.replace(/\.(pem|key)$/i, '') || item.name
      await Hosts.ImportSSHKey({
        name,
        path: item.path,
        passphrase: item.encrypted ? (scanPassphrases[item.path] ?? '') : '',
      })
      importedCount++
    }
    scanOpen.value = false
    await loadKeys()
    toast.success(t('已导入 {0} 个 SSH 密钥', importedCount))
  } catch (e) {
    if (importedCount > 0) await loadKeys()
    if (isVaultLockedError(e)) {
      requestVaultUnlock(() => void submitScanImport())
      return
    }
    scanError.value = message(e)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div class="keys-prefs">
    <section class="pref-section">
      <div class="section-head">
        <h3>{{ t('密钥列表') }}</h3>
        <div class="head-actions">
          <button type="button" class="button compact-btn" @click="openScan">
            <FolderSearch :size="14" aria-hidden="true" />
            {{ t('扫描 ~/.ssh') }}
          </button>
          <button type="button" class="button compact-btn" @click="openImport">
            <FileUp :size="14" aria-hidden="true" />
            {{ t('导入') }}
          </button>
          <button type="button" class="button primary compact-btn" @click="openGenerate">
            <Plus :size="14" aria-hidden="true" />
            {{ t('生成密钥') }}
          </button>
        </div>
      </div>

      <div class="pref-card">
        <p v-if="loading && !keys.length" class="empty-note">{{ t('正在读取…') }}</p>
        <div v-else-if="!keys.length" class="empty-state">
          <KeyRound :size="20" class="empty-icon" aria-hidden="true" />
          <p>{{ t('暂无保存的 SSH 密钥') }}</p>
        </div>
        <div v-for="item in keys" :key="item.id" class="key-row">
          <div class="key-info">
            <div class="key-top">
              <span class="key-name truncate">{{ item.name }}</span>
              <span class="key-pill">{{ item.algorithm }}</span>
              <span v-if="item.usedBy" class="key-pill used">{{ t('{0} 台主机', item.usedBy) }}</span>
              <LockKeyhole v-if="item.encrypted" :size="12" class="key-lock" aria-hidden="true" />
            </div>
            <code class="key-fp truncate">{{ item.fingerprint }}</code>
          </div>
          <div class="key-actions">
            <AppTooltip :text="copiedId === item.id ? t('已复制') : t('复制公钥')">
              <button
                type="button"
                class="icon-btn"
                :class="{ copied: copiedId === item.id }"
                :aria-label="t('复制公钥')"
                @click="copyPublicKey(item)"
              >
                <Check v-if="copiedId === item.id" :size="14" />
                <Copy v-else :size="14" />
              </button>
            </AppTooltip>
            <AppTooltip :text="t('导出密钥')">
              <button
                type="button"
                class="icon-btn"
                :aria-label="t('导出密钥')"
                @click="openExport(item)"
              >
                <Download :size="14" />
              </button>
            </AppTooltip>
            <AppTooltip :text="t('部署公钥到服务器')">
              <button
                type="button"
                class="icon-btn"
                :disabled="!hosts.length"
                :aria-label="t('部署公钥到服务器')"
                @click="openDeploy(item)"
              >
                <Send :size="14" />
              </button>
            </AppTooltip>
            <AppTooltip :text="t('重命名')">
              <button type="button" class="icon-btn" :aria-label="t('重命名')" @click="openRename(item)">
                <Pencil :size="14" />
              </button>
            </AppTooltip>
            <AppTooltip :text="t('删除')">
              <button
                type="button"
                class="icon-btn danger-btn"
                :aria-label="t('删除')"
                @click="openDelete(item)"
              >
                <Trash2 :size="14" />
              </button>
            </AppTooltip>
          </div>
        </div>
      </div>

      <p v-if="loadError" class="warning" role="alert">{{ loadError }}</p>
    </section>
  </div>

  <!-- Generate SSH key -->
  <AppDialog
    :open="generateOpen"
    :title="t('生成 SSH 密钥')"
    :icon="KeyRound"
    :width="440"
    :busy="busy"
    :error="genError"
    @close="generateOpen = false"
  >
    <form id="generate-ssh-key-form" class="form" @submit.prevent="submitGenerate">
      <label>
        {{ t('名称') }}
        <input
          v-model="genName"
          data-autofocus
          maxlength="80"
          :placeholder="t('例如：生产环境密钥')"
          autocomplete="off"
        />
      </label>
      <div class="field">
        <span>{{ t('算法') }}</span>
        <SegmentedControl v-model="genAlg" :label="t('算法')" :items="algorithmItems" />
      </div>
      <label>
        {{ t('备注') }}
        <input v-model="genComment" maxlength="120" :placeholder="t('可选，默认与名称一致')" autocomplete="off" />
      </label>
    </form>
    <template #actions>
      <button type="button" class="button" :disabled="busy" @click="generateOpen = false">{{ t('取消') }}</button>
      <button type="submit" form="generate-ssh-key-form" class="button primary" :disabled="busy">
        {{ t('生成') }}
      </button>
    </template>
  </AppDialog>

  <!-- Import SSH key -->
  <AppDialog
    :open="importOpen"
    :title="t('导入 SSH 密钥')"
    :icon="FileUp"
    :width="480"
    :busy="busy"
    :error="importError"
    @close="importOpen = false"
  >
    <form id="import-ssh-key-form" class="form" @submit.prevent="submitImport">
      <label>
        {{ t('名称') }}
        <input
          v-model="importName"
          data-autofocus
          maxlength="80"
          :placeholder="t('例如：旧服务器私钥')"
          autocomplete="off"
        />
      </label>
      <div class="field">
        <span>{{ t('来源') }}</span>
        <SegmentedControl v-model="importMode" :label="t('来源')" :items="importModeItems" />
      </div>
      <div v-if="importMode === 'file'" class="editor-field">
        <input
          v-model="importPath"
          :aria-label="t('私钥文件')"
          :placeholder="t('选择私钥文件或输入完整路径')"
          spellcheck="false"
        />
        <AppTooltip :text="t('选择私钥文件')">
          <button type="button" class="icon-btn" :aria-label="t('选择私钥文件')" @click="pickImportFile">
            <FolderOpen />
          </button>
        </AppTooltip>
      </div>
      <div v-else class="editor-field">
        <ScrollArea class="pem-box" padding="0 40px 0 12px">
          <textarea
            v-model="importText"
            class="pem-textarea"
            rows="3"
            :aria-label="t('私钥内容')"
            :placeholder="t('粘贴完整私钥，包含首尾标记')"
            spellcheck="false"
            autocomplete="off"
          />
        </ScrollArea>
        <AppTooltip :text="t('从剪贴板粘贴')">
          <button type="button" class="icon-btn paste-btn" :aria-label="t('从剪贴板粘贴')" @click="pasteImportKey">
            <ClipboardPaste />
          </button>
        </AppTooltip>
      </div>
      <label>
        {{ t('私钥口令') }}
        <PasswordInput ref="importPass" autocomplete="new-password" :placeholder="t('可留空')" />
      </label>
    </form>
    <template #actions>
      <button type="button" class="button" :disabled="busy" @click="importOpen = false">{{ t('取消') }}</button>
      <button type="submit" form="import-ssh-key-form" class="button primary" :disabled="busy">
        {{ t('导入') }}
      </button>
    </template>
  </AppDialog>

  <!-- Rename SSH key -->
  <AppDialog
    :open="!!renameTarget"
    :title="t('重命名密钥')"
    :icon="Pencil"
    :width="400"
    :busy="busy"
    :error="renameError"
    @close="renameTarget = null"
  >
    <form id="rename-ssh-key-form" class="form" @submit.prevent="submitRename">
      <label>
        {{ t('名称') }}
        <input v-model="renameValue" data-autofocus maxlength="80" autocomplete="off" />
      </label>
    </form>
    <template #actions>
      <button type="button" class="button" :disabled="busy" @click="renameTarget = null">{{ t('取消') }}</button>
      <button type="submit" form="rename-ssh-key-form" class="button primary" :disabled="busy">
        {{ t('保存') }}
      </button>
    </template>
  </AppDialog>

  <!-- Deploy public key -->
  <AppDialog
    :open="!!deployKey"
    :title="t('部署公钥到服务器')"
    :icon="Send"
    :width="440"
    :busy="deployBusy"
    :error="deployError"
    @close="closeDeploy"
  >
    <div class="form">
      <div v-if="deployKey" class="deploy-key-summary">
        <span class="key-name">{{ deployKey.name }}</span>
        <code class="key-fp truncate">{{ deployKey.fingerprint }}</code>
      </div>
      <AppSelect
        v-model="deployHostId"
        :label="t('目标主机')"
        :items="hostOptions"
        compact
      />
    </div>
    <template #actions>
      <button type="button" class="button" :disabled="deployBusy" @click="closeDeploy">{{ t('取消') }}</button>
      <button
        type="button"
        class="button primary"
        :disabled="deployBusy || !selectedDeployHost"
        @click="runDeploy"
      >
        {{ deployBusy ? t('正在部署…') : t('一键部署') }}
      </button>
    </template>
  </AppDialog>

  <SessionLogin
    v-if="selectedDeployHost"
    :open="!!deployKey && !!deployPrompt"
    :host="selectedDeployHost"
    :prompt="deployPrompt"
    @submit="resumeDeploy"
    @close="cancelDeployLogin"
  />

  <ConfirmDialog
    :open="!!deleteTarget"
    :title="t('删除 SSH 密钥')"
    :icon="Trash2"
    :description="t('删除密钥「{0}」？删除后无法恢复。', deleteTarget?.name ?? '')"
    :confirm-label="t('删除')"
    :busy="busy"
    :error="deleteError"
    @confirm="confirmDelete"
    @close="deleteTarget = null"
  />

  <!-- Export SSH key -->
  <AppDialog
    :open="!!exportTarget"
    :title="t('导出 SSH 密钥')"
    :icon="Download"
    :width="440"
    :busy="busy"
    :error="exportError"
    @close="exportTarget = null"
  >
    <div class="form">
      <div v-if="exportTarget" class="deploy-key-summary">
        <span class="key-name">{{ exportTarget.name }}</span>
        <code class="key-fp truncate">{{ exportTarget.fingerprint }}</code>
      </div>
      <div class="field">
        <span>{{ t('导出类型') }}</span>
        <SegmentedControl v-model="exportKind" :label="t('导出类型')" :items="exportKindItems" />
      </div>
      <label v-if="exportKind === 'private'">
        {{ t('导出保护口令') }}
        <PasswordInput ref="exportPass" autocomplete="new-password" :placeholder="t('可留空（明文 OpenSSH 私钥）')" />
      </label>
    </div>
    <template #actions>
      <button type="button" class="button" :disabled="busy" @click="exportTarget = null">{{ t('取消') }}</button>
      <button type="button" class="button primary" :disabled="busy" @click="submitExport">
        {{ t('选择位置并导出') }}
      </button>
    </template>
  </AppDialog>

  <!-- Scan ~/.ssh -->
  <AppDialog
    :open="scanOpen"
    :title="t('扫描 ~/.ssh 目录')"
    :icon="FolderSearch"
    :width="520"
    :busy="busy"
    :error="scanError"
    @close="scanOpen = false"
  >
    <div class="scan-shell">
      <div v-if="scanLoading" class="scan-state" role="status">
        <LoaderCircle :size="16" class="loading-spin" aria-hidden="true" />
        <span>{{ t('正在扫描 ~/.ssh…') }}</span>
      </div>
      <p v-else-if="!scanCandidates.length" class="scan-empty">{{ t('未在 ~/.ssh 中发现可导入的私钥') }}</p>
      <div v-else class="scan-list">
        <div v-for="cand in scanCandidates" :key="cand.path" class="scan-row" :class="{ imported: cand.imported }">
          <label class="scan-check">
            <AppCheckbox
              :model-value="scanSelected.has(cand.path)"
              :disabled="cand.imported"
              @update:model-value="(v) => toggleScanCandidate(cand.path, v)"
            />
            <span class="scan-meta">
              <span class="scan-top">
                <span class="key-name truncate">{{ cand.name }}</span>
                <span v-if="cand.algorithm" class="key-pill">{{ cand.algorithm }}</span>
                <span v-if="cand.encrypted" class="key-pill">{{ t('需口令') }}</span>
                <span v-if="cand.imported" class="key-pill used">{{ t('已存在') }}</span>
              </span>
              <code v-if="cand.fingerprint" class="key-fp truncate">{{ cand.fingerprint }}</code>
            </span>
          </label>
          <input
            v-if="cand.encrypted && scanSelected.has(cand.path) && !cand.imported"
            v-model="scanPassphrases[cand.path]"
            type="password"
            class="scan-pass"
            autocomplete="new-password"
            :placeholder="t('输入此私钥口令')"
            :aria-label="t('私钥口令')"
          />
        </div>
      </div>
    </div>
    <template #actions>
      <button type="button" class="button" :disabled="busy" @click="scanOpen = false">{{ t('取消') }}</button>
      <button
        type="button"
        class="button primary"
        :disabled="busy || scanLoading || !scanSelected.size"
        @click="submitScanImport"
      >
        {{ t('导入 ({0})', scanSelected.size) }}
      </button>
    </template>
  </AppDialog>

  <VaultDialog :open="vaultOpen" @unlocked="onVaultUnlocked" @close="cancelVault" />
</template>

<style scoped>
.keys-prefs {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 18px;
}
.pref-section {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 8px;
}
.section-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding-inline: 14px 4px;
}
.section-head h3 {
  color: var(--muted);
  font-size: 12px;
  font-weight: 500;
}
.head-actions {
  display: inline-flex;
  align-items: center;
  gap: 8px;
}
.pref-card {
  border-radius: 10px;
  background: var(--group-surface);
  overflow: hidden;
}
.empty-note {
  padding: 24px 14px;
  text-align: center;
  color: var(--muted);
  font-size: 13px;
}
.empty-state {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 8px;
  padding: 28px 14px;
  color: var(--muted);
  font-size: 13px;
}
.empty-icon {
  color: var(--placeholder);
}
.key-row {
  position: relative;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 10px 14px;
}
.key-row + .key-row::before {
  content: '';
  position: absolute;
  top: 0;
  left: 14px;
  right: 14px;
  border-top: 1px solid var(--group-divider);
}
.key-info {
  min-width: 0;
  flex: 1;
  display: flex;
  flex-direction: column;
  gap: 3px;
}
.key-top {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
}
.key-name {
  font-size: 13.5px;
  color: var(--ink);
}
.key-pill {
  flex: none;
  padding: 1px 6px;
  border-radius: 5px;
  background: var(--hover);
  color: var(--muted);
  font-size: 11px;
}
.key-pill.used {
  background: var(--accent-soft);
  color: var(--accent);
}
.key-lock {
  flex: none;
  color: var(--status-connected);
}
.key-fp {
  font: 11.5px/1.3 var(--mono);
  color: var(--muted);
}
.key-actions {
  flex: none;
  display: inline-flex;
  align-items: center;
  gap: 2px;
}
.copied {
  color: var(--accent);
}
.danger-btn:hover {
  color: var(--error);
}
.editor-field {
  position: relative;
}
.editor-field input {
  padding-right: 38px;
}
.editor-field > button {
  position: absolute;
  right: 4px;
  top: 4px;
}
.pem-box {
  height: 92px;
  border: 1px solid var(--input-border);
  background: var(--field-surface);
  border-radius: var(--control-radius);
}
.pem-box:focus-within {
  border-color: var(--accent);
  box-shadow: var(--focus-ring);
}
.paste-btn {
  right: 6px;
  top: 6px;
}
.pem-box textarea.pem-textarea {
  width: 100%;
  min-height: 100%;
  border: 0;
  border-radius: 0;
  background: transparent;
  box-shadow: none;
  field-sizing: content;
  resize: none;
  overflow: hidden;
  outline: none;
  padding: 8px 0;
  font: 13px/1.45 var(--mono);
  color: var(--ink);
  overflow-wrap: anywhere;
}
.pem-box textarea.pem-textarea:focus {
  border: 0;
  box-shadow: none;
}
.deploy-key-summary {
  display: flex;
  flex-direction: column;
  gap: 3px;
  padding: 10px 12px;
  border-radius: 8px;
  background: var(--group-surface);
}
.scan-shell {
  display: flex;
  flex-direction: column;
}
.scan-state {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  padding: 28px 12px;
  color: var(--muted);
  font-size: 13px;
}
.scan-empty {
  padding: 24px 12px;
  text-align: center;
  color: var(--muted);
  font-size: 13px;
}
.scan-list {
  display: flex;
  flex-direction: column;
  border-radius: 10px;
  background: var(--group-surface);
  overflow: hidden;
}
.scan-row {
  position: relative;
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 10px 12px;
}
.scan-row + .scan-row::before {
  content: '';
  position: absolute;
  top: 0;
  left: 12px;
  right: 12px;
  border-top: 1px solid var(--group-divider);
}
.scan-row.imported {
  opacity: 0.58;
}
.scan-check {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  cursor: pointer;
}
.scan-meta {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 3px;
}
.scan-top {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
}
.scan-pass {
  margin-left: 26px;
  height: var(--control-height-sm);
  padding: 0 10px;
  border: 1px solid var(--input-border);
  border-radius: var(--control-radius-sm);
  background: var(--field-surface);
  color: var(--ink);
  font-size: 13px;
}
.scan-pass:focus {
  border-color: var(--accent);
  box-shadow: var(--focus-ring);
  outline: none;
}
</style>
