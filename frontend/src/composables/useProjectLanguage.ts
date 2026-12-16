import { t } from '../i18n.ts'
import { message } from '../errors.ts'
import {
  computed,
  onScopeDispose,
  shallowReactive,
  shallowRef,
  watch,
  watchEffect,
  type ShallowRef,
} from 'vue'
import type { ToolAPI } from '../editor/tool'
import type { ProjectFile, ProjectFiles } from './useProjectFiles'
import {
  fileURI,
  isPosition,
  languageClient,
  languageForFile,
  projectPath,
  textDelta,
  validSpan,
  type Diagnostic,
  type EditorLanguage,
} from '../editor/lsp.ts'

type Document = {
  file: ProjectFile
  version: number
  text: string
  saved: string
  diagnostics: ShallowRef<Diagnostic[]>
  timer?: ReturnType<typeof setTimeout>
}

function projectServer(api: ToolAPI, session: string, root: string, name: string, files: ProjectFiles) {
  const ready = shallowRef(false)
  const error = shallowRef('')
  const notice = shallowRef('')
  const documents = shallowReactive(new Map<string, Document>())
  let version = 0
  let stopped = false
  let incremental = false
  let save = false
  let includeText = false

  const client = languageClient(
    api,
    session,
    root,
    name,
    ({ uri, version, diagnostics }) => {
      const path = projectPath(root, uri)
      const doc = path && documents.get(path)
      if (!doc || doc.text !== doc.file.draft.value || (version != null && version !== doc.version)) return
      doc.diagnostics.value = diagnostics.filter((d) => validSpan(d?.range) && typeof d.message === 'string')
    },
    fail,
  )

  function close(doc: Document) {
    clearTimeout(doc.timer)
    documents.delete(doc.file.fullPath)
    if (ready.value)
      void client.notify('textDocument/didClose', { textDocument: { uri: fileURI(doc.file.fullPath) } })
  }
  function stop() {
    if (stopped) return
    stopped = true
    for (const doc of documents.values()) close(doc)
    ready.value = false
    void client.stop()
  }
  function fail(reason: unknown) {
    if (stopped) return
    error.value = message(reason)
    stop()
  }

  void client
    .start()
    .then((sync) => {
      if (!sync || stopped) return
      incremental = sync.change === 2
      save = !!sync.save
      includeText = typeof sync.save === 'object' && !!sync.save.includeText
      ready.value = true
    })
    .catch(fail)

  function flush(doc: Document) {
    clearTimeout(doc.timer)
    const { file } = doc
    const uri = fileURI(file.fullPath)
    const text = file.draft.value
    if (doc.text !== text) {
      doc.version = ++version
      void client.notify('textDocument/didChange', {
        textDocument: { uri, version: doc.version },
        contentChanges: [incremental ? textDelta(doc.text, text) : { text }],
      })
      doc.text = text
    }
    const saved = file.source.value?.revision
    notice.value = ''
    if (saved !== undefined && doc.saved !== saved) {
      doc.saved = saved
      if (save)
        void client.notify('textDocument/didSave', {
          textDocument: { uri },
          text: includeText ? file.source.value?.text : undefined,
        })
    }
  }

  function sync(tabs: ProjectFile[]) {
    if (!ready.value) return
    for (const doc of documents.values()) if (!tabs.includes(doc.file)) close(doc)
    for (const file of tabs) {
      const language = languageForFile(file.name)
      if (language?.server !== name) continue
      const source = file.source.value
      if (!source) continue
      const text = file.draft.value
      const doc = documents.get(file.fullPath)
      if (!doc) {
        documents.set(file.fullPath, {
          file,
          version: ++version,
          text,
          saved: source.revision,
          diagnostics: shallowRef<Diagnostic[]>([]),
        })
        void client.notify('textDocument/didOpen', {
          textDocument: { uri: fileURI(file.fullPath), languageId: language.id, version, text },
        })
      } else if (source.revision !== doc.saved) {
        flush(doc)
      } else if (text !== doc.text) {
        doc.diagnostics.value = []
        clearTimeout(doc.timer)
        doc.timer = setTimeout(() => flush(doc), 150)
      }
    }
  }

  function editor(file: ProjectFile): EditorLanguage | undefined {
    if (!ready.value || !file.source.value) return
    const doc = documents.get(file.fullPath)
    if (!doc) return
    return {
      diagnostics: doc.diagnostics.value,
      async query(kind, position, signal) {
        if (
          signal.aborted ||
          stopped ||
          files.selected.value !== file ||
          documents.get(file.fullPath) !== doc
        )
          return
        flush(doc)
        const current = doc.version
        const reply = await client.request(
          'textDocument/' + kind,
          {
            textDocument: { uri: fileURI(file.fullPath) },
            position,
          },
          kind === 'completion' ? 2500 : 6000,
          signal,
        )
        if (
          signal.aborted ||
          stopped ||
          files.selected.value !== file ||
          current !== doc.version ||
          doc.text !== file.draft.value ||
          documents.get(file.fullPath) !== doc
        )
          return
        if (kind !== 'definition') return reply.result
        const target = Array.isArray(reply.result) ? reply.result[0] : reply.result
        const path = projectPath(root, target?.targetUri ?? target?.uri)
        const start = target?.targetSelectionRange?.start ?? target?.range?.start
        if (!path || !isPosition(start)) {
          notice.value = target && !path ? t('定义在当前项目之外') : t('未找到定义')
          return
        }
        notice.value = ''
        const slash = path.lastIndexOf('/')
        files.open(
          { session, path: path.slice(0, slash) || '/', name: path.slice(slash + 1) },
          {
            line: start.line + 1,
            column: start.character + 1,
            value: '',
          },
        )
      },
    }
  }

  return { ready, error, notice, sync, editor, stop }
}

// One opt-in server per project and tool. JS and TS share the same server,
// while other projects (even on the same host) never share document state.
export function useProjectLanguage(root: string, session: () => string, files: ProjectFiles, api: ToolAPI) {
  const servers = shallowReactive(new Map<string, ReturnType<typeof projectServer>>())
  const name = computed(() => languageForFile(files.selected.value?.name ?? '')?.server)
  const current = computed(() => servers.get(name.value ?? ''))
  const enabled = computed(() => !!current.value?.ready.value)
  const busy = computed(() => !!current.value && !enabled.value && !current.value.error.value)
  const warning = computed(() => current.value?.error.value || current.value?.notice.value)
  const language = computed(() =>
    files.selected.value ? current.value?.editor(files.selected.value) : undefined,
  )
  const label = computed(() => {
    if (busy.value) return t('取消启动语言服务')
    if (enabled.value) return t('停止语言服务')
    return current.value ? t('重试语言服务') : t('启动语言服务')
  })

  function remove(key: string) {
    servers.get(key)?.stop()
    servers.delete(key)
  }
  function reset() {
    for (const key of servers.keys()) remove(key)
  }
  function toggle() {
    const key = name.value
    if (!key || !session()) return
    const start = !current.value || !!current.value.error.value
    remove(key)
    if (start) servers.set(key, projectServer(api, session(), root, key, files))
  }
  watchEffect(() => {
    for (const [key, server] of servers) {
      if (!files.tabs.value.some((file) => languageForFile(file.name)?.server === key)) remove(key)
      else server.sync(files.tabs.value)
    }
  })
  watch(files.selected, () => {
    if (current.value) current.value.notice.value = ''
  })
  watch(session, reset, { flush: 'sync' })
  onScopeDispose(reset)
  return { name, enabled, busy, label, warning, language, toggle }
}
