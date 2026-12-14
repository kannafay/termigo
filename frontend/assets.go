//go:build production

// Package frontend provides the built Vue application for the desktop window.
package frontend

import "embed"

//go:embed all:dist
var Assets embed.FS

func TrayIcon() ([]byte, error) {
	return Assets.ReadFile("dist/icons/termigo-256.png")
}
