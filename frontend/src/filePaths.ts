// Preserve the caller's path and filename. Resolving symlinks belongs to the server.
export function remotePath(parent: string, name: string) {
  return (parent.endsWith('/') ? parent : parent + '/') + name
}

export function windowsPath(parent: string, name: string) {
  return (parent.endsWith('\\') ? parent : parent + '\\') + name
}

// Split an absolute SFTP path into the directory and name used by file calls.
export function splitRemotePath(full: string) {
  const slash = full.lastIndexOf('/')
  return { path: slash > 0 ? full.slice(0, slash) : '/', name: full.slice(slash + 1) }
}

export function remoteName(full: string) {
  return splitRemotePath(full).name || '/'
}
