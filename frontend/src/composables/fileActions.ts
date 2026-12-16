import type { Entry } from '../desktop'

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
  const where = session === undefined ? '本地' : '远程'
  const names = items
    .slice(0, 3)
    .map((item) => '「' + item.name + '」')
    .join('、')
  const count = items.length > 3 ? '等 ' + items.length + ' 项' : ''
  const contents = items.some((item) => item.kind === 'directory') ? '，包括文件夹内的所有内容' : ''
  return '将从' + where + '目录 ' + path + ' 永久删除' + names + count + contents + '。此操作无法撤销。'
}

export function selectionEnd(item: Entry) {
  const dot = item.name.lastIndexOf('.')
  return item.kind === 'file' && dot > 0 ? dot : item.name.length
}
