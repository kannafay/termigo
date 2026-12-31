export interface RawTabLabel {
  baseLabel: string
  discriminators?: readonly string[]
  additive?: boolean
}

export interface ResolvedTabLabel {
  label: string
  badge: string
  duplicate: boolean
}

function appendDiscriminator(prefix: string, discriminator: string): string {
  const value = discriminator.trim()
  if (!value || value === prefix || prefix.endsWith(` · ${value}`)) return prefix
  return `${prefix} · ${value}`
}

export function disambiguateTabLabels(items: readonly RawTabLabel[]): ResolvedTabLabel[] {
  const labels = items.map((item) => item.baseLabel)
  const applied = items.map(() => new Array<string>())
  const maxDepth = items.reduce((max, item) => Math.max(max, item.discriminators?.length ?? 0), 0)

  for (let level = 0; level < maxDepth; level++) {
    const groups = new Map<string, number[]>()
    for (let i = 0; i < labels.length; i++) {
      const key = labels[i]!
      const list = groups.get(key)
      if (list) list.push(i)
      else groups.set(key, [i])
    }

    for (const indices of groups.values()) {
      if (indices.length <= 1) continue
      const distinct = new Set<string>()
      for (const i of indices) {
        distinct.add((items[i]!.discriminators?.[level] ?? '').trim())
      }
      if (distinct.size <= 1) continue
      for (const i of indices) {
        const value = (items[i]!.discriminators?.[level] ?? '').trim()
        if (!value) continue
        if (items[i]!.additive) {
          // Keep the earliest scope discriminator when refining deeper path levels (e.g. scope + path).
          const head = applied[i]![0]
          const prefix = head ? appendDiscriminator(items[i]!.baseLabel, head) : items[i]!.baseLabel
          labels[i] = appendDiscriminator(prefix, value)
          if (!applied[i]!.length) applied[i]!.push(value)
        } else {
          labels[i] = appendDiscriminator(items[i]!.baseLabel, value)
        }
      }
    }
  }

  const counts = new Map<string, number>()
  for (const label of labels) {
    counts.set(label, (counts.get(label) ?? 0) + 1)
  }

  const seen = new Map<string, number>()
  return labels.map((label, i) => {
    const repeated = (counts.get(label) ?? 0) > 1
    let badge = ''
    if (repeated) {
      const next = (seen.get(label) ?? 0) + 1
      seen.set(label, next)
      badge = String(next)
    }
    return {
      label,
      badge,
      duplicate: repeated || label !== items[i]!.baseLabel,
    }
  })
}
