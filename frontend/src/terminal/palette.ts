import type { ITheme } from '@xterm/xterm'
import type { Theme } from '../appearance'

// xterm needs literal colours for its renderer and decoration API. Keep ANSI
// colours independent of the UI accent, including the bright PowerShell codes.
export const ansiKeys = [
  'black', 'red', 'green', 'yellow', 'blue', 'magenta', 'cyan', 'white',
  'brightBlack', 'brightRed', 'brightGreen', 'brightYellow',
  'brightBlue', 'brightMagenta', 'brightCyan', 'brightWhite',
] as const
export const colorKeys = ['foreground', 'background', 'cursor', 'selectionBackground', ...ansiKeys] as const
export type ColorKey = (typeof colorKeys)[number]
export type ColorOverrides = Partial<Record<ColorKey, string>>
type Palette = Required<Pick<ITheme, ColorKey>> & Pick<ITheme, 'cursorAccent' | 'selectionInactiveBackground'>

const palettes: Record<Theme, Omit<Palette, 'background'>> = {
  dark: {
    foreground: '#e7e7f1',
    selectionBackground: '#8274af73',
    cursor: '#c4acff',
    blue: '#87b9ff',
    green: '#71dcb3',
    red: '#ff808c',
    yellow: '#f4c578',
    magenta: '#c3a4ff',
    cyan: '#74daec',
    // Make xterm's previously implicit defaults editable without changing them.
    black: '#2e3436',
    white: '#d3d7cf',
    brightBlack: '#555753',
    brightRed: '#ef2929',
    brightGreen: '#8ae234',
    brightYellow: '#fce94f',
    brightBlue: '#729fcf',
    brightMagenta: '#ad7fa8',
    brightCyan: '#34e2e2',
    brightWhite: '#eeeeec',
  },
  light: {
    foreground: '#242638',
    selectionBackground: '#9671ed52',
    selectionInactiveBackground: '#a794d643',
    cursor: '#6841c5',
    cursorAccent: '#ffffff',
    black: '#202238',
    red: '#b22340',
    green: '#0b704a',
    yellow: '#925700',
    blue: '#2656b6',
    magenta: '#843790',
    cyan: '#086887',
    white: '#464960',
    brightBlack: '#697088',
    brightRed: '#cf223e',
    brightGreen: '#008254',
    brightYellow: '#9f6300',
    brightBlue: '#345fe0',
    brightMagenta: '#a438aa',
    brightCyan: '#057a92',
    brightWhite: '#232537',
  },
}

export function terminalTheme(theme: Theme, background: string, colors: ColorOverrides = {}): Palette {
  const defaults = palettes[theme]
  const palette = { ...defaults, background, ...colors }
  const selection = colors.selectionBackground
  if (selection) {
    palette.selectionBackground = selection + defaults.selectionBackground.slice(7)
    if (defaults.selectionInactiveBackground)
      palette.selectionInactiveBackground = selection + defaults.selectionInactiveBackground.slice(7)
  }
  return palette
}

export const searchColors = {
  dark: {
    matchBackground: '#51436f',
    matchOverviewRuler: '#8875c4',
    activeMatchBackground: '#7554b7',
    activeMatchBorder: '#c9b9ff',
    activeMatchColorOverviewRuler: '#b79aff',
  },
  light: {
    matchBackground: '#e6dffa',
    matchOverviewRuler: '#9375d9',
    activeMatchBackground: '#d0bbff',
    activeMatchBorder: '#6841c5',
    activeMatchColorOverviewRuler: '#6841c5',
  },
}
