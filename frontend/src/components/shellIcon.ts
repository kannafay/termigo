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
          style: { flex: 'none', display: 'block' },
        },
        children.map(([tag, attrs]) => h(tag, attrs)),
      )
    },
  })
}

// Windows PowerShell: 13x13 optical square badge centered at (8, 8).
export const PowerShellIcon = createShellIcon('PowerShellIcon', [
  ['rect', { x: 1.5, y: 1.5, width: 13, height: 13, rx: 3, fill: '#2563EB' }],
  ['path', { d: 'M4.7 5.5L8 8L4.7 10.5', stroke: '#FFFFFF', 'stroke-width': 1.65, 'stroke-linecap': 'round', 'stroke-linejoin': 'round' }],
  ['path', { d: 'M8.5 10.5H11.5', stroke: '#FFFFFF', 'stroke-width': 1.65, 'stroke-linecap': 'round' }],
])

// PowerShell 7 (pwsh): matching 13x13 dark slate badge with sky-blue prompt.
export const PwshIcon = createShellIcon('PwshIcon', [
  ['rect', { x: 1.5, y: 1.5, width: 13, height: 13, rx: 3, fill: '#1F2430', stroke: '#55607B', 'stroke-width': 0.9 }],
  ['path', { d: 'M4.7 5.5L8 8L4.7 10.5', stroke: '#60C5FF', 'stroke-width': 1.65, 'stroke-linecap': 'round', 'stroke-linejoin': 'round' }],
  ['path', { d: 'M8.5 10.5H11.5', stroke: '#60C5FF', 'stroke-width': 1.65, 'stroke-linecap': 'round' }],
])

// Git Bash: centered orange-red Git diamond with symmetric branch nodes.
export const GitBashIcon = createShellIcon('GitBashIcon', [
  ['rect', { x: 3.1, y: 3.1, width: 9.8, height: 9.8, rx: 1.8, transform: 'rotate(45 8 8)', fill: '#F05032' }],
  ['path', { d: 'M6 4.2L9.8 8M7.3 5.5V10.6', stroke: '#FFFFFF', 'stroke-width': 1.35, 'stroke-linecap': 'round' }],
  ['circle', { cx: 7.3, cy: 5.5, r: 1.2, fill: '#FFFFFF' }],
  ['circle', { cx: 7.3, cy: 10.6, r: 1.2, fill: '#FFFFFF' }],
  ['circle', { cx: 10, cy: 8.1, r: 1.2, fill: '#FFFFFF' }],
])

// WSL Ubuntu: 13.6px circle matching the optical weight of the 13x13 squares.
export const UbuntuIcon = createShellIcon('UbuntuIcon', [
  ['circle', { cx: 8, cy: 8, r: 6.8, fill: '#E95420' }],
  ['circle', { cx: 8, cy: 8, r: 3.2, stroke: '#FFFFFF', 'stroke-width': 1.35 }],
  ['circle', { cx: 4.6, cy: 8, r: 1.2, fill: '#FFFFFF' }],
  ['circle', { cx: 9.7, cy: 5.1, r: 1.2, fill: '#FFFFFF' }],
  ['circle', { cx: 9.7, cy: 10.9, r: 1.2, fill: '#FFFFFF' }],
])

// WSL Debian: matching 13.6px crimson badge.
export const DebianIcon = createShellIcon('DebianIcon', [
  ['circle', { cx: 8, cy: 8, r: 6.8, fill: '#D70A53' }],
  ['path', { d: 'M9.7 11.3C7.2 12 4.7 10.3 4.7 7.8C4.7 5.5 6.5 4.1 8.7 4.4C10.4 4.6 11.3 6 10.8 7.5C10.4 8.7 9 9.3 7.9 8.8C7.1 8.4 7.1 7.4 7.7 6.9', stroke: '#FFFFFF', 'stroke-width': 1.4, 'stroke-linecap': 'round' }],
])

// Generic WSL / Linux: matching 13.6px badge with Tux penguin.
export const WslIcon = createShellIcon('WslIcon', [
  ['circle', { cx: 8, cy: 8, r: 6.8, fill: '#2B313E' }],
  ['ellipse', { cx: 8, cy: 9.6, rx: 3.2, ry: 3.3, fill: '#FFFFFF' }],
  ['circle', { cx: 8, cy: 5.5, r: 2.2, fill: '#11141B' }],
  ['circle', { cx: 7.1, cy: 5.2, r: 0.65, fill: '#FFFFFF' }],
  ['circle', { cx: 8.9, cy: 5.2, r: 0.65, fill: '#FFFFFF' }],
  ['path', { d: 'M6.8 6.4L8 7.4L9.2 6.4Z', fill: '#F59E0B' }],
  ['ellipse', { cx: 6.3, cy: 12.9, rx: 1.4, ry: 0.75, fill: '#F59E0B' }],
  ['ellipse', { cx: 9.7, cy: 12.9, rx: 1.4, ry: 0.75, fill: '#F59E0B' }],
])

// Windows CMD: matching 13x13 console frame with classic titlebar strip.
export const CmdIcon = createShellIcon('CmdIcon', [
  ['rect', { x: 1.5, y: 1.5, width: 13, height: 13, rx: 2.5, fill: '#181B22', stroke: '#6E7485', 'stroke-width': 0.9 }],
  ['path', { d: 'M2 4.6H14', stroke: '#6E7485', 'stroke-width': 0.9 }],
  ['path', { d: 'M4.5 7.4L7.1 9.2L4.5 11', stroke: '#E5E7EB', 'stroke-width': 1.5, 'stroke-linecap': 'round', 'stroke-linejoin': 'round' }],
  ['path', { d: 'M8.2 11H11.4', stroke: '#E5E7EB', 'stroke-width': 1.5, 'stroke-linecap': 'round' }],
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
