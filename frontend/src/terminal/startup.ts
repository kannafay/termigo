export const maxStartupCommandBytes = 4096

// Allow normal newlines and tabs while blocking terminal control codes and
// Unicode line separators.
const forbiddenControl = /[\x00-\x08\x0b\x0c\x0e-\x1f\x7f-\x9f\u2028\u2029]/
const ansiSequence = /\x1b(?:\][^\x07\x1b]*(?:\x07|\x1b\\)|\[[0-?]*[ -/]*[@-~]|[@-Z\\-_])/g

export function normalizeStartupCommand(text: string): string {
  const normalized = text.replace(/\r\n?/g, '\n')
  return normalized.trim() ? normalized : ''
}

export function validateStartupCommand(text: string): 'length' | 'control' | '' {
  const normalized = normalizeStartupCommand(text)
  if (!normalized) return ''
  if (new TextEncoder().encode(normalized).length > maxStartupCommandBytes) return 'length'
  if (forbiddenControl.test(normalized)) return 'control'
  return ''
}

export function prepareStartupPayload(command: string): string {
  const normalized = normalizeStartupCommand(command)
  if (!normalized) return ''
  return normalized.replace(/\n+$/, '').replace(/\n/g, '\r') + '\r'
}

export function stripTerminalAnsi(text: string): string {
  return text.replace(ansiSequence, '')
}

// Recognize interactive OpenSSH host-key and authentication prompts so startup
// commands are never injected as a password or trust confirmation.
export function looksLikeInteractiveAuthPrompt(text: string): boolean {
  const clean = stripTerminalAnsi(text).replace(/\r/g, '\n')
  const tail = clean.slice(-240).trimEnd()
  if (!tail) return false
  const line = tail.slice(tail.lastIndexOf('\n') + 1)
  return (
    /continue connecting \(yes\/no/i.test(line) ||
    /\(yes\/no(?:\/\[fingerprint\])?\)\?\s*$/i.test(line) ||
    /(?:password|passphrase[^:\n]*|verification code|one-time password|enter pin[^:\n]*)\s*:\s*$/i.test(line)
  )
}

// Recognize transient OpenSSH pre-auth output lines so the settle timer does
// not fire startup commands before the password prompt arrives on slow links.
export function looksLikeTransientPreAuthNotice(text: string): boolean {
  const clean = stripTerminalAnsi(text).replace(/\r/g, '\n')
  const tail = clean.slice(-240).trimEnd()
  if (!tail) return false
  const line = tail.slice(tail.lastIndexOf('\n') + 1).trim()
  return (
    /(?:^|\?\s*)Warning:\s+Permanently added\b/i.test(line) ||
    /(?:^|:\s*)Permission denied,\s*please try again\.?$/i.test(line) ||
    /(?:^|:\s*)Authenticated with partial success\.?$/i.test(line) ||
    /^The authenticity of host\b/i.test(line) ||
    /^(?:ED25519|ECDSA|RSA|DSA)\s+key fingerprint is\b/i.test(line) ||
    /^This key is not known by any other names\.?$/i.test(line)
  )
}

export type StartupRunnerOptions = {
  command: string
  authenticated: boolean
  send: (payload: string) => void
  settleMs?: number
  fallbackMs?: number
  schedule?: (fn: () => void, ms: number) => ReturnType<typeof setTimeout>
  clear?: (handle: ReturnType<typeof setTimeout>) => void
}

export function createStartupRunner(options: StartupRunnerOptions) {
  const payload = prepareStartupPayload(options.command)
  const schedule = options.schedule ?? ((fn, ms) => setTimeout(fn, ms))
  const clear = options.clear ?? ((handle) => clearTimeout(handle))
  const settleMs = options.settleMs ?? (options.authenticated ? 120 : 280)
  const fallbackMs = options.fallbackMs ?? 900

  let done = !payload
  let timer: ReturnType<typeof setTimeout> | undefined
  let awaitingAuthPrompt = false
  let tail = ''

  function clearTimer() {
    if (timer !== undefined) {
      clear(timer)
      timer = undefined
    }
  }

  function fire() {
    if (done) return
    done = true
    clearTimer()
    options.send(payload)
  }

  function arm(delay: number) {
    clearTimer()
    if (done) return
    timer = schedule(fire, delay)
  }

  if (!done && options.authenticated) {
    arm(fallbackMs)
  }

  function onOutput(chunk: string) {
    if (done || !chunk) return
    if (options.authenticated) {
      arm(settleMs)
      return
    }
    tail = (tail + stripTerminalAnsi(chunk)).slice(-512)
    if (looksLikeInteractiveAuthPrompt(tail)) {
      awaitingAuthPrompt = true
      clearTimer()
      return
    }
    if (looksLikeTransientPreAuthNotice(tail)) {
      awaitingAuthPrompt = true
      clearTimer()
      return
    }
    awaitingAuthPrompt = false
    arm(settleMs)
  }

  function onUserInput() {
    if (done) return
    // Typing into an OpenSSH password/trust prompt should not discard the
    // startup command intended for the shell after login succeeds.
    if (!options.authenticated && awaitingAuthPrompt) return
    done = true
    clearTimer()
  }

  function cancel() {
    done = true
    clearTimer()
  }

  return { onOutput, onUserInput, cancel }
}
