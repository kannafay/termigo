import type { Component } from 'vue'
import { Terminal } from 'lucide-vue-next'
import { shellIconId, type ShellBrandIconId } from '../terminal/shells'
import { createBrandSvgIcon } from './brandSvg'

function createOfficialShellIcon(id: ShellBrandIconId): Component {
  return createBrandSvgIcon(id, Terminal, { namePrefix: 'ShellBrandIcon', className: 'shell-icon', defaultSize: 16 })
}

export const PowerShellIcon = createOfficialShellIcon('powershell')
export const PwshIcon = PowerShellIcon
export const GitBashIcon = createOfficialShellIcon('git')
export const CmdIcon = createOfficialShellIcon('cmd')
export const WslIcon = createOfficialShellIcon('linux')
export const UbuntuIcon = createOfficialShellIcon('ubuntu')
export const DebianIcon = createOfficialShellIcon('debian')

const shellIconMap: Record<ShellBrandIconId, Component> = {
  powershell: PowerShellIcon,
  git: GitBashIcon,
  cmd: CmdIcon,
  linux: WslIcon,
  ubuntu: UbuntuIcon,
  debian: DebianIcon,
  kali: createOfficialShellIcon('kali'),
  fedora: createOfficialShellIcon('fedora'),
  archlinux: createOfficialShellIcon('archlinux'),
  opensuse: createOfficialShellIcon('opensuse'),
  almalinux: createOfficialShellIcon('almalinux'),
  rockylinux: createOfficialShellIcon('rockylinux'),
  nixos: createOfficialShellIcon('nixos'),
  redhat: createOfficialShellIcon('redhat'),
  centos: createOfficialShellIcon('centos'),
}

export function shellIcon(id?: string, name = ''): Component {
  return shellIconMap[shellIconId(id, name)]
}
