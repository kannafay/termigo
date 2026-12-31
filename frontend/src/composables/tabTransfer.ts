import { t } from '../i18n.ts'
import type { EditorDraft, EditorFileRef, Host, TabTransfer } from '../desktop'
import type { Axis } from '../terminal/layout'
import type { Tab } from './useTabs'

export type TransferablePane = {
  focus?: () => void
  closePane?: (paneKey: number) => void
  getTransferPayload?: () =>
    | TabTransfer
    | { sessionId: string; draft?: EditorDraft; languageOverride?: string }
  splitHost?: (axis: Axis, host: Host | null, shell?: string) => boolean
  canSplit?: (axis: Axis) => boolean
  previewExternalHostDrop?: (host: Host, point: { x: number; y: number }) => boolean
  commitExternalHostDrop?: (host: Host, point: { x: number; y: number }) => boolean
  clearExternalHostDrop?: () => void
  search?: () => void
  openSnippets?: () => void
  pasteSnippet?: (text: string, execute?: boolean) => boolean
  toggleSftp?: () => void
  openForwards?: () => void
  isConnected?: () => boolean
  canForward?: () => boolean
}

export function tabTransferBlockReason(tab: Tab): string | undefined {
  if (tab.activity.edits?.saving) return t('正在保存文件，请等待当前操作完成')
  if (tab.activity.transfers > 0) return t('当前有进行中的传输任务，请等待完成后再移动标签')
  return undefined
}

export function buildTabTransfer(tab: Tab, pane?: TransferablePane): TabTransfer {
  if (tab.kind === 'editor') {
    const raw = pane?.getTransferPayload?.()
    const payload =
      raw && !('kind' in raw)
        ? raw
        : {
            sessionId: tab.connection?.id.value || tab.leasedSessionId || '',
            draft: tab.initialDraft,
            languageOverride: tab.initialLanguage,
          }
    return {
      kind: 'editor',
      host: tab.host ?? undefined,
      title: tab.file.name,
      path: tab.file.path,
      name: tab.file.name,
      sessionId: payload.sessionId || '',
      draft: payload.draft ?? null,
      languageOverride: payload.languageOverride || '',
    }
  }

  if (tab.kind === 'sftp') {
    const raw = pane?.getTransferPayload?.()
    if (raw && 'kind' in raw && raw.kind === 'sftp') return raw
    return {
      kind: 'sftp',
      host: tab.host ?? undefined,
      title: tab.title,
      localPath: tab.initialLocalPath || '',
      remotePath: tab.initialPath || '',
      sessionId: tab.leasedSessionId || '',
    }
  }

  const raw = pane?.getTransferPayload?.()
  if (raw && 'kind' in raw && raw.kind === 'terminal') {
    return {
      ...raw,
      title: tab.title,
      customTitle: !!tab.customTitle,
    }
  }
  return {
    kind: 'terminal',
    host: tab.host ?? undefined,
    title: tab.title,
    shell: tab.shell,
    customTitle: !!tab.customTitle,
    initialPath: tab.initialPath,
    skipForwards: tab.skipForwards,
    layout: tab.layout.snapshotWithKeys(),
    focusedPaneKey: tab.layout.current,
    panes: tab.adoptedPanes ? Object.values(tab.adoptedPanes) : undefined,
    drawer: tab.adoptedDrawer,
  }
}

export function collectEditorRefs(tabs: readonly Tab[]): EditorFileRef[] {
  const refs: EditorFileRef[] = []
  for (const tab of tabs) {
    if (tab.kind !== 'editor') continue
    refs.push({
      host: tab.host ?? undefined,
      path: tab.file.path,
      name: tab.file.name,
    })
  }
  return refs
}

export function collectTransferSessionIds(transfer: TabTransfer): string[] {
  const ids: string[] = []
  if ((transfer.kind === 'editor' || transfer.kind === 'sftp') && transfer.sessionId) {
    ids.push(transfer.sessionId)
  }
  if (transfer.kind === 'terminal') {
    for (const pane of transfer.panes ?? []) {
      if (pane.sessionId) ids.push(pane.sessionId)
    }
    if (transfer.drawer?.sessionId) ids.push(transfer.drawer.sessionId)
  }
  return ids
}
