import assert from 'node:assert/strict'
import test from 'node:test'
import { hexToHsv, hexToRgb, hsvToHex, normalizeHexInput, rgbToHex } from '../src/color.ts'

test('normalizeHexInput accepts 3-digit and 6-digit hex strings with or without #', () => {
  assert.equal(normalizeHexInput('#fff'), '#ffffff')
  assert.equal(normalizeHexInput('0Ab'), '#00aabb')
  assert.equal(normalizeHexInput('  #6841C5  '), '#6841c5')
  assert.equal(normalizeHexInput('242638'), '#242638')
  assert.equal(normalizeHexInput(''), null)
  assert.equal(normalizeHexInput('#12'), null)
  assert.equal(normalizeHexInput('#12345'), null)
  assert.equal(normalizeHexInput('#12345678'), null)
  assert.equal(normalizeHexInput('#gggggg'), null)
})

test('hex <-> rgb <-> hsv conversions round-trip accurately across primaries and palette colors', () => {
  const samples = [
    '#000000',
    '#ffffff',
    '#808080',
    '#ff0000',
    '#00ff00',
    '#0000ff',
    '#ffff00',
    '#00ffff',
    '#ff00ff',
    '#6841c5',
    '#b79aff',
    '#242638',
    '#e7e7f1',
    '#b22340',
    '#0b704a',
    '#925700',
  ]
  for (const hex of samples) {
    const rgb = hexToRgb(hex)
    assert.ok(rgb, hex)
    assert.equal(rgbToHex(rgb), hex)
    assert.equal(hsvToHex(hexToHsv(hex)), hex)
  }
})

test('hsvToHex handles wrap-around hues and clamps out-of-range inputs safely', () => {
  assert.equal(hsvToHex({ h: 360, s: 1, v: 1 }), '#ff0000')
  assert.equal(hsvToHex({ h: -60, s: 1, v: 1 }), '#ff00ff')
  assert.equal(hsvToHex({ h: 120, s: 2, v: 2 }), '#00ff00')
  assert.equal(hsvToHex({ h: 240, s: -1, v: -1 }), '#000000')
})
