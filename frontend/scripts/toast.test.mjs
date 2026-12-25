import assert from 'node:assert/strict'
import test from 'node:test'
import { createToastStore } from '../src/toast.ts'

function fakeClock() {
  let time = 1000
  let nextId = 1
  const tasks = new Map()
  return {
    now: () => time,
    advance(ms) {
      time += ms
      for (const [id, task] of [...tasks]) {
        if (task.at <= time) {
          tasks.delete(id)
          task.fn()
        }
      }
    },
    schedule(fn, ms) {
      const id = nextId++
      tasks.set(id, { fn, at: time + ms })
      return id
    },
    clear(id) {
      tasks.delete(id)
    },
  }
}

test('toast store auto-dismisses, deduplicates identical messages, and enforces stack limit', () => {
  const clock = fakeClock()
  const store = createToastStore({ max: 2, schedule: clock.schedule, clear: clock.clear, now: clock.now })

  assert.equal(store.info('   '), 0)
  const first = store.success('配置已导出', 2000)
  assert.equal(store.items.value.length, 1)

  // Duplicate refreshes timer instead of stacking a second card.
  clock.advance(1500)
  const dup = store.success('配置已导出', 2000)
  assert.equal(dup, first)
  assert.equal(store.items.value.length, 1)
  clock.advance(1000)
  assert.equal(store.items.value.length, 1)
  clock.advance(1000)
  assert.equal(store.items.value.length, 0)

  // Stack limit evicts the oldest item cleanly.
  store.info('A', 3000)
  store.warning('B', 3000)
  store.error('C', 3000)
  assert.deepEqual(
    store.items.value.map((i) => i.text),
    ['B', 'C'],
  )
})

test('pausing on hover holds a toast until mouse leaves', () => {
  const clock = fakeClock()
  const store = createToastStore({ schedule: clock.schedule, clear: clock.clear, now: clock.now })
  const id = store.error('连接失败', 2000)
  clock.advance(1000)
  store.pause(id)
  clock.advance(5000)
  assert.equal(store.items.value.length, 1)
  store.resume(id)
  clock.advance(999)
  assert.equal(store.items.value.length, 1)
  clock.advance(1)
  assert.equal(store.items.value.length, 0)
})
