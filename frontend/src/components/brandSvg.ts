import { defineComponent, h, useId, type Component } from 'vue'
import rawBrandIcons from '../assets/brand-icons.json'

type BrandIconData = {
  width: number
  height: number
  body: string
  monochrome?: boolean
}

const brandIcons: Record<string, BrandIconData> = rawBrandIcons

function scopeSvgIds(body: string, uid: string): string {
  return body
    .replace(/\bid="([^"]+)"/g, `id="${uid}-$1"`)
    .replace(/\burl\(#([^)]+)\)/g, `url(#${uid}-$1)`)
    .replace(/\bhref="#([^"]+)"/g, `href="#${uid}-$1"`)
}

export function createBrandSvgIcon(
  id: string,
  fallback: Component,
  options: { namePrefix: string; className: string; defaultSize?: number },
): Component {
  const data = brandIcons[id]
  if (!data) return fallback
  const hasIds = /\bid="/.test(data.body)
  const defaultSize = options.defaultSize ?? 16
  return defineComponent({
    name: `${options.namePrefix}_${id}`,
    props: {
      size: { type: [Number, String], default: defaultSize },
    },
    setup(props) {
      const uid = hasIds ? useId().replace(/[^a-zA-Z0-9_-]/g, '') : ''
      const innerHTML = hasIds ? scopeSvgIds(data.body, uid) : data.body
      return () =>
        h('svg', {
          viewBox: `0 0 ${data.width} ${data.height}`,
          width: props.size,
          height: props.size,
          preserveAspectRatio: 'xMidYMid meet',
          fill: data.monochrome ? 'currentColor' : undefined,
          'aria-hidden': 'true',
          class: options.className,
          style: { flex: 'none', display: 'block' },
          innerHTML,
        })
    },
  })
}
