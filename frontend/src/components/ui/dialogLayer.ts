import { computed, inject, provide, shallowRef, watch, type Component, type ComputedRef, type InjectionKey, type Ref } from 'vue'

interface LayerContext {
  id: symbol
  depth: Ref<number>
}

export interface DialogRailHeader {
  label: string
  icon?: Component
}

// A portalled tooltip or menu belongs to its trigger's dialog layer, not to the document body.
const layer: InjectionKey<LayerContext> = Symbol()
export const dialogRailHeaderKey: InjectionKey<Ref<DialogRailHeader | null>> = Symbol()
const stack = shallowRef<symbol[]>([])

export function useDialogLayer(open: () => boolean) {
  const id = Symbol()
  // Retain the last active depth during the exit animation so closing dialogs stay above their parent.
  const depth = shallowRef(0)
  provide(layer, { id, depth })
  watch(
    open,
    (visible, _, onCleanup) => {
      if (!visible) return
      const next = [...stack.value, id]
      stack.value = next
      depth.value = next.length - 1
      onCleanup(() => {
        stack.value = stack.value.filter((entry) => entry !== id)
      })
    },
    { immediate: true },
  )
  const index = computed(() => stack.value.indexOf(id))
  watch(index, (pos) => {
    if (pos >= 0) depth.value = pos
  })
  const covered = computed(() => index.value >= 0 && index.value < stack.value.length - 1)
  return { depth, covered }
}

export function useCoveredByDialog() {
  const owner = inject(layer, undefined)
  return computed(() => stack.value.at(-1) !== owner?.id)
}

// Dialog layers occupy [20 + depth*10, 21 + depth*10]. Menus/selects sit at +5, tooltips at +6.
export function useOverlayZIndex(offset = 5): ComputedRef<number> {
  const owner = inject(layer, undefined)
  return computed(() => (owner ? 20 + owner.depth.value * 10 + offset : 10 + offset))
}
