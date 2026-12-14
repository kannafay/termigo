//go:build !production

package frontend

import "os"

// Wails routes dev requests to Vite. Tests and binding generation can run
// before the first frontend build without manufacturing an empty index.html.
var Assets = os.DirFS("frontend/dist")

func TrayIcon() ([]byte, error) {
	return os.ReadFile("frontend/public/icons/termigo-256.png")
}
