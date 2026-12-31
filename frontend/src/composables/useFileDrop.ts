import { Events } from '@wailsio/runtime'
import { computed, inject, onScopeDispose, shallowRef, useId, watch } from 'vue'
import { transferKey } from './useTransfers'
import { useCoveredByDialog } from '../components/ui/dialogLayer'

const mime = 'application/x-termigo-selection'

// WebView2 resolves native paths only for Explorer drops. Cross-pane drags
// keep names in this tab, never in a payload supplied by another window.
export function useFileDrop(remote: boolean) {
  const { ready, remoteReady, dragging, run } = inject(transferKey)!
  const id = 'sftp-drop-' + useId()
  const covered = useCoveredByDialog()
  const external = computed(() => remote && remoteReady.value && !covered.value)
  const over = shallowRef<string>()

  function start(event: DragEvent, names: string[]) {
    if (!event.dataTransfer || !ready.value || !names.length) return event.preventDefault()
    event.dataTransfer.effectAllowed = 'copy'
    event.dataTransfer.setData(mime, id)
    dragging.value = { upload: !remote, names }
  }

  function dragOver(event: DragEvent) {
    const data = event.dataTransfer
    if (!data) return
    const internal = ready.value && dragging.value?.upload === remote && data.types.includes(mime)
    if (!internal && !(external.value && data.types.includes('Files'))) return
    event.preventDefault()
    data.dropEffect = 'copy'
    const folder = (event.target as Element).closest<HTMLElement>('[data-folder]')
    over.value = folder?.dataset.folder ?? ''
  }

  function leave(event: DragEvent) {
    if (!(event.currentTarget as Element).contains(event.relatedTarget as Node | null)) over.value = undefined
  }

  function drop(event: DragEvent) {
    const drag = dragging.value
    const folder = over.value
    over.value = undefined
    if (!drag || drag.upload !== remote || folder === undefined || !event.dataTransfer?.types.includes(mime))
      return
    event.preventDefault()
    dragging.value = undefined
    void run(drag.upload, drag.names, folder)
  }

  if (remote) {
    const stop = Events.On('sftp:drop', ({ data }) => {
      over.value = undefined
      if (!external.value || typeof data?.target !== 'string' || !Array.isArray(data.files)) return
      const target = document.getElementById(data.target)
      if (target?.closest('.directory-list')?.id !== id) return
      void run(true, data.files, target.dataset.folder, true)
    })
    onScopeDispose(stop)
  }
  watch(external, (ok) => {
    if (!ok) over.value = undefined
  })
  watch(dragging, (drag) => {
    if (!drag) over.value = undefined
  })

  return { id, external, dragging, over, start, dragOver, leave, drop }
}
