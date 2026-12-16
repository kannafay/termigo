// With three digits only the ordinary rwx bits change. A leading zero
// explicitly clears special bits on an entry such as a 2755 directory.
export function parsePermissions(value: string, original = '') {
  if (!/^[0-7]{3,4}$/.test(value)) return undefined
  const prefix = value.length === 3 && original.length === 4 ? original[0] : ''
  return Number.parseInt(prefix + value, 8)
}

export function togglePermission(mode: number, bit: number, original: string) {
  return (mode ^ bit).toString(8).padStart(original.length, '0')
}

export function symbolicPermissions(mode: number) {
  const execute = (bit: number, special: number, letter: string) => {
    if (mode & special) return mode & bit ? letter : letter.toUpperCase()
    return mode & bit ? 'x' : '-'
  }
  return [
    mode & 0o400 ? 'r' : '-',
    mode & 0o200 ? 'w' : '-',
    execute(0o100, 0o4000, 's'),
    mode & 0o040 ? 'r' : '-',
    mode & 0o020 ? 'w' : '-',
    execute(0o010, 0o2000, 's'),
    mode & 0o004 ? 'r' : '-',
    mode & 0o002 ? 'w' : '-',
    execute(0o001, 0o1000, 't'),
  ].join('')
}
