import { computed, inject, provide, shallowRef, type ComputedRef, type InjectionKey } from 'vue'
import {
  aggregateHostStatuses,
  type HostConnectionState,
  type HostStatusEntry,
  type HostStatusSummary,
} from '../hosts/status.ts'

export type HostStatusController = {
  statuses: ComputedRef<Record<string, HostStatusSummary>>
  report: (sourceKey: string, hostId: string, state: HostConnectionState) => void
  clear: (sourceKey: string) => void
}

const hostStatusKey: InjectionKey<HostStatusController> = Symbol('hostStatus')

export function createHostStatusController(): HostStatusController {
  const entries = shallowRef(new Map<string, HostStatusEntry>())
  const statuses = computed(() => aggregateHostStatuses(entries.value.values()))

  function report(sourceKey: string, hostId: string, state: HostConnectionState) {
    const id = hostId.trim()
    if (!id) return clear(sourceKey)
    const current = entries.value.get(sourceKey)
    if (current && current.hostId === id && current.state === state) return
    const next = new Map(entries.value)
    next.set(sourceKey, { hostId: id, state })
    entries.value = next
  }

  function clear(sourceKey: string) {
    if (!entries.value.has(sourceKey)) return
    const next = new Map(entries.value)
    next.delete(sourceKey)
    entries.value = next
  }

  return { statuses, report, clear }
}

export function provideHostStatus(): HostStatusController {
  const controller = createHostStatusController()
  provide(hostStatusKey, controller)
  return controller
}

export function useHostStatus(): HostStatusController | null {
  return inject(hostStatusKey, null)
}
