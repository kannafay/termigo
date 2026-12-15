import assert from 'node:assert/strict'
import { test } from 'node:test'
import { useLocalList } from '../src/composables/useLocalList.ts'

test('local lists persist independently and never publish a failed edit', () => {
  const data = new Map()
  const storage = {
    getItem: (key) => data.get(key) ?? null,
    setItem: (key, value) => data.set(key, value),
    removeItem: (key) => data.delete(key),
  }
  Object.defineProperty(globalThis, 'localStorage', { value: storage, configurable: true })
  const makeList = (key) => useLocalList(key, key, (entry) => typeof entry === 'string')
  const saved = makeList('saved')
  const other = makeList('other')
  assert.equal(saved.load(), true)
  assert.deepEqual(saved.entries.value, [])
  assert.equal(saved.save(['alpha']), true)
  assert.equal(other.save(['beta']), true)
  const reopened = makeList('saved')
  assert.equal(reopened.load(), true)
  assert.deepEqual(reopened.entries.value, ['alpha'])
  storage.setItem = () => {
    throw new Error('quota')
  }
  assert.equal(reopened.save(['lost']), false)
  assert.ok(reopened.error.value)
  assert.deepEqual(reopened.entries.value, ['alpha'])
  data.set('saved', '[false]')
  assert.equal(reopened.load(), false)
  assert.deepEqual(reopened.entries.value, [])
  assert.equal(data.get('saved'), '[false]')
  assert.equal(reopened.save([]), true)
  assert.equal(data.has('saved'), false)
  assert.equal(data.get('other'), '["beta"]')
})
