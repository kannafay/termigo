import type { Component } from 'vue'
import { formatTarget } from '../composables/useHosts.ts'
import type { Host } from '../desktop'

export type HostPickerExtraItem = {
  id: string
  label: string
  detail: string
  icon?: Component
  searchText?: string
  data?: unknown
}

export type HostPickerExtraSection = {
  key: string
  label: string
  icon?: Component
  items: readonly HostPickerExtraItem[]
  defaultExpanded?: boolean
}

export type HostPickerItem =
  | {
      key: string
      kind: 'host'
      host: Host
      label: string
      detail: string
    }
  | {
      key: string
      kind: 'extra'
      sectionKey: string
      extra: HostPickerExtraItem
      label: string
      detail: string
    }

export type HostPickerSection = {
  key: string
  kind: 'group' | 'ungrouped' | 'extra'
  label: string
  icon?: Component
  collapsible: boolean
  folded: boolean
  items: HostPickerItem[]
}

export interface BuildPickerSectionsOptions {
  hosts: readonly Host[]
  query: string
  extraSections?: readonly HostPickerExtraSection[]
  expanded: ReadonlySet<string>
  searchCollapsed: ReadonlySet<string>
}

export function buildHostPickerSections(options: BuildPickerSectionsOptions): HostPickerSection[] {
  const { hosts, extraSections = [], expanded, searchCollapsed } = options
  const needle = options.query.trim().toLowerCase()

  const named = new Map<string, HostPickerItem[]>()
  const ungrouped: HostPickerItem[] = []

  for (const host of hosts) {
    if (
      needle &&
      ![host.name, host.group, formatTarget(host)].some((value) =>
        value.toLowerCase().includes(needle),
      )
    ) {
      continue
    }
    const item: HostPickerItem = {
      key: `host:${host.id}`,
      kind: 'host',
      host,
      label: host.name,
      detail: formatTarget(host, false),
    }
    if (host.group) {
      let bucket = named.get(host.group)
      if (!bucket) {
        bucket = []
        named.set(host.group, bucket)
      }
      bucket.push(item)
    } else {
      ungrouped.push(item)
    }
  }

  const isFolded = (key: string, defaultExpanded = false) =>
    needle ? searchCollapsed.has(key) : defaultExpanded ? searchCollapsed.has(key) : !expanded.has(key)

  const sections: HostPickerSection[] = []

  for (const [group, items] of named) {
    const key = `group:${group}`
    sections.push({
      key,
      kind: 'group',
      label: group,
      collapsible: true,
      folded: isFolded(key),
      items,
    })
  }

  if (ungrouped.length) {
    sections.push({
      key: 'ungrouped',
      kind: 'ungrouped',
      label: '',
      collapsible: false,
      folded: false,
      items: ungrouped,
    })
  }

  for (const section of extraSections) {
    const items: HostPickerItem[] = []
    for (const extra of section.items) {
      if (
        needle &&
        ![extra.label, extra.detail, section.label, extra.searchText ?? ''].some((value) =>
          value.toLowerCase().includes(needle),
        )
      ) {
        continue
      }
      items.push({
        key: `extra:${section.key}:${extra.id}`,
        kind: 'extra',
        sectionKey: section.key,
        extra,
        label: extra.label,
        detail: extra.detail,
      })
    }
    if (!items.length) continue
    const key = `extra:${section.key}`
    const defaultExpanded = !!section.defaultExpanded
    sections.push({
      key,
      kind: 'extra',
      label: section.label,
      icon: section.icon,
      collapsible: !!section.label,
      folded: section.label ? isFolded(key, defaultExpanded) : false,
      items,
    })
  }

  return sections
}

export function visibleHostPickerItems(sections: readonly HostPickerSection[]): HostPickerItem[] {
  const result: HostPickerItem[] = []
  for (const section of sections) {
    if (!section.folded) result.push(...section.items)
  }
  return result
}

export function allHostPickerItems(sections: readonly HostPickerSection[]): HostPickerItem[] {
  return sections.flatMap((section) => section.items)
}
