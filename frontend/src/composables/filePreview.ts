import type { Entry } from '../desktop'

export type PreviewKind = 'image' | 'pdf' | 'audio' | 'video'

const rasterImageExt = /\.(png|jpe?g|gif|webp|bmp|ico|avif)$/i
const previewImageExt = /\.(png|jpe?g|gif|webp|bmp|ico|avif|svg)$/i
const pdfExt = /\.pdf$/i
const audioExt = /\.(mp3|wav|ogg|flac|m4a|aac|opus)$/i
const videoExt = /\.(mp4|m4v|webm|mov)$/i

export function previewKind(name: string): PreviewKind | null {
  if (previewImageExt.test(name)) return 'image'
  if (pdfExt.test(name)) return 'pdf'
  if (audioExt.test(name)) return 'audio'
  if (videoExt.test(name)) return 'video'
  return null
}

export function isRasterImage(name: string): boolean {
  return rasterImageExt.test(name)
}

export function isPreviewableImage(name: string): boolean {
  return previewImageExt.test(name)
}

export function isSvgImage(name: string): boolean {
  return /\.svg$/i.test(name)
}

export function isPreviewableFile(name: string): boolean {
  return previewKind(name) !== null
}

// Binary previewable files (raster images, PDF, audio, video) open directly in
// the preview dialog on double-click / Enter; SVG stays editable as text too.
export function isBinaryPreviewFile(name: string): boolean {
  const kind = previewKind(name)
  return kind !== null && !isSvgImage(name)
}

export function previewableEntries(entries: readonly Entry[]): Entry[] {
  return entries.filter((entry) => entry.kind === 'file' && isPreviewableFile(entry.name))
}

export function adjacentPreviewEntry(
  entries: readonly Entry[],
  currentName: string,
  delta: -1 | 1,
): Entry | undefined {
  const list = previewableEntries(entries)
  if (list.length <= 1) return undefined
  const index = list.findIndex((entry) => entry.name === currentName)
  if (index < 0) return list[0]
  return list[(index + delta + list.length) % list.length]
}

export function decodeBase64ToBytes(base64: string): Uint8Array<ArrayBuffer> {
  const binary = atob(base64)
  const bytes = new Uint8Array(new ArrayBuffer(binary.length))
  for (let i = 0; i < binary.length; i++) {
    bytes[i] = binary.charCodeAt(i)
  }
  return bytes
}

export function createPreviewBlobUrl(base64: string, mime: string): string {
  const bytes = decodeBase64ToBytes(base64)
  return URL.createObjectURL(new Blob([bytes], { type: mime }))
}

export function formatPreviewBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes < 0) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB']
  let value = bytes
  let unit = 0
  while (value >= 1024 && unit < units.length - 1) {
    value /= 1024
    unit++
  }
  return unit === 0 ? `${Math.round(value)} B` : `${value.toFixed(value >= 100 ? 0 : 1)} ${units[unit]}`
}
