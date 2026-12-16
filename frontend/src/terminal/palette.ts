import type { ITheme } from '@xterm/xterm'
import type { Theme } from '../appearance'

// xterm needs literal colours for its renderer and decoration API. Keep ANSI
// colours independent of the UI accent, including the bright PowerShell codes.
const palettes: Record<Theme, ITheme> = {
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

export function terminalTheme(theme: Theme, background: string): ITheme {
  return { ...palettes[theme], background }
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
