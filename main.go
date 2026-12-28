// DBNyawit is a lightweight desktop client for MySQL, MariaDB and SQL Server.
package main

import (
	"context"
	"embed"
	"fmt"
	"os"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/logger"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
	"github.com/wailsapp/wails/v2/pkg/options/windows"

	"dbnyawit/internal/app"
	"dbnyawit/internal/domain"
	"dbnyawit/internal/workspace"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed build/appicon.png
var icon []byte

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, app.Name+":", err)
		os.Exit(1)
	}
}

func run() error {
	dir, err := app.DataDir()
	if err != nil {
		return err
	}
	h := newHost()
	a, err := app.New(dir, h, nil)
	if err != nil {
		return err
	}
	size := workspace.Defaults()
	if b, err := a.Boot(); err == nil {
		size = b.Settings
	}
	state := options.Normal
	if size.Maximised {
		state = options.Maximised
	}
	return wails.Run(&options.App{
		Title: app.Name, Width: size.WindowWidth, Height: size.WindowHeight, MinWidth: 1024, MinHeight: 700, WindowStartState: state,
		AssetServer:      &assetserver.Options{Assets: assets},
		BackgroundColour: &options.RGBA{R: 17, G: 19, B: 24, A: 255},
		LogLevel:         logger.ERROR, LogLevelProduction: logger.ERROR,
		OnStartup:     func(ctx context.Context) { h.set(ctx) },
		OnBeforeClose: func(context.Context) bool { return a.BeforeClose() },
		OnShutdown:    func(context.Context) { a.Shutdown() },
		Bind:          []any{a},
		// Errors reach the UI as objects with a code, not as plain text.
		ErrorFormatter: func(err error) any { return domain.AsError(err) },
		Linux:          &linux.Options{Icon: icon, ProgramName: "dbnyawit", WebviewGpuPolicy: linux.WebviewGpuPolicyOnDemand},
		Windows:        &windows.Options{Theme: windows.SystemDefault, DisablePinchZoom: true},
	})
}
