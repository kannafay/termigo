import { inject, provide, toValue, type InjectionKey, type MaybeRefOrGetter } from 'vue'
import { EditorWindows } from '../desktop'

export type WindowSessionController = {
  readonly windowId: string
  register: (sessionId: string) => void
  release: (sessionId: string) => void
}

const windowSessionKey: InjectionKey<WindowSessionController> = Symbol('windowSession')

export function provideWindowSession(windowId: MaybeRefOrGetter<string>): WindowSessionController {
  const controller: WindowSessionController = {
    get windowId() {
      return toValue(windowId)
    },
    register(sessionId: string) {
      const id = toValue(windowId)
      if (!id || !sessionId) return
      void EditorWindows.RegisterWindowSession(id, sessionId).catch(() => {})
    },
    release(sessionId: string) {
      const id = toValue(windowId)
      if (!id || !sessionId) return
      void EditorWindows.ReleaseWindowSession(id, sessionId).catch(() => {})
    },
  }
  provide(windowSessionKey, controller)
  return controller
}

export function useWindowSession(): WindowSessionController | null {
  return inject(windowSessionKey, null)
}
