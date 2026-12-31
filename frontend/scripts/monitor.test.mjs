import assert from 'node:assert/strict'
import test from 'node:test'
import {
  formatBytePair,
  formatCompactBytes,
  formatRate,
  formatUptime,
  metricSeverity,
} from '../src/terminal/monitor.ts'

test('monitor byte, rate, uptime and severity helpers format compact metrics accurately', () => {
  assert.equal(formatCompactBytes(0), '0B')
  assert.equal(formatCompactBytes(512), '512B')
  assert.equal(formatCompactBytes(1536), '1.5K')
  assert.equal(formatCompactBytes(1024 * 1024 * 12.5), '12.5M')
  assert.equal(formatBytePair(4 * 1024 ** 3, 16 * 1024 ** 3), '4.0/16.0G')
  assert.equal(formatBytePair(0, 0), '—')
  assert.equal(formatRate(-1), '—')
  assert.equal(formatRate(2048), '2.0K/s')
  assert.equal(formatUptime(90061), '1d 1h')
  assert.equal(formatUptime(7300), '2h 1m')
  assert.equal(formatUptime(45), '1m')
  assert.equal(metricSeverity(40), 'normal')
  assert.equal(metricSeverity(75), 'warn')
  assert.equal(metricSeverity(92), 'high')
  assert.equal(formatBytePair(Number.NaN, 1024), '0.0/1.0K')
  assert.equal(metricSeverity(Number.NaN), 'normal')
})
