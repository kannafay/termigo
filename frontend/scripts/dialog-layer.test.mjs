import assert from 'node:assert/strict'
import { test } from 'node:test'
import { effectScope, nextTick, shallowRef } from 'vue'
import { useCoveredByDialog, useDialogLayer, useOverlayZIndex } from '../src/components/ui/dialogLayer.ts'

test('multi-level dialog stack tracks depth, covered state, and preserves z-order during close', async () => {
  const scope = effectScope()
  const open1 = shallowRef(false)
  const open2 = shallowRef(false)
  const open3 = shallowRef(false)

  let layer1, layer2, layer3, rootCovered, rootOverlayZ

  scope.run(() => {
    rootCovered = useCoveredByDialog()
    rootOverlayZ = useOverlayZIndex(5)
    layer1 = useDialogLayer(() => open1.value)
    layer2 = useDialogLayer(() => open2.value)
    layer3 = useDialogLayer(() => open3.value)
  })

  assert.equal(rootCovered.value, false)
  assert.equal(rootOverlayZ.value, 15)
  assert.equal(layer1.depth.value, 0)
  assert.equal(layer1.covered.value, false)

  open1.value = true
  await nextTick()
  assert.equal(rootCovered.value, true)
  assert.equal(layer1.depth.value, 0)
  assert.equal(layer1.covered.value, false)

  open2.value = true
  await nextTick()
  assert.equal(layer1.depth.value, 0)
  assert.equal(layer1.covered.value, true)
  assert.equal(layer2.depth.value, 1)
  assert.equal(layer2.covered.value, false)

  open3.value = true
  await nextTick()
  assert.equal(layer1.covered.value, true)
  assert.equal(layer2.covered.value, true)
  assert.equal(layer3.depth.value, 2)
  assert.equal(layer3.covered.value, false)

  // Closing the top dialog keeps its last depth so its exit animation stays above layer2.
  open3.value = false
  await nextTick()
  assert.equal(layer3.depth.value, 2)
  assert.equal(layer2.covered.value, false)
  assert.equal(layer1.covered.value, true)

  open2.value = false
  await nextTick()
  assert.equal(layer2.depth.value, 1)
  assert.equal(layer1.covered.value, false)

  open1.value = false
  await nextTick()
  assert.equal(rootCovered.value, false)

  scope.stop()
})
