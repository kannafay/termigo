<script setup lang="ts">
import { t } from '../i18n.ts'
import { computed, onBeforeUnmount, onMounted, provide, shallowRef, useTemplateRef, watch } from 'vue'
import {
  AppWindow,
  Download,
  ExternalLink,
  FileWarning,
  FolderOpen,
  LoaderCircle,
  Map as MapIcon,
  RefreshCw,
  Replace,
  Save,
  Search,
  ServerOff,
  WrapText,
} from 'lucide-vue-next'
import { Events, System } from '@wailsio/runtime'
import { remotePath, windowsPath } from '../filePaths.ts'
import { matchShortcut } from '../shortcuts'
import { toast } from '../toast'
import { Hosts, Sessions, type EditorDraft, type Host, type Login } from '../desktop'
import { useErrorMessage } from '../errors'
import { createSftpConnection, type SftpConnection } from '../composables/sftpConnection'
import { useWindowSession } from '../composables/windowSession'
import { useEditorActions, useEditorFocus } from '../composables/useEditorActions'
import { useRemoteText, type TextTarget } from '../composables/useRemoteText'
import { watchEdits, type EditStatus } from '../composables/useExitProtection'
import { formatTarget } from '../composables/useHosts'
import { transferKey, useTransfers } from '../composables/useTransfers'
import type { OpenTarget } from '../composables/fileActions'
import { editorLanguageOptions } from '../editor/language'
import type { EditorCursor } from '../editor/monaco'
import { projectFileIcon } from './projectFileIcon'
import AppSelect from './ui/AppSelect.vue'
import AppTooltip from './ui/AppTooltip.vue'
import CodeEditor from './ui/CodeEditor.vue'
import ConfirmDialog from './ui/ConfirmDialog.vue'
import EditorTools from './EditorTools.vue'
import OpenWithDialog from './OpenWithDialog.vue'
import SessionLogin from './SessionLogin.vue'
import TransferQueue from './TransferQueue.vue'

const wordWrapKey = 'editorWordWrap'
const minimapKey = 'editorMinimap'

function readBool(key: string, fallback: boolean): boolean {
  try {
    const raw = localStorage.getItem(key)
    return raw === null ? fallback : raw === 'true'
  } catch {
    return fallback
  }
}

const props = defineProps<{
  host: Host | null
  file: { path: string; name: string }
  connection?: SftpConnection
  leasedSessionId?: string
  ownsLease?: boolean
  initialDraft?: EditorDraft
  initialLanguage?: string
  standalone?: boolean
  hidePopout?: boolean
  active: boolean
}>()
const emit = defineEmits<{
  edits: [status: EditStatus]
  transfers: [count: number]
  openSftp: [host: Host, path: string]
  popout: [payload: { sessionId: string; draft?: EditorDraft; languageOverride?: string }]
  releaseLease: []
}>()

const windowSession = useWindowSession()
const isLocal = props.host === null
const activeLeasedId = shallowRef(!isLocal ? (props.leasedSessionId ?? '') : '')
const leasedFailure = useErrorMessage()
const ownedConnection = shallowRef<SftpConnection | undefined>(
  isLocal
    ? undefined
    : (props.connection ??
      (!activeLeasedId.value
        ? createSftpConnection(Sessions, props.host!, {
            registerSession: windowSession?.register,
            releaseSession: windowSession?.release,
          })
        : undefined)),
)
const id = computed(() => {
  if (isLocal) return 'local'
  return activeLeasedId.value || ownedConnection.value?.id.value || ''
})
const prompt = computed(() => ownedConnection.value?.prompt.value)
const failure = computed(() => {
  if (isLocal || activeLeasedId.value) return ''
  return ownedConnection.value ? ownedConnection.value.failure.value : leasedFailure.value
})
let unmounted = false

function releaseLeasedSession(reason?: unknown) {
  const sid = activeLeasedId.value
  if (!sid) return
  activeLeasedId.value = ''
  if (reason !== undefined) leasedFailure.value = reason
  if (windowSession) windowSession.release(sid)
  else if (props.ownsLease) void Sessions.Close(sid)
  else emit('releaseLease')
}

function cancel() {
  ownedConnection.value?.cancel()
}

async function connect(reply?: Login) {
  if (isLocal || activeLeasedId.value || !props.host) return
  if (!ownedConnection.value) {
    leasedFailure.value = ''
    const next = createSftpConnection(Sessions, props.host, {
      registerSession: windowSession?.register,
      releaseSession: windowSession?.release,
    })
    ownedConnection.value = next
    next.attach()
    return
  }
  await ownedConnection.value.connect(reply)
}

const transfers = useTransfers(Sessions, () => props.active)
provide(transferKey, transfers)
watch(transfers.pending, (count) => emit('transfers', count), { flush: 'sync' })
watch(
  id,
  (session) => {
    transfers.remote.value =
      !isLocal && session ? { id: session, path: props.file.path, blocked: false, refresh: () => {} } : undefined
  },
  { immediate: true, flush: 'sync' },
)

const panel = useTemplateRef('panel')
const editorRef = useTemplateRef('editorRef')
const focus = useEditorFocus(panel, editorRef)

const target = computed<TextTarget>(() => ({
  session: id.value,
  path: props.file.path,
  name: props.file.name,
}))
const fullPath = computed(() =>
  isLocal ? windowsPath(props.file.path, props.file.name) : remotePath(props.file.path, props.file.name),
)
const hostLabel = computed(() => (props.host ? formatTarget(props.host, false) : t('本地')))
const fileIcon = computed(() => projectFileIcon(props.file.name))

const documents = isLocal
  ? {
      ReadRemoteText: (_session: string, dir: string, name: string) => Sessions.ReadLocalText(dir, name),
      SaveRemoteText: (_session: string, edit: Parameters<typeof Sessions.SaveLocalText>[0]) =>
        Sessions.SaveLocalText(edit),
    }
  : {
      ReadRemoteText: Sessions.ReadRemoteText,
      SaveRemoteText: Sessions.SaveRemoteText,
      recovery: { host: props.host!, vault: Hosts, storage: localStorage },
    }

const remoteFile = useRemoteText(
  documents,
  () => target.value,
  () => id.value,
  () => {
    toast.success(t('已保存「{0}」', props.file.name))
  },
  true,
)
const { source, draft, loading, saving, dirty, externalChanged, connected, canSave, save, format } = remoteFile
const { confirm, request, discard } = useEditorActions(() => {})

const wordWrap = shallowRef(readBool(wordWrapKey, false))
const minimap = shallowRef(readBool(minimapKey, false))
const languageId = shallowRef(props.initialLanguage || 'plaintext')
const languageOverride = shallowRef(props.initialLanguage ?? '')
const cursor = shallowRef<EditorCursor>({ line: 1, column: 1, selected: 0 })
const external = shallowRef<OpenTarget>()

const notice = computed(() => (connected.value ? remoteFile.notice.value : failure.value || t('正在连接…')))
const loadFailed = computed(() => !source.value && !loading.value && connected.value && !!remoteFile.error.value)
const languageItems = computed(() => {
  const known = editorLanguageOptions.some((item) => item.value === languageId.value)
  if (known) return [...editorLanguageOptions]
  return [{ value: languageId.value, label: languageId.value }, ...editorLanguageOptions]
})

function toggleWordWrap() {
  wordWrap.value = !wordWrap.value
  try {
    localStorage.setItem(wordWrapKey, String(wordWrap.value))
  } catch {
    // Ignore storage quota errors.
  }
}

function toggleMinimap() {
  minimap.value = !minimap.value
  try {
    localStorage.setItem(minimapKey, String(minimap.value))
  } catch {
    // Ignore storage quota errors.
  }
}

function onLanguageSelect(next: string) {
  languageId.value = next
  languageOverride.value = next
  editorRef.value?.setLanguage(next)
}

function onDetectedLanguage(detected: string) {
  if (!languageOverride.value) languageId.value = detected
}

function openExternal() {
  if (!isLocal && !id.value) return
  external.value = {
    session: isLocal ? undefined : id.value,
    path: props.file.path,
    name: props.file.name,
    kind: 'file',
  }
}

function saveByKey(event: KeyboardEvent) {
  if (!matchShortcut(event, 'save')) return
  event.preventDefault()
  event.stopPropagation()
  if (!event.repeat) void save()
}

const showPopout = computed(() => !props.standalone && !props.hidePopout && System.IsDesktop())
let pendingInitialDraft = props.initialDraft

function getTransferPayload(): { sessionId: string; draft?: EditorDraft; languageOverride?: string } {
  return {
    sessionId: isLocal ? '' : id.value,
    draft:
      dirty.value && source.value
        ? { text: draft.value, revision: source.value.revision }
        : undefined,
    languageOverride: languageOverride.value || undefined,
  }
}

function requestPopout() {
  if (saving.value) return
  emit('popout', getTransferPayload())
}

watch(
  () => props.host,
  (next) => {
    if (next) ownedConnection.value?.updateHost(next)
  },
)
watchEdits(remoteFile, (edits) => emit('edits', edits))
function syncLocalFromDisk() {
  void remoteFile.syncExternal((nextText) => {
    editorRef.value?.syncText(nextText)
  })
}

watch(
  () => props.active,
  (isActive) => {
    if (isActive) {
      focus()
      if (isLocal) void syncLocalFromDisk()
    }
  },
  { flush: 'post' },
)
watch(
  source,
  (doc) => {
    if (!doc || !pendingInitialDraft) return
    const incoming = pendingInitialDraft
    pendingInitialDraft = undefined
    if (!incoming.revision || doc.revision === incoming.revision) {
      draft.value = incoming.text
    } else if (incoming.text !== doc.text) {
      source.value = { ...doc, revision: incoming.revision }
      draft.value = incoming.text
      externalChanged.value = true
    }
  },
  { flush: 'sync' },
)
watch(source, (doc) => {
  if (doc && props.active) focus()
})

let localWatchId = ''
let stopLocalWatch: (() => void) | undefined

function onWindowSync() {
  if (!isLocal || document.hidden) return
  void syncLocalFromDisk()
}

onMounted(() => {
  const leaseSid = activeLeasedId.value
  if (leaseSid) {
    void Sessions.WaitSFTP(leaseSid)
      .then(() => {
        if (unmounted || activeLeasedId.value !== leaseSid) return
        releaseLeasedSession('SFTP 连接已断开')
      })
      .catch((e) => {
        if (unmounted || activeLeasedId.value !== leaseSid) return
        releaseLeasedSession(e)
      })
  } else {
    ownedConnection.value?.attach()
  }
  if (isLocal) {
    window.addEventListener('focus', onWindowSync)
    document.addEventListener('visibilitychange', onWindowSync)
    if (System.IsDesktop()) {
      const targetPath = props.file.path.toLowerCase()
      const targetName = props.file.name.toLowerCase()
      stopLocalWatch = Events.On('local-file:changed', ({ data }) => {
        const payload = data as { watchId?: string; path?: string; name?: string } | undefined
        if (!payload) return
        const matched =
          (localWatchId && payload.watchId === localWatchId) ||
          (payload.path?.toLowerCase() === targetPath && payload.name?.toLowerCase() === targetName)
        if (matched) void syncLocalFromDisk()
      })
      void Sessions.WatchLocalFile(props.file.path, props.file.name)
        .then((wid) => {
          if (!wid) return
          if (unmounted) {
            void Sessions.UnwatchLocalFile(wid).catch(() => {})
            return
          }
          localWatchId = wid
        })
        .catch(() => {})
    }
  }
  if (props.active) focus()
})
onBeforeUnmount(() => {
  unmounted = true
  if (isLocal) {
    window.removeEventListener('focus', onWindowSync)
    document.removeEventListener('visibilitychange', onWindowSync)
    stopLocalWatch?.()
    stopLocalWatch = undefined
    if (localWatchId) {
      const wid = localWatchId
      localWatchId = ''
      void Sessions.UnwatchLocalFile(wid).catch(() => {})
    }
  }
  if (activeLeasedId.value) {
    const sid = activeLeasedId.value
    activeLeasedId.value = ''
    if (windowSession) windowSession.release(sid)
    else if (props.ownsLease) void Sessions.Close(sid)
  }
  ownedConnection.value?.detach()
})
defineExpose({ focus, getTransferPayload })
</script>

<template>
  <div
    ref="panel"
    class="remote-file-workspace"
    :inert="!active"
    tabindex="-1"
    @focus.self="focus"
    @keydown.capture="saveByKey"
  >
    <div class="editor-bar" role="toolbar" :aria-label="t('编辑器工具栏')">
      <div class="bar-left">
        <component :is="fileIcon" v-if="!standalone" :size="16" class="file-icon" aria-hidden="true" />
        <bdi class="file-path truncate">{{ fullPath }}</bdi>
        <span v-if="dirty && !standalone" class="dirty-badge">{{ t('未保存') }}</span>
        <span v-else-if="source?.readOnly" class="readonly-badge">{{ t('只读') }}</span>
        <span v-if="!standalone" class="host-chip truncate">{{ hostLabel }}</span>
      </div>
      <div class="bar-right">
        <template v-if="source">
          <AppTooltip :text="t('查找 (Ctrl+F)')" side="bottom">
            <button
              type="button"
              class="bar-icon"
              :aria-label="t('查找')"
              @click="editorRef?.openFind()"
            >
              <Search :size="14" aria-hidden="true" />
            </button>
          </AppTooltip>
          <AppTooltip :text="t('替换 (Ctrl+H)')" side="bottom">
            <button
              type="button"
              class="bar-icon"
              :disabled="!!source.readOnly || loading || saving"
              :aria-label="t('替换')"
              @click="editorRef?.openReplace()"
            >
              <Replace :size="14" aria-hidden="true" />
            </button>
          </AppTooltip>
          <AppTooltip :text="t('自动换行')" side="bottom">
            <button
              type="button"
              class="bar-icon"
              :class="{ active: wordWrap }"
              :aria-pressed="wordWrap"
              :aria-label="t('自动换行')"
              @click="toggleWordWrap"
            >
              <WrapText :size="14" aria-hidden="true" />
            </button>
          </AppTooltip>
          <AppTooltip :text="t('代码缩略图')" side="bottom">
            <button
              type="button"
              class="bar-icon"
              :class="{ active: minimap }"
              :aria-pressed="minimap"
              :aria-label="t('代码缩略图')"
              @click="toggleMinimap"
            >
              <MapIcon :size="14" aria-hidden="true" />
            </button>
          </AppTooltip>
          <span class="bar-sep" aria-hidden="true" />
        </template>
        <EditorTools
          :file="remoteFile"
          tooltip-side="bottom"
          compact
          @reload="focus(); request(remoteFile, 'reload')"
        />
        <AppTooltip v-if="showPopout" :text="t('在新窗口中打开')" side="bottom">
          <button
            type="button"
            class="bar-icon"
            :disabled="saving"
            :aria-label="t('在新窗口中打开')"
            @click="requestPopout"
          >
            <AppWindow :size="14" aria-hidden="true" />
          </button>
        </AppTooltip>
        <button
          v-if="!connected && failure"
          type="button"
          class="button primary save-btn"
          @click="connect()"
        >
          <RefreshCw :size="13" aria-hidden="true" />
          {{ t('重新连接') }}
        </button>
        <button
          v-else-if="source && !source.readOnly"
          type="button"
          class="button primary save-btn"
          :disabled="!canSave"
          @click="save"
        >
          <Save :size="13" aria-hidden="true" />
          {{ saving ? t('保存中…') : t('保存') }}
        </button>
      </div>
    </div>

    <div v-if="source && notice" class="editor-banner" role="alert">
      <span class="truncate">{{ notice }}</span>
    </div>
    <div v-else-if="source && externalChanged" class="editor-banner info" role="status">
      <span class="truncate">{{ t('文件已在外部修改') }}</span>
      <button type="button" class="banner-action" @click="focus(); request(remoteFile, 'reload')">
        {{ t('重新加载') }}
      </button>
    </div>

    <div class="editor-stage">
      <CodeEditor
        v-if="source"
        ref="editorRef"
        v-model="draft"
        class="editor-fill"
        flush
        :name="file.name"
        :read-only="!!source.readOnly || loading || saving"
        :active="active"
        :word-wrap="wordWrap"
        :minimap="minimap"
        :language-override="languageOverride || undefined"
        @cursor="cursor = $event"
        @detected-language="onDetectedLanguage"
      />
      <div v-else-if="!connected && failure" class="editor-state" role="status">
        <ServerOff :size="28" class="state-icon" aria-hidden="true" />
        <strong>{{ file.name }}</strong>
        <p>{{ failure }}</p>
        <div class="state-actions">
          <button type="button" class="button primary compact-btn" @click="connect()">
            <RefreshCw :size="14" aria-hidden="true" />
            {{ t('重新连接') }}
          </button>
        </div>
      </div>
      <div v-else-if="loadFailed" class="editor-state" role="alert">
        <FileWarning :size="28" class="state-icon warn" aria-hidden="true" />
        <strong>{{ file.name }}</strong>
        <p class="state-path">{{ fullPath }}</p>
        <p class="state-reason">{{ remoteFile.error.value }}</p>
        <div class="state-actions">
          <button type="button" class="button primary compact-btn" @click="openExternal">
            <component :is="isLocal ? ExternalLink : Download" :size="14" aria-hidden="true" />
            {{ isLocal ? t('用本地程序打开') : t('下载或用本地程序打开') }}
          </button>
          <button
            v-if="host"
            type="button"
            class="button compact-btn"
            @click="emit('openSftp', host, file.path)"
          >
            <FolderOpen :size="14" aria-hidden="true" />
            {{ t('在 SFTP 中查看') }}
          </button>
          <button type="button" class="button compact-btn" @click="remoteFile.reload()">
            <RefreshCw :size="14" aria-hidden="true" />
            {{ t('重试') }}
          </button>
        </div>
      </div>
      <div v-else class="editor-state" role="status">
        <LoaderCircle :size="24" class="state-icon loading-spin" aria-hidden="true" />
        <p>{{ connected ? t('正在读取…') : prompt ? t('等待验证') : t('正在连接…') }}</p>
      </div>
    </div>

    <div v-if="source" class="editor-status" role="status">
      <span class="status-pos">
        {{ t('行 {0}, 列 {1}', cursor.line, cursor.column) }}
        <template v-if="cursor.selected > 0">
          · {{ t('已选 {0} 字符', cursor.selected) }}
        </template>
      </span>
      <div class="status-right">
        <span class="status-format">{{ format }}</span>
        <AppSelect
          :model-value="languageId"
          class="lang-select"
          :label="t('语法高亮模式')"
          :items="languageItems"
          hide-label
          compact
          @update:model-value="onLanguageSelect"
        />
      </div>
    </div>

    <TransferQueue />
    <SessionLogin v-if="host" :open="active && !!prompt" :host="host" :prompt="prompt" @submit="connect" @close="cancel" />
    <OpenWithDialog :target="external" @close="external = undefined" />
    <ConfirmDialog
      :open="!!confirm"
      :title="t('放弃未保存的修改？')"
      :description="isLocal ? t('将用磁盘中的最新版本替换当前草稿。') : t('将用远程版本替换当前草稿。')"
      :confirm-label="t('放弃并重新加载')"
      @close="confirm = undefined"
      @confirm="discard"
    />
  </div>
</template>

<style scoped>
.remote-file-workspace {
  position: absolute;
  inset: 0;
  z-index: 0;
  isolation: isolate;
  display: flex;
  flex-direction: column;
  background: var(--input);
  outline: none;
  overflow: clip;
}
.remote-file-workspace[inert] {
  visibility: hidden;
  content-visibility: hidden;
}
.editor-bar {
  flex: none;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  height: 36px;
  padding: 0 10px 0 14px;
  background: var(--canvas);
  border-bottom: 1px solid var(--group-divider);
}
.bar-left {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  flex: 1 1 auto;
}
.file-icon {
  flex: none;
  color: var(--accent);
}
.file-path {
  color: var(--ink);
  font: 12.5px/1.2 var(--mono);
  min-width: 0;
  user-select: text;
}
.dirty-badge,
.readonly-badge {
  flex: none;
  padding: 2px 6px;
  border-radius: 5px;
  font-size: 11px;
  font-weight: 500;
}
.dirty-badge {
  color: var(--accent);
  background: var(--accent-soft);
}
.readonly-badge {
  color: var(--muted);
  background: var(--group-surface);
}
.host-chip {
  flex: 0 1 auto;
  color: var(--muted);
  font: 11.5px/1.2 var(--mono);
  padding-inline-start: 4px;
}
.bar-right {
  flex: none;
  display: inline-flex;
  align-items: center;
  gap: 2px;
}
.bar-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 26px;
  height: 26px;
  border-radius: 6px;
  color: var(--muted);
}
.bar-icon:not(.active):enabled:hover {
  background: var(--hover);
  color: var(--ink);
}
.bar-icon.active {
  background: var(--accent-soft);
  color: var(--accent);
}
.bar-sep {
  width: 0;
  height: 14px;
  margin-inline: 4px;
  border-left: 1px solid var(--group-divider);
}
.save-btn {
  height: 26px;
  padding: 0 10px;
  margin-inline-start: 4px;
  gap: 5px;
  font-size: 12px;
  border-radius: 6px;
}
.editor-banner {
  flex: none;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 5px 14px;
  background: var(--danger-soft);
  color: var(--error);
  font-size: 12px;
}
.editor-banner.info {
  background: var(--broadcast-soft);
  color: var(--broadcast);
}
.banner-action {
  flex: none;
  padding: 2px 8px;
  border-radius: 5px;
  font-size: 11.5px;
  font-weight: 500;
  color: inherit;
  background: color-mix(in srgb, currentColor 14%, transparent);
}
.banner-action:hover {
  background: color-mix(in srgb, currentColor 22%, transparent);
}
.editor-stage {
  position: relative;
  flex: 1;
  min-height: 0;
  display: grid;
  grid-template: minmax(0, 1fr) / minmax(0, 1fr);
}
.editor-fill {
  min-width: 0;
  min-height: 0;
}
.editor-state {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 8px;
  padding: 24px;
  text-align: center;
  background: var(--canvas);
}
.state-icon {
  color: var(--muted);
}
.state-icon.warn {
  color: var(--broadcast);
}
.editor-state strong {
  color: var(--ink);
  font-size: 14px;
  font-weight: 560;
}
.state-path {
  margin: 0;
  color: var(--muted);
  font: 12px/1.4 var(--mono);
  user-select: text;
}
.state-reason {
  margin: 2px 0 4px;
  max-width: 440px;
  color: var(--label);
  font-size: 13px;
  line-height: 1.5;
}
.state-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: center;
  gap: 8px;
  margin-top: 6px;
}
.editor-status {
  flex: none;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  height: 28px;
  padding: 0 8px 0 14px;
  background: var(--canvas);
  border-top: 1px solid var(--group-divider);
  color: var(--muted);
  font-size: 11.5px;
  font-variant-numeric: tabular-nums;
}
.status-pos {
  white-space: nowrap;
}
.status-right {
  display: inline-flex;
  align-items: center;
  gap: 10px;
}
.status-format {
  font-family: var(--mono);
  white-space: nowrap;
}
.lang-select {
  width: auto;
  min-width: 92px;
}
.lang-select :deep(.select-trigger.compact) {
  height: 22px;
  padding: 0 6px 0 8px;
  border: 0;
  border-radius: 5px;
  background: transparent;
  color: var(--label);
  font-size: 11.5px;
  gap: 4px;
}
.lang-select :deep(.select-trigger.compact:enabled:hover) {
  background: var(--hover);
  color: var(--ink);
}
</style>
