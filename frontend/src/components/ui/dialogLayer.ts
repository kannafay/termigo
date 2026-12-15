import { computed, inject, provide, shallowRef, watch, type InjectionKey } from 'vue'

// A portalled tooltip belongs to its trigger's dialog, not to the document body.
const layer: InjectionKey<symbol> = Symbol()
const stack = shallowRef<symbol[]>([])

export function useDialogLayer(open: () => boolean) {
  const id = Symbol()
  provide(layer, id)
  watch(
    open,
    (visible, _, onCleanup) => {
      if (!visible) return
      stack.value = [...stack.value, id]
      onCleanup(() => {
        stack.value = stack.value.filter((entry) => entry !== id)
      })
    },
    { immediate: true },
  )
}

export function useCoveredByDialog() {
  const owner = inject(layer, undefined)
  return computed(() => stack.value.at(-1) !== owner)
}
