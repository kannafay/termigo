export type EditableField = HTMLInputElement | HTMLTextAreaElement

const textInputTypes = new Set(['', 'text', 'search', 'url', 'tel', 'email', 'password', 'number'])
const selectionInputTypes = new Set(['', 'text', 'search', 'url', 'tel', 'password'])

export function isTextInputType(type: string) {
  return textInputTypes.has(type.toLowerCase())
}

export function supportsSelectionRange(tagName: string, type = '') {
  return tagName.toUpperCase() === 'TEXTAREA' || selectionInputTypes.has(type.toLowerCase())
}

export function findEditableField(target: EventTarget | null): EditableField | null {
  if (!(target instanceof Element)) return null
  const field = target.closest('input, textarea')
  if (!field) return null
  if (field.closest('.xterm, .monaco-editor')) return null
  if (field.tagName === 'TEXTAREA') {
    const area = field as HTMLTextAreaElement
    return area.disabled ? null : area
  }
  const input = field as HTMLInputElement
  if (input.disabled || !isTextInputType(input.type)) return null
  return input
}

export function sanitizePasteText(
  text: string,
  isTextarea: boolean,
  maxLength: number,
  currentLength: number,
  selectedLength: number,
): string {
  const normalized = isTextarea ? text.replace(/\r\n?/g, '\n') : text.replace(/[\r\n]+/g, '')
  if (maxLength < 0) return normalized
  const remaining = Math.max(0, maxLength - Math.max(0, currentLength - selectedLength))
  return normalized.slice(0, remaining)
}

export function computeMenuPosition(
  x: number,
  y: number,
  width: number,
  height: number,
  viewportWidth: number,
  viewportHeight: number,
  padding = 10,
) {
  let left = x
  let top = y
  if (left + width + padding > viewportWidth) left = Math.max(padding, x - width)
  if (top + height + padding > viewportHeight) top = Math.max(padding, y - height)
  left = Math.max(padding, Math.min(left, Math.max(padding, viewportWidth - width - padding)))
  top = Math.max(padding, Math.min(top, Math.max(padding, viewportHeight - height - padding)))
  return { left: Math.round(left), top: Math.round(top) }
}
