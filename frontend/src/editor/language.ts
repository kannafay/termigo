import type { languages } from 'monaco-editor/editor'

type Definition = Pick<languages.ILanguageExtensionPoint, 'id' | 'filenames' | 'extensions'>

export const editorLanguageOptions = [
  { value: 'plaintext', label: 'Plain Text' },
  { value: 'shell', label: 'Shell' },
  { value: 'ini', label: 'INI / Conf' },
  { value: 'json', label: 'JSON' },
  { value: 'yaml', label: 'YAML' },
  { value: 'markdown', label: 'Markdown' },
  { value: 'dockerfile', label: 'Dockerfile' },
  { value: 'go', label: 'Go' },
  { value: 'python', label: 'Python' },
  { value: 'javascript', label: 'JavaScript' },
  { value: 'typescript', label: 'TypeScript' },
  { value: 'html', label: 'HTML / Vue' },
  { value: 'css', label: 'CSS' },
  { value: 'scss', label: 'SCSS' },
  { value: 'less', label: 'Less' },
  { value: 'sql', label: 'SQL' },
  { value: 'xml', label: 'XML' },
  { value: 'php', label: 'PHP' },
  { value: 'rust', label: 'Rust' },
  { value: 'cpp', label: 'C / C++' },
  { value: 'java', label: 'Java' },
  { value: 'csharp', label: 'C#' },
  { value: 'lua', label: 'Lua' },
  { value: 'ruby', label: 'Ruby' },
  { value: 'powershell', label: 'PowerShell' },
  { value: 'bat', label: 'Batch' },
  { value: 'hcl', label: 'HCL' },
] as const

export function languageLabel(id: string): string {
  return editorLanguageOptions.find((item) => item.value === id)?.label ?? id
}

export function languageFor(name: string, text: string, definitions: readonly Definition[]) {
  const file = name.toLowerCase()
  if (file.endsWith('.vue') || file.endsWith('.svelte')) return 'html'
  if (
    /^\.(?:bashrc|bash_profile|bash_login|bash_logout|bash_aliases|bash_history|profile|zshrc|zprofile|zshenv|zsh_history|kshrc|cshrc)$/.test(
      file,
    ) ||
    /\.(?:zsh|ksh|bash)$/.test(file) ||
    /^(?:sshd_config|ssh_config|crontab|hosts|fstab|caddyfile|makefile|gnumakefile)$/.test(file)
  ) {
    return 'shell'
  }
  if (
    /^\.env(?:\.|$)/.test(file) ||
    /^\.(?:gitconfig|npmrc|yarnrc|editorconfig|inputrc|htaccess|my\.cnf|pgpass)$/.test(file) ||
    /\.(?:conf|cfg|cnf|toml|properties|service|timer|socket|target|mount|path|slice|network|netdev|link)$/.test(file)
  ) {
    return 'ini'
  }
  if (/^\.(?:eslintrc|prettierrc|babelrc)$|\.(?:jsonc|jsonl|geojson)$/.test(file)) return 'json'
  if (/^(?:docker-)?compose(?:\.[^.]+)?\.ya?ml$|^\.yamllint$/.test(file)) return 'yaml'
  if (/^(?:dockerfile|containerfile)(?:\.|$)/.test(file)) return 'dockerfile'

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
