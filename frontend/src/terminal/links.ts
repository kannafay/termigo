import type { IBufferLine, IBufferRange, ILink, ILinkProvider, Terminal } from '@xterm/xterm'

export type TerminalLinkMatch = {
  url: string
  start: number
  end: number
}

const urlPattern = /https?:\/\/[^\s<>"'`\x00-\x1f\x7f]+/gi

function trimTrailingPunctuation(raw: string): string {
  let end = raw.length
  while (end > 0) {
    const ch = raw[end - 1]!
    if (/[.,;:!?'"\]]/.test(ch)) {
      end--
      continue
    }
    if (ch === ')') {
      const slice = raw.slice(0, end)
      const opens = (slice.match(/\(/g) ?? []).length
      const closes = (slice.match(/\)/g) ?? []).length
      if (closes > opens) {
        end--
        continue
      }
    }
    if (ch === '}') {
      const slice = raw.slice(0, end)
      const opens = (slice.match(/\{/g) ?? []).length
      const closes = (slice.match(/\}/g) ?? []).length
      if (closes > opens) {
        end--
        continue
      }
    }
    break
  }
  return raw.slice(0, end)
}

export function validTerminalUrl(candidate: string): string | null {
  try {
    const parsed = new URL(candidate)
    if (parsed.protocol !== 'http:' && parsed.protocol !== 'https:') return null
    if (!parsed.hostname) return null
    return parsed.href
  } catch {
    return null
  }
}

export function findTerminalLinks(text: string): TerminalLinkMatch[] {
  if (!text || (!text.includes('http://') && !text.includes('https://') && !/https?:\/\//i.test(text))) {
    return []
  }
  const matches: TerminalLinkMatch[] = []
  urlPattern.lastIndex = 0
  let match: RegExpExecArray | null
  while ((match = urlPattern.exec(text)) !== null) {
    const trimmed = trimTrailingPunctuation(match[0])
    if (!trimmed) continue
    if (!validTerminalUrl(trimmed)) continue
    matches.push({
      url: trimmed,
      start: match.index,
      end: match.index + trimmed.length,
    })
  }
  return matches
}

type WrappedSegment = {
  row: number // 0-based buffer row
  line: IBufferLine
  text: string
  offset: number // UTF-16 offset within joined logical line
}

function mapOffsetToPoint(segments: readonly WrappedSegment[], targetOffset: number, inclusiveEnd: boolean) {
  for (let i = 0; i < segments.length; i++) {
    const seg = segments[i]!
    const segEnd = seg.offset + seg.text.length
    const fits = inclusiveEnd ? targetOffset <= segEnd : targetOffset < segEnd
    if (!fits && i < segments.length - 1) continue

    const localTarget = Math.max(0, Math.min(seg.text.length, targetOffset - seg.offset))
    let utf16 = 0
    let lastCol = 1
    for (let col = 0; col < seg.line.length; col++) {
      const cell = seg.line.getCell(col)
      if (!cell) break
      const width = cell.getWidth()
      if (width === 0) continue
      const chars = cell.getChars() || ' '
      const next = utf16 + chars.length
      if (!inclusiveEnd && next > localTarget) {
        return { x: col + 1, y: seg.row + 1 }
      }
      if (inclusiveEnd && next >= localTarget) {
        return { x: col + width, y: seg.row + 1 }
      }
      utf16 = next
      lastCol = col + width
    }
    return { x: lastCol, y: seg.row + 1 }
  }
  const last = segments[segments.length - 1]!
  return { x: Math.max(1, last.line.length), y: last.row + 1 }
}

export function createTerminalLinkProvider(
  terminal: Terminal,
  options: {
    onOpen: (url: string) => void
    onHover?: (url: string, event: MouseEvent) => void
    onLeave?: () => void
  },
): ILinkProvider {
  return {
    provideLinks(bufferLineNumber, callback) {
      const buffer = terminal.buffer.active
      const rowIndex = bufferLineNumber - 1
      if (rowIndex < 0 || rowIndex >= buffer.length) return callback(undefined)

      // Walk backwards to the start of the wrapped logical line.
      let startRow = rowIndex
      while (startRow > 0 && buffer.getLine(startRow)?.isWrapped) {
        startRow--
        if (rowIndex - startRow >= 8) break
      }

      // Collect all contiguous wrapped rows belonging to this logical line.
      const segments: WrappedSegment[] = []
      let joined = ''
      for (let r = startRow; r < buffer.length && r - startRow < 16; r++) {
        const line = buffer.getLine(r)
        if (!line) break
        if (r > startRow && !line.isWrapped) break
        const nextWrapped = r + 1 < buffer.length && !!buffer.getLine(r + 1)?.isWrapped
        const text = line.translateToString(!nextWrapped)
        segments.push({ row: r, line, text, offset: joined.length })
        joined += text
      }
      if (!segments.length) return callback(undefined)

      const found = findTerminalLinks(joined)
      if (!found.length) return callback(undefined)

      const links: ILink[] = []
      for (const item of found) {
        const start = mapOffsetToPoint(segments, item.start, false)
        const end = mapOffsetToPoint(segments, item.end, true)
        if (end.y < bufferLineNumber || start.y > bufferLineNumber) continue
        const range: IBufferRange = { start, end }
        links.push({
          range,
          text: item.url,
          decorations: { pointerCursor: true, underline: true },
          activate(event, text) {
            if (!event.ctrlKey && !event.metaKey) return
            const valid = validTerminalUrl(text)
            if (valid) options.onOpen(valid)
          },
          hover(event, text) {
            options.onHover?.(text, event)
          },
          leave() {
            options.onLeave?.()
          },
        })
      }
      callback(links.length ? links : undefined)
    },
  }
}
