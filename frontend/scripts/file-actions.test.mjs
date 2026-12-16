import assert from 'node:assert/strict'
import { test } from 'node:test'
import { canEdit, deleteDescription, selectionEnd } from '../src/composables/fileActions.ts'

const file = { kind: 'file', name: '报告 1.txt' }
const folder = { kind: 'directory', name: '项目.1' }

test('allow creation without a selection, restrict rename and delete to appropriate selections', () => {
  assert.ok(canEdit('file', []))
  assert.ok(canEdit('directory', []))
  assert.equal(canEdit('rename', []), false)
  assert.ok(canEdit('rename', [file]))
  assert.equal(canEdit('rename', [file, folder]), false)
  assert.ok(canEdit('delete', [file, folder]))
  assert.equal(canEdit('delete', []), false)
  assert.equal(canEdit('delete', [file, { kind: 'drive' }]), false)
  assert.equal(canEdit('rename', [{ kind: 'other' }]), false)
})

test('rename selects the filename stem but does not strip dotfiles and directory suffixes', () => {
  assert.equal(selectionEnd(file), 4)
  assert.equal(selectionEnd(folder), folder.name.length)
  assert.equal(selectionEnd({ ...file, name: '.env' }), 4)
  assert.equal(selectionEnd({ ...file, name: 'archive.tar.gz' }), 11)
})

test('permanent delete distinguishes the side, path, number of targets and recursive scope', () => {
  const local = deleteDescription({ path: 'C:\\files', items: [file] })
  assert.ok(local.includes('本地目录 C:\\files'))
  assert.ok(local.includes(file.name))
  assert.equal(local.includes('文件夹内'), false)
  const remote = deleteDescription({ session: 'active', path: '/tmp', items: [file, folder, file, file] })
  assert.match(remote, /远程目录 .*\/tmp.*永久删除.*4 项.*文件夹内的所有内容.*无法撤销/)
})
