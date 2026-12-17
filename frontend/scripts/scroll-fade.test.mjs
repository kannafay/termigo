import assert from 'node:assert/strict'
import { test } from 'node:test'
import { scrollFadeSize, updateScrollFade } from '../src/composables/scrollFade.ts'

for (const axis of ['horizontal', 'vertical']) {
  test(`${axis} masks follow hidden content at both edges, including fractional offsets`, () => {
    const el = {
      clientWidth: 100,
      clientHeight: 100,
      scrollWidth: 100,
      scrollHeight: 100,
      scrollLeft: 0,
      scrollTop: 0,
      toggleAttribute(name, active) {
        this[name] = active
      },
      style: {
        setProperty(name, value) {
          this[name] = value
        },
      },
    }

    function check(extent, offset, overflow, start, end) {
      el[axis === 'horizontal' ? 'scrollWidth' : 'scrollHeight'] = extent
      el[axis === 'horizontal' ? 'scrollLeft' : 'scrollTop'] = offset
      updateScrollFade(el, axis)
      assert.equal(el['data-overflow'], overflow)
      assert.equal(el.style['--fade-start'], `${start}px`)
      assert.equal(el.style['--fade-end'], `${end}px`)
    }

    check(200, 0, true, 0, scrollFadeSize)
    check(200, 12.5, true, 12.5, scrollFadeSize)
    check(200, 50, true, scrollFadeSize, scrollFadeSize)
    check(200, 99.5, true, scrollFadeSize, 0)
    check(101, 0, false, 0, 0)
    check(100, 0, false, 0, 0)
  })
}
