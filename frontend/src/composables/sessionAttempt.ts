import type { Login, OpenResult, Sessions } from '../desktop'

// Cancelling a Wails promise would discard the ID of a session that just
// finished opening. Interrupt the dial separately and keep awaiting the ID.
export function beginSession(
  api: Pick<typeof Sessions, 'CancelOpen'>,
  login: Login,
  open: (request: Login) => Promise<OpenResult>,
) {
  const attempt = crypto.randomUUID()
  const result = open({ ...login, attempt })
  return {
    result,
    cancel() {
      void api.CancelOpen(attempt).catch(() => {})
    },
  }
}
