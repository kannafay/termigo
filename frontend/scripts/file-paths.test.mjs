import assert from 'node:assert/strict'
import { test } from 'node:test'
import { remoteName, remotePath, splitRemotePath, windowsPath } from '../src/filePaths.ts'

test('compose and split absolute SFTP paths without changing file names', () => {
  for (const [path, name] of [['/', 'foo.txt'], ['/中文 目录', 'file #%?.go'], ['/a/b', '.env']]) {
    const full = remotePath(path, name)
    assert.deepEqual(splitRemotePath(full), { path, name })
    assert.equal(remoteName(full), name)
  }
  assert.equal(remoteName('/'), '/')
  assert.equal(remotePath('/', 'src/main.go'), '/src/main.go')
  assert.equal(remotePath('/repo/', 'src'), '/repo/src')
  assert.equal(windowsPath('D:\\', 'test'), 'D:\\test')
  assert.equal(windowsPath('\\\\server\\share', 'test'), '\\\\server\\share\\test')
})
