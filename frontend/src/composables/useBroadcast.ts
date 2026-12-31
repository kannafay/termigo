import { computed, inject, provide, readonly, shallowRef, type InjectionKey } from 'vue'

export type BroadcastMode = 'off' | 'tab' | 'selected'

export type BroadcastTarget = {
  id: string
  tabKey: number
  paneKey: number
  title: string
  detail: string
  ready: () => boolean
  write: (text: string) => void
  paste?: (text: string) => void
}

// Automated terminal protocol replies (CPR, DA1/DA2, DSR, focus, OSC colors, mouse reports)
// belong strictly to the originating pane and must never fan out.
const terminalReplyPatterns = [
  /^\x1b\[\d+;\d+R$/,
  /^\x1b\[[?>=][\d;]*c$/,
  /^\x1b\[[IO]$/,
  /^\x1b\](?:10|11|12);/,
  /^\x1b\[\??\d+(?:;\d+)*\$y$/,
  /^\x1b\[0n$/,
  /^\x1b\[<?\d+;\d+;\d+[Mm]$/,
  /^\x1b\[M[\s\S]{3}$/,
]

const bracketedPasteStart = '\x1b[200~'
const bracketedPasteEnd = '\x1b[201~'

export function isTerminalResponse(text: string) {
  return !!text && terminalReplyPatterns.some((pattern) => pattern.test(text))
}

export function createBroadcastController() {
  const targets = shallowRef<readonly BroadcastTarget[]>([])
  const mode = shallowRef<BroadcastMode>('off')
  const scopeTabKey = shallowRef<number | null>(null)
  const selectedIds = shallowRef<ReadonlySet<string>>(new Set())
  const dialogOpen = shallowRef(false)
  const dialogTabKey = shallowRef<number | null>(null)

  const liveTargets = computed(() => targets.value.filter((item) => item.ready()))

  const activeIds = computed<ReadonlySet<string>>(() => {
    if (mode.value === 'off') return new Set()
    if (mode.value === 'tab') {
      if (scopeTabKey.value === null) return new Set()
      return new Set(
        targets.value
          .filter((item) => item.tabKey === scopeTabKey.value && item.ready())
          .map((item) => item.id),
      )
    }
    const allowed = selectedIds.value
    return new Set(targets.value.filter((item) => allowed.has(item.id) && item.ready()).map((item) => item.id))
  })

  const activeCount = computed(() => activeIds.value.size)

  function stop() {
    mode.value = 'off'
    scopeTabKey.value = null
    selectedIds.value = new Set()
  }

  function register(target: BroadcastTarget) {
    targets.value = [...targets.value.filter((item) => item.id !== target.id), target]
    return () => unregister(target.id)
  }

  function updateTarget(id: string, patch: Partial<Pick<BroadcastTarget, 'title' | 'detail'>>) {
    targets.value = targets.value.map((item) => (item.id === id ? { ...item, ...patch } : item))
  }

  function unregister(id: string) {
    const next = targets.value.filter((item) => item.id !== id)
    if (next.length === targets.value.length) return
    targets.value = next
    if (selectedIds.value.has(id)) {
      const updated = new Set(selectedIds.value)
      updated.delete(id)
      selectedIds.value = updated
      if (mode.value === 'selected' && updated.size === 0) stop()
    }
    if (mode.value === 'tab' && scopeTabKey.value !== null) {
      const remaining = next.filter((item) => item.tabKey === scopeTabKey.value && item.ready())
      if (remaining.length < 2) stop()
    }
  }

  function setTabBroadcast(tabKey: number) {
    const tabTargets = targets.value.filter((item) => item.tabKey === tabKey && item.ready())
    if (tabTargets.length < 2) return false
    mode.value = 'tab'
    scopeTabKey.value = tabKey
    selectedIds.value = new Set()
    return true
  }

  function toggleTabBroadcast(tabKey: number) {
    if (mode.value === 'tab' && scopeTabKey.value === tabKey) {
      stop()
      return false
    }
    return setTabBroadcast(tabKey)
  }

  function setSelectedBroadcast(ids: Iterable<string>) {
    const live = new Set(targets.value.filter((item) => item.ready()).map((item) => item.id))
    const filtered = new Set<string>()
    for (const id of ids) {
      if (live.has(id)) filtered.add(id)
    }
    if (filtered.size === 0) {
      stop()
      return false
    }
    mode.value = 'selected'
    scopeTabKey.value = null
    selectedIds.value = filtered
    return true
  }

  function isTargetActive(id: string) {
    return activeIds.value.has(id)
  }

  function isTabBroadcasting(tabKey: number) {
    if (mode.value === 'off') return false
    if (mode.value === 'tab') return scopeTabKey.value === tabKey && activeIds.value.size > 0
    for (const item of targets.value) {
      if (item.tabKey === tabKey && activeIds.value.has(item.id)) return true
    }
    return false
  }

  function dispatch(senderId: string, text: string, writeOwn: () => void) {
    if (!text) return
    if (mode.value === 'off' || isTerminalResponse(text) || !activeIds.value.has(senderId)) {
      writeOwn()
      return
    }
    const isBracketedPaste =
      text.startsWith(bracketedPasteStart) &&
      text.endsWith(bracketedPasteEnd) &&
      text.length >= bracketedPasteStart.length + bracketedPasteEnd.length
    const rawPaste = isBracketedPaste
      ? text.slice(bracketedPasteStart.length, text.length - bracketedPasteEnd.length)
      : null
    const members = activeIds.value
    let deliveredOwn = false
    for (const target of targets.value) {
      if (!members.has(target.id) || !target.ready()) continue
      if (target.id === senderId) {
        deliveredOwn = true
        writeOwn()
      } else if (rawPaste !== null) {
        if (target.paste) target.paste(rawPaste)
        else target.write(rawPaste)
      } else {
        target.write(text)
      }
    }
    if (!deliveredOwn) writeOwn()
  }

  function openDialog(tabKey: number) {
    dialogTabKey.value = tabKey
    dialogOpen.value = true
  }

  function closeDialog() {
    dialogOpen.value = false
  }

  return {
    targets: readonly(targets),
    liveTargets,
    mode: readonly(mode),
    scopeTabKey: readonly(scopeTabKey),
    selectedIds: readonly(selectedIds),
    activeIds,
    activeCount,
    dialogOpen: readonly(dialogOpen),
    dialogTabKey: readonly(dialogTabKey),
    register,
    updateTarget,
    unregister,
    setTabBroadcast,
    toggleTabBroadcast,
    setSelectedBroadcast,
    stop,
    isTargetActive,
    isTabBroadcasting,
    dispatch,
    openDialog,
    closeDialog,
  }
}

export type BroadcastController = ReturnType<typeof createBroadcastController>

const broadcastKey: InjectionKey<BroadcastController> = Symbol('broadcast')

export function provideBroadcast() {
  const controller = createBroadcastController()
  provide(broadcastKey, controller)
  return controller
}

export function useBroadcastContext(): BroadcastController {
  const controller = inject(broadcastKey)
  if (!controller) throw new Error('useBroadcastContext requires provideBroadcast')
  return controller
}
