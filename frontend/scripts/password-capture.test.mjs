import assert from 'node:assert/strict'
import test from 'node:test'
import { createPasswordCapture, looksLikeSshPasswordPrompt } from '../src/terminal/passwordCapture.ts'
import {
  clearPasswordPromptDismissal,
  dismissPasswordPrompt,
  isPasswordPromptDismissed,
} from '../src/hosts/passwordPrompt.ts'

function fakeClock() {
  let nextId = 1
  const tasks = new Map()
  return {
    schedule(fn, ms) {
      const id = nextId++
      tasks.set(id, { fn, ms })
      return id
    },
    clear(id) {
      tasks.delete(id)
    },
    flush() {
      for (const [id, task] of [...tasks]) {
        tasks.delete(id)
        task.fn()
      }
    },
    pending: () => tasks.size,
  }
}

test('looksLikeSshPasswordPrompt matches SSH login prompts and rejects sudo/passphrase/OTP prompts', () => {
  assert.equal(looksLikeSshPasswordPrompt("root@104.233.234.81's password: "), true)
  assert.equal(looksLikeSshPasswordPrompt('\x1b[0mPassword: '), true)
  assert.equal(looksLikeSshPasswordPrompt("Enter passphrase for key '/home/dev/.ssh/id_ed25519': "), false)
  assert.equal(looksLikeSshPasswordPrompt('[sudo] password for root: '), false)
  assert.equal(looksLikeSshPasswordPrompt('Verification code: '), false)
  assert.equal(looksLikeSshPasswordPrompt('New password: '), false)
  assert.equal(looksLikeSshPasswordPrompt('Are you sure you want to continue connecting (yes/no)? '), false)
})

test('captures password after host-key prompt, handles backspace and paste, and fires once on login', () => {
  const clock = fakeClock()
  const saved = []
  const capture = createPasswordCapture({
    onSuccess: (secret) => saved.push(secret),
    schedule: clock.schedule,
    clear: clock.clear,
  })

  // Automated ConPTY replies before login must never abort password capture.
  capture.onInput('\x1b[?1;2c')
  capture.onOutput("The authenticity of host '104.233.234.81' can't be established.\r\nAre you sure you want to continue connecting (yes/no/[fingerprint])? ")
  capture.onInput('yes\r')
  capture.onOutput("Warning: Permanently added '104.233.234.81' to the list of known hosts.\r\nroot@104.233.234.81's password: ")

  // Type with a typo + backspace, then Ctrl+U reset, then bracketed paste + Enter.
  capture.onInput('wrong')
  capture.onInput('\x7f')
  capture.onInput('\x15')
  capture.onInput('\x1b[200~s3cr3t!#')
  capture.onInput('\x1b[201~')
  capture.onInput('\r')

  // Only blank CRLF echo must not trigger success yet.
  capture.onOutput('\r\n')
  assert.equal(clock.pending(), 0)

  capture.onOutput('Linux host 6.12.118 #1 SMP\r\nLast login: Fri Dec 25\r\nroot@host:~# ')
  assert.equal(clock.pending(), 1)
  clock.flush()
  assert.deepEqual(saved, ['s3cr3t!#'])

  // Subsequent password prompts (e.g. sudo or nested ssh) must never trigger again.
  capture.onOutput("other@box's password: ")
  capture.onInput('another\r')
  capture.onOutput('Welcome\r\n')
  clock.flush()
  assert.deepEqual(saved, ['s3cr3t!#'])
})

test('discards rejected first attempt and captures the successful retry', () => {
  const clock = fakeClock()
  const saved = []
  const capture = createPasswordCapture({
    onSuccess: (secret) => saved.push(secret),
    schedule: clock.schedule,
    clear: clock.clear,
  })

  capture.onOutput("dev@example.com's password: ")
  capture.onInput('bad-pass\r')
  capture.onOutput("\r\nPermission denied, please try again.\r\ndev@example.com's password: ")
  clock.flush()
  assert.deepEqual(saved, [])

  capture.onInput('good-pass\r')
  capture.onOutput('\r\nWelcome to Ubuntu\r\ndev@example:~$ ')
  clock.flush()
  assert.deepEqual(saved, ['good-pass'])
})

test('never triggers on pubkey login followed by sudo, OTP prompt, or abrupt disconnect', () => {
  const clock = fakeClock()
  const saved = []
  const pubkey = createPasswordCapture({
    onSuccess: (secret) => saved.push(secret),
    schedule: clock.schedule,
    clear: clock.clear,
  })
  pubkey.onOutput('Welcome to Debian\r\ndev@box:~$ ')
  pubkey.onInput('sudo -i\r')
  pubkey.onOutput('[sudo] password for dev: ')
  pubkey.onInput('sudo-pass\r')
  pubkey.onOutput('root@box:~# ')
  clock.flush()
  assert.deepEqual(saved, [])

  const otp = createPasswordCapture({
    onSuccess: (secret) => saved.push(secret),
    schedule: clock.schedule,
    clear: clock.clear,
  })
  otp.onOutput("dev@box's password: ")
  otp.onInput('first-factor\r')
  otp.onOutput('\r\nVerification code: ')
  clock.flush()
  assert.deepEqual(saved, [])

  const closed = createPasswordCapture({
    onSuccess: (secret) => saved.push(secret),
    schedule: clock.schedule,
    clear: clock.clear,
  })
  closed.onOutput("dev@box's password: ")
  closed.onInput('pass\r')
  closed.onOutput('Banner text\r\n')
  closed.cancel()
  clock.flush()
  assert.deepEqual(saved, [])
})

test('per-host password save prompt dismissal persists cleanly and clears on host deletion', () => {
  const map = new Map()
  const store = {
    getItem: (k) => map.get(k) ?? null,
    setItem: (k, v) => map.set(k, String(v)),
    removeItem: (k) => map.delete(k),
  }

  assert.equal(isPasswordPromptDismissed('h1', store), false)
  assert.equal(dismissPasswordPrompt('h1', store), true)
  assert.equal(dismissPasswordPrompt('h1', store), true)
  assert.equal(dismissPasswordPrompt('h2', store), true)
  assert.equal(isPasswordPromptDismissed('h1', store), true)
  assert.equal(isPasswordPromptDismissed('h2', store), true)
  assert.equal(isPasswordPromptDismissed('h3', store), false)

  clearPasswordPromptDismissal('h1', store)
  assert.equal(isPasswordPromptDismissed('h1', store), false)
  assert.equal(isPasswordPromptDismissed('h2', store), true)

  clearPasswordPromptDismissal('h2', store)
  assert.equal(map.has('dismissedPasswordPrompts'), false)
})

test('Ctrl+C or Ctrl+D while verifying aborts password capture', () => {
  const clock = fakeClock()
  const saved = []
  const capture = createPasswordCapture({
    onSuccess: (secret) => saved.push(secret),
    schedule: clock.schedule,
    clear: clock.clear,
  })
  capture.onOutput("dev@box's password: ")
  capture.onInput('secret123\r')
  capture.onInput('\x03')
  capture.onOutput('Welcome\r\n')
  clock.flush()
  assert.deepEqual(saved, [])
})
