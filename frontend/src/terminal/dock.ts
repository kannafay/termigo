export type SftpDock = 'left' | 'right' | 'top' | 'bottom'

export const sftpDockStorageKey = 'terminalSftpDock'

export function parseSftpDock(value: string | null | undefined): SftpDock {
  if (value === 'left' || value === 'right' || value === 'top' || value === 'bottom') return value
  return 'right'
}

export function nextSftpDock(current: SftpDock): SftpDock {
  if (current === 'right') return 'bottom'
  if (current === 'bottom') return 'left'
  if (current === 'left') return 'top'
  return 'right'
}
