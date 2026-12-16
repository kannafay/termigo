import type { languages } from 'monaco-editor/editor'

type Definition = Pick<languages.ILanguageExtensionPoint, 'id' | 'filenames' | 'extensions'>

export function languageFor(name: string, text: string, definitions: readonly Definition[]) {
  const file = name.toLowerCase()
  if (file.endsWith('.vue')) return 'html'
  if (/^\.env(?:\.|$)/.test(file)) return 'ini'
  if (/^(?:dockerfile|containerfile)(?:\.|$)/.test(file)) return 'dockerfile'
  if (/^\.(?:bashrc|bash_profile|bash_login|profile|zshrc|zprofile|zshenv)$|\.(?:zsh|ksh)$/.test(file))
    return 'shell'
  const match = definitions.find(
    ({ extensions, filenames }) =>
      extensions?.some((ext) => file.endsWith(ext.toLowerCase())) ||
      filenames?.some((n) => n.toLowerCase() === file),
  )
  if (match) return match.id

  // Many scripts on remote hosts have no extension. Only inspect the interpreter,
  // never run it or use the file contents to resolve a module path.
  const interpreter = text
    .slice(0, 256)
    .match(/^#![ \t]*(?:\S*\/)?(?:env[ \t]+(?:-S[ \t]+)?)?([\w.-]+)(?=\s|$)/)?.[1]
  if (!interpreter) return 'plaintext'
  if (/^(?:ba|da|z|k)?sh$/.test(interpreter)) return 'shell'
  if (/^python(?:\d+(?:\.\d+)*)?$/.test(interpreter)) return 'python'
  if (interpreter === 'node' || interpreter === 'nodejs') return 'javascript'
  if (interpreter === 'php' || interpreter === 'ruby') return interpreter
  if (interpreter === 'pwsh') return 'powershell'
  return 'plaintext'
}
