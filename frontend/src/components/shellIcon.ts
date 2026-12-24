import { defineComponent, h, type Component } from 'vue'

type IconChild = [tag: string, attrs: Record<string, string | number>]

function createShellIcon(name: string, children: IconChild[]): Component {
  return defineComponent({
    name,
    render() {
      return h(
        'svg',
        {
          viewBox: '0 0 16 16',
          width: 16,
          height: 16,
          fill: 'none',
          'aria-hidden': 'true',
          class: 'shell-icon',
          style: { flex: 'none' },
        },
        children.map(([tag, attrs]) => h(tag, attrs)),
      )
    },
  })
}

// Windows PowerShell: classic blue rounded console badge with slanted prompt.
export const PowerShellIcon = createShellIcon('PowerShellIcon', [
  ['rect', { x: 1, y: 2, width: 14, height: 12, rx: 3, fill: '#2563EB' }],
  ['path', { d: 'M4.5 5.4L8.1 8L4.5 10.6', stroke: '#FFFFFF', 'stroke-width': 1.7, 'stroke-linecap': 'round', 'stroke-linejoin': 'round' }],
  ['path', { d: 'M8.7 10.6H11.8', stroke: '#FFFFFF', 'stroke-width': 1.7, 'stroke-linecap': 'round' }],
])

// PowerShell 7 (pwsh): dark slate console badge with bright sky-blue prompt.
export const PwshIcon = createShellIcon('PwshIcon', [
  ['rect', { x: 1, y: 2, width: 14, height: 12, rx: 3, fill: '#1F2430', stroke: '#525C76', 'stroke-width': 0.9 }],
  ['path', { d: 'M4.5 5.4L8.1 8L4.5 10.6', stroke: '#60C5FF', 'stroke-width': 1.7, 'stroke-linecap': 'round', 'stroke-linejoin': 'round' }],
  ['path', { d: 'M8.7 10.6H11.8', stroke: '#60C5FF', 'stroke-width': 1.7, 'stroke-linecap': 'round' }],
])

// Git Bash: iconic orange-red Git diamond with white branch graph.
export const GitBashIcon = createShellIcon('GitBashIcon', [
  ['rect', { x: 8, y: 0.7, width: 10.3, height: 10.3, rx: 2, transform: 'rotate(45 8 0.7)', fill: '#F05032' }],
  ['path', { d: 'M6.3 3.7L9.8 7.2M7.6 5V10.6', stroke: '#FFFFFF', 'stroke-width': 1.35, 'stroke-linecap': 'round' }],
  ['circle', { cx: 7.6, cy: 5.1, r: 1.25, fill: '#FFFFFF' }],
  ['circle', { cx: 7.6, cy: 10.7, r: 1.25, fill: '#FFFFFF' }],
  ['circle', { cx: 10.2, cy: 7.6, r: 1.25, fill: '#FFFFFF' }],
])

// WSL Ubuntu: Ubuntu orange circle with crisp 3-node circle of friends.
export const UbuntuIcon = createShellIcon('UbuntuIcon', [
  ['circle', { cx: 8, cy: 8, r: 7, fill: '#E95420' }],
  ['circle', { cx: 8, cy: 8, r: 3.3, stroke: '#FFFFFF', 'stroke-width': 1.35 }],
  ['circle', { cx: 4.5, cy: 8, r: 1.25, fill: '#FFFFFF' }],
  ['circle', { cx: 9.8, cy: 5, r: 1.25, fill: '#FFFFFF' }],
  ['circle', { cx: 9.8, cy: 11, r: 1.25, fill: '#FFFFFF' }],
])

// WSL Debian: crimson badge with clean spiral swirl.
export const DebianIcon = createShellIcon('DebianIcon', [
  ['circle', { cx: 8, cy: 8, r: 7, fill: '#D70A53' }],
  ['path', { d: 'M9.8 11.4C7.2 12.1 4.6 10.4 4.6 7.8C4.6 5.4 6.5 3.9 8.7 4.2C10.5 4.4 11.4 5.9 10.9 7.5C10.5 8.8 9 9.4 7.9 8.9C7.1 8.5 7 7.4 7.7 6.9', stroke: '#FFFFFF', 'stroke-width': 1.45, 'stroke-linecap': 'round' }],
])

// Generic WSL / Linux: recognizable Tux penguin silhouette.
export const WslIcon = createShellIcon('WslIcon', [
  ['circle', { cx: 8, cy: 8, r: 7, fill: '#2B313E' }],
  ['ellipse', { cx: 8, cy: 9.7, rx: 3.3, ry: 3.4, fill: '#FFFFFF' }],
  ['circle', { cx: 8, cy: 5.5, r: 2.3, fill: '#11141B' }],
  ['circle', { cx: 7.1, cy: 5.1, r: 0.65, fill: '#FFFFFF' }],
  ['circle', { cx: 8.9, cy: 5.1, r: 0.65, fill: '#FFFFFF' }],
  ['path', { d: 'M6.8 6.4L8 7.5L9.2 6.4Z', fill: '#F59E0B' }],
  ['ellipse', { cx: 6.2, cy: 13.1, rx: 1.5, ry: 0.8, fill: '#F59E0B' }],
  ['ellipse', { cx: 9.8, cy: 13.1, rx: 1.5, ry: 0.8, fill: '#F59E0B' }],
])

// Windows CMD: classic titlebar + dark console frame with crisp prompt.
export const CmdIcon = createShellIcon('CmdIcon', [
  ['rect', { x: 1, y: 2, width: 14, height: 12, rx: 2.5, fill: '#181B22', stroke: '#6E7485', 'stroke-width': 0.9 }],
  ['path', { d: 'M1.5 4.8H14.5', stroke: '#6E7485', 'stroke-width': 0.9 }],
  ['path', { d: 'M4.4 7.3L7 9.1L4.4 10.9', stroke: '#E5E7EB', 'stroke-width': 1.5, 'stroke-linecap': 'round', 'stroke-linejoin': 'round' }],
  ['path', { d: 'M8.2 10.9H11.5', stroke: '#E5E7EB', 'stroke-width': 1.5, 'stroke-linecap': 'round' }],
])

export function shellIcon(id?: string, name = ''): Component {
  const key = (id ?? '').toLowerCase()
  const label = `${key} ${name.toLowerCase()}`
  if (key === 'pwsh') return PwshIcon
  if (key === 'powershell' || !key) return PowerShellIcon
  if (key === 'gitbash') return GitBashIcon
  if (key === 'cmd') return CmdIcon
  if (key === 'wsl' || key.startsWith('wsl:')) {
    if (label.includes('ubuntu')) return UbuntuIcon
    if (label.includes('debian')) return DebianIcon
    return WslIcon
  }
  return PowerShellIcon
}
