import { File, FileCode2, FileJson, FileText } from 'lucide-vue-next'

export function projectFileIcon(name: string) {
  if (/\.jsonc?$/i.test(name)) return FileJson
  if (/\.(md|txt|log)$/i.test(name)) return FileText
  if (/\.(vue|[cm]?[jt]sx?|html|css|go|py|rs|php|sh|java)$/i.test(name)) return FileCode2
  return File
}
