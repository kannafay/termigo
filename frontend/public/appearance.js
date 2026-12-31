// Run before the stylesheet and Vue module graph. The tray must be transparent
// from its first frame, even when the main window has a light background.
;(() => {
  const root = document.documentElement
  const params = new URLSearchParams(location.search)
  root.classList.toggle('tray', params.has('tray'))
  try {
    const mode = localStorage.getItem('theme')
    if (mode === 'light' || (mode === 'system' && matchMedia('(prefers-color-scheme: light)').matches)) {
      root.dataset.theme = 'light'
    }
    const accent = localStorage.getItem('accent')
    if (accent && ['blue', 'cyan', 'green', 'orange', 'rose', 'graphite'].includes(accent)) {
      root.dataset.accent = accent
    }
  } catch {
    // The stylesheet already defaults to dark purple.
  }
})()
