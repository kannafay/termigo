type DomRendererLike = {
  _updateDimensions?: () => void
  _setDefaultSpacing?: () => void
  _coreBrowserService?: { dpr?: number }
  _bufferService?: { cols?: number; rows?: number }
  _rowElements?: HTMLElement[]
  _screenElement?: HTMLElement
  dimensions?: {
    device: {
      cell: { width: number; height: number }
      canvas: { width: number; height: number }
    }
    css: {
      cell: { width: number; height: number }
      canvas: { width: number; height: number }
    }
  }
}

type TerminalLike = {
  cols: number
  rows: number
  _core?: {
    _renderService?: {
      _renderer?: {
        value?: DomRendererLike
      }
    }
  }
}

// xterm 6's DomRenderer computes css.cell.height as
// Math.round(device.cell.height * rows / dpr) / rows (and similarly for width).
// At fractional Windows DPI (125%, 150%, 175%), rounding the total canvas size
// leaks row-count-dependent drift into every row's height and line-height,
// causing visible line-spacing jitter whenever rows change (e.g. toggling the
// monitor bar). Keep CSS cell dimensions strictly invariant at device.cell / dpr.
export function stabilizeTerminalCellMetrics(terminal: TerminalLike): boolean {
  const renderer = terminal._core?._renderService?._renderer?.value
  if (!renderer || typeof renderer._updateDimensions !== 'function' || !renderer.dimensions) return false

  const original = renderer._updateDimensions.bind(renderer)
  const applyInvariantMetrics = () => {
    original()
    const dims = renderer.dimensions
    if (!dims) return
    const dpr =
      renderer._coreBrowserService?.dpr ||
      (typeof window !== 'undefined' ? window.devicePixelRatio : 1) ||
      1
    const rows = renderer._bufferService?.rows ?? terminal.rows
    const cols = renderer._bufferService?.cols ?? terminal.cols
    if (!rows || !cols || !dims.device.cell.height || !dims.device.cell.width) return

    const cellH = dims.device.cell.height / dpr
    const cellW = dims.device.cell.width / dpr
    const canvasH = cellH * rows
    const canvasW = cellW * cols

    dims.css.cell.height = cellH
    dims.css.cell.width = cellW
    dims.css.canvas.height = canvasH
    dims.css.canvas.width = canvasW

    const rowHeight = `${cellH}px`
    const rowWidth = `${canvasW}px`
    for (const el of renderer._rowElements ?? []) {
      el.style.width = rowWidth
      el.style.height = rowHeight
      el.style.lineHeight = rowHeight
    }
    if (renderer._screenElement) {
      renderer._screenElement.style.width = rowWidth
      renderer._screenElement.style.height = `${canvasH}px`
    }
  }

  renderer._updateDimensions = applyInvariantMetrics
  applyInvariantMetrics()
  renderer._setDefaultSpacing?.()
  return true
}
