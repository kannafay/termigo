import type { IBufferCell, IBufferLine } from '@xterm/xterm'

type BufferLike = {
  length: number
  type?: 'normal' | 'alternate'
  baseY?: number
  cursorX?: number
  cursorY?: number
  getLine: (y: number) => Pick<IBufferLine, 'isWrapped' | 'translateToString' | 'length' | 'getCell'> | undefined
  getNullCell?: () => IBufferCell
}

// Extract clean text across scrollback and viewport, joining soft-wrapped rows
// and dropping trailing blank padding rows.
export function extractTerminalText(terminal: { buffer: { active: BufferLike } }): string {
  const buffer = terminal.buffer.active
  const lines: string[] = []
  for (let y = 0; y < buffer.length; y++) {
    const line = buffer.getLine(y)
    if (!line) continue
    const text = line.translateToString(true)
    if (line.isWrapped && lines.length > 0) {
      lines[lines.length - 1] += text
    } else {
      lines.push(text)
    }
  }
  while (lines.length > 0 && !lines[lines.length - 1]!.trim()) {
    lines.pop()
  }
  return lines.length ? lines.join('\n') + '\n' : ''
}

export type TerminalBufferSnapshot = {
  snapshot: string
  altScreen: boolean
  cursorX: number
  cursorY: number
}

function cellStyleKey(cell: IBufferCell): string {
  const flags =
    (cell.isBold() ? 1 : 0) |
    (cell.isDim() ? 2 : 0) |
    (cell.isItalic() ? 4 : 0) |
    (cell.isUnderline() ? 8 : 0) |
    (cell.isInverse() ? 16 : 0) |
    (cell.isStrikethrough() ? 32 : 0)
  const fgMode = cell.getFgColorMode()
  const fg = cell.isFgDefault() ? -1 : cell.getFgColor()
  const bgMode = cell.getBgColorMode()
  const bg = cell.isBgDefault() ? -1 : cell.getBgColor()
  return `${flags}:${fgMode}:${fg}:${bgMode}:${bg}`
}

function cellSgr(cell: IBufferCell): string {
  const codes: number[] = [0]
  if (cell.isBold()) codes.push(1)
  if (cell.isDim()) codes.push(2)
  if (cell.isItalic()) codes.push(3)
  if (cell.isUnderline()) codes.push(4)
  if (cell.isInverse()) codes.push(7)
  if (cell.isStrikethrough()) codes.push(9)

  if (cell.isFgPalette()) {
    const c = cell.getFgColor()
    if (c < 8) codes.push(30 + c)
    else if (c < 16) codes.push(90 + (c - 8))
    else codes.push(38, 5, c)
  } else if (cell.isFgRGB()) {
    const c = cell.getFgColor()
    codes.push(38, 2, (c >> 16) & 255, (c >> 8) & 255, c & 255)
  }

  if (cell.isBgPalette()) {
    const c = cell.getBgColor()
    if (c < 8) codes.push(40 + c)
    else if (c < 16) codes.push(100 + (c - 8))
    else codes.push(48, 5, c)
  } else if (cell.isBgRGB()) {
    const c = cell.getBgColor()
    codes.push(48, 2, (c >> 16) & 255, (c >> 8) & 255, c & 255)
  }

  return `\x1b[${codes.join(';')}m`
}

// Serialize styled scrollback + active viewport into an ANSI stream so a live
// terminal can migrate across windows while preserving colors and history.
export function serializeTerminalBuffer(
  terminal: { buffer: { active: BufferLike } },
  maxRows = 1500,
): TerminalBufferSnapshot {
  const buffer = terminal.buffer.active
  const altScreen = buffer.type === 'alternate'
  const baseY = buffer.baseY ?? 0
  const cursorX = buffer.cursorX ?? 0
  const cursorY = buffer.cursorY ?? 0
  const cursorRow = altScreen ? cursorY : baseY + cursorY

  const startRow = altScreen ? 0 : Math.max(0, buffer.length - maxRows)
  let endRow = Math.min(buffer.length - 1, cursorRow)
  for (let y = buffer.length - 1; y > endRow; y--) {
    const line = buffer.getLine(y)
    if (line && line.translateToString(true).length > 0) {
      endRow = y
      break
    }
  }

  const reusableCell = buffer.getNullCell?.()
  const defaultStyle = '0:0:-1:0:-1'
  let activeStyle = defaultStyle
  const out: string[] = []
  if (altScreen) out.push('\x1b[?1049h\x1b[H')

  for (let y = startRow; y <= endRow; y++) {
    const line = buffer.getLine(y)
    if (!line) {
      if (y < endRow) out.push('\r\n')
      continue
    }
    const nextWrapped = y < endRow && !!buffer.getLine(y + 1)?.isWrapped
    const rowLen = line.length ?? 0

    let lastContentCol = -1
    if (nextWrapped) {
      lastContentCol = rowLen - 1
    } else {
      for (let x = rowLen - 1; x >= 0; x--) {
        const cell = line.getCell?.(x, reusableCell)
        if (!cell) continue
        if (cell.getChars() !== '' || !cell.isBgDefault() || cell.isInverse()) {
          lastContentCol = x
          break
        }
      }
      if (y === cursorRow && cursorX > lastContentCol + 1) {
        // Keep exact spacing up to cursor on the active prompt line only if needed.
        const trimmed = line.translateToString(true)
        if (trimmed.length === 0 && lastContentCol < 0) lastContentCol = -1
      }
    }

    for (let x = 0; x <= lastContentCol; x++) {
      const cell = line.getCell?.(x, reusableCell)
      if (!cell) {
        out.push(' ')
        continue
      }
      if (cell.getWidth() === 0) continue
      const style = cellStyleKey(cell)
      if (style !== activeStyle) {
        out.push(style === defaultStyle ? '\x1b[0m' : cellSgr(cell))
        activeStyle = style
      }
      const ch = cell.getChars()
      out.push(ch === '' ? ' ' : ch)
    }

    if (y < endRow && !nextWrapped) {
      if (activeStyle !== defaultStyle) {
        out.push('\x1b[0m')
        activeStyle = defaultStyle
      }
      out.push('\r\n')
    }
  }

  if (activeStyle !== defaultStyle) {
    out.push('\x1b[0m')
  }
  if (altScreen) {
    out.push(`\x1b[${cursorY + 1};${cursorX + 1}H`)
  }

  return {
    snapshot: out.join(''),
    altScreen,
    cursorX,
    cursorY,
  }
}
