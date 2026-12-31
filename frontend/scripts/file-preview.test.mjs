import test from 'node:test'
import assert from 'node:assert/strict'
import {
  adjacentPreviewEntry,
  formatPreviewBytes,
  isBinaryPreviewFile,
  isPreviewableFile,
  isPreviewableImage,
  isRasterImage,
  isSvgImage,
  previewableEntries,
  previewKind,
} from '../src/composables/filePreview.ts'

test('preview predicates classify images, svg, pdf, audio, and video cleanly', () => {
  assert.equal(isPreviewableImage('photo.JPG'), true)
  assert.equal(isPreviewableImage('diagram.svg'), true)
  assert.equal(isRasterImage('photo.JPG'), true)
  assert.equal(isRasterImage('diagram.svg'), false)
  assert.equal(isSvgImage('diagram.SVG'), true)
  assert.equal(previewKind('report.PDF'), 'pdf')
  assert.equal(previewKind('track.mp3'), 'audio')
  assert.equal(previewKind('clip.webm'), 'video')
  assert.equal(previewKind('archive.tar.gz'), null)
  assert.equal(isPreviewableFile('report.pdf'), true)
  assert.equal(isBinaryPreviewFile('report.pdf'), true)
  assert.equal(isBinaryPreviewFile('diagram.svg'), false)
})

test('adjacentPreviewEntry cycles through sibling previewable files while skipping folders and text', () => {
  const entries = [
    { name: 'assets', kind: 'directory' },
    { name: 'a.png', kind: 'file' },
    { name: 'readme.md', kind: 'file' },
    { name: 'doc.pdf', kind: 'file' },
    { name: 'clip.mp4', kind: 'file' },
    { name: 'c.svg', kind: 'file' },
  ]
  assert.deepEqual(
    previewableEntries(entries).map((e) => e.name),
    ['a.png', 'doc.pdf', 'clip.mp4', 'c.svg'],
  )
  assert.equal(adjacentPreviewEntry(entries, 'a.png', 1)?.name, 'doc.pdf')
  assert.equal(adjacentPreviewEntry(entries, 'c.svg', 1)?.name, 'a.png')
  assert.equal(adjacentPreviewEntry(entries, 'a.png', -1)?.name, 'c.svg')
})

test('formatPreviewBytes formats sizes cleanly', () => {
  assert.equal(formatPreviewBytes(512), '512 B')
  assert.equal(formatPreviewBytes(2048), '2.0 KB')
  assert.equal(formatPreviewBytes(150 * 1024), '150 KB')
  assert.equal(formatPreviewBytes(3 * 1024 * 1024), '3.0 MB')
})
