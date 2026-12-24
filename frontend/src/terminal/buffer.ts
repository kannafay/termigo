import type { IBufferLine } from '@xterm/xterm'

type BufferLike = {
  length: number
  getLine: (y: number) => Pick<IBufferLine, 'isWrapped' | 'translateToString'> | undefined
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
