export type Rgb = { r: number; g: number; b: number }
export type Hsv = { h: number; s: number; v: number }

export function clamp01(value: number) {
  return Math.min(1, Math.max(0, Number.isFinite(value) ? value : 0))
}

export function normalizeHexInput(raw: string): string | null {
  const trimmed = raw.trim().replace(/^#/, '')
  if (/^[0-9a-f]{3}$/i.test(trimmed)) {
    const [r, g, b] = trimmed.toLowerCase()
    return `#${r}${r}${g}${g}${b}${b}`
  }
  if (/^[0-9a-f]{6}$/i.test(trimmed)) return `#${trimmed.toLowerCase()}`
  return null
}

export function hexToRgb(hex: string): Rgb | null {
  const normalized = normalizeHexInput(hex)
  if (!normalized) return null
  return {
    r: parseInt(normalized.slice(1, 3), 16),
    g: parseInt(normalized.slice(3, 5), 16),
    b: parseInt(normalized.slice(5, 7), 16),
  }
}

export function rgbToHex({ r, g, b }: Rgb): string {
  const channel = (value: number) =>
    Math.min(255, Math.max(0, Math.round(Number.isFinite(value) ? value : 0)))
      .toString(16)
      .padStart(2, '0')
  return `#${channel(r)}${channel(g)}${channel(b)}`
}

export function rgbToHsv({ r, g, b }: Rgb): Hsv {
  const nr = clamp01(r / 255)
  const ng = clamp01(g / 255)
  const nb = clamp01(b / 255)
  const max = Math.max(nr, ng, nb)
  const min = Math.min(nr, ng, nb)
  const delta = max - min
  let h = 0
  if (delta > 0) {
    if (max === nr) h = 60 * (((ng - nb) / delta) % 6)
    else if (max === ng) h = 60 * ((nb - nr) / delta + 2)
    else h = 60 * ((nr - ng) / delta + 4)
    if (h < 0) h += 360
  }
  return {
    h: h >= 360 ? 0 : h,
    s: max === 0 ? 0 : delta / max,
    v: max,
  }
}

export function hsvToRgb({ h, s, v }: Hsv): Rgb {
  const hue = (((Number.isFinite(h) ? h : 0) % 360) + 360) % 360
  const sat = clamp01(s)
  const val = clamp01(v)
  const c = val * sat
  const x = c * (1 - Math.abs(((hue / 60) % 2) - 1))
  const m = val - c
  let r = 0
  let g = 0
  let b = 0
  if (hue < 60) [r, g, b] = [c, x, 0]
  else if (hue < 120) [r, g, b] = [x, c, 0]
  else if (hue < 180) [r, g, b] = [0, c, x]
  else if (hue < 240) [r, g, b] = [0, x, c]
  else if (hue < 300) [r, g, b] = [x, 0, c]
  else [r, g, b] = [c, 0, x]
  return {
    r: Math.round((r + m) * 255),
    g: Math.round((g + m) * 255),
    b: Math.round((b + m) * 255),
  }
}

export function hexToHsv(hex: string): Hsv {
  const rgb = hexToRgb(hex)
  return rgb ? rgbToHsv(rgb) : { h: 0, s: 0, v: 0 }
}

export function hsvToHex(hsv: Hsv): string {
  return rgbToHex(hsvToRgb(hsv))
}
