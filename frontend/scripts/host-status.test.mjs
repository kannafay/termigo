import assert from 'node:assert/strict'
import test from 'node:test'
import { aggregateHostStatuses } from '../src/hosts/status.ts'
import { createHostStatusController } from '../src/composables/useHostStatus.ts'

test('aggregateHostStatuses prioritizes connected sessions and tracks counts per host', () => {
  assert.deepEqual(aggregateHostStatuses([]), {})
  assert.deepEqual(
    aggregateHostStatuses([
      { hostId: 'h1', state: 'connecting' },
      { hostId: 'h1', state: 'connected' },
      { hostId: 'h1', state: 'connected' },
      { hostId: 'h2', state: 'connecting' },
      { hostId: ' ', state: 'connected' },
    ]),
    {
      h1: { state: 'connected', count: 2 },
      h2: { state: 'connecting', count: 1 },
    },
  )
})

test('host status controller tracks multiple panes/tabs per host and clears cleanly on close', () => {
  const controller = createHostStatusController()
  assert.deepEqual(controller.statuses.value, {})

  controller.report('terminal:1:0', 'h1', 'connecting')
  assert.deepEqual(controller.statuses.value, { h1: { state: 'connecting', count: 1 } })

  controller.report('terminal:1:0', 'h1', 'connected')
  controller.report('sftp:1', 'h1', 'connected')
  assert.deepEqual(controller.statuses.value, { h1: { state: 'connected', count: 2 } })

  controller.clear('terminal:1:0')
  assert.deepEqual(controller.statuses.value, { h1: { state: 'connected', count: 1 } })

  controller.clear('sftp:1')
  assert.deepEqual(controller.statuses.value, {})
})
