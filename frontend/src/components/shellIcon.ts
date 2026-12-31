import type { Component } from 'vue'
import { SlidersHorizontal, Terminal } from 'lucide-vue-next'
import { t } from '../i18n.ts'
import { openSettingsSection } from '../settingsNav'
import {
  localShells,
  shellIconId,
  type ShellBrandIconId,
} from '../terminal/shells'
import type { Action } from './ui/ActionMenu.vue'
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

export function buildLocalShellMenuActions(onOpen: (shellId: string) => void): Action[] {
  const shells = localShells.value
  const items: Action[] = shells.map((shell) => ({
    label: shell.name,
    icon: shellIcon(shell.id, shell.name),
    run: () => onOpen(shell.id),
  }))
  if (shells.length > 1) {
    items.push({
      label: t('设置默认终端'),
      icon: SlidersHorizontal,
      separatorBefore: true,
      run: () => openSettingsSection('terminal', 'defaultShell'),
    })
  }
  return items
}
