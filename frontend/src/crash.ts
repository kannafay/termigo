import type { App } from 'vue'

type Source = 'vue' | 'script' | 'promise' | 'startup'
type Report = (source: Source, kind: string, frames: string[]) => Promise<void>
const kinds = ['TypeError', 'RangeError', 'ReferenceError', 'SyntaxError', 'URIError', 'AggregateError']

// Only local bundle/source locations cross the bridge. The first stack line
// usually contains exception text, which can include SSH or editor content.
export function diagnostic(error: unknown, origin: string) {
  const frames: string[] = []
  const kind = error instanceof Error && kinds.includes(error.name) ? error.name : 'Error'
  if (error instanceof Error && typeof error.stack === 'string') {
    for (const line of error.stack.slice(0, 32768).split('\n').slice(1)) {
      const match = line.match(/^\s*at (?:.*? \()?(\S+):(\d{1,8}):(\d{1,8})\)?$/)
      if (!match) continue
      let url: URL
      try {
        url = new URL(match[1]!)
      } catch {
        continue
      }
      if (url.origin !== origin || !/^\/(src|assets)\//.test(url.pathname)) continue
      const name = url.pathname.split('/').at(-1)!
      if (!/^[\w][\w.-]{0,95}\.(vue|js|ts)$/.test(name)) continue
      frames.push(name + ':' + match[2] + ':' + match[3])
      if (frames.length === 16) break
    }
  }
  return { kind, frames }
}

export function startDiagnostics(send: Report) {
  let next = 0
  function report(source: Source, reason: unknown) {
    if (Date.now() < next) return
    next = Date.now() + 1000
    try {
      const { kind, frames } = diagnostic(reason, location.origin)
      void send(source, kind, frames).catch(() => {})
    } catch {
      // A failed bridge or a throwing Error getter must not create a loop.
    }
  }
  const script = (event: ErrorEvent) => report('script', event.error)
  const rejection = (event: PromiseRejectionEvent) => report('promise', event.reason)
  window.addEventListener('error', script)
  window.addEventListener('unhandledrejection', rejection)
  return {
    install(app: App) {
      app.config.errorHandler = (error) => report('vue', error)
    },
    startup: (reason: unknown) => report('startup', reason),
    stop() {
      window.removeEventListener('error', script)
      window.removeEventListener('unhandledrejection', rejection)
    },
  }
}
