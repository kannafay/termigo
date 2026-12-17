import assert from 'node:assert/strict'
import test from 'node:test'
import { computed } from 'vue'
import { english } from '../src/en.ts'
import { parseTarget } from '../src/composables/useHosts.ts'
import { message, rawMessage, useErrorMessage } from '../src/errors.ts'
import { readConfig } from '../src/configuration.ts'
import { language, startLanguage, t } from '../src/i18n.ts'
import { commands, shortcutHint } from '../src/shortcuts.ts'

test('English messages use all original placeholders and no unresolved labels', () => {
  const slots = (s) => [...s.matchAll(/\{(\d+)\}/g)].map((m) => m[1]).sort()
  for (const [key, text] of Object.entries(english)) {
    assert.ok(text.trim(), key)
    assert.doesNotMatch(text, /\p{Script=Han}|\$\{/u, key)
    assert.deepEqual(slots(text), slots(key), key)
  }
})

test('language is reactive across settings, shortcuts and storage changes from other windows', (ctx) => {
  const store = new Map([['language', 'unknown']])
  const events = new EventTarget()
  globalThis.window = Object.assign(events, {
    localStorage: { getItem: (k) => store.get(k), setItem: (k, v) => store.set(k, v) },
  })
  globalThis.document = { documentElement: {} }
  const stop = startLanguage()
  ctx.after(() => {
    stop()
    language.value = 'zh-CN'
    delete globalThis.window
    delete globalThis.document
  })
  const hint = computed(() => shortcutHint('quick'))
  assert.equal(document.documentElement.lang, 'zh-CN')
  assert.match(hint.value, /快速连接/)
  language.value = 'en'
  assert.equal(store.get('language'), 'en')
  assert.equal(document.documentElement.lang, 'en')
  assert.equal(commands.newHost.label, 'New host')
  assert.match(hint.value, /Quick connect/)
  assert.equal(t('删除「{0}」？', '删除 {1} $&'), 'Delete “删除 {1} $&”?')
  store.clear()
  events.dispatchEvent(Object.assign(new Event('storage'), { key: null }))
  assert.equal(commands.newHost.label, '新建主机')
  assert.equal(document.documentElement.lang, 'zh-CN')
  store.set('language', 'en')
  events.dispatchEvent(Object.assign(new Event('storage'), { key: 'language' }))
  assert.equal(language.value, 'en')
  stop()
  store.clear()
  events.dispatchEvent(Object.assign(new Event('storage'), { key: 'language' }))
  assert.equal(language.value, 'en')
})

test('translate known errors, preserve file names, wrapped details and unknown diagnostics', (ctx) => {
  const denied = Error('没有权限执行此操作')
  assert.equal(message(denied), denied.message)
  language.value = 'en'
  ctx.after(() => { language.value = 'zh-CN' })
  assert.equal(message(denied), 'Permission denied.')
  assert.equal(message('传输「会话已关闭」失败，没有权限执行此操作'), 'Cannot transfer “会话已关闭”: Permission denied.')
  assert.equal(message('第 3 条转发规则的监听端口 443 已被使用'), 'Port 443 in forwarding rule 3 is already in use.')
  assert.match(message('无法监听远程端口 8000，请检查端口占用和转发权限'), /remote port 8000/)
  assert.equal(message('工具输出: 未知错误'), '工具输出: 未知错误')
})

test('a settings error raised in English can switch back without parsing the backup again', (ctx) => {
  ctx.after(() => { language.value = 'zh-CN' })
  const issue = useErrorMessage()
  language.value = 'en'
  assert.throws(() => readConfig('{'), (error) => {
    issue.value = error
    return error instanceof Error
  })
  assert.equal(issue.value, 'Could not parse JSON file')
  language.value = 'zh-CN'
  assert.equal(issue.value, '无法解析 JSON 文件')
  issue.value = Error('server: 删除 {1} $&')
  language.value = 'en'
  assert.equal(issue.value, 'server: 删除 {1} $&')
  issue.value = ''
  assert.equal(issue.value, '')
})

test('an existing address error follows language changes without resubmitting', (ctx) => {
  ctx.after(() => { language.value = 'zh-CN' })
  for (const [target, zh, en] of [
    ['not a host', '请使用 用户名@主机地址 或 用户名@主机地址:端口', 'Use user@host or user@host:port'],
    ['user@host:0', '端口须在 1 到 65535 之间', 'Port must be between 1 and 65535'],
    ['user@bad..host', '请输入有效的 IP 地址或主机名', 'Enter a valid IP address or host name'],
  ]) {
    language.value = 'en'
    let reason
    assert.throws(() => parseTarget(target), (error) => {
      reason = rawMessage(error)
      return error instanceof Error
    })
    const text = computed(() => message(reason))
    assert.equal(text.value, en)
    language.value = 'zh-CN'
    assert.equal(text.value, zh)
    language.value = 'en'
    assert.equal(text.value, en)
  }
})
