import { t } from '../i18n.ts'
import type { Entry } from '../desktop'

export type OpenItem = Pick<Entry, 'name' | 'kind'>
export type OpenTarget = OpenItem & { path: string; session?: string }

export function openTarget(path: string, item: OpenItem, session?: string): OpenTarget | undefined {
  if (item.kind !== 'file' && item.kind !== 'directory') return
  if (!path || path === '此电脑' || session === '' || !item.name || item.name === '.' || item.name === '..') return
  if (/[\\/]/.test(item.name)) return
  return { path, name: item.name, kind: item.kind, session }
}

export type FileAction = 'file' | 'directory' | 'rename' | 'permissions' | 'delete'
export type FileEdit = {
  action: FileAction
  path: string
  session?: string
  items: Entry[]
  index: number
}

export function canEdit(action: FileAction, items: Entry[]) {
  if (action === 'file' || action === 'directory') return true
  if (action === 'permissions') {
    const item = items[0]
    return items.length === 1 && !!item?.permissions && (item.kind === 'file' || item.kind === 'directory')
  }
  if (!items.length || (action === 'rename' && items.length !== 1)) return false
  return items.every((item) => ['file', 'directory', 'link'].includes(item.kind))
}

export function deleteDescription({ session, path, items }: FileEdit) {
  const where = session === undefined ? t('本地') : t('远程')
  const names = items
    .slice(0, 3)
    .map((item) => t('「{0}」', item.name))
    .join(t('、'))
  const count = items.length > 3 ? t('等 {0} 项', items.length) : ''
  const contents = items.some((item) => item.kind === 'directory') ? t('，包括文件夹内的所有内容') : ''
  return t('将从{0}目录 {1} 永久删除{2}{3}{4}。此操作无法撤销。', where, path, names, count, contents)
}

export function selectionEnd(item: Entry) {
  const dot = item.name.lastIndexOf('.')
  return item.kind === 'file' && dot > 0 ? dot : item.name.length
}
