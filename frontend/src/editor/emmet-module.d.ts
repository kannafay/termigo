declare module 'emmet' {
  export interface Config {
    type: 'markup' | 'stylesheet'
    syntax: string
    snippets: Record<string, string>
    options: Record<string, unknown>
  }
  export interface UserConfig {
    type?: 'markup' | 'stylesheet'
    syntax?: string
    snippets?: Record<string, string>
    variables?: Record<string, string>
    options?: Record<string, unknown>
  }
  export interface ExtractedAbbreviation {
    abbreviation: string
    location: number
    start: number
    end: number
  }
  export interface ExtractOptions {
    type?: 'markup' | 'stylesheet'
    lookAhead?: boolean
    prefix?: string
    baseName?: string
  }
  export default function expandAbbreviation(abbr: string, config?: UserConfig | Config): string
  export function extract(line: string, pos?: number, options?: ExtractOptions): ExtractedAbbreviation | undefined
  export function resolveConfig(config?: UserConfig): Config
}
