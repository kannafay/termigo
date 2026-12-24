import { defineComponent, h, useId, type Component } from 'vue'
import {
  Boxes,
  Cloud,
  Cpu,
  Database,
  FlaskConical,
  Globe,
  HardDrive,
  House,
  Router,
  Server,
  Shield,
  Terminal,
} from 'lucide-vue-next'
import { brandIcons } from 'virtual:brand-icons'
import { t } from '../i18n.ts'
import {
  hostBrandIconIds,
  normalizeHostColor,
  normalizeHostIcon,
  type HostBrandIconId,
  type HostColorId,
  type HostGeneralIconId,
  type HostIconId,
} from '../hosts/appearance'

function scopeSvgIds(body: string, uid: string): string {
  return body
    .replace(/\bid="([^"]+)"/g, `id="${uid}-$1"`)
    .replace(/\burl\(#([^)]+)\)/g, `url(#${uid}-$1)`)
    .replace(/\bhref="#([^"]+)"/g, `href="#${uid}-$1"`)
}

function createBrandIcon(id: HostBrandIconId): Component {
  const data = brandIcons[id]
  if (!data) return Server
  const hasIds = /\bid="/.test(data.body)
  return defineComponent({
    name: `HostBrandIcon_${id}`,
    props: {
      size: { type: [Number, String], default: 16 },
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
          class: 'host-brand-icon',
          style: { flex: 'none', display: 'block' },
          innerHTML,
        })
    },
  })
}

const generalIconMap: Record<HostGeneralIconId, Component> = {
  '': Server,
  terminal: Terminal,
  database: Database,
  cloud: Cloud,
  boxes: Boxes,
  router: Router,
  shield: Shield,
  'hard-drive': HardDrive,
  cpu: Cpu,
  flask: FlaskConical,
  globe: Globe,
  home: House,
}

const brandIconMap = Object.fromEntries(
  hostBrandIconIds.map((id) => [id, createBrandIcon(id)]),
) as Record<HostBrandIconId, Component>

const iconMap: Record<HostIconId, Component> = {
  ...generalIconMap,
  ...brandIconMap,
}

export function hostIconComponent(icon?: string): Component {
  return iconMap[normalizeHostIcon(icon)]
}

export const hostIconPresets: readonly { id: HostGeneralIconId; icon: Component; readonly label: string }[] = [
  { id: '', icon: Server, get label() { return t('服务器') } },
  { id: 'terminal', icon: Terminal, get label() { return t('终端') } },
  { id: 'database', icon: Database, get label() { return t('数据库') } },
  { id: 'cloud', icon: Cloud, get label() { return t('云主机') } },
  { id: 'boxes', icon: Boxes, get label() { return t('容器集群') } },
  { id: 'router', icon: Router, get label() { return t('路由网关') } },
  { id: 'shield', icon: Shield, get label() { return t('安全跳板') } },
  { id: 'hard-drive', icon: HardDrive, get label() { return t('存储设备') } },
  { id: 'cpu', icon: Cpu, get label() { return t('算力节点') } },
  { id: 'flask', icon: FlaskConical, get label() { return t('测试沙盒') } },
  { id: 'globe', icon: Globe, get label() { return t('网络节点') } },
  { id: 'home', icon: House, get label() { return t('家庭主机') } },
]

const brandLabels: Record<HostBrandIconId, string> = {
  linux: 'Linux',
  ubuntu: 'Ubuntu',
  debian: 'Debian',
  centos: 'CentOS',
  rockylinux: 'Rocky Linux',
  almalinux: 'AlmaLinux',
  redhat: 'Red Hat',
  fedora: 'Fedora',
  archlinux: 'Arch Linux',
  opensuse: 'openSUSE',
  nixos: 'NixOS',
  freebsd: 'FreeBSD',
  windows: 'Windows',
  macos: 'macOS',
  kali: 'Kali Linux',
  raspberrypi: 'Raspberry Pi',
  docker: 'Docker',
  kubernetes: 'Kubernetes',
}

export const hostBrandIconPresets: readonly { id: HostBrandIconId; icon: Component; label: string }[] =
  hostBrandIconIds.map((id) => ({
    id,
    icon: brandIconMap[id],
    label: brandLabels[id],
  }))

export const hostColorPresets: readonly { id: HostColorId; color: string; readonly label: string }[] = [
  { id: '', color: 'var(--accent)', get label() { return t('默认') } },
  { id: 'red', color: 'var(--host-color-red)', get label() { return t('红色') } },
  { id: 'orange', color: 'var(--host-color-orange)', get label() { return t('橙色') } },
  { id: 'green', color: 'var(--host-color-green)', get label() { return t('绿色') } },
  { id: 'cyan', color: 'var(--host-color-cyan)', get label() { return t('青色') } },
  { id: 'blue', color: 'var(--host-color-blue)', get label() { return t('蓝色') } },
  { id: 'pink', color: 'var(--host-color-pink)', get label() { return t('粉色') } },
  { id: 'gray', color: 'var(--host-color-gray)', get label() { return t('灰色') } },
]

export function currentHostColor(color?: string): HostColorId {
  return normalizeHostColor(color)
}
