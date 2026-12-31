import { defineComponent, h, useId, type Component } from 'vue'
import { File, Folder, HardDrive, Link2 } from 'lucide-vue-next'
import rawFileIcons from '../assets/file-icons.json'
import { activeTheme } from '../appearance'
import { resolveFileIconId, resolveFolderIconId } from './fileIcons'

type FileIconData = {
  left?: number
  top?: number
  width: number
  height: number
  body: string
  lightBody?: string
  lightLeft?: number
  lightTop?: number
  lightWidth?: number
  lightHeight?: number
}

const fileIcons: Record<string, FileIconData> = rawFileIcons
const componentCache = new Map<string, Component>()

function scopeSvgIds(body: string, uid: string): string {
  return body
    .replace(/\bid="([^"]+)"/g, `id="${uid}-$1"`)
    .replace(/\burl\(#([^)]+)\)/g, `url(#${uid}-$1)`)
    .replace(/\bhref="#([^"]+)"/g, `href="#${uid}-$1"`)
}

function getFileSvgIcon(id: string, fallback: Component): Component {
  const cached = componentCache.get(id)
  if (cached) return cached
  const data = fileIcons[id]
  if (!data) return fallback

  const hasDarkIds = /\bid="/.test(data.body)
  const hasLightIds = !!data.lightBody && /\bid="/.test(data.lightBody)
  const hasIds = hasDarkIds || hasLightIds

  const comp = defineComponent({
    name: `VscodeFileIcon_${id}`,
    props: {
      size: { type: [Number, String], default: 16 },
    },
    setup(props) {
      const uid = hasIds ? useId().replace(/[^a-zA-Z0-9_-]/g, '') : ''
      const darkHtml = hasDarkIds ? scopeSvgIds(data.body, `${uid}d`) : data.body
      const lightHtml = data.lightBody
        ? hasLightIds
          ? scopeSvgIds(data.lightBody, `${uid}l`)
          : data.lightBody
        : ''

      return () => {
        const useLight = !!lightHtml && activeTheme.value === 'light'
        const left = useLight ? (data.lightLeft ?? data.left ?? 0) : (data.left ?? 0)
        const top = useLight ? (data.lightTop ?? data.top ?? 0) : (data.top ?? 0)
        const width = useLight ? (data.lightWidth ?? data.width) : data.width
        const height = useLight ? (data.lightHeight ?? data.height) : data.height
        return h('svg', {
          viewBox: `${left} ${top} ${width} ${height}`,
          width: props.size,
          height: props.size,
          preserveAspectRatio: 'xMidYMid meet',
          'aria-hidden': 'true',
          class: 'vscode-file-icon',
          style: { flex: 'none', display: 'block' },
          innerHTML: useLight ? lightHtml : darkHtml,
        })
      }
    },
  })
  componentCache.set(id, comp)
  return comp
}

export function projectFileIcon(name: string): Component {
  return getFileSvgIcon(resolveFileIconId(name), File)
}

export function projectFolderIcon(name: string): Component {
  return getFileSvgIcon(resolveFolderIconId(name), Folder)
}

export function projectEntryIcon(entry: { kind: string; name: string }): Component {
  switch (entry.kind) {
    case 'directory':
      return projectFolderIcon(entry.name)
    case 'drive':
      return HardDrive
    case 'link':
      return Link2
    default:
      return projectFileIcon(entry.name)
  }
}
