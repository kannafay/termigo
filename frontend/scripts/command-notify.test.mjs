import test from 'node:test'
import assert from 'node:assert/strict'
import { createCommandNotifier, formatCommandDuration } from '../src/terminal/notify.ts'

test('formatCommandDuration formats seconds, minutes, and hours cleanly', () => {
  assert.equal(formatCommandDuration(400), '1s')
  assert.equal(formatCommandDuration(12_400), '12s')
  assert.equal(formatCommandDuration(75_000), '1m 15s')
  assert.equal(formatCommandDuration(3_720_000), '1h 02m')
})

test('createCommandNotifier notifies via OSC 133 when running in background past threshold', () => {
  let clock = 1000
  let background = true
  const events = []
  const notifier = createCommandNotifier({
    thresholdMs: 10_000,
    isEnabled: () => true,
    isBackground: () => background,
    onNotify: (ms, code) => events.push({ ms, code }),
    now: () => clock,
  })

  notifier.onOsc133('C')
  clock += 15_000
  notifier.onOsc133('D;0')
  assert.deepEqual(events, [{ ms: 15_000, code: 0 }])

  // Non-zero exit code reported cleanly.
  notifier.onOsc133('C')
  clock += 12_000
  notifier.onOsc133('D;2')
  assert.deepEqual(events, [
    { ms: 15_000, code: 0 },
    { ms: 12_000, code: 2 },
  ])

  // Foreground command does not fire notification.
  background = false
  notifier.onOsc133('C')
  clock += 20_000
  notifier.onOsc133('D;0')
  assert.equal(events.length, 2)
})

test('createCommandNotifier falls back to Enter -> output settle and cancels on Ctrl+C or alt-screen', () => {
  let clock = 0
  let nextTimerId = 1
  const timers = new Map()
  const events = []
  const notifier = createCommandNotifier({
    thresholdMs: 5_000,
    idleSettleMs: 1_500,
    isEnabled: () => true,
    isBackground: () => true,
    onNotify: (ms, code) => events.push({ ms, code }),
    now: () => clock,
    setTimer: (cb) => {
      const id = nextTimerId++
      timers.set(id, cb)
      return id
    },
    clearTimer: (id) => timers.delete(id),
  })

  notifier.onUserInput('npm run build\r', false)
  clock += 6_000
  notifier.onOutput(false)
  assert.equal(timers.size, 1)
  const [cb] = timers.values()
  timers.clear()
  cb()
  assert.deepEqual(events, [{ ms: 6_000, code: undefined }])

  // Ctrl+C cancels tracking.
  notifier.onUserInput('sleep 30\r', false)
  clock += 8_000
  notifier.onUserInput('\x03', false)
  notifier.onOutput(false)
  assert.equal(timers.size, 0)

  // Alt-screen (vim/htop) cancels tracking.
  notifier.onUserInput('htop\r', false)
  clock += 10_000
  notifier.onOutput(true)
  assert.equal(timers.size, 0)
})
