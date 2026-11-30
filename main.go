//go:build !server

package main

import (
	"log"
	"os"
	"sync/atomic"
	"syscall"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/Andr0id88/hivemind/internal/overview"
	"github.com/Andr0id88/hivemind/internal/services"
)

// main starts the desktop app. The loopback web version, built with
// -tags server, starts from main_server.go with the same services.
func main() {
	if code, ok := subcommand(); ok {
		os.Exit(code)
	}
	hub, err := overview.Open(overview.DefaultPaths())
	if err != nil {
		log.Fatalf("hivemind: %v", err)
	}
	var restart atomic.Pointer[string]
	services.DesktopRestart = func(path string) {
		restart.Store(&path)
		application.Get().Quit()
	}
	app := application.New(application.Options{
		Name:        "Hivemind",
		Description: "Your AI coding agents in one view",
		Services:    services.All(hub),
		Assets:      application.AssetOptions{Handler: application.AssetFileServerFS(assets)},
	})
	// GTK draws what the page's CSS cannot reach (an open dropdown list,
	// the title bar). The app is always dark, so GTK is too; an old ui.theme
	// value in prefs.json or config.toml is accepted and ignored.
	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		application.InvokeAsync(func() { setColorScheme("dark") })
	})
	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "Hivemind",
		Width:            1400,
		Height:           900,
		MinWidth:         960,
		MinHeight:        600,
		BackgroundColour: application.NewRGB(0x10, 0x15, 0x1c),
		URL:              "/",
	})
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
	if path := restart.Load(); path != nil {
		if err := syscall.Exec(*path, append([]string{*path}, os.Args[1:]...), os.Environ()); err != nil {
			log.Fatalf("restart failed; launch %s manually: %v", *path, err)
		}
	}
}
