// SQL Server signs its own certificate at each start, at times with a negative
// serial number. Go refuses to read those; every other check stays.
//
//go:debug x509negativeserial=1

// DBNyawit is a lightweight desktop client for MySQL, MariaDB and SQL Server.
package main

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"syscall"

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
	// A terminate signal (logout, kill) must not wait for a confirmation.
	term := make(chan os.Signal, 1)
	signal.Notify(term, syscall.SIGTERM, os.Interrupt)
	go func() { <-term; a.Quit() }()
	return wails.Run(&options.App{
		Title: app.Name, Width: size.WindowWidth, Height: size.WindowHeight, MinWidth: 1024, MinHeight: 700, WindowStartState: state,
		AssetServer:      &assetserver.Options{Assets: assets},
		BackgroundColour: &options.RGBA{R: 15, G: 21, B: 19, A: 255},
		LogLevel:         logger.ERROR, LogLevelProduction: logger.ERROR,
		OnStartup:      func(ctx context.Context) { h.set(ctx) },
		OnBeforeClose:  func(context.Context) bool { return a.BeforeClose() },
		OnShutdown:     func(context.Context) { a.Shutdown() },
		Bind:           []any{a},
		ErrorFormatter: formatError,
		// Painting this flat interface on the CPU is smoother without a good GPU and
		// needs about 130 MiB less: docs/decisions/0005.
		Linux:   &linux.Options{Icon: icon, ProgramName: "dbnyawit", WebviewGpuPolicy: linux.WebviewGpuPolicyNever},
		Windows: &windows.Options{Theme: windows.SystemDefault, DisablePinchZoom: true},
	})
}

// formatError sends the structured error as JSON text: the Wails runtime wraps
// whatever it gets in new Error(...), which would flatten an object.
func formatError(err error) any {
	b, e := json.Marshal(domain.AsError(err))
	if e != nil {
		return err.Error()
	}
	return string(b)
}
