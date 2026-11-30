package main

import (
	"embed"
	"log/slog"
	"os"
	"os/exec"

	"ja-service-bus-ui/internal/azure"
	"ja-service-bus-ui/internal/logging"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

//go:embed all:frontend/dist
var assets embed.FS

// version is stamped at link time by the Makefile (-ldflags "-X main.version=...").
var version = "dev"

func main() {
	dir, err := azure.Dir()
	if err != nil {
		println("Error:", err.Error())
		os.Exit(1)
	}
	logPath := logging.Setup(dir)
	slog.Info("ja-service-bus-ui starting", "version", version, "log", logPath)

	app, err := NewApp(dir, logPath)
	if err != nil {
		slog.Error("startup failed", "error", err)
		os.Exit(1)
	}

	err = wails.Run(&options.App{
		Title:     "ja-service-bus-ui " + version,
		Width:     1440,
		Height:    900,
		MinWidth:  1000,
		MinHeight: 640,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 13, G: 17, B: 23, A: 1},
		OnStartup:        app.startup,
		// Releasing locks on the way out matters: anything still held would
		// otherwise stay invisible to real consumers until the broker expires
		// the lock.
		OnShutdown: app.shutdown,
		Bind: []interface{}{
			app,
		},
		Windows: &windows.Options{
			WebviewIsTransparent: false,
			WindowIsTranslucent:  false,
		},
	})

	if err != nil {
		slog.Error("wails exited", "error", err)
	}

	if app.relaunch != "" {
		slog.Info("relaunching after update", "exe", app.relaunch)
		if err := exec.Command(app.relaunch).Start(); err != nil {
			slog.Error("relaunch failed", "error", err)
		}
	}
}
