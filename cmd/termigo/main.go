package main

import (
	"crypto/sha256"
	"flag"
	"fmt"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"

	"github.com/kannafay/termigo/frontend"
	"github.com/kannafay/termigo/internal/config"
	"github.com/kannafay/termigo/internal/crash"
	"github.com/kannafay/termigo/internal/host"
	"github.com/kannafay/termigo/internal/session"
	"github.com/kannafay/termigo/internal/update"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/updater"
)

func main() {
	// Run a swap helper before reading flags, credentials or WebView data.
	updater.HandleHelperMode()
	exe, err := os.Executable()
	if err != nil {
		log.Fatal(err)
	}
	portable := flag.Bool("portable", update.TakePortable(config.DefaultPortable(exe)), "将用户数据保存在程序旁的 data 目录")
	monitor := flag.Bool("crash-monitor", false, "读取崩溃诊断管道")
	flag.Parse()
	if err := waitForPreviousInstance(); err != nil {
		log.Fatalf("等待 Termigo 退出失败: %v", err)
	}
	devRunner := os.Getenv("TERMIGO_DEV_RUNNER") == "1"
	os.Unsetenv("TERMIGO_DEV_RUNNER")
	update.FinishSwap(exe)
	profile, err := config.Resolve(exe, *portable)
	if err != nil {
		log.Fatal(err)
	}

	logs := crash.New(profile.Directory, profile.Version)
	if *monitor {
		crash.Monitor(logs, os.Stdin)
		return
	}
	if err := crash.Watch(exe, profile.Portable); err != nil {
		log.Print("无法启动崩溃日志监视器")
	}

	hosts := host.New(profile.Directory)
	hosts.EnableAutoVault()
	hosts.EnablePlaintextDefault()
	sessions := session.New(hosts, profile.Directory)
	icons, err := frontend.LoadIcons()
	if err != nil {
		log.Printf("加载应用图标失败: %v", err)
	}
	var window *application.WebviewWindow
	var editors *session.EditorWindows
	var flushWindow func()
	chooseBackup := func() (string, error) {
		return application.Get().Dialog.SaveFile().AttachToWindow(window).
			SetFilename("termigo.json").AddFilter("Termigo JSON", "*.json").PromptForSingleSelection()
	}
	cfg := config.New(profile, chooseBackup)
	cfg.SetProxyPasswordEncryption(hosts.IsCredentialEncryptionEnabled())
	hosts.SetOnEncryptionChange(cfg.ConvertProxyPasswordEncryption)
	sessions.SetProxyResolver(cfg.ResolveSSHProxy)
	sessions.SetProxyNodeDialer(cfg.DialProxyNode)
	key := sha256.Sum256([]byte(strings.ToLower(profile.Directory)))
	app := application.New(application.Options{
		Name:        "Termigo",
		Description: "Termigo SSH Client",
		LogLevel:    slog.LevelWarn, // Debug RPC traces may contain form arguments.
		Flags: map[string]any{
			"system.resizeHandleWidth":  4,
			"system.resizeHandleHeight": 4,
			"resizeCornerExtra":         4,
		},
		PanicHandler: func(details *application.PanicDetails) {
			crash.Wails(logs, details.StackTrace)
		},
		Windows: application.WindowsOptions{WebviewUserDataPath: filepath.Join(profile.Directory, "WebView2")},
		Assets: application.AssetOptions{
			Handler:    application.AssetFileServerFS(frontend.Assets),
			Middleware: icons.Middleware,
		},
		Services: []application.Service{
			application.NewService(cfg),
			application.NewService(logs),
			application.NewService(hosts),
			application.NewService(sessions),
		},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: fmt.Sprintf("io.github.kannafay.termigo.%x", key[:12]),
			OnSecondInstanceLaunch: func(application.SecondInstanceData) {
				showWindow(window)
			},
		},
		OnShutdown: func() {
			if editors != nil {
				editors.CloseAll()
			}
			if flushWindow != nil {
				flushWindow()
			}
			hosts.LockVault()
			sessions.Shutdown()
			cfg.ShutdownProxyNodes()
		},
	})
	var restarting atomic.Bool
	app.RegisterService(application.NewService(update.New(app.Updater, profile.Version, profile.Portable, &restarting, cfg.AppTransport())))
	if !profile.Portable && profile.Version != "dev" {
		config.SyncInstalledVersion(exe)
	}
	window = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:                      "Termigo",
		URL:                        "/",
		Width:                      config.DefaultWindowWidth,
		Height:                     config.DefaultWindowHeight,
		MinWidth:                   config.MinWindowWidth,
		MinHeight:                  config.MinWindowHeight,
		Hidden:                     true,
		Frameless:                  true,
		Windows:                    application.WindowsWindow{NonClientRegionSupport: true},
		BackgroundColour:           application.NewRGB(23, 23, 25),
		DefaultContextMenuDisabled: true,
		EnableFileDrop:             true,
	})
	flushWindow = attachWindowState(app, window, cfg)
	sessions.SetLogPicker(func(defaultName string, english bool) (string, error) {
		filter := "日志文件"
		if english {
			filter = "Log files"
		}
		return application.Get().Dialog.SaveFile().AttachToWindow(window).
			SetFilename(defaultName).AddFilter(filter, "*.log;*.txt").PromptForSingleSelection()
	})
	hosts.SetSSHConfigPicker(func(english bool) (string, error) {
		title, filter := "选择 SSH 配置文件", "所有文件"
		if english {
			title, filter = "Choose SSH config file", "All files"
		}
		dialog := application.Get().Dialog.OpenFile().AttachToWindow(window).
			SetTitle(title).CanChooseFiles(true).CanChooseDirectories(false).
			AddFilter(filter, "*")
		if home, err := os.UserHomeDir(); err == nil {
			sshDir := filepath.Join(home, ".ssh")
			if info, err := os.Stat(sshDir); err == nil && info.IsDir() {
				dialog.SetDirectory(sshDir)
			}
		}
		return dialog.PromptForSingleSelection()
	})
	app.RegisterService(application.NewService(newOpener(window)))
	sessions.SetLocalFileChanged(func(watchID, dir, name string) {
		app.Event.Emit("local-file:changed", map[string]any{
			"watchId": watchID,
			"path":    dir,
			"name":    name,
		})
	})
	editors = configureEditorWindows(app, window, sessions)
	app.RegisterService(application.NewService(editors))
	window.OnWindowEvent(events.Common.WindowFilesDropped, func(event *application.WindowEvent) {
		target := event.Context().DropTargetDetails()
		if target != nil && strings.HasPrefix(target.ElementID, "sftp-drop-") {
			window.EmitEvent("sftp:drop", map[string]any{
				"target": target.ElementID,
				"files":  event.Context().DroppedFiles(),
			})
		}
	})
	configureTray(app, window, icons[256])
	app.Event.On("app:restart", func(event *application.CustomEvent) {
		if event.Sender != window.Name() || !restarting.CompareAndSwap(false, true) {
			return
		}
		if !devRunner {
			if err := startReplacement(exe, restartArgs(profile.Portable, flag.Args())); err != nil {
				restarting.Store(false)
				showWindow(window)
				app.Dialog.Error().SetTitle("无法重启 Termigo").SetMessage(err.Error()).Show()
				return
			}
		}
		if editors != nil {
			editors.CloseAll()
		}
		app.Quit()
	})
	if err := app.Run(); err != nil {
		crash.Startup(logs)
		log.Fatal(err)
	}
	if restarting.Load() && devRunner {
		// The dev runner owns Vite and must keep it alive between instances.
		os.Exit(75)
	}
}

func showWindow(window *application.WebviewWindow) {
	if window == nil {
		return
	}
	applyFramelessFrame(window)
	window.Show()
	if window.IsMinimised() {
		window.UnMinimise()
	}
	window.Focus()
}
