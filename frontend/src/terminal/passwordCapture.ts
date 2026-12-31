import { looksLikeInteractiveAuthPrompt, stripTerminalAnsi } from './startup.ts'

const terminalReplyPatterns = [
  /^\x1b\[\d+;\d+R$/,
  /^\x1b\[[?>=][\d;]*c$/,
  /^\x1b\[[IO]$/,
  /^\x1b\](?:10|11|12);/,
  /^\x1b\[\??\d+(?:;\d+)*\$y$/,
  /^\x1b\[0n$/,
]

const escapeSequence = /\x1b(?:\][^\x07\x1b]*(?:\x07|\x1b\\)|\[[0-?]*[ -/]*[@-~]|O.)/g
const hostKeyPrompt = /continue connecting \(yes\/no|\(yes\/no(?:\/\[fingerprint\])?\)\?\s*$/i
const authRejection =
  /permission denied|access denied|authentication failed|too many authentication failures|connection closed|connection reset|disconnected|please try again/i
const nonLoginPassword =
  /\[sudo\]|\bsudo\b|passphrase|verification code|one-time|authenticator|\botp\b|\b2fa\b|\btoken\b|\bpin\b|new password|current password|old password|retype|confirm password/i
const maxPasswordBytes = 4096

function isAutomatedReply(text: string): boolean {
  return !!text && terminalReplyPatterns.some((pattern) => pattern.test(text))
}

export function looksLikeSshPasswordPrompt(text: string): boolean {
  const clean = stripTerminalAnsi(text).replace(/\r/g, '\n')
  const tail = clean.slice(-240).trimEnd()
  if (!tail) return false
  const line = tail.slice(tail.lastIndexOf('\n') + 1).trim()
  if (!line || nonLoginPassword.test(line)) return false
  return /'s password\s*:\s*$/i.test(line) || /^(?:.*@\S+\s+)?(?:enter\s+)?password\s*:\s*$/i.test(line)
}

export type PasswordCaptureOptions = {
  onSuccess: (password: string) => void
  settleMs?: number
  schedule?: (fn: () => void, ms: number) => ReturnType<typeof setTimeout>
  clear?: (handle: ReturnType<typeof setTimeout>) => void
}

export function createPasswordCapture(options: PasswordCaptureOptions) {
  const schedule = options.schedule ?? ((fn, ms) => setTimeout(fn, ms))
  const clear = options.clear ?? ((handle) => clearTimeout(handle))
  const settleMs = options.settleMs ?? 450

  let state: 'idle' | 'hostkey' | 'capturing' | 'verifying' | 'done' = 'idle'
  let tail = ''
  let postOutput = ''
  let buffer = ''
  let candidate = ''
  let timer: ReturnType<typeof setTimeout> | undefined

  function clearTimer() {
    if (timer !== undefined) {
      clear(timer)
      timer = undefined
    }
  }

  function wipe() {
    clearTimer()
    buffer = ''
    candidate = ''
    postOutput = ''
  }

  function armVerify() {
    clearTimer()
    timer = schedule(() => {
      timer = undefined
      if (state !== 'verifying' || !candidate) return
      const secret = candidate
      wipe()
      state = 'done'
      options.onSuccess(secret)
    }, settleMs)
  }

  function onOutput(chunk: string) {
    if (state === 'done' || !chunk) return
    const clean = stripTerminalAnsi(chunk)
    if (!clean) return

    if (state === 'verifying') {
      postOutput = (postOutput + clean).slice(-1024)
      if (looksLikeSshPasswordPrompt(postOutput)) {
        wipe()
        state = 'capturing'
        return
      }
      if (authRejection.test(postOutput)) {
        const nextTail = postOutput.slice(-512)
        wipe()
        tail = nextTail
        state = 'idle'
        return
      }
      if (looksLikeInteractiveAuthPrompt(postOutput)) {
        wipe()
        state = 'done'
        return
      }
      if (postOutput.trim()) {
        armVerify()
      }
      return
    }

    tail = (tail + clean).slice(-512)
    if (state === 'capturing') {
      if (authRejection.test(clean)) {
        wipe()
        state = 'idle'
      }
      return
    }

    if (looksLikeSshPasswordPrompt(tail)) {
      buffer = ''
      state = 'capturing'
      return
    }
    if (hostKeyPrompt.test(tail)) {
      state = 'hostkey'
    }
  }

  function onInput(text: string) {
    if (state === 'done' || !text || isAutomatedReply(text)) return
    const cleaned = text.replace(escapeSequence, '')
    if (!cleaned) return

    if (state === 'idle') {
      // User is typing directly into an already-authenticated shell (e.g. pubkey login).
      // Stop observing so later sudo/app password prompts are never captured.
      wipe()
      state = 'done'
      return
    }

    if (state === 'hostkey') {
      if (/[\r\n]/.test(cleaned)) {
        tail = ''
        state = 'idle'
      }
      return
    }

    if (state === 'verifying') {
      if (cleaned.includes('\x03') || cleaned.includes('\x04')) {
        wipe()
        state = 'done'
      }
      return
    }

    if (state !== 'capturing') return

    for (const ch of cleaned) {
      if (ch === '\r' || ch === '\n') {
        const submitted = buffer
        buffer = ''
        if (submitted && new TextEncoder().encode(submitted).length <= maxPasswordBytes) {
          candidate = submitted
          postOutput = ''
          state = 'verifying'
        }
        return
      }
      if (ch === '\x7f' || ch === '\x08') {
        const chars = Array.from(buffer)
        chars.pop()
        buffer = chars.join('')
        continue
      }
      if (ch === '\x15') {
        buffer = ''
        continue
      }
      if (ch === '\x03' || ch === '\x04') {
        wipe()
        state = 'done'
        return
      }
      const code = ch.charCodeAt(0)
      if (code < 0x20) continue
      if (buffer.length < maxPasswordBytes) buffer += ch
    }
  }

  function cancel() {
    wipe()
    state = 'done'
  }

  return { onOutput, onInput, cancel }
}
