import assert from 'node:assert/strict'
import { test } from 'node:test'
import { inProject, remoteName, remotePath, splitRemotePath, windowsPath } from '../src/filePaths.ts'
import { projectSource } from '../src/editor/tool.ts'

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

test('directory navigation allows the root while editor tools require a child file', () => {
  for (const root of ['/', '/app']) {
    assert.equal(inProject(root, root), true)
    assert.equal(projectSource(root, root), undefined)
    const valid = remotePath(root, 'src/a.go')
    assert.equal(projectSource(root, valid), valid)
    for (const part of ['../a', 'src/../file', 'src/..']) {
      const invalid = remotePath(root, part)
      assert.equal(inProject(root, invalid), false)
      assert.equal(projectSource(root, invalid), undefined)
    }
    for (const part of ['src/.', 'src//file', 'src/', 'src/\n', 'src/\0']) {
      assert.equal(projectSource(root, remotePath(root, part)), undefined)
    }
  }
  assert.equal(inProject('/app', '/app-old/file'), false)
  assert.equal(inProject('/', 'relative'), false)
})
