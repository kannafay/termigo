package main

import (
	"crypto/sha256"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/kannafay/termigo/frontend"
	"github.com/kannafay/termigo/internal/config"
	"github.com/kannafay/termigo/internal/host"
	"github.com/kannafay/termigo/internal/session"
	"github.com/wailsapp/wails/v3/pkg/application"
)

func main() {
	portable := flag.Bool("portable", false, "将用户数据保存在程序旁的 data 目录")
	flag.Parse()
	exe, err := os.Executable()
	if err != nil {
		log.Fatal(err)
	}
	profile, err := config.Resolve(exe, *portable)
	if err != nil {
		log.Fatal(err)
	}

	hosts := host.New(profile.Directory)
	sessions := session.New(hosts, profile.Directory)
	icons, err := frontend.LoadIcons()
	if err != nil {
		log.Printf("加载应用图标失败: %v", err)
	}
	var window *application.WebviewWindow
	key := sha256.Sum256([]byte(strings.ToLower(profile.Directory)))
	app := application.New(application.Options{
		Name:        "Termigo",
		Description: "Termigo SSH Client",
		Windows:     application.WindowsOptions{WebviewUserDataPath: filepath.Join(profile.Directory, "WebView2")},
		Assets: application.AssetOptions{
			Handler:    application.AssetFileServerFS(frontend.Assets),
			Middleware: icons.Middleware,
		},
		Services: []application.Service{
			application.NewService(config.New(profile)),
			application.NewService(hosts),
			application.NewService(sessions),
		},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: fmt.Sprintf("io.github.kannafay.termigo.%x", key[:12]),
			OnSecondInstanceLaunch: func(application.SecondInstanceData) {
				if window != nil {
					window.Restore()
					window.Focus()
				}
			},
		},
		OnShutdown: sessions.Shutdown,
	})
	window = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title: "Termigo", URL: "/", Width: 1160, Height: 740, MinWidth: 780, MinHeight: 500,
		Frameless:                  true,
		BackgroundColour:           application.NewRGB(24, 26, 34),
		DefaultContextMenuDisabled: true,
	})
	if icon := icons[256]; len(icon) > 0 {
		tray := app.SystemTray.New().SetIcon(icon)
		tray.SetTooltip("Termigo")
		tray.OnClick(func() {
			if window.IsMinimised() {
				window.UnMinimise()
			}
			window.Focus()
		})
	}
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
