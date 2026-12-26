export type SftpDock = 'left' | 'right' | 'bottom'

export type DockBounds = {
  left: number
  top: number
  width: number
  height: number
}

export const sftpDockStorageKey = 'terminalSftpDock'

export function parseSftpDock(value: string | null | undefined): SftpDock {
  if (value === 'left' || value === 'bottom' || value === 'right') return value
  return 'right'
}

export function nextSftpDock(current: SftpDock): SftpDock {
  if (current === 'right') return 'bottom'
  if (current === 'bottom') return 'left'
  return 'right'
}

// Resolve a VS Code-style dock drop zone (left / right / bottom) from pointer
// coordinates relative to the workspace body. Allows a 64px outer gutter so
// dragging cleanly to the window edge stays snapped instead of cancelling.
export function resolveDockDropZone(
  point: { x: number; y: number },
  bounds: DockBounds,
  edgeMargin = 64,
): SftpDock | null {
  if (bounds.width <= 0 || bounds.height <= 0) return null
  if (
    point.x < bounds.left - edgeMargin ||
    point.x > bounds.left + bounds.width + edgeMargin ||
    point.y < bounds.top - edgeMargin ||
    point.y > bounds.top + bounds.height + edgeMargin
  ) {
    return null
  }
  const nx = Math.max(0, Math.min(1, (point.x - bounds.left) / bounds.width))
  const ny = Math.max(0, Math.min(1, (point.y - bounds.top) / bounds.height))
  const distBottom = 1 - ny
  const distSide = Math.min(nx, 1 - nx)
  if (ny >= 0.55 && distBottom < distSide) return 'bottom'
  return nx < 0.5 ? 'left' : 'right'
}
