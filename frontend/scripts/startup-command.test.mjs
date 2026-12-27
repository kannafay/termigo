import assert from 'node:assert/strict'
import test from 'node:test'
import {
  createStartupRunner,
  looksLikeInteractiveAuthPrompt,
  maxStartupCommandBytes,
  normalizeStartupCommand,
  prepareStartupPayload,
  validateStartupCommand,
} from '../src/terminal/startup.ts'

function fakeTimers() {
  let nextId = 1
  const pending = new Map()
  return {
    schedule(fn, ms) {
      const id = nextId++
      pending.set(id, { fn, ms })
      return id
    },
    clear(id) {
      pending.delete(id)
    },
    count() {
      return pending.size
    },
    flushAll() {
      for (const [id, entry] of [...pending]) {
        pending.delete(id)
        entry.fn()
      }
    },
  }
}

test('startup command validation and payload formatting', () => {
  assert.equal(normalizeStartupCommand('  \r\n\t '), '')
  assert.equal(validateStartupCommand('cd /srv/app\r\n\tls -la'), '')
  assert.equal(validateStartupCommand('a'.repeat(maxStartupCommandBytes + 1)), 'length')
  assert.equal(validateStartupCommand('echo \x1b[31mhi'), 'control')
  assert.equal(prepareStartupPayload('cd /srv/app\r\nls -la\n\n'), 'cd /srv/app\rls -la\r')
})

test('interactive auth prompt detection ignores ANSI codes and matches OpenSSH prompts', () => {
  assert.equal(looksLikeInteractiveAuthPrompt("ops@10.0.1.12's password: "), true)
  assert.equal(looksLikeInteractiveAuthPrompt("\x1b[33mEnter passphrase for key '/id_ed25519': \x1b[0m"), true)
  assert.equal(
    looksLikeInteractiveAuthPrompt('Are you sure you want to continue connecting (yes/no/[fingerprint])? '),
    true,
  )
  assert.equal(looksLikeInteractiveAuthPrompt('Welcome to Ubuntu\r\nops@prod:~$ '), false)
})

test('authenticated session runs startup command once after output settles or fallback fires', () => {
  const timers = fakeTimers()
  const sent = []
  const runner = createStartupRunner({
    command: 'cd /srv/app\npwd',
    authenticated: true,
    send: (payload) => sent.push(payload),
    schedule: timers.schedule,
    clear: timers.clear,
  })
  assert.equal(timers.count(), 1)
  runner.onOutput('ops@prod:~$ ')
  assert.equal(timers.count(), 1)
  timers.flushAll()
  assert.deepEqual(sent, ['cd /srv/app\rpwd\r'])
  runner.onOutput('more output')
  timers.flushAll()
  assert.equal(sent.length, 1)
})

test('native OpenSSH runner waits through fingerprint and password prompts before sending', () => {
  const timers = fakeTimers()
  const sent = []
  const runner = createStartupRunner({
    command: 'tmux a',
    authenticated: false,
    send: (payload) => sent.push(payload),
    schedule: timers.schedule,
    clear: timers.clear,
  })
  assert.equal(timers.count(), 0)
  runner.onOutput('Are you sure you want to continue connecting (yes/no/[fingerprint])? ')
  assert.equal(timers.count(), 0)
  runner.onUserInput() // typing "yes" must not cancel
  runner.onOutput("Warning: Permanently added '10.0.1.12' (ED25519) to the list of known hosts.\r\n")
  assert.equal(timers.count(), 0)
  runner.onOutput("ops@10.0.1.12's password: ")
  assert.equal(timers.count(), 0)
  runner.onUserInput() // typing password must not cancel
  runner.onOutput('Permission denied, please try again.\r\n')
  assert.equal(timers.count(), 0)
  runner.onOutput("ops@10.0.1.12's password: ")
  assert.equal(timers.count(), 0)
  runner.onUserInput()
  runner.onOutput('Last login: Thu Dec 24\r\nops@prod:~$ ')
  assert.equal(timers.count(), 1)
  timers.flushAll()
  assert.deepEqual(sent, ['tmux a\r'])
})

test('manual typing after shell is ready cancels pending startup command', () => {
  const timers = fakeTimers()
  const sent = []
  const runner = createStartupRunner({
    command: 'ls',
    authenticated: true,
    send: (payload) => sent.push(payload),
    schedule: timers.schedule,
    clear: timers.clear,
  })
  runner.onOutput('ops@prod:~$ ')
  runner.onUserInput()
  timers.flushAll()
  assert.deepEqual(sent, [])
})
