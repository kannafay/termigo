export type Snippet = { name: string; command: string }

// Shell control characters, including CR/LF, can act like keystrokes on paste.
export function validCommand(text: string) {
  return typeof text === 'string' && !!text.trim() && !/[\p{Cc}\p{Zl}\p{Zp}]/u.test(text)
}

export function validSnippet(item: Snippet) {
  return typeof item?.name === 'string' && !!item.name.trim() && validCommand(item.command)
}
